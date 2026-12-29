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
// tela de login. Com "--segundo-plano" (inicio automatico com o
// Windows) sobe sem abrir navegador. Instancia unica: abrir de
// novo so abre a pagina da instancia que ja esta rodando.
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
	"time"
)

const pilotoUnifiedPort = 8090

type pilotoUnifiedOptions struct {
	Background     bool // inicio com o Windows: nao abre navegador
	ForceSimulated bool // --simulador: apresentacao sem aparelho
	Port           int  // 0 = 8090..8099
	DataDir        string
	NoBrowser      bool // teste automatizado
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

// comando gravado no inicio automatico do Windows
func pilotoAutostartCommand(exe string) string {
	return `"` + exe + `" piloto --segundo-plano`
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
// calibrando/assentando) = real. "Nenhum aparelho" = simulador,
// marcado como teste. Outro erro (ex.: programa do fabricante
// aberto) continua real, com as novas tentativas automaticas,
// para nao mascarar aparelho presente com traçado sintetico.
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
			return strings.HasPrefix(msg, "nenhum aparelho")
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
	server.onShutdown = func() {
		diagEvent("piloto unificado: fechando pelo botao da pagina")
		cancel()
		dynShutdown()
		_ = srv.Close()
	}
	go func() { _ = srv.Serve(ln) }()
	diagEvent("piloto unificado aberto em %s (segundo plano=%v)", url, opts.Background)

	// agente interno: pareamento automatico com o token do proprio
	// servidor, sem a pessoa ver nem colar nada
	go func() {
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
	}()

	if !opts.Background && !opts.NoBrowser {
		openBrowser(url)
	}
	<-ctx.Done()
	_ = srv.Close()
	return nil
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

func (s *pilotoServer) handleSistemaEstado(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
	if !s.unified {
		writeJSON(w, 404, map[string]string{"error": "endereco nao encontrado"})
		return
	}
	enabled, supported := pilotoAutostartState()
	s.mu.Lock()
	agent := s.agentOnlineLocked()
	simulated := agent != nil && agent.Simulated
	recording := s.recordingExamLocked()
	s.mu.Unlock()
	writeJSON(w, 200, map[string]any{
		"unified": true, "autostart": enabled,
		"autostart_supported": supported,
		"agent_online":        agent != nil, "simulated": simulated,
		"recording": recording,
	})
}

func (s *pilotoServer) handleSistemaAutostart(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
	if !s.unified {
		writeJSON(w, 404, map[string]string{"error": "endereco nao encontrado"})
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req)
	if err := pilotoSetAutostart(req.Enabled); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	enabled, supported := pilotoAutostartState()
	msg := "Inicio automatico com o computador desligado."
	if enabled {
		msg = "Pronto: o sistema vai iniciar sozinho com o computador, em segundo plano. Para abrir a tela, de dois cliques no programa."
	}
	writeJSON(w, 200, map[string]any{"ok": msg, "autostart": enabled,
		"autostart_supported": supported})
}

// fechar de verdade pelo botao da pagina: com exame gravando,
// pede confirmacao (force) antes; sem processo escondido depois
func (s *pilotoServer) handleSistemaFechar(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
	if !s.unified {
		writeJSON(w, 404, map[string]string{"error": "endereco nao encontrado"})
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	var req struct {
		Force bool `json:"force"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req)
	s.mu.Lock()
	recording := s.recordingExamLocked()
	s.mu.Unlock()
	if recording && !req.Force {
		writeJSON(w, 409, map[string]any{
			"error":     "Ha um exame gravando agora. Fechar o programa agora perde esse exame.",
			"recording": true,
		})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": "Programa fechado. Pode fechar esta aba do navegador."})
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	if s.onShutdown != nil {
		go func() {
			time.Sleep(300 * time.Millisecond) // resposta chega a pagina
			s.onShutdown()
		}()
	}
}
