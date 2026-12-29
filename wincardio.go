package main

// Captura direta do Micromed/WinCardio v5 (validada no aparelho real com
// simulador em 28/12/2026, ver analise-wincardio-v5/conclusoes.md).
//
// Protocolo: FTDI VID_0403&PID_6001 (a COM muda conforme a porta USB),
// 57600 baud 8N1, DTR/RTS ligados, sem controle de fluxo, latencia do
// driver usada de 8 ms. Comandos de 1 byte ASCII: P para, I sincroniza
// (resposta com >19 bytes I seguidos), calibracao completa a cada
// abertura (I,S,Z,B+coleta256 / I,B,C+coleta256 / I,U+coleta256, S, S),
// O inicia a aquisicao. Pacote de 14 bytes, 8 canais brutos de 12 bits
// com sinal na ordem DI,DII,V1-V6; DIII/aVR/aVL/aVF calculadas no PC.
// O contador do nibble baixo do ultimo byte veio sempre 0 no aparelho
// real, entao ele NAO serve para contar perda: o alinhamento usa a
// assinatura byte13&0x0F==0 confirmada em varios pacotes seguidos.
// Calibracao: saida corrigida em 200 contagens/mV = 5 uV/contagem.
// Depois de calibrar, o front-end leva ~35 s lendo para assentar e
// enquadrar (o programa original leva ~50 s no total); sem a espera,
// DII nasce saturada. Durante o assentamento o tracado aparece ao
// vivo, mas gravar registro so libera depois de assentado.

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	deviceDynamis   = "dynamis"
	deviceWinCardio = "wincardio-v5"

	wcPacketSize   = 14
	wcSampleRateHz = 300
	wcBaud         = 57600
	wcLatencyMS    = 8 // latencia FTDI usada no cabo do v5
)

// tempo de assentamento apos a calibracao; variavel para teste
var wcSettleDuration = 35 * time.Second

func wcSettle() time.Duration {
	if v := os.Getenv("ECG_DESKTOP_WC_SETTLE_SECONDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			return time.Duration(n) * time.Second
		}
	}
	return wcSettleDuration
}

var comPortRe = regexp.MustCompile(`^COM[0-9]{1,3}$`)

func deviceDisplayName(device string) string {
	if device == deviceWinCardio {
		return "WinCardio v5"
	}
	if device == deviceWinCardioV6 {
		return "WinCardio v6"
	}
	if device == deviceWinCardioRev2 {
		return "WinCardio Rev 2 (versão 11)"
	}
	if device == deviceAuto {
		return "Automatico"
	}
	return "Dynamis"
}

func deviceSampleRate(device string) int {
	if device == deviceWinCardio {
		return wcSampleRateHz
	}
	if device == deviceWinCardioV6 {
		return v6SampleRateHz
	}
	if device == deviceWinCardioRev2 {
		return rev2SampleRateHz
	}
	return dynSampleRateHz
}

// aparelho calibrado em mV (v5/v6: 200 contagens/mV; Rev 2: 384)
func deviceCalibrated(device string) bool {
	return device == deviceWinCardio || device == deviceWinCardioV6 || device == deviceWinCardioRev2
}

// contagens por mV da saida corrigida (0 = sem calibracao em mV)
func deviceCountsPerMV(device string) int {
	if device == deviceWinCardioRev2 {
		return rev2CountsPerMV
	}
	if device == deviceWinCardio || device == deviceWinCardioV6 {
		return 200
	}
	return 0
}

// aparelho USB direto, sem porta COM (Rev 1 e Rev 2)
func isUSBDevice(device string) bool {
	return device == deviceWinCardioV6 || device == deviceWinCardioRev2
}

// escolha salva na configuracao (padrao Dynamis, como nas versoes
// anteriores a v0.5.0; "auto" so se o usuario selecionar)
func savedDevice() string {
	if cfg.Device == deviceWinCardio || cfg.Device == deviceWinCardioV6 || cfg.Device == deviceWinCardioRev2 || cfg.Device == deviceAuto {
		return cfg.Device
	}
	return deviceDynamis
}

