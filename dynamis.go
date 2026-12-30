package main

// Captura direta do Dynamis ECG (validada no aparelho real com simulador em
// 28/12/2026, ver analise-dynamis/conclusoes.md secoes 10-12).
//
// Protocolo: porta COM 460800 baud 8N1 sem controle de fluxo.
//   parar:    06 01 03 A6 2F 00 7B
//   combinado:01 05 90 00 20 21 22 C2  (3 rodadas, resposta de 23 bytes)
//   iniciar:  01 03 A6 30 00 7A
// Depois chegam pacotes de 21 bytes: 14 <flags|0x0D> + 18 bytes de dados +
// CRC. O nibble baixo do segundo byte e sempre 0xD; os bits altos sao flags
// do aparelho (0x2D/0xAD no uso normal; 0x6D/0xED com derivacao solta/
// saturada, captura6 de 28/12/2026). Aceitar so 2D/AD congelava a tela
// inteira quando um eletrodo soltava, embora o aparelho nunca pare de
// transmitir. Nao ha mapeamento bit->derivacao conhecido das flags: a
// derivacao solta e nomeada pela saturacao do canal bruto (0 ou 4095),
// e flags fora de 2D/AD de forma sustentada tambem contam como eletrodo
// solto/saturado do aparelho. Teste real da v0.3.5: apos o reset com o
// cabo ainda solto, nem saturacao nem flags indicam solto (o aparelho
// "esquece" o eletrodo solto; so satura de novo quando o cabo volta).
// Por isso o estado solto e uma TRAVA (v0.3.6): uma vez detectado, so
// limpa com sinal plausivel e estavel na derivacao que estava solta.
// Teste real da v0.3.6 (log de diagnostico, V1): a trava manteve o
// solto, mas nao limpou quando a derivacao voltou a ler na mesma sessao
// pos-reconexao (saturacao nos primeiros segundos rearme a exigencia de
// outra reconexao) e disparou reconexao desnecessaria com tudo normal.
// Desde a v0.3.7 a plausibilidade estavel da derivacao nomeada e o
// criterio decisivo de limpeza.
// Os 18 bytes sao um fluxo de bits little-endian: sequencia de 12 bits +
// 10 valores brutos de 12 bits (raw[0..9]), a ~1200 pacotes/s.
// raw[9] e referencia/status do aparelho, nao entra em derivacao nenhuma.
// A escala absoluta (contagens/mV) ainda nao foi calibrada: os valores sao
// contagens centradas (+-2048), nao mV.

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var (
	dynCmdStop     = []byte{0x06, 0x01, 0x03, 0xA6, 0x2F, 0x00, 0x7B}
	dynCmdCombined = []byte{0x01, 0x05, 0x90, 0x00, 0x20, 0x21, 0x22, 0xC2}
	dynCmdStart    = []byte{0x01, 0x03, 0xA6, 0x30, 0x00, 0x7A}
)

const (
	dynPacketSize   = 21
	dynSampleRateHz = 1200
	dynBufferSecs   = 60 // buffer circular de amostras e do binario bruto

	// Tempo minimo com a porta FECHADA antes de reabrir. Teste real
	// (28/12/2026): derivacao que soltou e foi reconectada nao voltava a
	// ler com Parar->Iniciar imediato; so voltava fechando o programa
	// inteiro e abrindo de novo. A diferenca pratica e o tempo com o
	// handle fechado (linhas de controle caidas) enquanto a pessoa
	// reabre o programa e clica de novo: o front-end do aparelho
	// precisa desse tempo para descarregar e sair da saturacao.
	// Pausa escalonada (v0.3.8, aprovado para testar pausa menor sem
	// perder a recuperacao que os 4 s ja provaram): a primeira
	// tentativa de reconexao com derivacao solta espera 2 s de porta
	// fechada; se continuar saturado/solto, as seguintes escalam para
	// 4 s e depois 6 s (teto). Ao recuperar e limpar a trava, a
	// proxima ocorrencia volta a comecar em 2 s. Ver takeDwellLocked.

	// Reconexao automatica (v0.3.4; ciclo de 20 s reduzido para 5 s na
	// v0.3.9 a pedido, para testar no aparelho): derivacao solta
	// CONFIRMADA (saturacao/flags anormais/sinal implausivel) dispara o
	// Reconectar aparelho sozinho 5 s depois da deteccao, para a leitura
	// voltar sem clique depois que o eletrodo e reconectado. Os 2 s de
	// estabilidade evitam disparo por transiente. Trava em recuperacao
	// limpa (flags normais, sem saturacao, sinal plausivel contando os
	// 3 s de estabilidade) NAO agenda nem dispara: com ciclo curto, o
	// vigia interromperia a recuperacao em andamento (ver looseConfirmed).
	dynAutoReconnectEvery = 5 * time.Second
	// Reset curto provado no simulador (29/12/2026): derivacao solta
	// nao voltou ao reconectar; parar, esperar 500 ms e iniciar SEM
	// fechar a porta recuperou o canal. E a primeira tentativa de
	// recuperacao; se continuar solto confirmado, a seguinte fecha e
	// reabre a porta com a pausa de descarga (fallback).
	dynShortResetPause = 500 * time.Millisecond
	// v0.10.0 (diagnostico de 29/12/2026): o reset curto unico
	// disparava 5 s apos a derivacao soltar, ainda com o cabo fora
	// (flags anormais e canal saturado durante toda a avaliacao);
	// as flags so normalizaram depois da avaliacao vencida e o
	// programa fechou a porta 0-1 s depois, sem tentar o reset
	// curto com o cabo de volta (a condicao provada no teste) e
	// sem dar tempo a plausibilidade. Agora o reset curto repete
	// com pausas crescentes antes de qualquer fechar/reabrir.
	dynShortResetEvalGrace = 8 * time.Second // carencia com flags/saturacao limpas
	// v0.9.8: depois do reset curto, avaliar so amostras novas por
	// esta janela antes de confirmar falha/fallback. Sem isto, as
	// amostras saturadas anteriores no buffer faziam o vigia fechar
	// a porta em ~5 s, antes da trava limpar (plausivel + 3 s).
	dynShortResetEvalFor   = 8 * time.Second
	dynAutoLooseStableFor  = 2 * time.Second
	dynAutoWatcherInterval = 250 * time.Millisecond

	// Recuperado so apos este tempo estavel com flags normais, nenhum
	// canal saturado E sinal plausivel na derivacao que estava solta
	// (ver looseLocked; plausibilidade estavel e o criterio decisivo).
	dynLooseRecoveredStableFor = 3 * time.Second

	// Inicio automatico (v0.3.7): ao abrir, o programa ja comeca a ler
	// o Dynamis na porta salva, sem clique. Se a porta nao abrir ou o
	// aparelho nao responder, mostra o erro na tela e tenta de novo
	// neste intervalo, ate conseguir ou ate clicarem em Parar.
	dynRetryEvery = 15 * time.Second
)

// degraus da pausa de descarga com a porta fechada (v0.3.8)
var dynDwellSteps = []time.Duration{2 * time.Second, 4 * time.Second, 6 * time.Second}

// pausas do reset curto sem fechar a porta, em ordem (v0.10.0):
// repete antes do fallback, porque a primeira tentativa pode cair
// com o cabo ainda fora; as seguintes pegam o cabo ja reconectado
var dynShortResetPauses = []time.Duration{dynShortResetPause, time.Second, 2 * time.Second}

// intervalo entre novas tentativas de inicio; ECG_DESKTOP_RETRY_SECONDS
// permite encurtar em teste automatizado.
func dynRetryInterval() time.Duration {
	if v := os.Getenv("ECG_DESKTOP_RETRY_SECONDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return time.Duration(n) * time.Second
		}
	}
	return dynRetryEvery
}

// porta salva na configuracao, normalizada; padrao COM9
func dynSavedPort() string {
	port := strings.ToUpper(strings.TrimSpace(cfg.DynamisPort))
	if !strings.HasPrefix(port, "COM") {
		return "COM9"
	}
	return port
}

// ordem das 12 derivacoes no .ecgpack e nos endpoints
var dynLeadNames = []string{"D1", "D2", "D3", "AVR", "AVL", "AVF", "V1", "V2", "V3", "V4", "V5", "V6"}

// raw[0..9] -> indice em dynLeadNames da derivacao direta (-1: sem derivacao;
// raw[2] so alimenta o canal extra e raw[9] e status)
var dynRawLead = [10]int{0, 1, -1, 10, 7, 8, 9, 6, 11, -1}

type dynSample struct {
	seq   int
	flags byte      // segundo byte do pacote (flags do aparelho, nibble baixo 0xD)
	leads [12]int16 // D1 D2 D3 AVR AVL AVF V1 V2 V3 V4 V5 V6, em contagens
	// sat: bit i ligado se a derivacao i (indice em dynLeadNames) veio de
	// canal bruto saturado (raw 0 ou 4095) neste pacote. So as derivacoes
	// diretas tem canal proprio; D3/AVR/AVL/AVF sao calculadas de D1/D2.
	sat uint16
}

func dynClamp(v float64) int16 {
	if v > 2047 {
		return 2047
	}
	if v < -2048 {
		return -2048
	}
	return int16(math.Round(v))
}

// decodifica um pacote de 21 bytes ja alinhado (cabecalho conferido fora)
func dynDecodePacket(pkt []byte) dynSample {
	var vals [11]int // sequencia + raw[0..9]
	bitPos := 0
	for i := range vals {
		v := 0
		for b := 0; b < 12; b++ {
			byteIdx := 2 + (bitPos+b)/8
			bitIdx := uint((bitPos + b) % 8)
			if pkt[byteIdx]>>bitIdx&1 == 1 {
				v |= 1 << uint(b)
			}
		}
		vals[i] = v
		bitPos += 12
	}
	raw := vals[1:]
	d1 := float64(2047 - raw[0])
	d2 := float64(2047 - raw[1])
	s := dynSample{seq: vals[0], flags: pkt[1]}
	// canal bruto -> indice da derivacao direta correspondente (-1: nenhum)
	for rawIdx, leadIdx := range dynRawLead {
		if leadIdx >= 0 && (raw[rawIdx] == 0 || raw[rawIdx] == 4095) {
			s.sat |= 1 << uint(leadIdx)
		}
	}
	s.leads[0] = dynClamp(d1)                         // D1
	s.leads[1] = dynClamp(d2)                         // D2
	s.leads[2] = dynClamp(d2 - d1)                    // D3
	s.leads[3] = dynClamp(-1 - math.Round((d1+d2)/2)) // AVR
	s.leads[4] = dynClamp(d1 - d2/2)                  // AVL
	s.leads[5] = dynClamp(d2 - d1/2)                  // AVF
	s.leads[6] = dynClamp(float64(2047 - raw[7]))     // V1
	s.leads[7] = dynClamp(float64(2047 - raw[4]))     // V2
	s.leads[8] = dynClamp(float64(2047 - raw[5]))     // V3
	s.leads[9] = dynClamp(float64(2047 - raw[6]))     // V4
	s.leads[10] = dynClamp(float64(2047 - raw[3]))    // V5
	s.leads[11] = dynClamp(float64(2047 - raw[8]))    // V6
	return s
}

// Cabecalho do pacote: 0x14 + byte com nibble baixo 0xD. Os bits altos do
// segundo byte sao flags (eletrodo solto/saturacao etc.): 2D/AD normal,
// 6D/ED com derivacao solta. Exigir 2D/AD rejeitava todos os pacotes com
// eletrodo solto e congelava a tela; a protecao contra cabecalho falso
// dentro dos dados e a coerencia da sequencia (confirmacao pelo pacote
// seguinte), nao o valor exato das flags.
func dynIsHeader(b []byte, i int) bool {
	return i+1 < len(b) && b[i] == 0x14 && b[i+1]&0x0F == 0x0D
}

// Parser de fluxo com ressincronizacao. Aceita pacote fora de sequencia
// somente se o pacote seguinte confirmar o alinhamento (cabecalho +
// sequencia seguinte), para nao sincronizar em cabecalho falso dentro dos
// dados. Conta pacotes perdidos pelo salto da sequencia de 12 bits.
type dynParser struct {
	buf       []byte
	haveSeq   bool
	lastSeq   int
	packets   int64
	lost      int64
	resyncs   int64
	discarded int64 // bytes jogados fora ao ressincronizar
}

