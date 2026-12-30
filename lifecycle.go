package main

// Ciclo de vida a prova de leigo (v0.3.7, reforcado na v0.3.8): o exe
// Windows roda sem janela de console (-H=windowsgui), entao nao ha CMD
// para fechar na mao -- o programa precisa encerrar sozinho, liberando
// a porta COM, sem ficar rodando escondido.
//
// Tres caminhos de encerramento, todos registrados no log de
// diagnostico com o motivo:
//  1. Botao "Fechar programa" na tela (POST /api/shutdown): o caminho
//     garantido, pensado para o enfermeiro. Para a captura, libera a
//     porta COM e encerra o processo.
//  2. Fechar a aba: a tela manda beacon (sendBeacon + fetch keepalive)
//     no pagehide/beforeunload; sem heartbeat novo na tolerancia
//     curta, encerra. F5 nao mata: a pagina nova manda heartbeat na
//     hora, dentro da tolerancia.
//  3. Heartbeat sumiu (aba fechada sem beacon, navegador morto): sem
//     heartbeat por alguns segundos, encerra.
//
// Gravacao de exame em andamento adia o encerramento automatico e o
// botao pede confirmacao extra nesse caso.
//
// Instancia unica: porta local fixa (padrao 8765). Abrir o programa de
// novo com ele ja rodando so abre a tela da instancia existente, sem
// uma segunda copia brigando pela porta COM; esse reaproveitamento
// tambem fica registrado no log.

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"
)

const appVersion = "0.19.11"

const (
	// sem heartbeat da tela por este tempo, encerra o programa.
	// 60 s (era 8 s): dialogo de impressao, aba em segundo plano com
	// timer estrangulado pelo navegador ou confirmacao aberta nao
	// podem matar o programa no meio do exame; fechar a aba de
	// verdade continua encerrando rapido pelo beacon (uiCloseGrace).
	uiHeartbeatTimeout = 60 * time.Second
	// apos o beacon de fechamento, espera isto por um heartbeat novo
	// (F5/outra aba) antes de encerrar
	uiCloseGrace = 3 * time.Second
	// navegador lancado mas nenhuma tela apareceu neste tempo: encerra
	// (nada visivel rodando escondido; abrir de novo funciona)
	uiNeverSeenTimeout = 90 * time.Second

	defaultLocalPort = 8765
	localPortTries   = 10 // 8765..8774 se a porta estiver com outro programa
)

// tempos ajustaveis por ambiente para teste automatizado (segundos;
// 0 no heartbeat desliga o encerramento automatico)
func envSeconds(name string, def time.Duration) time.Duration {
	if v := os.Getenv(name); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			return time.Duration(n) * time.Second
		}
	}
	return def
}

func uiHeartbeatLimit() time.Duration {
	return envSeconds("ECG_DESKTOP_HEARTBEAT_SECONDS", uiHeartbeatTimeout)
}

func uiCloseGraceLimit() time.Duration {
	return envSeconds("ECG_DESKTOP_UI_CLOSE_GRACE_SECONDS", uiCloseGrace)
}

// evento no log de diagnostico (arquivo ao lado do exe + memoria),
// para saber depois por que o programa encerrou ou foi reaproveitado
func diagEvent(format string, args ...any) {
	dynCap.diagAppend(time.Now().Format("2006-01-02 15:04:05") +
		" EVENTO " + fmt.Sprintf(format, args...))
}

// presenca da tela no navegador
type uiPresence struct {
	mu              sync.Mutex
	startedAt       time.Time
	browserLaunched bool
	seen            bool // alguma tela ja mandou heartbeat
	lastPing        time.Time
	closedAt        time.Time // beacon de fechamento da aba
}

var ui = &uiPresence{startedAt: time.Now()}

func (p *uiPresence) ping(now time.Time) {
	p.mu.Lock()
	p.seen = true
	p.lastPing = now
	p.closedAt = time.Time{} // tela viva de novo (F5/outra aba)
	p.mu.Unlock()
}

func (p *uiPresence) closed(now time.Time) {
	p.mu.Lock()
	if p.closedAt.IsZero() {
		p.closedAt = now
	}
	p.mu.Unlock()
}

// motivo para encerrar o programa agora, ou "" para continuar.
// Nunca durante registro de exame nem com registro capturado ainda
// nao salvo (busy): perder o exame do paciente por timeout de tela
// e pior que ficar aberto; reabrir o exe reaproveita esta instancia
// com os registros intactos.
func (p *uiPresence) exitReason(now time.Time, busy bool) string {
	if busy {
		return ""
	}
	timeout := uiHeartbeatLimit()
	if timeout <= 0 {
		return "" // desligado por ambiente (teste/headless)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.seen {
		// so encerra sem tela se lancamos o navegador e ele nao abriu;
		// sem navegador (ECG_DESKTOP_NO_BROWSER) fica rodando
		if p.browserLaunched && now.Sub(p.startedAt) > uiNeverSeenTimeout {
			return "navegador lancado e nenhuma tela apareceu"
		}
		return ""
	}
	if !p.closedAt.IsZero() && p.lastPing.Before(p.closedAt) {
		// aba fechou e nenhum heartbeat novo chegou na tolerancia
		// (F5 mandaria heartbeat da pagina nova bem antes)
		if now.Sub(p.closedAt) > uiCloseGraceLimit() {
			return "aba fechada (beacon de fechamento, sem heartbeat novo)"
		}
		return ""
	}
	if now.Sub(p.lastPing) > timeout {
		return "sem heartbeat da tela"
	}
	return ""
}