func wcSavedPort() string {
	port := strings.ToUpper(strings.TrimSpace(cfg.WinCardioPort))
	if !strings.HasPrefix(port, "COM") {
		return ""
	}
	return port
}

// calibracao do v5: offset e ganho por canal bruto (DI,DII,V1-V6),
// pela formula do programa original
type wcCalibration struct {
	Offsets [8]int     `json:"offsets"`
	Deltas  [8]int     `json:"deltas_counts_per_mv"`
	Gains   [8]float64 `json:"gain_factors"`
	// Rev 2: escala da saida corrigida e versao lida do aparelho
	CountsPerMV   int    `json:"counts_per_mv,omitempty"`
	DeviceVersion string `json:"device_version,omitempty"`
}

func wcIdentityCalibration() wcCalibration {
	cal := wcCalibration{}
	for i := range cal.Gains {
		cal.Gains[i] = 1
		cal.Deltas[i] = 200
	}
	return cal
}

// canais brutos de um pacote de 14 bytes ja alinhado
func wcDecodeRaw(pkt []byte) [8]int {
	var out [8]int
	for g := 0; g < 4; g++ {
		b0, b1, b2 := pkt[g*3], pkt[g*3+1], pkt[g*3+2]
		out[g*2] = (int(int8(b0)) << 4) | int(b1>>4)
		hi := int(b1 & 0x0F)
		if hi > 7 {
			hi -= 16
		}
		out[g*2+1] = (hi << 8) | int(b2)
	}
	return out
}

// amostra corrigida nas 12 derivacoes (ordem dynLeadNames:
// D1 D2 D3 AVR AVL AVF V1..V6), em contagens de 5 uV
func wcDecodePacket(pkt []byte, cal wcCalibration) dynSample {
	raw := wcDecodeRaw(pkt)
	var corr [8]float64
	s := dynSample{flags: pkt[13]}
	leadOfRaw := [8]int{0, 1, 6, 7, 8, 9, 10, 11}
	for i, v := range raw {
		corr[i] = float64(v-cal.Offsets[i]) * cal.Gains[i]
		if v >= 2047 || v <= -2048 {
			s.sat |= 1 << uint(leadOfRaw[i])
		}
	}
	di, dii := corr[0], corr[1]
	s.leads[0] = dynClamp(di)
	s.leads[1] = dynClamp(dii)
	s.leads[2] = dynClamp(dii - di)
	s.leads[3] = dynClamp(-(di / 2) - (dii / 2))
	s.leads[4] = dynClamp(di - dii/2)
	s.leads[5] = dynClamp(dii - di/2)
	for i := 0; i < 6; i++ {
		s.leads[6+i] = dynClamp(corr[2+i])
	}
	return s
}

// calcula offset/ganho das 3 coletas de calibracao (256 pacotes cada),
// pela formula do original: offset = media da coleta 1; delta =
// media(coleta3-offset) - media(coleta2-offset); ganho mira
// 200 contagens/mV. Valido so com delta entre 100 e 400 e
// |offset| <= 200 (criterios do original).
func wcComputeCalibration(cal1, cal2, cal3 [][8]int) (wcCalibration, error) {
	if len(cal1) < 256 || len(cal2) < 256 || len(cal3) < 256 {
		return wcCalibration{}, fmt.Errorf("coleta de calibracao incompleta (%d/%d/%d pacotes)", len(cal1), len(cal2), len(cal3))
	}
	mean := func(rows [][8]int, ch int) float64 {
		sum := 0
		for i := 0; i < 256; i++ {
			sum += rows[i][ch]
		}
		return float64(sum) / 256
	}
	out := wcCalibration{}
	for ch := 0; ch < 8; ch++ {
		offset := int(math.Round(mean(cal1, ch)))
		delta := int(math.Round((mean(cal3, ch) - float64(offset)) - (mean(cal2, ch) - float64(offset))))
		if delta < 100 || delta > 400 {
			return wcCalibration{}, fmt.Errorf("calibracao fora da faixa no canal %d: delta %d contagens/mV (valido 100-400)", ch, delta)
		}
		if offset > 200 || offset < -200 {
			return wcCalibration{}, fmt.Errorf("calibracao fora da faixa no canal %d: offset %d (limite 200)", ch, offset)
		}
		out.Offsets[ch] = offset
		out.Deltas[ch] = delta
		out.Gains[ch] = 200 / float64(delta)
	}
	return out, nil
}