type dynParsed struct {
	sample dynSample
	raw    []byte
}

func (p *dynParser) feed(data []byte, flush bool) []dynParsed {
	p.buf = append(p.buf, data...)
	out := []dynParsed{}
	for {
		// procura o cabecalho
		idx := -1
		for i := 0; i+1 < len(p.buf); i++ {
			if dynIsHeader(p.buf, i) {
				idx = i
				break
			}
		}
		if idx < 0 {
			// guarda um possivel 0x14 final esperando o proximo byte
			keep := 0
			if n := len(p.buf); n > 0 && p.buf[n-1] == 0x14 && !flush {
				keep = 1
			}
			p.discarded += int64(len(p.buf) - keep)
			p.buf = append(p.buf[:0], p.buf[len(p.buf)-keep:]...)
			break
		}
		if idx > 0 {
			p.discarded += int64(idx)
			if p.haveSeq {
				p.resyncs++
			}
			p.buf = p.buf[idx:]
		}
		if len(p.buf) < dynPacketSize {
			if flush {
				p.discarded += int64(len(p.buf))
				p.buf = p.buf[:0]
			}
			break
		}
		sample := dynDecodePacket(p.buf[:dynPacketSize])
		if !p.haveSeq && len(p.buf) >= 2*dynPacketSize {
			// sincronizacao inicial tambem exige confirmacao: com as flags
			// livres no nibble alto, um 14 ?D dentro dos dados e mais
			// provavel; so aceita se o pacote seguinte alinhar na sequencia
			confirmed := dynIsHeader(p.buf, dynPacketSize) &&
				dynDecodePacket(p.buf[dynPacketSize:2*dynPacketSize]).seq == (sample.seq+1)%4096
			if !confirmed {
				p.discarded++
				p.resyncs++
				p.buf = p.buf[1:]
				continue
			}
		}
		if !p.haveSeq && len(p.buf) < 2*dynPacketSize && !flush {
			break // espera o pacote seguinte para confirmar o alinhamento
		}
		if p.haveSeq {
			expected := (p.lastSeq + 1) % 4096
			if sample.seq != expected {
				// desalinhado ou pacote perdido: so aceita com confirmacao
				// do pacote seguinte; sem dados suficientes, espera mais.
				if len(p.buf) < 2*dynPacketSize && !flush {
					break
				}
				confirmed := false
				if len(p.buf) >= 2*dynPacketSize && dynIsHeader(p.buf, dynPacketSize) {
					next := dynDecodePacket(p.buf[dynPacketSize : 2*dynPacketSize])
					confirmed = next.seq == (sample.seq+1)%4096
				}
				if !confirmed {
					// cabecalho falso ou pacote corrompido: pula 1 byte e procura de novo
					p.discarded++
					p.resyncs++
					p.buf = p.buf[1:]
					continue
				}
				gap := (sample.seq - expected + 4096) % 4096
				if gap < 2048 {
					p.lost += int64(gap)
				}
			}
		}
		raw := append([]byte{}, p.buf[:dynPacketSize]...)
		out = append(out, dynParsed{sample: sample, raw: raw})
		p.packets++
		p.lastSeq = sample.seq
		p.haveSeq = true
		p.buf = p.buf[dynPacketSize:]
	}
	// nao deixa o buffer crescer sem limite se vier lixo continuo
	if len(p.buf) > 1<<20 {
		p.discarded += int64(len(p.buf))
		p.buf = p.buf[:0]
		p.haveSeq = false
	}
	return out
}

// ---------- reconexao automatica com derivacao solta ----------
//
// Logica pura e testavel sem aparelho: o vigia alimenta tick() com o
// relogio e o estado atual; tick() diz se e hora de reconectar.
// Ciclo: derivacao solta confirmada -> 2 s estavel (anti-transiente)
// -> contagem ate 5 s da deteccao -> reconecta. Se depois da
// reconexao continuar solta confirmada, o ciclo recomeca (nova
// deteccao + 5 s), indefinidamente, como pedido. Sem solto confirmado
// (inclui trava em recuperacao limpa), zera tentativas e relogio.
type dynAutoState struct {
	looseSince time.Time
	deadline   time.Time
	attempt    int
	deferred   bool // prazo vencido, esperando a gravacao terminar
}

func (a *dynAutoState) resetClock() {
	a.looseSince = time.Time{}
	a.deadline = time.Time{}
	a.deferred = false
}

func (a *dynAutoState) reset() {
	a.resetClock()
	a.attempt = 0
}

// tick retorna true quando deve disparar a reconexao agora.
func (a *dynAutoState) tick(now time.Time, enabled, runningSerial bool, looseCount int, recording bool) bool {
	if !enabled || !runningSerial {
		a.resetClock()
		return false
	}
	if looseCount == 0 {
		a.reset()
		return false
	}
	if a.looseSince.IsZero() {
		a.looseSince = now
		return false
	}
	if now.Sub(a.looseSince) < dynAutoLooseStableFor {
		return false
	}
	if a.deadline.IsZero() {
		a.deadline = a.looseSince.Add(dynAutoReconnectEvery)
	}
	if now.Before(a.deadline) {
		a.deferred = false
		return false
	}
	if recording {
		a.deferred = true
		return false
	}
	a.attempt++
	a.resetClock()
	return true
}

// segundos ate a reconexao automatica (-1: nenhuma agendada)
func (a *dynAutoState) secondsLeft(now time.Time) int {
	if a.looseSince.IsZero() {
		return -1
	}
	deadline := a.deadline
	if deadline.IsZero() {
		deadline = a.looseSince.Add(dynAutoReconnectEvery)
	}
	left := deadline.Sub(now)
	if left <= 0 {
		return 0
	}
	return int(left.Seconds()) + 1
}

func dynAutoReconnectEnabled() bool {
	return cfg.DynamisAutoReconnect == nil || *cfg.DynamisAutoReconnect
}

// vigia: roda desde a abertura do programa, so age com captura serial
// rodando (nunca na reproducao de .bin, nunca apos Parar).
func init() {
	go func() {
		ticker := time.NewTicker(dynAutoWatcherInterval)
		defer ticker.Stop()
		for now := range ticker.C {
			dynCap.autoTick(now)
		}
	}()
}

// Nova tentativa de inicio vencida? Com wantRunning ligado e estado de
// erro (porta nao abriu/aparelho nao respondeu), agenda e dispara a
// reconexao sozinho a cada dynRetryInterval, ate conseguir. Parar
// desliga wantRunning e nada reinicia sozinho. Chamar com mutex segurado;
// se disparar, ja deixa o estado em "conectando" e retorna a geracao.
func (c *dynCapture) retryDueLocked(now time.Time) (bool, int64, string) {
	if !c.wantRunning || c.replay || c.state != dynStateError {
		return false, 0, ""
	}
	if c.retryAt.IsZero() {
		c.retryAt = now.Add(dynRetryInterval())
		return false, 0, ""
	}
	if now.Before(c.retryAt) {
		return false, 0, ""
	}
	port := c.port
	if c.selectionLocked() == deviceAuto || isUSBDevice(c.deviceLocked()) {
		port = "" // automatico refaz a deteccao; v6 e USB, sem COM
	} else if c.deviceLocked() == deviceDynamis && !strings.HasPrefix(port, "COM") {
		port = dynSavedPort()
	}
	gen := c.beginTransitionLocked(port, false)
	if gen == 0 {
		return false, 0, ""
	}
	c.retryAt = time.Time{}
	if c.selectionLocked() == deviceAuto {
		c.message = fmt.Sprintf("Tentando detectar o aparelho de novo (tentativa %d)…", c.retryAttempt+1)
	} else {
		c.message = fmt.Sprintf("Tentando conectar de novo no %s (tentativa %d)…", deviceDisplayName(c.deviceLocked()), c.retryAttempt+1)
	}
	return true, gen, port
}

// Inicio automatico ao abrir o programa: comeca a ler o Dynamis na
// porta salva (padrao COM9), sem clique. Erro vira nova tentativa pelo
// vigia (retryDueLocked), com a mensagem clara na tela.
func dynAutoStart() {
	device := savedDevice()
	port := dynSavedPort()
	if device == deviceWinCardio {
		port = wcSavedPort() // pode ser "": detecta sozinho
	}
	if isUSBDevice(device) {
		port = "" // USB, sem porta COM
	}
	if device == deviceAuto {
		port = "" // sonda as portas e identifica o aparelho
	}
	dynCap.mu.Lock()
	dynCap.wantRunning = true
	dynCap.retryAttempt = 0
	dynCap.retryAt = time.Time{}
	dynCap.mu.Unlock()
	gen := dynCap.beginTransitionDevice(port, false, device)
	if gen == 0 {
		return
	}
	dynCap.mu.Lock()
	if device == deviceAuto {
		dynCap.message = "Detectando o aparelho conectado…"
	} else {
		dynCap.message = "Iniciando a captura do " + deviceDisplayName(device) + " automaticamente…"
	}
	dynCap.mu.Unlock()
	go startSessionForDevice(gen, port)
}

// despacha a sessao pela escolha do seletor; no automatico, detecta
// primeiro e so entao entra na sessao do aparelho identificado
func startSessionForDevice(gen int64, port string) {
	dynCap.mu.Lock()
	selection := dynCap.selectionLocked()
	device := dynCap.deviceLocked()
	dynCap.mu.Unlock()
	if selection == deviceAuto {
		autoStartSession(gen)
		return
	}
	if device == deviceWinCardio {
		wcStartSession(gen, port)
		return
	}
	if device == deviceWinCardioV6 {
		wc6StartSession(gen, "")
		return
	}
	if device == deviceWinCardioRev2 {
		rev2StartSession(gen, "")
		return
	}
	dynStartSession(gen, port)
}

func (c *dynCapture) autoTick(now time.Time) {
	c.mu.Lock()
	runningSerial := c.state == dynStateRunning && !c.replay && c.deviceLocked() == deviceDynamis
	loose := 0
	// so solto CONFIRMADO agenda/dispara: trava em recuperacao limpa
	// (sinal plausivel contando a estabilidade) nao pode ser
	// interrompida pelo ciclo curto de 5 s
	if runningSerial && c.looseLocked(now) && c.looseConfirmed {
		loose = 1
	}
	enabled := dynAutoReconnectEnabled()
	fire := c.auto.tick(now, enabled, runningSerial, loose, c.recording > 0)
	port := c.port
	attempt := c.auto.attempt
	stage := c.recoveryStage
	evalExpired := stage >= 1 && !c.shortResetEvalUntil.IsZero() && !now.Before(c.shortResetEvalUntil)
	recording := c.recording > 0
	fireRetry, retryGen, retryPort := c.retryDueLocked(now)
	diagLine := c.diagLineLocked(now)
	c.mu.Unlock()
	if diagLine != "" {
		c.diagAppend(diagLine)
	}
	if fireRetry {
		go startSessionForDevice(retryGen, retryPort)
	}
	// v0.10.0: avaliacao do reset curto vencida e solto ainda
	// confirmado: a proxima tentativa e imediata (outro reset
	// curto, se ainda houver; senao o fallback), sem esperar outro
	// ciclo de 5 s — o cabo pode ter voltado nesse meio-tempo
	if !fire && enabled && runningSerial && loose == 1 && !recording && evalExpired {
		fire = true
		if attempt == 0 {
			attempt = stage + 1
		}
	}
	if !fire {
		return
	}
	// reset curto sem fechar a porta (provado no simulador),
	// repetido com pausas crescentes; fechar/reabrir so depois de
	// esgotar as tentativas curtas e confirmar a falha
	if c.tryShortReset(attempt, false) {
		return
	}
	if c.shortResetEvaluating() {
		return // avaliando o reset curto: fallback so apos confirmar falha
	}
	c.logShortResetFailureIfDue()
	gen := c.beginTransition(port, false)
	if gen == 0 {
		return // outra operacao em andamento; o proximo ciclo tenta de novo
	}
	c.diagAppend(fmt.Sprintf("%s EVENTO reconexao automatica disparada (tentativa %d, porta %s) [fallback: fechar/reabrir a porta]",
		time.Now().Format("2006-01-02 15:04:05"), attempt, port))
	c.mu.Lock()
	c.message = fmt.Sprintf("Derivacao solta: reconectando automaticamente (tentativa %d)…", attempt)
	c.mu.Unlock()
	go startSessionForDevice(gen, port)
}