func (p *uiPresence) shouldExit(now time.Time, busy bool) bool {
	return p.exitReason(now, busy) != ""
}

func handleHeartbeat(w http.ResponseWriter, r *http.Request) {
	ui.ping(time.Now())
	// segunda abertura: a tela mostra o aviso "ja esta aberto"
	writeJSON(w, 200, map[string]any{
		"ok": true, "already_open_notice": takeAlreadyOpenNotice(),
	})
}

func handleUIClosed(w http.ResponseWriter, r *http.Request) {
	diagEvent("beacon de fechamento da aba recebido (fechar ou recarregar a pagina)")
	ui.closed(time.Now())
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// ---------- botao "Fechar programa" ----------

// substituiveis em teste
var (
	exitProcess   = os.Exit
	shutdownDelay = 300 * time.Millisecond // tempo da resposta chegar a tela
	shutdownOnce  sync.Once
)

// encerra de verdade: registra o motivo, para a captura liberando a
// porta COM e sai do processo. So roda uma vez.
func shutdownProgram(reason string) {
	shutdownOnce.Do(func() {
		diagEvent("encerrando o programa: %s", reason)
		removeInstanceFile()
		dynShutdown()
		exitProcess(0)
	})
}

// POST /api/shutdown {"force":bool}: caminho garantido de fechamento
// para quem usa na unidade (sem console para fechar na mao). Com
// registro de exame em andamento e sem force, responde 409 para a
// tela confirmar com a pessoa antes de fechar mesmo assim.
func handleShutdown(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	var req struct {
		Force bool `json:"force"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if dynRecording() && !req.Force {
		writeJSON(w, 409, map[string]any{
			"error":     "Ha uma registro de exame em andamento. Fechar agora pode perder esse exame.",
			"recording": true,
		})
		return
	}
	if n := pendingCount(); n > 0 && !req.Force {
		writeJSON(w, 409, map[string]any{
			"error":           fmt.Sprintf("Ha %d registro(s) capturado(s) ainda nao salvo(s). Fechar agora perde esses registros.", n),
			"pending_records": n,
		})
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	go func() {
		time.Sleep(shutdownDelay)
		shutdownProgram("botao Fechar programa")
	}()
}

// identifica esta instancia para a abertura seguinte nao duplicar
func handlePing(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]string{"app": "ecg-desktop", "version": appVersion})
}

// ha uma instancia nossa respondendo nesta porta?
func instanceRunning(port int) bool {
	client := &http.Client{Timeout: 400 * time.Millisecond}
	for try := 0; try < 3; try++ {
		resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/api/ping", port))
		if err == nil {
			var body struct {
				App string `json:"app"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&body)
			resp.Body.Close()
			return resp.StatusCode == 200 && body.App == "ecg-desktop"
		}
		time.Sleep(200 * time.Millisecond) // instancia abrindo agora
	}
	return false
}

// Abre a porta local. Retorna o listener, ou (nil, urlExistente) se ja
// houver uma instancia nossa rodando: nesse caso quem chamou so abre a
// tela existente e sai, sem segunda copia.
func listenLocal() (net.Listener, string, error) {
	// instancia unica (v0.19.3): primeiro procura quem ja esta
	// aberto (inclusive minimizado ocupando a porta) e reaproveita,
	// SEM tentar abrir a porta de novo.
	if existing := findExistingInstance(); existing != "" {
		return nil, existing, nil
	}
	if portEnv := os.Getenv("ECG_DESKTOP_PORT"); portEnv != "" {
		ln, err := net.Listen("tcp", "127.0.0.1:"+portEnv)
		if err == nil {
			writeInstanceFile(ln.Addr().(*net.TCPAddr).Port)
			return ln, "", nil
		}
		// corrida: outra copia abriu entre a sondagem e agora
		if port, convErr := strconv.Atoi(portEnv); convErr == nil && instanceRunning(port) {
			return nil, fmt.Sprintf("http://127.0.0.1:%d/", port), nil
		}
		return nil, "", err
	}
	for port := defaultLocalPort; port < defaultLocalPort+localPortTries; port++ {
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			writeInstanceFile(port)
			return ln, "", nil
		}
		if instanceRunning(port) {
			return nil, fmt.Sprintf("http://127.0.0.1:%d/", port), nil
		}
		// porta ocupada por outro programa: tenta a proxima
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err == nil {
		writeInstanceFile(ln.Addr().(*net.TCPAddr).Port)
	}
	return ln, "", err
}

// vigia da tela: encerra o processo (liberando a porta COM) quando a
// tela fecha/some, sem matar em F5 nem no meio de uma gravacao.
func watchUI() {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for now := range ticker.C {
		if reason := ui.exitReason(now, dynRecording() || pendingCount() > 0); reason != "" {
			shutdownProgram(reason)
			return
		}
	}
}