// Parser do fluxo de 14 bytes com ressincronizacao por assinatura:
// byte13 com nibble baixo 0 em varios pacotes seguidos (o contador
// real veio sempre 0, entao nao da para contar perda por ele).
type wcParser struct {
	buf       []byte
	aligned   bool
	packets   int64
	resyncs   int64
	discarded int64
	badStreak int
	cal       wcCalibration
}

func wcSignatureAt(b []byte, off int) bool {
	return off+wcPacketSize <= len(b) && b[off+13]&0x0F == 0
}

// procura o deslocamento 0..13 do alinhamento. A assinatura
// (nibble baixo do byte 13 = 0) sozinha empata entre deslocamentos
// na captura real assentada; o desempate e a continuidade do sinal:
// no alinhamento certo os canais mudam pouco entre pacotes seguidos
// (300 Hz), no errado saltam centenas de contagens.
func (p *wcParser) findAlignment() int {
	avail := len(p.buf) / wcPacketSize
	if avail == 0 {
		return -1
	}
	need := avail
	if need > 16 {
		need = 16
	}
	best, bestCost := -1, -1.0
	for off := 0; off < wcPacketSize && off < len(p.buf); off++ {
		score := 0
		for i := 0; i < need; i++ {
			if wcSignatureAt(p.buf, off+i*wcPacketSize) {
				score++
			} else {
				break
			}
		}
		if score < 8 && !(avail < 8 && score == avail) {
			continue
		}
		n := (len(p.buf) - off) / wcPacketSize
		if n > 32 {
			n = 32
		}
		cost := 0.0
		var prev [8]int
		for i := 0; i < n; i++ {
			raw := wcDecodeRaw(p.buf[off+i*wcPacketSize:])
			if i > 0 {
				for ch := 0; ch < 8; ch++ {
					d := raw[ch] - prev[ch]
					if d < 0 {
						d = -d
					}
					cost += float64(d)
				}
			}
			prev = raw
		}
		if n > 1 {
			cost /= float64(n - 1)
		}
		if best < 0 || cost < bestCost {
			best, bestCost = off, cost
		}
	}
	return best
}

func (p *wcParser) feed(data []byte, flush bool) []dynParsed {
	p.buf = append(p.buf, data...)
	out := []dynParsed{}
	for {
		if !p.aligned {
			if len(p.buf) < 8*wcPacketSize && !flush {
				break // espera pacotes suficientes para confirmar
			}
			off := p.findAlignment()
			if off < 0 {
				if flush {
					p.discarded += int64(len(p.buf))
					p.buf = p.buf[:0]
				} else if len(p.buf) > 64*wcPacketSize {
					// lixo continuo: mantem so o rabo para tentar de novo
					drop := len(p.buf) - 16*wcPacketSize
					p.discarded += int64(drop)
					p.buf = append(p.buf[:0], p.buf[drop:]...)
				}
				break
			}
			if off > 0 {
				p.discarded += int64(off)
				p.resyncs++
				p.buf = p.buf[off:]
			}
			p.aligned = true
			p.badStreak = 0
		}
		if len(p.buf) < wcPacketSize {
			if flush {
				p.discarded += int64(len(p.buf))
				p.buf = p.buf[:0]
				p.aligned = false
			}
			break
		}
		if !wcSignatureAt(p.buf, 0) {
			p.badStreak++
			if p.badStreak >= 3 {
				// perdeu o alinhamento: procura de novo
				p.aligned = false
				p.resyncs++
				continue
			}
		} else {
			p.badStreak = 0
		}
		raw := append([]byte{}, p.buf[:wcPacketSize]...)
		out = append(out, dynParsed{sample: wcDecodePacket(raw, p.cal), raw: raw})
		p.packets++
		p.buf = p.buf[wcPacketSize:]
	}
	return out
}