// tryShortReset tenta recuperar a derivacao solta do Dynamis sem
// fechar a porta: parar, esperar a pausa da tentativa (500 ms, 1 s,
// 2 s) e iniciar na mesma porta aberta (500 ms provado no simulador
// em 29/12/2026, com o cabo ja reconectado). Retorna false sem
// fazer nada se nao for o caso (outro aparelho, parado, reproducao,
// reset ja em andamento ou tentativas curtas esgotadas nesta
// ocorrencia: ai quem chama segue para fechar/reabrir, o fallback).
// A trava, o aviso e o botao Reconectar continuam iguais; se o
// sinal voltar plausivel e estavel, looseLocked limpa a trava.
func (c *dynCapture) tryShortReset(attempt int, manual bool) bool {
	c.mu.Lock()
	if c.state != dynStateRunning || c.replay || c.deviceLocked() != deviceDynamis ||
		c.serial == nil || c.shortResetting || c.recoveryStage >= len(dynShortResetPauses) || !c.looseLatched {
		c.mu.Unlock()
		return false
	}
	serial := c.serial
	gen := c.gen
	port := c.port
	pause := dynShortResetPauses[c.recoveryStage]
	c.shortResetting = true
	c.recoveryStage++ // conta as tentativas curtas desta ocorrencia
	stage := c.recoveryStage
	c.shortResetEvalUntil = time.Now().Add(pause + dynShortResetEvalFor)
	c.shortResetFailLogged = false
	c.auto.resetClock() // nao herdar prazo antigo durante a avaliacao
	if manual {
		c.message = "Derivacao solta: tentando recuperar sem fechar a porta…"
	} else {
		c.message = fmt.Sprintf("Derivacao solta: tentando recuperar sem fechar a porta (tentativa %d)…", attempt)
	}
	c.mu.Unlock()
	c.diagAppend(fmt.Sprintf("%s EVENTO recuperacao Dynamis etapa 1/2: reset curto SEM fechar a porta (parar, %s, iniciar; tentativa curta %d/%d, porta %s; avaliando amostras novas por %s antes de qualquer fallback)",
		time.Now().Format("2006-01-02 15:04:05"), pause, stage, len(dynShortResetPauses), port, dynShortResetEvalFor))
	go func() {
		_, stopErr := serial.Write(dynCmdStop)
		time.Sleep(pause)
		serial.Purge()
		_, startErr := serial.Write(dynCmdStart)
		c.mu.Lock()
		c.shortResetting = false
		same := c.gen == gen && c.serial == serial && c.state == dynStateRunning
		if same && stopErr == nil && startErr == nil {
			// fronteira de sessao no buffer e trava liberada para
			// limpar com sinal plausivel estavel, como na reconexao
			c.noteSessionStartedLocked()
			c.recoveryStage = stage
			c.shortResetEvalUntil = time.Now().Add(dynShortResetEvalFor)
			c.message = "Leitura reiniciada sem fechar a porta; avaliando a derivacao…"
		}
		c.mu.Unlock()
		if same && (stopErr != nil || startErr != nil) {
			// reset curto falhou ao escrever: fallback imediato
			// fechando e reabrindo a porta
			c.diagAppend(fmt.Sprintf("%s EVENTO reset curto falhou (%v/%v); fechando e reabrindo a porta",
				time.Now().Format("2006-01-02 15:04:05"), stopErr, startErr))
			gen2 := c.beginTransition(port, false)
			if gen2 != 0 {
				go startSessionForDevice(gen2, port)
			}
		}
	}()
	return true
}

func (c *dynCapture) shortResetEvaluating() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.recoveryStage >= 1 && !c.shortResetEvalUntil.IsZero() && time.Now().Before(c.shortResetEvalUntil)
}

// registra uma unica vez que a avaliacao terminou sem recuperar;
// so depois disso o fallback fechar/reabrir pode disparar
func (c *dynCapture) logShortResetFailureIfDue() {
	c.mu.Lock()
	due := c.recoveryStage >= 1 && c.looseLatched && !c.shortResetEvalUntil.IsZero() &&
		!time.Now().Before(c.shortResetEvalUntil) && !c.shortResetFailLogged
	if due {
		c.shortResetFailLogged = true
	}
	port := c.port
	stage := c.recoveryStage
	leads := append([]string{}, c.looseLeadNames...)
	c.mu.Unlock()
	if due && stage < len(dynShortResetPauses) {
		c.diagAppend(fmt.Sprintf("%s EVENTO recuperacao Dynamis etapa 1/2: tentativa curta %d/%d nao recuperou apos avaliar amostras novas (derivacoes %v, porta %s); proxima tentativa e outro reset curto, sem fechar a porta",
			time.Now().Format("2006-01-02 15:04:05"), stage, len(dynShortResetPauses), leads, port))
	} else if due {
		c.diagAppend(fmt.Sprintf("%s EVENTO recuperacao Dynamis etapa 1/2 nao recuperou apos avaliar amostras novas (derivacoes %v, porta %s); liberado fallback etapa 2/2 fechar/reabrir a porta",
			time.Now().Format("2006-01-02 15:04:05"), leads, port))
	}
}

// ---------- log de diagnostico ----------
//
// 1 linha por segundo enquanto captura/reconecta ou ha trava de solto:
// flags, canais saturados, estado da trava e contagem da automatica,
// mais linhas de EVENTO nas reconexoes. Fica na memoria (ultimas 5000
// linhas) e em arquivo ao lado do executavel, para enviar se o status
// ainda inverter. Sem dado de paciente (so estado do aparelho/tela).

var dynDiagLogPath = func() string {
	exe, err := os.Executable()
	if err == nil && exe != "" {
		return filepath.Join(filepath.Dir(exe), "ecg-desktop-diagnostico.log")
	}
	return "ecg-desktop-diagnostico.log"
}()

func (c *dynCapture) diagAppend(line string) {
	c.diagMu.Lock()
	defer c.diagMu.Unlock()
	c.diagLines = append(c.diagLines, line)
	if len(c.diagLines) > 5000 {
		c.diagLines = append([]string{}, c.diagLines[len(c.diagLines)-5000:]...)
	}
	if c.diagCaptureOn.Load() {
		c.diagCaptureLines = append(c.diagCaptureLines, line)
		if len(c.diagCaptureLines) > diagCaptureMaxLines {
			excesso := len(c.diagCaptureLines) - diagCaptureMaxLines
			c.diagCaptureDropped += excesso
			c.diagCaptureLines = append([]string{}, c.diagCaptureLines[excesso:]...)
		}
	}
	if f, err := os.OpenFile(dynDiagLogPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600); err == nil {
		_, _ = f.WriteString(line + "\r\n")
		_ = f.Close()
	}
}

// linha de diagnostico do segundo, ou "" se nao e hora/nao ha o que logar.
// Chamar com o mutex segurado; a escrita fica fora dele.
func (c *dynCapture) diagLineLocked(now time.Time) string {
	// com a captura de diagnostico ligada, loga 1 linha/s mesmo
	// parado: o relatorio precisa mostrar a transicao inteira
	if c.state == dynStateStopped && !c.looseLatched && !c.diagCaptureOn.Load() {
		return ""
	}
	if now.Sub(c.diagLastAt) < time.Second {
		return ""
	}
	c.diagLastAt = now
	saturated := c.saturatedLeadsLocked()
	evalLeft := -1
	if c.recoveryStage >= 1 && !c.shortResetEvalUntil.IsZero() {
		evalLeft = int(c.shortResetEvalUntil.Sub(now).Seconds())
		if evalLeft < 0 {
			evalLeft = 0
		}
	}
	ultimaAmostraHa := -1
	if !c.lastSampleAt.IsZero() {
		ultimaAmostraHa = int(now.Sub(c.lastSampleAt).Seconds())
	}
	estavelHa := -1
	if !c.cleanSince.IsZero() {
		estavelHa = int(now.Sub(c.cleanSince).Seconds())
	}
	return fmt.Sprintf("%s aparelho=%s fase=%s estado=%s porta=%s replay=%v flags=0x%02X flags_anormais=%v saturadas=%v trava_solto=%v derivacoes_travadas=%v esperando_reconexao=%v solto_confirmado=%v sinal_plausivel=%v plausivel_estavel_ha=%ds pausa_descarga=%ds proxima_pausa=%ds pacotes=%d perdidos=%d ressincronizacoes=%d descartados=%d amostras_sessao=%d ultima_amostra_ha=%ds auto_em=%ds tentativa=%d etapa_recuperacao=%d reset_curto=%v avaliando_reset_curto=%v avaliacao_restam=%ds ultimo_erro=%q msg=%q",
		now.Format("2006-01-02 15:04:05"), c.deviceLocked()+"/"+c.selectionLocked(), c.phase, c.state, c.port, c.replay,
		c.lastFlags, c.flagsAbnormalLocked(), saturated,
		c.looseLatched, c.looseLeadNames, c.looseNeedsReconnect, c.looseConfirmed,
		c.state == dynStateRunning && c.looseSignalPlausibleLocked(), estavelHa,
		int(c.dwellUsed/time.Second), int(c.nextDwellLocked()/time.Second), c.packets, c.lost, c.resyncs, c.discarded,
		c.sessionSamples, ultimaAmostraHa, c.auto.secondsLeft(now), c.auto.attempt, c.recoveryStage, c.shortResetting,
		c.recoveryStage >= 1 && !c.shortResetEvalUntil.IsZero() && now.Before(c.shortResetEvalUntil), evalLeft, c.lastErr, c.message)
}

