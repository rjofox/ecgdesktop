package main

// Piloto simplificado para apresentacao: UM executavel, dois cliques.
//
// O ECGPiloto.exe (ou qualquer copia com "piloto" no nome, ou o
// argumento "piloto") sobe servidor + agente juntos no mesmo
// processo, sem cmd, sem bat e sem token para colar: o pareamento
// entre site e agente e interno e automatico. Detecta o aparelho
// com a logica existente (Dynamis, v5, v6, Rev 2); se nenhum
// aparelho for encontrado, entra no simulador de apresentacao,
// claramente marcado na tela. Abre o navegador padrao direto na
// tela de login; a conexao com o aparelho comeca assim que o
// cliente loga. Fechar o navegador/aba encerra o programa de
// verdade (presenca da pagina, com margem para recarregar e sem
// matar exame gravando). Instancia unica: abrir de novo so abre
// a pagina da instancia que ja esta rodando.
//
// O site escuta so neste computador (127.0.0.1): e apresentacao
// local, sem expor exame na rede.

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const pilotoUnifiedPort = 8090

type pilotoUnifiedOptions struct {
	Background     bool // compatibilidade: sobe sem abrir navegador
	ForceSimulated bool // --simulador: apresentacao sem aparelho
	Port           int  // 0 = 8090..8099
	DataDir        string
	NoBrowser      bool // teste automatizado
	presenceGrace  time.Duration
	presenceLimit  time.Duration
}

// o executavel do piloto se reconhece pelo nome: dois cliques nele
// ja abrem o sistema, sem argumento nenhum
func pilotoExeIsUnified(exeName string) bool {
	return strings.Contains(strings.ToLower(filepath.Base(exeName)), "piloto")
}

func pilotoUnifiedRequested(args []string, exeName string) bool {
	for _, a := range args {
		if a == "piloto" || a == "--piloto" || a == "--segundo-plano" {
			return true
		}
	}
	// sem argumento de modo: so o exe do piloto entra direto;
	// o ECG Desktop normal continua abrindo a janela dele
	if len(args) == 0 && pilotoExeIsUnified(exeName) {
		return true
	}
	return false
}

func pilotoUnifiedOptionsFromArgs(args []string) pilotoUnifiedOptions {
	opts := pilotoUnifiedOptions{
		Background:     pilotoFlagBool(args, "--segundo-plano"),
		ForceSimulated: pilotoFlagBool(args, "--simulador"),
		DataDir:        pilotoFlagValue(args, "--dados", ""),
	}
	if p, err := strconv.Atoi(pilotoFlagValue(args, "--porta", "")); err == nil && p > 0 {
		opts.Port = p
	}
	return opts
}

// pasta de dados ao lado do exe; se nao der para gravar ali
// (pasta protegida), cai para Documentos\ECGDesktop\dados-piloto
func pilotoUnifiedDataDir(explicit string) string {
	if explicit != "" {
		return explicit
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Join(filepath.Dir(exe), "dados-piloto")
		if os.MkdirAll(dir, 0755) == nil {
			probe := filepath.Join(dir, ".gravavel")
			if os.WriteFile(probe, []byte("ok"), 0600) == nil {
				_ = os.Remove(probe)
				return dir
			}
		}
	}
	home, _ := os.UserHomeDir()
	if home == "" {
		home = "."
	}
	return filepath.Join(home, "Documents", "ECGDesktop", "dados-piloto")
}