// ---------- conversa com o aparelho (testavel com serial falsa) ----------

type wcProgress func(phase, message string)

// le e descarta o que chegar durante o tempo dado
func wcDiscardFor(sp serialPort, d time.Duration) {
	deadline := time.Now().Add(d)
	buf := make([]byte, 4096)
	for time.Now().Before(deadline) {
		n, err := sp.Read(buf)
		if err != nil {
			return
		}
		if n == 0 {
			time.Sleep(2 * time.Millisecond)
		}
	}
}

func wcWriteByte(sp serialPort, b byte) error {
	_, err := sp.Write([]byte{b})
	return err
}

// sincronizacao: P, espera, I a cada 50 ms ate >19 I seguidos
// (timeout 1500 ms). So depois disso e seguro calibrar: e a prova de
// que a porta e mesmo o v5, e nao o Dynamis (tambem FTDI).
func wcHandshake(sp serialPort, aborted func() bool) bool {
	_ = wcWriteByte(sp, 'P')
	wcDiscardFor(sp, 200*time.Millisecond)
	sp.Purge()
	deadline := time.Now().Add(1500 * time.Millisecond)
	next := time.Now()
	seq := 0
	buf := make([]byte, 256)
	for time.Now().Before(deadline) {
		if aborted != nil && aborted() {
			return false
		}
		if !time.Now().Before(next) {
			if err := wcWriteByte(sp, 'I'); err != nil {
				return false
			}
			next = time.Now().Add(50 * time.Millisecond)
		}
		n, err := sp.Read(buf)
		if err != nil {
			return false
		}
		for _, b := range buf[:n] {
			if b == 'I' {
				seq++
				if seq > 19 {
					return true
				}
			} else {
				seq = 0
			}
		}
		if n == 0 {
			time.Sleep(2 * time.Millisecond)
		}
	}
	return false
}

// espera resposta terminando em I (retry a cada 50 ms, timeout 1000 ms)
func wcWaitI(sp serialPort, aborted func() bool) bool {
	deadline := time.Now().Add(1000 * time.Millisecond)
	next := time.Now()
	buf := make([]byte, 256)
	for time.Now().Before(deadline) {
		if aborted != nil && aborted() {
			return false
		}
		if !time.Now().Before(next) {
			if err := wcWriteByte(sp, 'I'); err != nil {
				return false
			}
			next = time.Now().Add(50 * time.Millisecond)
		}
		n, err := sp.Read(buf)
		if err != nil {
			return false
		}
		if n > 0 && buf[n-1] == 'I' {
			return true
		}
		if n == 0 {
			time.Sleep(2 * time.Millisecond)
		}
	}
	return false
}

// coleta de calibracao: O ate 256 pacotes ou 1500 ms, para com P
func wcCollect(sp serialPort, aborted func() bool) ([][8]int, error) {
	sp.Purge()
	if err := wcWriteByte(sp, 'O'); err != nil {
		return nil, err
	}
	parser := &wcParser{cal: wcIdentityCalibration()}
	rows := make([][8]int, 0, 256)
	deadline := time.Now().Add(1500 * time.Millisecond)
	buf := make([]byte, 8192)
	for len(rows) < 256 && time.Now().Before(deadline) {
		if aborted != nil && aborted() {
			_ = wcWriteByte(sp, 'P')
			return nil, fmt.Errorf("calibracao interrompida")
		}
		n, err := sp.Read(buf)
		if err != nil {
			_ = wcWriteByte(sp, 'P')
			return nil, err
		}
		if n == 0 {
			time.Sleep(2 * time.Millisecond)
			continue
		}
		for _, item := range parser.feed(buf[:n], false) {
			rows = append(rows, wcDecodeRaw(item.raw))
			if len(rows) >= 256 {
				break
			}
		}
	}
	_ = wcWriteByte(sp, 'P')
	wcDiscardFor(sp, 100*time.Millisecond)
	sp.Purge()
	if len(rows) < 256 {
		return nil, fmt.Errorf("coleta de calibracao incompleta: %d de 256 pacotes", len(rows))
	}
	return rows, nil
}