func handleDynamisDiagLog(w http.ResponseWriter, r *http.Request) {
	dynCap.diagMu.Lock()
	text := strings.Join(dynCap.diagLines, "\r\n")
	dynCap.diagMu.Unlock()
	if text == "" {
		if data, err := os.ReadFile(dynDiagLogPath); err == nil {
			text = string(data)
		}
	}
	if text == "" {
		text = "Sem registro de diagnostico ainda. Inicie a captura direta e reproduza o problema.\r\n"
	} else if !strings.HasSuffix(text, "\n") {
		text += "\r\n"
	}
	if r.URL.Query().Get("save") == "1" {
		// janela propria do programa: grava em Downloads e avisa o
		// caminho, sem download de navegador
		dir := downloadsDir()
		if err := os.MkdirAll(dir, 0755); err != nil {
			writeJSON(w, 500, map[string]string{"error": "nao consegui acessar a pasta Downloads: " + err.Error()})
			return
		}
		path := filepath.Join(dir, "ecg-desktop-diagnostico.log")
		if err := os.WriteFile(path, []byte(text), 0644); err != nil {
			writeJSON(w, 500, map[string]string{"error": "nao consegui gravar o diagnostico em Downloads: " + err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "path": path})
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=ecg-desktop-diagnostico.log")
	_, _ = w.Write([]byte(text))
}

// ---------- gerenciador da captura ----------
//
// Estados: parado -> conectando -> rodando -> parando -> parado (ou erro).
// Os handlers HTTP nunca bloqueiam esperando handshake, leitura ou parada:
// respondem na hora com o estado e o trabalho roda em goroutine. A tela
// acompanha pelo status embutido na resposta de amostras.
//
// O mutex protege so o estado e o buffer circular, sempre por trechos
// curtos. Ninguem segura o mutex esperando goroutine (era o travamento do
// botao Parar na v0.3: stopLocked segurava o mutex e esperava a goroutine
// de leitura, que precisava do mesmo mutex para entregar amostras).

const (
	dynStateStopped    = "parado"
	dynStateConnecting = "conectando"
	dynStateRunning    = "rodando"
	dynStateStopping   = "parando"
	dynStateError      = "erro"
)

type dynCapture struct {
	mu     sync.Mutex
	state  string
	replay bool
	device string // aparelho da sessao: deviceDynamis ou deviceWinCardio
	// escolha do seletor: deviceAuto, deviceDynamis ou deviceWinCardio
	// (vazio nas sessoes antigas/testes = o aparelho da sessao)
	selection string
	// resultado da deteccao automatica da sessao atual
	detectedAuto bool
	bothDetected bool
	detectNote   string
	port         string
	// fase da sessao do v5: procurando/conectando/calibrando/
	// assentando/pronto; readyAt = quando o assentamento termina
	// (registrar tracado so libera depois); readyTotal = indice no
	// buffer a partir do qual o tracado ja esta assentado
	phase       string
	readyAt     time.Time
	readyTotal  int64
	calibration *wcCalibration
	// recalibracao entre pacientes/troca de cabo (v0.19.5): aviso
	// so no rodape, sem cartao grande; liberacao por estabilidade
	recalibrating       bool
	settleStableSince   time.Time
	settleReleasedEarly bool
	// latencia FTDI da porta do v5 (alvo 8 ms) e instancia do
	// registro para o caminho elevado de aplicar
	latencyMS       int
	latencyInstance string
	candidates      []string
	bufferDevice    string
	startedAt       time.Time
	lastErr         string
	message         string
	deviceHex       string
	gen             int64 // geracao da sessao; goroutines velhas nao mexem no estado

	serial serialPort
	stopCh chan struct{}
	doneCh chan struct{}

	portClosedAt time.Time // quando a porta foi fechada de verdade (dwell)
	// pausa de descarga escalonada (v0.3.8): indice do degrau da
	// proxima tentativa (2/4/6 s) e pausa usada na tentativa atual,
	// para a tela e o log mostrarem qual foi
	dwellStep int
	dwellUsed time.Duration

	// estatisticas publicadas pela goroutine de leitura (dona do parser)
	packets   int64
	lost      int64
	resyncs   int64
	discarded int64
	lastFlags byte // flags (2o byte) do pacote mais recente

	// buffer circular dos ultimos dynBufferSecs segundos
	ring    []dynSample
	rawRing [][]byte
	head    int // proxima posicao de escrita
	count   int
	total   int64 // total de amostras desde o inicio (indice p/ a tela)

	hrCache float64
	hrAt    time.Time

	auto      dynAutoState // reconexao automatica com derivacao solta
	recording int          // gravacoes de exame em andamento (adia a automatica)
	// recuperacao do Dynamis: quantas tentativas de reset curto sem
	// fechar a porta ja foram feitas nesta ocorrencia (pausas
	// crescentes); esgotadas, a proxima e fechar/reabrir (fallback).
	// Volta a 0 ao limpar a trava ou ao concluir sessao pelo fallback.
	recoveryStage        int
	shortResetting       bool
	shortResetEvalUntil  time.Time // fallback proibido ate aqui
	shortResetFailLogged bool

	// Inicio automatico (v0.3.7): wantRunning = a captura deve estar
	// rodando (ligado ao abrir o programa e nos botoes Iniciar/
	// Reconectar; desligado no Parar e na reproducao de .bin). Com ele
	// ligado, erro de abertura/sem resposta agenda nova tentativa em
	// retryAt, sem travar a tela.
	wantRunning  bool
	retryAt      time.Time
	retryAttempt int

	// Trava de estado solto (v0.3.6): liga na hora que ha canal saturado
	// ou flags anormais sustentadas e NAO desliga so porque saturacao/
	// flags sumiram (apos o reset com o cabo solto o aparelho nao indica
	// mais nada). So limpa com sinal plausivel e estavel na derivacao
	// que estava solta (v0.3.7: mesmo se a saturacao apareceu no inicio
	// da sessao pos-reconexao). Nao e zerada no resetLocked de
	// proposito: atravessa as reconexoes.
	looseLatched        bool
	looseLeadNames      []string // ultima(s) derivacao(oes) nomeada(s) solta(s)
	looseNeedsReconnect bool     // esperando uma reconexao para poder limpar
	cleanSince          time.Time
	// looseConfirmed: solto confirmado AGORA (saturacao, flags
	// anormais, sinal implausivel ou trava so pelas flags esperando
	// reconexao). Falso enquanto a trava esta em recuperacao limpa
	// (flags normais, sem saturacao, sinal plausivel contando a
	// estabilidade): o vigia de 5 s so agenda/dispara com confirmado,
	// para nao interromper a recuperacao. Atualizado em looseLocked.
	looseConfirmed bool
	// desde quando flags e saturacao estao limpas com a trava ligada
	// (cabo provavelmente de volta): carencia para a plausibilidade
	// assentar antes de confirmar solto e escalar (v0.10.0)
	looseCleanSince time.Time

	// continuidade do buffer entre sessoes (v0.3.9): o buffer dos
	// ultimos 60 s NAO e zerado na reconexao, para o Registrar exame nao
	// ficar sem tracado logo apos um reset. Se a janela gravada cruzar
	// a fronteira de uma reconexao, o manifest avisa a descontinuidade.
	lastSampleAt   time.Time
	gapAtTotal     int64   // indice total onde comecou a sessao atual
	gapSeconds     float64 // tempo sem amostras antes desta sessao
	sessionSamples int64   // amostras desde o inicio da sessao atual

	// diagnostico: 1 linha/s no log (memoria + arquivo ao lado do exe)
	diagMu     sync.Mutex
	diagLines  []string
	diagLastAt time.Time
	// captura de diagnostico delimitada pelo botao Diagnostico
	// (v0.9.9, ver diagnostico.go): enquanto ligada, toda linha do
	// log tambem entra no relatorio txt gerado ao finalizar
	diagCaptureOn            atomic.Bool
	diagCaptureStartedAt     time.Time
	diagCaptureLines         []string
	diagCaptureDropped       int
	diagCaptureStartSnapshot string
	diagLastReport           string
	diagLastReportName       string
}

var dynCap = &dynCapture{state: dynStateStopped, device: deviceDynamis, latencyMS: -1}

// aparelho da sessao atual (padrao Dynamis nas sessoes antigas/testes)
func (c *dynCapture) deviceLocked() string {
	if c.device == deviceWinCardio || c.device == deviceWinCardioV6 || c.device == deviceWinCardioRev2 {
		return c.device
	}
	return deviceDynamis
}

func (c *dynCapture) sampleRateLocked() int {
	return deviceSampleRate(c.deviceLocked())
}

// pronto para registrar tracado: rodando e, no v5, assentamento
// terminado (no Dynamis, rodando ja basta)
func (c *dynCapture) readyLocked() bool {
	if c.state != dynStateRunning {
		return false
	}
	if deviceCalibrated(c.deviceLocked()) && !c.replay {
		return !c.readyAt.IsZero() && !time.Now().Before(c.readyAt)
	}
	return true
}

// resetLocked zera as estatisticas da sessao, mas PRESERVA o buffer
// circular de amostras (v0.3.9): antes cada reconexao zerava os
// ultimos 60 s e o Registrar exame logo apos um reset falhava ou gravava
// so um pedaco, sem aviso claro na tela. A fronteira da sessao fica
// registrada (gapAtTotal/gapSeconds) para o manifest avisar se a
// janela gravada cruzar uma reconexao.
func (c *dynCapture) resetLocked() {
	c.packets, c.lost, c.resyncs, c.discarded = 0, 0, 0, 0
	c.lastFlags = 0
	c.lastErr = ""
	c.deviceHex = ""
	c.hrCache, c.hrAt = 0, time.Time{}
	c.sessionSamples = 0
	if c.ring == nil {
		c.ring = make([]dynSample, dynBufferSecs*dynSampleRateHz)
		c.rawRing = make([][]byte, dynBufferSecs*dynSampleRateHz)
	}
}

// clearBufferLocked apaga o buffer de amostras: usado na reproducao de
// .bin (teste sem aparelho nao mistura com a captura anterior).
func (c *dynCapture) clearBufferLocked() {
	c.head, c.count, c.total = 0, 0, 0
	c.lastSampleAt = time.Time{}
	c.gapAtTotal, c.gapSeconds, c.sessionSamples = 0, 0, 0
	c.resetLocked()
}

// appendParsed grava no buffer circular e publica as estatisticas do parser.
// Chamada so pela goroutine de leitura/reproducao da sessao atual.
type packetParser interface {
	feed(data []byte, flush bool) []dynParsed
	stats() (packets, lost, resyncs, discarded int64)
}

func (p *dynParser) stats() (int64, int64, int64, int64) {
	return p.packets, p.lost, p.resyncs, p.discarded
}

func (p *wcParser) stats() (int64, int64, int64, int64) {
	return p.packets, 0, p.resyncs, p.discarded
}

func (c *dynCapture) appendParsed(parsed []dynParsed, p packetParser) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ring == nil {
		c.resetLocked()
	}
	for _, item := range parsed {
		c.lastFlags = item.sample.flags
		c.ring[c.head] = item.sample
		c.rawRing[c.head] = item.raw
		c.head = (c.head + 1) % len(c.ring)
		if c.count < len(c.ring) {
			c.count++
		}
		c.total++
		c.sessionSamples++
	}
	if len(parsed) > 0 {
		c.lastSampleAt = time.Now()
	}
	if p != nil {
		c.packets, c.lost, c.resyncs, c.discarded = p.stats()
	}
}

// amostra pelo indice absoluto (total), se ainda estiver no buffer
func (c *dynCapture) atLocked(idx int64) (dynSample, []byte, bool) {
	startIdx := c.total - int64(c.count)
	if idx < startIdx || idx >= c.total || c.count == 0 {
		return dynSample{}, nil, false
	}
	pos := (c.head - c.count + int(idx-startIdx)) % len(c.ring)
	if pos < 0 {
		pos += len(c.ring)
	}
	return c.ring[pos], c.rawRing[pos], true
}

// ultimas n amostras (e pacotes brutos) em ordem
func (c *dynCapture) lastLocked(n int) ([]dynSample, [][]byte) {
	if n > c.count {
		n = c.count
	}
	samples := make([]dynSample, 0, n)
	raws := make([][]byte, 0, n)
	for idx := c.total - int64(n); idx < c.total; idx++ {
		s, raw, ok := c.atLocked(idx)
		if ok {
			samples = append(samples, s)
			raws = append(raws, raw)
		}
	}
	return samples, raws
}

// ultimas n amostras somente da sessao atual (apos o ultimo inicio/
// reset). A avaliacao de solto/recuperacao usa esta janela para nao
// ser contaminada por amostras saturadas anteriores ao reset curto,
// que continuam no buffer circular preservado.
func (c *dynCapture) lastSessionLocked(n int) ([]dynSample, [][]byte) {
	if int64(n) > c.sessionSamples {
		n = int(c.sessionSamples)
	}
	if n < 0 {
		n = 0
	}
	return c.lastLocked(n)
}

// FC estimada simples: picos de D2 nos ultimos 10 s, com cache de 1 s para
// o status nao pesar na tela.
func (c *dynCapture) heartRate() float64 {
	c.mu.Lock()
	if time.Since(c.hrAt) < time.Second {
		hr := c.hrCache
		c.mu.Unlock()
		return hr
	}
	rate := c.sampleRateLocked()
	samples, _ := c.lastLocked(10 * rate)
	c.mu.Unlock()

	hr := estimateHeartRateRate(samples, rate)
	c.mu.Lock()
	c.hrCache, c.hrAt = hr, time.Now()
	c.mu.Unlock()
	return hr
}

func estimateHeartRate(samples []dynSample) float64 {
	return estimateHeartRateRate(samples, dynSampleRateHz)
}

func estimateHeartRateRate(samples []dynSample, rate int) float64 {
	if rate <= 0 || len(samples) < 2*rate {
		return 0
	}
	// DII saturada/solta ou no trilho: nao estimar (FC fica "--")
	saturated := 0
	raw := make([]float64, len(samples))
	for i, s := range samples {
		raw[i] = float64(s.leads[1])
		if s.sat&(1<<1) != 0 || raw[i] > 1800 || raw[i] < -1800 {
			saturated++
		}
	}
	if saturated*50 > len(samples) {
		return 0
	}
	// estima sobre o sinal filtrado (60 Hz + muscular + base), igual
	// a tela; sem cabo, o ruido de rede some e nao inventa FC
	filtered := filterLeadDisplay(raw, rate, true, true)
	if len(filtered) > rate { // bordas do filtro fora da estimativa
		filtered = filtered[rate/2 : len(filtered)-rate/2]
		raw = raw[rate/2 : len(raw)-rate/2]
	}
	// ruido dominante: residuo (rede/muscular) muito maior que o
	// sinal filtrado = sem sinal valido, nao estimar
	var resSq, sigSq float64
	for i := range raw {
		d := raw[i] - filtered[i]
		resSq += d * d
		sigSq += filtered[i] * filtered[i]
	}
	if sigSq <= 0 || resSq > 10000*sigSq {
		return 0
	}
	step := rate / 300
	if step < 1 {
		step = 1
	}
	n := len(filtered) / step
	if n < 600 {
		return 0
	}
	vals := make([]float64, n)
	for i := 0; i < n; i++ {
		vals[i] = filtered[i*step]
	}
	sorted := append([]float64{}, vals...)
	sort.Float64s(sorted)
	median := sorted[n/2]
	max := sorted[n-1] - median
	if max < 30 { // sinal fraco demais para estimar
		return 0
	}
	thr := median + max*0.55
	peaks := []int{}
	for i := 1; i < n-1; i++ {
		if vals[i] > thr && vals[i] >= vals[i-1] && vals[i] >= vals[i+1] {
			if len(peaks) == 0 || i-peaks[len(peaks)-1] > 90 { // 300 Hz, teto 200 bpm
				peaks = append(peaks, i)
			}
		}
	}
	if len(peaks) < 2 {
		return 0
	}
	rr := make([]float64, 0, len(peaks)-1)
	for i := 1; i < len(peaks); i++ {
		rr = append(rr, float64(peaks[i]-peaks[i-1])/300)
	}
	sort.Float64s(rr)
	med := rr[len(rr)/2]
	if med <= 0 {
		return 0
	}
	// picos irregulares demais = ruido, nao batimento: nao inventar FC
	dev := make([]float64, len(rr))
	for i, v := range rr {
		dev[i] = math.Abs(v - med)
	}
	sort.Float64s(dev)
	if dev[len(dev)/2] > 0.25*med {
		return 0
	}
	return 60 / med
}

// Derivacoes diretas saturadas/soltas agora: canal bruto em 0 ou 4095 em
// pelo menos 20% das ultimas 300 amostras (0,25 s). Janela curta para a
// queda e a volta aparecerem na hora; o limiar evita piscar com um pacote
// isolado. Nomeia a derivacao; as flags (sem mapeamento bit->derivacao
// conhecido) entram separadas em flagsAbnormalLocked.
func (c *dynCapture) saturatedLeadsLocked() []string {
	out := []string{}
	if c.state != dynStateRunning || c.count == 0 {
		return out
	}
	n := c.sampleRateLocked() / 4
	if n < 75 {
		n = 75
	}
	samples, _ := c.lastSessionLocked(n)
	n = len(samples)
	if n == 0 {
		return out
	}
	var counts [12]int
	for _, s := range samples {
		for i := 0; i < 12; i++ {
			if s.sat&(1<<uint(i)) != 0 {
				counts[i]++
			}
		}
	}
	for i, name := range dynLeadNames {
		if counts[i]*5 >= n { // >= 20% da janela
			out = append(out, name)
		}
	}
	return out
}

// flags normais do aparelho em uso normal; qualquer outra (6D/ED na
// captura6) e indicacao de eletrodo solto/saturado.
func dynFlagsAbnormal(flags byte) bool {
	return flags != 0x2D && flags != 0xAD
}

// Flags anormais de forma sustentada: pelo menos metade das ultimas 300
// amostras (0,25 s) fora de 2D/AD. Com eletrodo solto o aparelho marca
// praticamente todo pacote (captura6), entao o limiar alto nao perde o
// caso real e ignora transiente isolado; o vigia ainda exige ~2 s de
// estabilidade antes de agendar a reconexao.
func (c *dynCapture) flagsAbnormalLocked() bool {
	if c.state != dynStateRunning || c.count == 0 || c.deviceLocked() != deviceDynamis {
		return false // v5 nao tem flags de eletrodo solto no pacote
	}
	samples, _ := c.lastSessionLocked(300)
	n := len(samples)
	if n == 0 {
		return false
	}
	abnormal := 0
	for _, s := range samples {
		if dynFlagsAbnormal(s.flags) {
			abnormal++
		}
	}
	return abnormal*2 >= n
}

// Sinal plausivel de ECG numa derivacao, nas ultimas amostras (ate 3 s):
// variacao compativel com tracado de verdade, nem linha quase reta (cabo
// fora apos o reset, canal flutuando dessaturado) nem ruido enorme.
// Calibrado nas capturas reais 4/6 (simulador, janela de 3 s): V5 normal
// pico a pico 607-747 contagens, desvio 62-76, |diff| medio ~6; D1 (bem
// menor) pico a pico ~215, desvio ~24. As faixas abaixo sao largas de
// proposito para nao prender a trava num tracado real de amplitude
// diferente; quem separa o caso relatado e o piso (reta) e o teto de
// ruido (flutuando).
func (c *dynCapture) leadPlausibleLocked(leadIdx int) bool {
	if c.sessionSamples < dynSampleRateHz { // menos de 1 s novo: nao julgar
		return false
	}
	samples, _ := c.lastSessionLocked(3 * dynSampleRateHz)
	n := len(samples)
	if n < dynSampleRateHz {
		return false
	}
	min, max := math.Inf(1), math.Inf(-1)
	sum, diffSum := 0.0, 0.0
	prev := 0.0
	for i, sm := range samples {
		v := float64(sm.leads[leadIdx])
		if v < min {
			min = v
		}
		if v > max {
			max = v
		}
		sum += v
		if i > 0 {
			diffSum += math.Abs(v - prev)
		}
		prev = v
	}
	mean := sum / float64(n)
	varSum := 0.0
	for _, sm := range samples {
		d := float64(sm.leads[leadIdx]) - mean
		varSum += d * d
	}
	std := math.Sqrt(varSum / float64(n))
	meanAbsDiff := diffSum / float64(n-1)
	p2p := max - min
	return p2p >= 80 && p2p <= 3000 &&
		std >= 15 && std <= 500 &&
		meanAbsDiff <= 30 &&
		math.Abs(mean) <= 1500
}

// Sinal plausivel em todas as derivacoes travadas como soltas (ou em D2,
// se a trava ligou so pelas flags, sem derivacao nomeada).
func (c *dynCapture) looseSignalPlausibleLocked() bool {
	if len(c.looseLeadNames) == 0 {
		return c.leadPlausibleLocked(1) // D2
	}
	for _, name := range c.looseLeadNames {
		for i, n := range dynLeadNames {
			if n == name && !c.leadPlausibleLocked(i) {
				return false
			}
		}
	}
	return true
}

// Pausa de descarga da proxima tentativa, pelo degrau atual (2/4/6 s).
// Chamar com o mutex segurado.
func (c *dynCapture) nextDwellLocked() time.Duration {
	step := c.dwellStep
	if step < 0 {
		step = 0
	}
	if step >= len(dynDwellSteps) {
		step = len(dynDwellSteps) - 1
	}
	return dynDwellSteps[step]
}

// Consome a pausa desta tentativa de reconexao: devolve o tempo de
// porta fechada a respeitar e, se a trava de solto estiver ligada, ja
// deixa o degrau seguinte pronto (2 -> 4 -> 6 s, teto em 6 s) para o
// caso de continuar saturado/solto. Sem trava, comeca sempre em 2 s.
// Ao recuperar e limpar a trava, looseLocked zera o degrau.
// Chamar com o mutex segurado.
func (c *dynCapture) takeDwellLocked() time.Duration {
	if !c.looseLatched {
		c.dwellStep = 0
	}
	d := c.nextDwellLocked()
	c.dwellUsed = d
	if c.looseLatched && c.dwellStep < len(dynDwellSteps)-1 {
		c.dwellStep++
	}
	return d
}

// Sessao nova comecou (reconexao automatica/manual ou iniciar): a partir
// daqui a trava pode limpar, se o sinal voltar plausivel e estavel.
func (c *dynCapture) noteSessionStartedLocked() {
	if c.looseLatched {
		c.looseNeedsReconnect = false
		c.cleanSince = time.Time{}
		c.looseCleanSince = time.Time{}
	}
	// fronteira de sessao no buffer preservado: se ja havia amostras e
	// passou tempo sem receber, a janela gravada que cruzar daqui tem
	// descontinuidade (reconexao) e o manifest precisa avisar
	c.gapAtTotal = c.total
	c.gapSeconds = 0
	if c.count > 0 && !c.lastSampleAt.IsZero() {
		if gap := time.Since(c.lastSampleAt).Seconds(); gap > 1 {
			c.gapSeconds = gap
		}
	}
	c.sessionSamples = 0
}

// Ha eletrodo solto/saturado, com TRAVA de estado (v0.3.6): canal
// saturado OU flags anormais sustentadas ligam a trava na hora (nomeando
// a derivacao saturada) e ela atravessa as reconexoes. Nao limpa so
// porque saturacao/flags sumiram: apos o reset com o cabo ainda solto o
// aparelho nao indica mais nada (teste real da v0.3.5, status invertia).
// Limpa apos dynLooseRecoveredStableFor com flags normais, nenhum canal
// saturado E sinal plausivel na derivacao que estava solta. A
// plausibilidade estavel e o criterio decisivo (v0.3.7): no log real da
// v0.3.6 a sessao pos-reconexao comecou saturada por ~2 s (rearmando
// looseNeedsReconnect) e depois a derivacao voltou a ler plausivel na
// mesma sessao, mas a trava exigia outra reconexao e disparou uma
// desnecessaria. Com o cabo ainda fora o sinal pos-reset nao e
// plausivel, entao nao limpa e o vigia continua tentando. Se o cabo
// voltar entre ciclos, o canal satura de novo (trava continua ate o
// reset recuperar com sinal plausivel). Trava sem derivacao nomeada (so
// flags) continua exigindo uma reconexao, pois a plausibilidade dela e
// julgada em D2, que pode estar boa com outra derivacao solta.
// Atualiza a trava; chamar com o mutex segurado.
func (c *dynCapture) looseLocked(now time.Time) bool {
	if deviceCalibrated(c.deviceLocked()) {
		// v5/v6: sem flag do aparelho e sem trava/reconexao automatica
		// (recalibrar+assentar leva ~45 s); aviso pela saturacao do
		// canal e botao Reconectar manual
		saturated := c.saturatedLeadsLocked()
		c.looseConfirmed = len(saturated) > 0
		if len(saturated) > 0 {
			c.looseLeadNames = saturated
			return true
		}
		c.looseLeadNames = nil
		return false
	}
	if c.state != dynStateRunning || c.count == 0 {
		c.looseConfirmed = c.looseLatched
		return c.looseLatched
	}
	saturated := c.saturatedLeadsLocked()
	evaluating := c.recoveryStage >= 1 && !c.shortResetEvalUntil.IsZero() && now.Before(c.shortResetEvalUntil)
	if evaluating && c.looseLatched {
		// Janela de avaliacao do reset curto: amostras novas ainda
		// assentando nao confirmam falha nem disparam fallback.
		// So limpa se ja estiver plausivel e estavel; senao aguarda.
		if len(saturated) == 0 && !c.flagsAbnormalLocked() && c.looseSignalPlausibleLocked() {
			c.looseConfirmed = false
			if c.cleanSince.IsZero() {
				c.cleanSince = now
				return true
			}
			if now.Sub(c.cleanSince) >= dynLooseRecoveredStableFor {
				c.looseLatched = false
				c.looseLeadNames = nil
				c.looseNeedsReconnect = false
				c.cleanSince = time.Time{}
				c.dwellStep = 0
				c.recoveryStage = 0
				c.looseCleanSince = time.Time{}
				c.shortResetEvalUntil = time.Time{}
				return false
			}
			return true
		}
		c.looseConfirmed = false
		c.cleanSince = time.Time{}
		return true
	}
	if len(saturated) > 0 || c.flagsAbnormalLocked() {
		c.looseLatched = true
		c.looseConfirmed = true
		c.looseNeedsReconnect = true
		c.cleanSince = time.Time{}
		c.looseCleanSince = time.Time{}
		if len(saturated) > 0 {
			c.looseLeadNames = saturated
		}
		return true
	}
	if !c.looseLatched {
		c.looseConfirmed = false
		c.looseCleanSince = time.Time{}
		return false
	}
	if !c.looseSignalPlausibleLocked() {
		// Flags normais e sem saturacao, mas plausibilidade ainda
		// nao: no diagnostico de 29/12/2026 as flags normalizaram
		// (cabo de volta) e o programa fechou a porta 0-1 s depois,
		// com a janela de plausibilidade ainda cheia de amostras
		// saturadas. Carencia: nao confirma solto (nem escala)
		// enquanto o sinal assenta; vencida a carencia sem
		// plausibilidade, confirma e a proxima tentativa acontece.
		if c.looseCleanSince.IsZero() {
			c.looseCleanSince = now
		}
		if now.Sub(c.looseCleanSince) < dynShortResetEvalGrace {
			c.looseConfirmed = false
			c.cleanSince = time.Time{}
			return true
		}
		c.looseConfirmed = true
		c.cleanSince = time.Time{}
		return true
	}
	if c.looseNeedsReconnect && len(c.looseLeadNames) == 0 {
		// trava so pelas flags, sem derivacao nomeada: a plausibilidade
		// e julgada em D2 e nao prova que a derivacao solta voltou;
		// continua exigindo uma reconexao antes de limpar
		c.looseConfirmed = true
		c.cleanSince = time.Time{}
		return true
	}
	// recuperacao limpa em andamento: nao e solto confirmado, o vigia
	// de 5 s nao agenda nem dispara ate a trava limpar (ou voltar a
	// saturar/ficar implausivel, o que confirma de novo acima)
	c.looseConfirmed = false
	if c.cleanSince.IsZero() {
		c.cleanSince = now
		return true
	}
	if now.Sub(c.cleanSince) >= dynLooseRecoveredStableFor {
		c.looseLatched = false
		c.looseLeadNames = nil
		c.looseNeedsReconnect = false
		c.cleanSince = time.Time{}
		c.dwellStep = 0 // recuperou: proxima ocorrencia volta a 2 s
		c.recoveryStage = 0
		c.looseCleanSince = time.Time{}
		c.shortResetEvalUntil = time.Time{}
		return false
	}
	return true
}

func (c *dynCapture) status() map[string]any {
	c.mu.Lock()
	saturated := c.saturatedLeadsLocked()
	flagsAbnormal := c.flagsAbnormalLocked()
	loose := c.looseLocked(time.Now())
	looseLeads := []string{}
	if loose && len(c.looseLeadNames) > 0 {
		looseLeads = append(looseLeads, c.looseLeadNames...)
	} else if len(saturated) > 0 {
		looseLeads = saturated
	}
	st := map[string]any{
		"state":      c.state,
		"running":    c.state == dynStateRunning,
		"replay":     c.replay,
		"port":       c.port,
		"packets":    c.packets,
		"lost":       c.lost,
		"resyncs":    c.resyncs,
		"discarded":  c.discarded,
		"total":      c.total,
		"buffered":   c.count,
		"last_error": c.lastErr,
		"message":    c.message,
		"device_hex": c.deviceHex,
		// flags do pacote mais recente (bits altos: eletrodo solto/
		// saturacao; sem mapeamento bit->derivacao conhecido), se elas
		// estao anormais de forma sustentada, e as derivacoes
		// saturadas/soltas detectadas pelo canal bruto
		"flags":           int(c.lastFlags),
		"flags_hex":       fmt.Sprintf("0x%02X", c.lastFlags),
		"flags_abnormal":  flagsAbnormal,
		"saturated_leads": saturated,
		// trava de solto: loose_leads guarda a ultima derivacao detectada
		// solta mesmo depois que saturacao/flags somem pos-reset
		"loose_leads":      looseLeads,
		"loose_electrodes": looseElectrodes(looseLeads),
		"loose_message":    looseMessage(looseLeads),
		"loose":            loose,
		"loose_confirmed":  c.looseConfirmed,
		"buffered_seconds": float64(c.count) / float64(c.sampleRateLocked()),
		"device":           c.deviceLocked(),
		"device_name":      deviceDisplayName(c.deviceLocked()),
		"device_selection": c.selectionLocked(),
		"detected_auto":    c.detectedAuto,
		"both_detected":    c.bothDetected,
		"detect_note":      c.detectNote,
		"sample_rate_hz":   c.sampleRateLocked(),
		"counts_per_mv":    deviceCountsPerMV(c.deviceLocked()),
		"phase":            c.phase,
		"ready":            c.readyLocked(),
		"candidates":       c.candidates,
		"pending_records":  pendingCount(),
	}
	// pausa de descarga: a usada na tentativa atual e a da proxima
	// (escalada 2/4/6 s enquanto continuar solto)
	st["discharge_pause_seconds"] = int(c.dwellUsed / time.Second)
	st["next_discharge_pause_seconds"] = int(c.nextDwellLocked() / time.Second)
	st["auto_reconnect_enabled"] = dynAutoReconnectEnabled() && c.deviceLocked() == deviceDynamis
	st["auto_reconnect_in_seconds"] = c.auto.secondsLeft(time.Now())
	st["auto_reconnect_attempt"] = c.auto.attempt
	st["auto_reconnect_deferred"] = c.auto.deferred
	st["dynamis_recovery_stage"] = c.recoveryStage
	st["dynamis_short_resetting"] = c.shortResetting
	st["dynamis_short_reset_evaluating"] = c.recoveryStage >= 1 && !c.shortResetEvalUntil.IsZero() && time.Now().Before(c.shortResetEvalUntil)
	// inicio automatico: captura deve estar rodando e, em erro, quando
	// e a proxima tentativa sozinho (-1: nenhuma agendada)
	st["want_running"] = c.wantRunning
	st["retry_attempt"] = c.retryAttempt
	retryIn := -1
	if c.wantRunning && c.state == dynStateError && !c.retryAt.IsZero() {
		retryIn = int(time.Until(c.retryAt).Seconds()) + 1
		if retryIn < 0 {
			retryIn = 0
		}
	}
	st["retry_in_seconds"] = retryIn
	if c.state == dynStateRunning {
		st["seconds"] = time.Since(c.startedAt).Seconds()
	}
	// v5: contagem do assentamento, latencia e calibracao
	phaseLeft := -1
	if deviceCalibrated(c.deviceLocked()) && !c.readyAt.IsZero() && time.Now().Before(c.readyAt) {
		// v0.19.5: contagem do rodape e a do caminho rapido
		// (minimo + estabilidade); sem estabilizar, espera ate 35 s
		phaseLeft = c.settleFastSecondsLeftLocked(time.Now())
		if phaseLeft < 0 {
			phaseLeft = int(time.Until(c.readyAt).Seconds()) + 1
		}
	}
	st["phase_seconds_left"] = phaseLeft
	st["recalibrating"] = c.recalibrating
	st["settle_released_early"] = c.settleReleasedEarly
	st["latency_ms"] = c.latencyMS
	st["latency_target_ms"] = wcLatencyMS
	st["latency_needs_apply"] = c.deviceLocked() == deviceWinCardio && !c.replay &&
		c.latencyInstance != "" && c.latencyMS != wcLatencyMS
	if c.calibration != nil {
		st["calibration"] = c.calibration
	}
	c.mu.Unlock()
	st["heart_rate"] = math.Round(c.heartRate()*10) / 10
	st["version"] = appVersion
	st["disk_free_bytes"] = diskFreeBytes()
	st["output_folder"] = cfg.OutputFolder
	st["unit_name"] = cfg.UnitName
	st["unit_logo_set"] = unitLogoSet()
	st["unit_logo_version"] = unitLogoVersion()
	st["doctor_name"] = cfg.DoctorName
	st["doctor_crm"] = cfg.DoctorCRM
	return st
}

func (c *dynCapture) setState(gen int64, state, message string) {
	c.mu.Lock()
	if c.gen == gen {
		c.state = state
		if message != "" {
			c.message = message
		}
	}
	c.mu.Unlock()
}

// encerra a sessao anterior (se houver) sem segurar o mutex enquanto espera.
// So pode ser chamada pela goroutine dona da transicao atual.
func (c *dynCapture) stopPrevious() {
	c.mu.Lock()
	serial, stopCh, doneCh := c.serial, c.stopCh, c.doneCh
	device := c.deviceLocked()
	c.serial, c.stopCh, c.doneCh = nil, nil, nil
	c.mu.Unlock()
	if stopCh == nil {
		return
	}
	close(stopCh)
	if serial != nil {
		if deviceCalibrated(device) {
			_, _ = serial.Write([]byte{'P'})
		} else {
			_, _ = serial.Write(dynCmdStop)
		}
		serial.Cancel() // acorda um ReadFile pendente na hora
		serial.DropControlLines()
		_ = serial.Close()
		c.mu.Lock()
		c.portClosedAt = time.Now()
		c.mu.Unlock()
	}
	if doneCh != nil {
		select {
		case <-doneCh:
		case <-time.After(2 * time.Second):
			// nao trava a interface: a goroutine velha sai ao ver o
			// stopCh fechado/erro de leitura e nao mexe mais no estado
		}
	}
}

// comeca uma transicao (iniciar/reproduzir). Retorna a geracao, ou 0 se ja
// houver uma transicao em andamento.
func (c *dynCapture) beginTransition(port string, replay bool) int64 {
	return c.beginTransitionDevice(port, replay, "")
}

func (c *dynCapture) beginTransitionDevice(port string, replay bool, device string) int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.beginTransitionDeviceLocked(port, replay, device)
}