// ja ha um piloto unificado respondendo nesta porta?
func pilotoInstanceRunning(port int) bool {
	client := &http.Client{Timeout: 500 * time.Millisecond}
	for try := 0; try < 3; try++ {
		resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/api/piloto-ping", port))
		if err == nil {
			var body struct {
				App     string `json:"app"`
				Unified bool   `json:"unified"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&body)
			resp.Body.Close()
			return resp.StatusCode == 200 && body.App == "ecg-piloto" && body.Unified
		}
		time.Sleep(200 * time.Millisecond) // instancia abrindo agora
	}
	return false
}

// abre a porta local do piloto; se ja houver instancia nossa,
// devolve a URL dela para so abrir a pagina e sair
func pilotoUnifiedListen(port int) (net.Listener, string, error) {
	ports := []int{}
	if port > 0 {
		ports = []int{port}
	} else {
		for p := pilotoUnifiedPort; p < pilotoUnifiedPort+10; p++ {
			ports = append(ports, p)
		}
	}
	var lastErr error
	for _, p := range ports {
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
		if err == nil {
			return ln, "", nil
		}
		lastErr = err
		if pilotoInstanceRunning(p) {
			return nil, fmt.Sprintf("http://127.0.0.1:%d/", p), nil
		}
	}
	return nil, "", lastErr
}

// decide aparelho real x simulador de apresentacao: comeca a
// deteccao automatica e espera o desfecho. Aparelho rodando (ou
// calibrando/assentando) = real. Simulador, marcado como teste,
// SO quando nada esta conectado ("nenhum aparelho encontrado
// para detectar": nenhuma candidata FTDI/USB). Aparelho presente
// mas sem responder ("nenhum aparelho identificado", ex.:
// programa do fabricante aberto segurando) continua real, com as
// novas tentativas automaticas, para nao mascarar aparelho
// presente com tracado sintetico escondido.
func pilotoDecideSimulated(ctx context.Context, force bool, status func() map[string]any, wait time.Duration) bool {
	if force {
		return true
	}
	deadline := time.Now().Add(wait)
	for {
		st := status()
		switch st["state"] {
		case dynStateRunning:
			return false
		case dynStateError:
			msg, _ := st["message"].(string)
			return strings.HasPrefix(msg, "nenhum aparelho encontrado para detectar")
		}
		if time.Now().After(deadline) {
			return false // conectando/calibrando: aparelho presente
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(250 * time.Millisecond):
		}
	}
}

func runPilotoUnified(opts pilotoUnifiedOptions) error {
	loadConfig()
	_ = os.MkdirAll(cfg.OutputFolder, 0755)

	ln, existingURL, err := pilotoUnifiedListen(opts.Port)
	if existingURL != "" {
		// ja esta rodando: so abre a pagina, sem duplicar nada
		if !opts.Background && !opts.NoBrowser {
			openBrowser(existingURL)
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("nao consegui abrir a porta local do sistema: %v", err)
	}
	url := "http://" + ln.Addr().String() + "/"

	server, err := newPilotoServer(pilotoUnifiedDataDir(opts.DataDir))
	if err != nil {
		_ = ln.Close()
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv := &http.Server{Handler: recoverHandler(server.handler()),
		ReadHeaderTimeout: 10 * time.Second}
	server.unified = true
	server.presence = newPilotoPresence(!opts.Background && !opts.NoBrowser,
		opts.presenceGrace, opts.presenceLimit)
	var shutdownOnce sync.Once
	server.onShutdown = func() {
		shutdownOnce.Do(func() {
			diagEvent("piloto unificado: navegador fechado, encerrando o programa")
			cancel()
			dynShutdown()
			_ = srv.Close()
		})
	}
	go func() { _ = srv.Serve(ln) }()
	go server.watchPilotoPresence(ctx)
	diagEvent("piloto unificado aberto em %s (segundo plano=%v)", url, opts.Background)

	// agente interno: pareamento automatico com o token do proprio
	// servidor, sem a pessoa ver nem colar nada. So comeca quando o
	// cliente loga no site: ai detecta/calibra o aparelho.
	var startOnce sync.Once
	server.onClientLogin = func() {
		startOnce.Do(func() { go pilotoUnifiedAgent(ctx, opts, server, url) })
	}
	if !opts.Background && !opts.NoBrowser {
		openBrowser(url)
	}
	<-ctx.Done()
	_ = srv.Close()
	return nil
}

func pilotoUnifiedAgent(ctx context.Context, opts pilotoUnifiedOptions, server *pilotoServer, url string) {
	simulated := opts.ForceSimulated
	captureStarted := false
	if !simulated {
		startPilotoRealCapture()
		captureStarted = true
		simulated = pilotoDecideSimulated(ctx, false, dynCap.status, 25*time.Second)
		if simulated {
			dynShutdown() // para as retentativas do aparelho ausente
			captureStarted = false
			diagEvent("piloto unificado: nenhum aparelho encontrado, simulador de apresentacao ligado")
		}
	}
	name := "aparelho deste computador"
	if simulated {
		name = "simulador de apresentacao (teste, sem aparelho)"
	}
	for ctx.Err() == nil {
		_ = runPilotoAgentCtx(ctx, pilotoAgentOptions{
			ServerURL:      strings.TrimRight(url, "/"),
			Token:          server.pairingToken,
			Name:           name,
			Simulated:      simulated,
			captureStarted: captureStarted,
		})
		captureStarted = true // simulador/captura ja estao de pe
		select {
		case <-ctx.Done():
			return
		case <-time.After(3 * time.Second):
		}
	}
}

// ---------- endpoints do modo unificado (pagina do sistema) ----------

func (s *pilotoServer) handlePilotoPing(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"app": "ecg-piloto", "version": appVersion, "unified": s.unified})
}

func (s *pilotoServer) recordingExamLocked() bool {
	for _, e := range s.exams {
		if e.Status == pilotoStatusRec {
			return true
		}
	}
	return false
}

// ---------- presenca da pagina: fechar o navegador fecha tudo ----------

// margem para recarregar (F5) sem encerrar; sem heartbeat por este
// tempo (navegador morto/sem beacon) tambem encerra
const (
	pilotoCloseGrace     = 5 * time.Second
	pilotoHeartbeatLimit = 60 * time.Second
	pilotoNeverSeenLimit = 90 * time.Second
)

type pilotoPresence struct {
	mu              sync.Mutex
	startedAt       time.Time
	browserLaunched bool
	seen            bool
	lastPing        time.Time
	closedAt        time.Time
	grace           time.Duration
	limit           time.Duration
}

func newPilotoPresence(browserLaunched bool, grace, limit time.Duration) *pilotoPresence {
	if grace <= 0 {
		grace = pilotoCloseGrace
	}
	if limit <= 0 {
		limit = pilotoHeartbeatLimit
	}
	return &pilotoPresence{startedAt: time.Now(), browserLaunched: browserLaunched,
		grace: grace, limit: limit}
}

func (p *pilotoPresence) ping(now time.Time) {
	p.mu.Lock()
	p.seen = true
	p.lastPing = now
	p.closedAt = time.Time{} // pagina viva de novo (recarregou/reabriu)
	p.mu.Unlock()
}

func (p *pilotoPresence) closed(now time.Time) {
	p.mu.Lock()
	if p.closedAt.IsZero() {
		p.closedAt = now
	}
	p.mu.Unlock()
}

// motivo para encerrar agora, ou "" para continuar
func (p *pilotoPresence) exitReason(now time.Time) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.seen {
		if p.browserLaunched && now.Sub(p.startedAt) > pilotoNeverSeenLimit {
			return "navegador aberto e nenhuma pagina apareceu"
		}
		return ""
	}
	if !p.closedAt.IsZero() && p.lastPing.Before(p.closedAt) {
		if now.Sub(p.closedAt) > p.grace {
			return "navegador/aba fechado"
		}
		return ""
	}
	if now.Sub(p.lastPing) > p.limit {
		return "sem presenca da pagina"
	}
	return ""
}

func (s *pilotoServer) pilotoBusy() bool {
	s.mu.Lock()
	recording := s.recordingExamLocked()
	s.mu.Unlock()
	return recording || dynRecording() || pendingCount() > 0
}

// vigia: navegador fechado encerra de verdade, sem processo
// escondido. Gravando exame (ou registro nao salvo), segura o
// fechamento: avisa na pagina ao reabrir e so encerra depois que
// a gravacao terminar, se a pagina nao voltar.
func (s *pilotoServer) watchPilotoPresence(ctx context.Context) {
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			reason := s.presence.exitReason(now)
			if reason == "" {
				continue
			}
			if s.pilotoBusy() {
				s.mu.Lock()
				if s.closeWarning == "" {
					s.closeWarning = "O navegador foi fechado com um exame gravando. O programa foi mantido aberto para nao perder o exame; confira o resultado em Meus exames antes de fechar de novo."
					diagEvent("piloto unificado: fechamento segurado, exame gravando")
				}
				s.mu.Unlock()
				continue
			}
			diagEvent("piloto unificado: encerrando (%s)", reason)
			if s.onShutdown != nil {
				s.onShutdown()
			}
			return
		}
	}
}

func (s *pilotoServer) handlePilotoPresence(w http.ResponseWriter, r *http.Request) {
	if !s.unified || s.presence == nil {
		writeJSON(w, 404, map[string]string{"error": "endereco nao encontrado"})
		return
	}
	s.presence.ping(time.Now())
	s.mu.Lock()
	warning := s.closeWarning
	s.closeWarning = "" // aviso entregue a pagina que reabriu
	s.mu.Unlock()
	writeJSON(w, 200, map[string]any{"ok": true, "close_warning": warning})
}

func (s *pilotoServer) handlePilotoClosed(w http.ResponseWriter, r *http.Request) {
	if !s.unified || s.presence == nil {
		writeJSON(w, 404, map[string]string{"error": "endereco nao encontrado"})
		return
	}
	s.presence.closed(time.Now())
	writeJSON(w, 200, map[string]any{"ok": true})
}