// calibracao completa, ate 3 tentativas, igual ao programa original
func wcCalibrate(sp serialPort, aborted func() bool, progress wcProgress) (wcCalibration, error) {
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		if progress != nil {
			progress("calibrando", fmt.Sprintf("Calibrando o WinCardio v5 (tentativa %d de 3)…", attempt))
		}
		cal, err := wcCalibrateOnce(sp, aborted, progress, attempt)
		if err == nil {
			return cal, nil
		}
		lastErr = err
		if aborted != nil && aborted() {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	return wcCalibration{}, lastErr
}

func wcCalibrateOnce(sp serialPort, aborted func() bool, progress wcProgress, attempt int) (wcCalibration, error) {
	phase := func(n int, cmds string) {
		if progress != nil {
			progress("calibrando", fmt.Sprintf("Calibrando o WinCardio v5 (tentativa %d de 3, fase %d de 3)…", attempt, n))
		}
		_ = cmds
	}
	// fase 1: I, S 500 ms, Z 500 ms, B 500 ms, coleta (offset)
	phase(1, "S,Z,B")
	if !wcWaitI(sp, aborted) {
		return wcCalibration{}, fmt.Errorf("aparelho nao respondeu ao I na fase 1 da calibracao")
	}
	for _, cmd := range []byte{'S', 'Z', 'B'} {
		if err := wcWriteByte(sp, cmd); err != nil {
			return wcCalibration{}, err
		}
		wcDiscardFor(sp, 500*time.Millisecond)
	}
	cal1, err := wcCollect(sp, aborted)
	if err != nil {
		return wcCalibration{}, err
	}
	// fase 2: I, B 500 ms, C 1000 ms, coleta (referencia)
	phase(2, "B,C")
	if !wcWaitI(sp, aborted) {
		return wcCalibration{}, fmt.Errorf("aparelho nao respondeu ao I na fase 2 da calibracao")
	}
	if err := wcWriteByte(sp, 'B'); err != nil {
		return wcCalibration{}, err
	}
	wcDiscardFor(sp, 500*time.Millisecond)
	if err := wcWriteByte(sp, 'C'); err != nil {
		return wcCalibration{}, err
	}
	wcDiscardFor(sp, 1000*time.Millisecond)
	cal2, err := wcCollect(sp, aborted)
	if err != nil {
		return wcCalibration{}, err
	}
	// fase 3: I, U 1000 ms, coleta (degrau de 1 mV)
	phase(3, "U")
	if !wcWaitI(sp, aborted) {
		return wcCalibration{}, fmt.Errorf("aparelho nao respondeu ao I na fase 3 da calibracao")
	}
	if err := wcWriteByte(sp, 'U'); err != nil {
		return wcCalibration{}, err
	}
	wcDiscardFor(sp, 1000*time.Millisecond)
	cal3, err := wcCollect(sp, aborted)
	if err != nil {
		return wcCalibration{}, err
	}
	cal, err := wcComputeCalibration(cal1, cal2, cal3)
	if err != nil {
		return wcCalibration{}, err
	}
	// S ao fim da calibracao e S de novo ao liberar, como o original
	_ = wcWriteByte(sp, 'S')
	wcDiscardFor(sp, 200*time.Millisecond)
	_ = wcWriteByte(sp, 'S')
	wcDiscardFor(sp, 200*time.Millisecond)
	sp.Purge()
	return cal, nil
}

// candidatos ordenados: porta salva primeiro (se presente), depois as
// demais FTDI presentes em ordem de COM
func orderCandidates(cands []ftdiPort, preferred string) []ftdiPort {
	out := append([]ftdiPort{}, cands...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Port == preferred {
			return true
		}
		if out[j].Port == preferred {
			return false
		}
		ni, _ := strconv.Atoi(strings.TrimPrefix(out[i].Port, "COM"))
		nj, _ := strconv.Atoi(strings.TrimPrefix(out[j].Port, "COM"))
		return ni < nj
	})
	return out
}