func (c *dynCapture) beginTransitionLocked(port string, replay bool) int64 {
	return c.beginTransitionDeviceLocked(port, replay, "")
}

func (c *dynCapture) beginTransitionDeviceLocked(port string, replay bool, device string) int64 {
	if c.state == dynStateConnecting || c.state == dynStateStopping {
		return 0
	}
	if device == deviceWinCardio || device == deviceWinCardioV6 || device == deviceWinCardioRev2 || device == deviceDynamis {
		c.device = device
		c.selection = device
		c.detectedAuto = false
		c.bothDetected = false
		c.detectNote = ""
	} else if device == deviceAuto {
		c.selection = deviceAuto
	}
	c.gen++
	c.state = dynStateConnecting
	c.replay = replay
	c.port = port
	c.phase = "conectando"
	c.readyAt = time.Time{}
	c.message = "Conectando…"
	c.lastErr = ""
	return c.gen
}

func handleDynamisStart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Port   string `json:"port"`
		Device string `json:"device"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	device := req.Device
	if device != deviceWinCardio && device != deviceWinCardioV6 && device != deviceWinCardioRev2 && device != deviceAuto {
		device = deviceDynamis
	}
	port := strings.ToUpper(strings.TrimSpace(req.Port))
	if device == deviceAuto || isUSBDevice(device) {
		port = ""
	}
	if port == "" && device == deviceDynamis {
		port = dynSavedPort()
	}
	if port != "" && !strings.HasPrefix(port, "COM") {
		writeJSON(w, 400, map[string]string{"error": "informe a porta no formato COM9"})
		return
	}
	dynCap.mu.Lock()
	dynCap.auto.reset()
	dynCap.wantRunning = true // Iniciar: se der erro, tenta de novo sozinho
	dynCap.retryAttempt = 0
	dynCap.retryAt = time.Time{}
	dynCap.mu.Unlock()
	gen := dynCap.beginTransitionDevice(port, false, device)
	if gen == 0 {
		writeJSON(w, 200, map[string]any{"ok": "Ja ha uma operacao em andamento…", "status": dynCap.status()})
		return
	}
	go startSessionForDevice(gen, port)
	okMsg := "Conectando no " + deviceDisplayName(device) + "…"
	if device == deviceAuto {
		okMsg = "Detectando o aparelho conectado…"
	}
	writeJSON(w, 200, map[string]any{"ok": okMsg, "status": dynCap.status()})
}

// Reconectar aparelho: fecha a porta de verdade, espera a descarga
// (pausa escalonada 2/4/6 s) e reabre com handshake completo, sem fechar o
// programa. E o caminho para recuperar derivacao que soltou, foi
// reconectada e continuou saturada.
func handleDynamisReconnect(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Port   string `json:"port"`
		Device string `json:"device"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	device := req.Device
	if device != deviceWinCardio && device != deviceWinCardioV6 && device != deviceWinCardioRev2 && device != deviceDynamis && device != deviceAuto {
		dynCap.mu.Lock()
		device = dynCap.selectionLocked()
		dynCap.mu.Unlock()
	}
	port := strings.ToUpper(strings.TrimSpace(req.Port))
	if device == deviceAuto || isUSBDevice(device) {
		port = "" // automatico refaz a deteccao; USB sem COM
	}
	if port == "" && device != deviceAuto {
		dynCap.mu.Lock()
		port = dynCap.port
		dynCap.mu.Unlock()
	}
	if device == deviceDynamis && !strings.HasPrefix(port, "COM") {
		port = dynSavedPort()
	}
	dynCap.mu.Lock()
	dynCap.auto.reset() // clique manual zera o relogio da automatica
	dynCap.wantRunning = true
	dynCap.retryAttempt = 0
	dynCap.retryAt = time.Time{}
	currentDevice := dynCap.deviceLocked()
	looseNow := dynCap.looseLocked(time.Now())
	dynCap.mu.Unlock()
	// Dynamis rodando com derivacao solta: o botao tenta primeiro o
	// reset curto sem fechar a porta; clicando de novo com o solto
	// confirmado, fecha e reabre (fallback)
	if looseNow && currentDevice == deviceDynamis && dynCap.tryShortReset(0, true) {
		writeJSON(w, 200, map[string]any{"ok": "Tentando recuperar a derivacao sem fechar a porta…", "status": dynCap.status()})
		return
	}
	if looseNow && currentDevice == deviceDynamis && dynCap.shortResetEvaluating() {
		writeJSON(w, 200, map[string]any{"ok": "Avaliando a recuperacao sem fechar a porta; aguardando antes de fechar/reabrir…", "status": dynCap.status()})
		return
	}
	dynCap.logShortResetFailureIfDue()
	gen := dynCap.beginTransitionDevice(port, false, device)
	if gen == 0 {
		writeJSON(w, 200, map[string]any{"ok": "Ja ha uma operacao em andamento…", "status": dynCap.status()})
		return
	}
	go startSessionForDevice(gen, port)
	okMsg := "Reconectando o " + deviceDisplayName(device) + "…"
	if device == deviceAuto {
		okMsg = "Detectando o aparelho conectado de novo…"
	}
	writeJSON(w, 200, map[string]any{"ok": okMsg, "status": dynCap.status()})
}

// handshake + inicio do stream do Dynamis, fora do handler HTTP.
// Sonda as portas FTDI presentes (porta salva primeiro) e usa a que
// responder ao quadro combinado: com os dois aparelhos FTDI, a COM
// salva pode ser a do WinCardio v5.
func dynStartSession(gen int64, preferred string) {
	dynCap.stopPrevious()
	dynCap.mu.Lock()
	dynCap.prepareBufferLocked(deviceDynamis)
	closedAt := dynCap.portClosedAt
	dwell := dynCap.takeDwellLocked()
	dynCap.mu.Unlock()

	// Pausa com a porta fechada, equivalente ao tempo de fechar e
	// reabrir o programa, escalonada 2/4/6 s enquanto continuar solto
	// (ver dynDwellSteps). Sem sessao anterior (primeira abertura) nao
	// espera nada. A contagem na tela e o log mostram a pausa usada.
	if !closedAt.IsZero() {
		diagEvent("pausa de descarga desta tentativa: %d s com a porta fechada (escalada 2/4/6 s enquanto continuar solto; porta fechada ha %d s)",
			int(dwell/time.Second), int(time.Since(closedAt)/time.Second))
		for {
			remain := dwell - time.Since(closedAt)
			if remain <= 0 {
				break
			}
			dynCap.mu.Lock()
			aborted := dynCap.gen != gen
			if !aborted {
				dynCap.message = fmt.Sprintf("Porta fechada, aguardando o aparelho descarregar (%d s de %d s)…",
					int(remain.Seconds())+1, int(dwell/time.Second))
			}
			dynCap.mu.Unlock()
			if aborted {
				return
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
	if preferred == "" {
		preferred = dynSavedPort()
	}
	cands := deviceCandidates(preferred)
	names := []string{}
	for _, c := range cands {
		names = append(names, c.Port)
	}
	dynCap.mu.Lock()
	dynCap.candidates = names
	dynCap.mu.Unlock()
	if len(cands) == 0 {
		dynCap.fail(gen, "nenhuma porta COM do Dynamis encontrada. Confira: aparelho conectado no USB e programa original fechado.")
		return
	}
	var sp serialPort
	var lastResp []byte
	port := ""
	for _, cand := range cands {
		if dynCap.aborted(gen) {
			return
		}
		dynCap.setPhase(gen, "procurando", "Procurando o Dynamis na "+cand.Port+"…")
		p, err := openSerialFunc(cand.Port, 460800, false)
		if err != nil {
			diagEvent("dynamis: nao abriu %s: %v", cand.Port, err)
			continue
		}
		_, _ = p.Write(dynCmdStop)
		time.Sleep(150 * time.Millisecond)
		p.Purge()
		// quadro combinado em 3 rodadas, como o programa original
		responded := false
		for round := 0; round < 3 && !responded; round++ {
			if dynCap.aborted(gen) {
				_, _ = p.Write(dynCmdStop)
				_ = p.Close()
				return
			}
			if _, err := p.Write(dynCmdCombined); err != nil {
				break
			}
			resp := readSerialFor(p, 23, 400*time.Millisecond)
			// so a assinatura exata confirma o Dynamis: resposta
			// parcial/lixo (ex.: a porta do v5) nao inicia stream
			if dynSignatureValid(resp) {
				responded = true
				lastResp = resp
			}
		}
		if responded {
			sp, port = p, cand.Port
			break
		}
		_ = p.Close()
		diagEvent("dynamis: %s nao respondeu ao quadro combinado (pode ser o WinCardio v5)", cand.Port)
	}
	if sp == nil {
		if dynCap.aborted(gen) {
			return
		}
		dynCap.fail(gen, "o Dynamis nao respondeu em nenhuma porta ("+strings.Join(names, ", ")+"). Confira: aparelho ligado e conectado, programa original fechado.")
		return
	}
	sp.Purge()
	if _, err := sp.Write(dynCmdStart); err != nil {
		_ = sp.Close()
		dynCap.fail(gen, "erro ao iniciar o tracado: "+err.Error())
		return
	}
	stopCh := make(chan struct{})
	doneCh := make(chan struct{})
	dynCap.mu.Lock()
	if dynCap.gen != gen {
		dynCap.mu.Unlock()
		_, _ = sp.Write(dynCmdStop)
		_ = sp.Close()
		return
	}
	dynCap.state = dynStateRunning
	dynCap.noteSessionStartedLocked()
	dynCap.recoveryStage = 0 // fallback concluido: proximo ciclo recomeca no reset curto
	dynCap.recalibrating = false // Dynamis nao calibra: sessao nova ja e a recalibracao
	dynCap.phase = "pronto"
	dynCap.readyAt = time.Time{}
	dynCap.readyTotal = dynCap.total
	dynCap.port = port
	dynCap.message = "Captura direta do Dynamis iniciada na " + port + "."
	dynCap.startedAt = time.Now()
	dynCap.serial = sp
	dynCap.deviceHex = strings.ToUpper(hex.EncodeToString(lastResp))
	dynCap.stopCh, dynCap.doneCh = stopCh, doneCh
	dynCap.mu.Unlock()

	cfg.DynamisPort = port
	noteWorkedDevice(deviceDynamis)
	go dynReadLoop(gen, sp, stopCh, doneCh)
}

func (c *dynCapture) fail(gen int64, msg string) {
	c.mu.Lock()
	if c.gen == gen {
		c.recalibrating = false
		c.state = dynStateError
		c.lastErr = msg
		c.message = msg
		if c.wantRunning && !c.replay {
			// inicio automatico: nova tentativa sozinho em alguns
			// segundos, com o erro claro na tela enquanto isso
			c.retryAttempt++
			c.retryAt = time.Now().Add(dynRetryInterval())
		}
	}
	c.mu.Unlock()
}

// le ate want bytes ou o prazo acabar; retorna assim que completar
func readSerialFor(sp serialPort, want int, timeout time.Duration) []byte {
	deadline := time.Now().Add(timeout)
	out := make([]byte, 0, want)
	buf := make([]byte, 256)
	for len(out) < want {
		remain := time.Until(deadline)
		if remain <= 0 {
			break
		}
		n, err := sp.Read(buf)
		if n > 0 {
			out = append(out, buf[:n]...)
		}
		if err != nil {
			break
		}
		if n == 0 {
			time.Sleep(2 * time.Millisecond)
		}
	}
	return out
}

// goroutine dedicada de leitura: bloco moderado, parser proprio (sem
// disputar mutex com a tela), entrega amostras no buffer circular.
func dynReadLoop(gen int64, sp serialPort, stopCh <-chan struct{}, doneCh chan<- struct{}) {
	deviceReadLoop(gen, sp, stopCh, doneCh, &dynParser{})
}

func deviceReadLoop(gen int64, sp serialPort, stopCh <-chan struct{}, doneCh chan<- struct{}, parser packetParser) {
	defer close(doneCh)
	buf := make([]byte, 8192)
	for {
		select {
		case <-stopCh:
			return
		default:
		}
		n, err := sp.Read(buf)
		if n > 0 {
			dynCap.appendParsed(parser.feed(buf[:n], false), parser)
		}
		if err != nil {
			select {
			case <-stopCh:
				return
			default:
			}
			// leitura caiu (ex.: cabo USB retirado): erro claro e, se a
			// captura deve estar rodando, nova tentativa automatica
			dynCap.mu.Lock()
			running := dynCap.gen == gen && dynCap.state == dynStateRunning
			dynCap.mu.Unlock()
			if running {
				dynCap.fail(gen, "leitura interrompida: "+err.Error()+" Confira o cabo do aparelho.")
			}
			return
		}
	}
}

func handleDynamisStop(w http.ResponseWriter, r *http.Request) {
	dynCap.mu.Lock()
	dynCap.auto.reset() // Parar cancela qualquer reconexao automatica
	// Parar tambem cancela o inicio automatico: nao reinicia sozinho
	// ate clicarem em Iniciar ou reabrirem o programa
	dynCap.wantRunning = false
	dynCap.retryAt = time.Time{}
	dynCap.retryAttempt = 0
	if dynCap.state == dynStateStopped || dynCap.state == dynStateError {
		dynCap.state = dynStateStopped
		dynCap.message = "Captura parada. Clique em Conectar e iniciar para voltar a ler o aparelho."
		dynCap.mu.Unlock()
		writeJSON(w, 200, map[string]any{"ok": "Captura parada. Nao vou tentar de novo sozinho.", "status": dynCap.status()})
		return
	}
	if dynCap.state == dynStateStopping {
		dynCap.mu.Unlock()
		writeJSON(w, 200, map[string]any{"ok": "Parando…", "status": dynCap.status()})
		return
	}
	dynCap.gen++ // invalida handshake/leitura em andamento
	gen := dynCap.gen
	dynCap.state = dynStateStopping
	dynCap.message = "Parando…"
	dynCap.mu.Unlock()

	go func() {
		dynCap.stopPrevious()
		dynCap.mu.Lock()
		if dynCap.gen == gen {
			dynCap.state = dynStateStopped
			dynCap.replay = false
			dynCap.message = "Captura parada."
		}
		dynCap.mu.Unlock()
	}()
	writeJSON(w, 200, map[string]any{"ok": "Parando…", "status": dynCap.status()})
}

func handleDynamisStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, dynCap.status())
}

// registro de exame em andamento? (o encerramento ao fechar a tela
// espera ela terminar)
func dynRecording() bool {
	dynCap.mu.Lock()
	defer dynCap.mu.Unlock()
	return dynCap.recording > 0
}

// encerra a captura liberando a porta COM (fechamento do programa ao
// fechar a tela): invalida a sessao, manda parar e fecha a porta.
func dynShutdown() {
	dynCap.mu.Lock()
	dynCap.wantRunning = false
	dynCap.retryAt = time.Time{}
	dynCap.gen++
	dynCap.state = dynStateStopped
	dynCap.mu.Unlock()
	dynCap.stopPrevious()
}

// Amostras novas desde o indice informado, decimadas por 4 (300 Hz).
// A tela sempre mostra o trecho mais recente: se ela atrasar mais de 2 s
// (computador lento, aba em segundo plano), o atraso e descartado em vez
// de acumulado — como no programa original. O status vai junto para a
// tela fazer uma requisicao so por ciclo.
func handleDynamisSamples(w http.ResponseWriter, r *http.Request) {
	since, _ := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	writeJSON(w, 200, samplesSince(since))
}

// amostras novas desde o indice, decimadas para a tela (300 Hz);
// reaproveitado pelo agente do piloto web
func samplesSince(since int64) map[string]any {
	dynCap.mu.Lock()
	rate := dynCap.sampleRateLocked()
	step := rate / 300 // tela sempre a 300 Hz
	if step < 1 {
		step = 1
	}
	maxBacklog := int64(2 * rate) // 2 s de atraso maximo
	keepAfterJump := int64(rate)  // apos descartar, entrega 1 s

	total := dynCap.total
	startIdx := total - int64(dynCap.count)
	from := since
	dropped := int64(0)
	if from < startIdx || from > total {
		from = startIdx
	}
	if total-from > maxBacklog {
		dropped = (total - keepAfterJump) - from
		from = total - keepAfterJump
	}
	// Filtro da tela ao vivo (60 Hz/muscular/linha de base) sobre a
	// taxa nativa, com 1 s de historico para o filtro assentar; a
	// gravacao continua com o sinal bruto original. Derivacao
	// saturada/solta entra como linha baixa (aviso continua no
	// status), sem bloco cheio de ruido.
	normalizeDisplayConfig(&cfg)
	redeHz, muscHz := intOr(cfg.FilterRedeHz, 60), intOr(cfg.FilterMuscularHz, 35)
	histFrom := from - int64(rate)
	if histFrom < startIdx {
		histFrom = startIdx
	}
	raw := make([][]float64, 12)
	sat := make([][]bool, 12)
	for idx := histFrom; idx < total; idx++ {
		s, _, ok := dynCap.atLocked(idx)
		if !ok {
			continue
		}
		for i := range dynLeadNames {
			raw[i] = append(raw[i], float64(s.leads[i]))
			sat[i] = append(sat[i], s.sat&(1<<uint(i)) != 0)
		}
	}
	dynCap.mu.Unlock()
	leads := make(map[string][]int, 12)
	for i, name := range dynLeadNames {
		filtered := filterLeadDisplayParams(raw[i], rate, redeHz, muscHz, cfg.BaselineHz, boolOr(cfg.NotchEnabled, true))
		out := []int{}
		offset := int(from - histFrom)
		for j := offset; j < len(filtered); j++ {
			idx := histFrom + int64(j)
			if (idx-startIdx)%int64(step) != 0 && idx != from {
				continue
			}
			v := filtered[j]
			if sat[i][j] {
				v = 0 // solta/saturada: linha baixa, aviso no status
			}
			out = append(out, int(v+0.5*math.Copysign(1, v)))
		}
		leads[name] = out
	}
	return map[string]any{
		"total": total, "from": from, "step": step, "dropped": dropped,
		"sample_rate_hz": rate / step, "leads": leads,
		"status": dynCap.status(),
	}
}

// reproducao de arquivo .bin capturado, para testar a tela sem o aparelho
func handleDynamisReplay(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		writeJSON(w, 400, map[string]string{"error": "envio invalido"})
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "nenhum arquivo .bin enviado"})
		return
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "nao consegui ler o arquivo"})
		return
	}
	name := filepath.Base(header.Filename)
	device := r.FormValue("device")
	if device == deviceAuto {
		device = lastWorkedDevice() // reproducao usa o ultimo aparelho
	}
	if !deviceCalibrated(device) {
		device = deviceDynamis
	}
	dynCap.mu.Lock()
	dynCap.wantRunning = false // reproducao de teste: sem inicio automatico
	dynCap.retryAt = time.Time{}
	dynCap.mu.Unlock()
	gen := dynCap.beginTransitionDevice("reproducao: "+name, true, device)
	if gen == 0 {
		writeJSON(w, 200, map[string]any{"ok": "Ja ha uma operacao em andamento…", "status": dynCap.status()})
		return
	}
	go dynReplaySession(gen, name, data, device)
	writeJSON(w, 200, map[string]any{"ok": "Reproduzindo " + name + " em ritmo real.", "status": dynCap.status()})
}

func dynReplaySession(gen int64, name string, data []byte, device string) {
	dynCap.stopPrevious()
	stopCh := make(chan struct{})
	doneCh := make(chan struct{})
	dynCap.mu.Lock()
	if dynCap.gen != gen {
		dynCap.mu.Unlock()
		return
	}
	dynCap.clearBufferLocked()
	dynCap.bufferDevice = device
	dynCap.calibration = nil // reproducao sem calibracao do aparelho
	dynCap.state = dynStateRunning
	dynCap.phase = "pronto"
	dynCap.readyAt = time.Time{}
	dynCap.noteSessionStartedLocked()
	dynCap.readyTotal = dynCap.total
	dynCap.message = "Reproduzindo " + name + " em ritmo real."
	dynCap.startedAt = time.Now()
	dynCap.stopCh, dynCap.doneCh = stopCh, doneCh
	dynCap.mu.Unlock()

	go func() {
		defer close(doneCh)
		var parser packetParser = &dynParser{}
		chunk := dynPacketSize * dynSampleRateHz / 40
		if device == deviceWinCardio {
			// sem as coletas de calibracao, reproduz com ganho nominal
			parser = &wcParser{cal: wcIdentityCalibration()}
			chunk = wcPacketSize * wcSampleRateHz / 40
		}
		if device == deviceWinCardioV6 {
			parser = &v6Parser{cal: wcIdentityCalibration()}
			chunk = v6FrameSize * v6SampleRateHz / 40
		}
		if device == deviceWinCardioRev2 {
			parser = &rev2Parser{cal: rev2IdentityCalibration()}
			chunk = rev2FrameSize * rev2SampleRateHz / 40
		}
		// ritmo real, em fatias de 25 ms
		ticker := time.NewTicker(25 * time.Millisecond)
		defer ticker.Stop()
		for off := 0; off < len(data); off += chunk {
			end := off + chunk
			if end > len(data) {
				end = len(data)
			}
			dynCap.appendParsed(parser.feed(data[off:end], end == len(data)), parser)
			select {
			case <-stopCh:
				return
			case <-ticker.C:
			}
		}
		dynCap.mu.Lock()
		if dynCap.gen == gen && dynCap.state == dynStateRunning {
			dynCap.state = dynStateStopped
			dynCap.message = "Reproducao terminou."
		}
		dynCap.mu.Unlock()
	}()
}

// ---------- registrar exame (.ecgpack) com cadastro do paciente ----------
//
// Cadastro simples na tela (v0.3.9, igual ao visualizador WinCardio):
// nome, nascimento, sexo e nota do exame (medicacao/informacoes).
// Vai para o manifest.json (paciente) e para o LEIAME interno do
// pacote; o nome do arquivo inclui o nome do paciente saneado. NAO
// persiste em configuracao nem no log de diagnostico (o log registra
// inicio/fim/erro da gravacao sem nenhum dado de paciente, nem o nome
// do arquivo, que pode conter o nome).
type dynRecordPatient struct {
	ID               string `json:"id"`
	RequestingDoctor string `json:"requesting_doctor"`
	Indication       string `json:"indication"`
	Name             string `json:"name"`
	CPF              string `json:"cpf"`
	BirthDate        string `json:"birth_date"`
	Sex              string `json:"sex"`
	Note             string `json:"note"`
}

func cleanPatientField(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) > maxRunes {
		r = r[:maxRunes]
	}
	return strings.TrimSpace(string(r))
}

// nome seguro para arquivo: sem caracteres invalidos no Windows, sem
// espacos, tamanho limitado. Vazio se nao sobrar nada aproveitavel.
func sanitizeFileNamePart(s string) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.TrimSpace(s) {
		switch {
		case r < 32 || strings.ContainsRune(`<>:"/\|?*`, r):
			// descarta
		case r == ' ' || r == '_' || r == '-':
			if b.Len() > 0 && !lastDash {
				b.WriteByte('-')
				lastDash = true
			}
		default:
			b.WriteRune(r)
			lastDash = false
		}
	}
	out := strings.Trim(b.String(), "-.")
	if r := []rune(out); len(r) > 60 {
		out = strings.Trim(string(r[:60]), "-.")
	}
	return out
}

// Caminho antigo de um registro so (v0.3.9), mantido para
// compatibilidade: captura os ultimos N segundos e ja salva o
// .ecgpack. A tela usa o fluxo novo de varios registros
// (records.go): Registrar tracado -> lista -> Salvar exame.
func handleDynamisRecord(w http.ResponseWriter, r *http.Request) {
	dynCap.mu.Lock()
	dynCap.recording++
	dynCap.mu.Unlock()
	defer func() {
		dynCap.mu.Lock()
		dynCap.recording--
		dynCap.mu.Unlock()
	}()
	diagEvent("registro de exame iniciado")
	fail := func(status int, msg string) {
		diagEvent("registro de exame FALHOU: %s", msg)
		writeJSON(w, status, map[string]string{"error": msg})
	}
	var req struct {
		Seconds int              `json:"seconds"`
		Patient dynRecordPatient `json:"patient"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	snap, err := captureSnapshot(req.Seconds)
	if err != nil {
		fail(400, err.Error())
		return
	}
	resp, err := saveExamPackage(patientFromRequest(req.Patient), []*pendingRecord{snap})
	if err != nil {
		fail(500, err.Error())
		return
	}
	diagEvent("registro de exame concluido: %.1f s, %d amostras por derivacao, %d KB salvos na pasta de exames",
		snap.seconds, snap.samples, resp["package_bytes"].(int)/1024)
	okMsg := fmt.Sprintf("Exame registrado com sucesso: %.1f segundos (%d amostras por derivacao).", snap.seconds, snap.samples)
	for _, wmsg := range snap.warnings {
		okMsg += " Atencao: " + wmsg
	}
	resp["ok"] = okMsg
	resp["samples_per_lead"] = snap.samples
	writeJSON(w, 200, resp)
}

// download do .ecgpack recem-gravado, pelo navegador. So aceita nome de
// arquivo simples .ecgpack dentro da pasta de exames (sem caminho).
func handleDynamisRecordDownload(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(r.URL.Query().Get("name"))
	if name == "" || name == "." || !(strings.HasSuffix(strings.ToLower(name), ".ecgpack") || strings.HasSuffix(strings.ToLower(name), ".wxml")) {
		writeJSON(w, 400, map[string]string{"error": "nome de arquivo invalido"})
		return
	}
	path := filepath.Join(cfg.OutputFolder, name)
	f, err := os.Open(path)
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": "arquivo do exame nao encontrado na pasta de exames"})
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		writeJSON(w, 404, map[string]string{"error": "arquivo do exame nao encontrado na pasta de exames"})
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+name+"\"")
	http.ServeContent(w, r, name, info.ModTime(), f)
}
