package main

// Piloto simplificado: UM executavel, so agente em segundo plano.
//
// O ECGPiloto.exe (ou qualquer copia com "piloto" no nome, ou o
// argumento "piloto") sobe servidor + agente juntos no mesmo
// processo, sem cmd, sem bat, sem token, SEM janela e SEM abrir
// navegador sozinho: nenhuma informacao aparece na tela pelo
// executavel. Quem abre o site e a pessoa (atalho "Abrir site
// ECG" do pacote ou o endereco local), e toda informacao
// (aparelho, calibracao, tracado, erros, suporte) aparece so na
// pagina. No Windows fica um icone discreto na bandeja, perto do
// relogio, com menu minimo (abrir o site, Suporte, iniciar com o
// Windows, sair). Detecta o aparelho com a logica existente
// (Dynamis, v5, v6, Rev 2) quando o cliente loga. Sem aparelho
// conectado/identificado, o exame fica travado com erro claro e
// nova tentativa automatica: demonstracao real nao usa tracado
// sintetico. Simulador interno so com a flag explicita de
// desenvolvimento --simulador, fora da experiencia normal.
// Fechar o navegador nao encerra: volta a aguardar. Sempre
// ligado, sem sair/desativar na interface. Instancia
// unica: abrir de novo nao mostra nada nem duplica.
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
	Background     bool // sempre segundo plano; flag mantida por compatibilidade
	ForceSimulated bool // --simulador: desenvolvimento/teste, nunca automatico
	Port           int  // 0 = 8090..8099
	DataDir        string
	NoBrowser      bool // compatibilidade; navegador nunca abre sozinho
	presenceGrace  time.Duration
	presenceLimit  time.Duration
	onStarted      func(*pilotoServer) // teste automatizado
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
		Background:     true, // executavel e so agente em segundo plano
		ForceSimulated: pilotoFlagBool(args, "--simulador"),
		DataDir:        pilotoFlagValue(args, "--dados", ""),
	}
	if p, err := strconv.Atoi(pilotoFlagValue(args, "--porta", "")); err == nil && p > 0 {
		opts.Port = p
	}
	return opts
}

// pasta de dados ao lado do exe; se nao der para registrar ali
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
// devolve a URL dela e quem chamou sai sem mostrar nada
func pilotoUnifiedListen(port int) (net.Listener, string, error) {
	ports := []int{}
	if port > 0 {
		ports = []int{port}
	} else {
		for p := pilotoUnifiedPort; p < pilotoUnifiedPort+10; p++ {
			ports = append(ports, p)
		}
	}
	// servico nosso ja rodando: mesma versao nao duplica; versao
	// diferente e substituida automaticamente (gravando, recusa e
	// nada e encerrado). Versao antiga sem endpoint de substituicao
	// so sai pelo atualizador do pacote; aqui sobe na porta livre
	// seguinte sem matar processo de ninguem.
	if pilotoReplaceOlderInstances(ports) {
		return nil, fmt.Sprintf("http://127.0.0.1:%d/", ports[0]), nil
	}
	var lastErr error
	for _, p := range ports {
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
		if err == nil {
			return ln, "", nil
		}
		lastErr = err
	}
	return nil, "", lastErr
}

// simulador interno so com flag explicita de desenvolvimento:
// sem aparelho, nunca entra sozinho (demonstracao real)
func pilotoUnifiedSimulated(opts pilotoUnifiedOptions) bool {
	return opts.ForceSimulated
}

func runPilotoUnified(opts pilotoUnifiedOptions) error {
	pilotoQuietLog.Store(true)
	loadConfig()
	_ = os.MkdirAll(cfg.OutputFolder, 0755)

	ln, existingURL, err := pilotoUnifiedListen(opts.Port)
	if existingURL != "" {
		// ja esta rodando em segundo plano: nao mostra nada,
		// nao abre navegador, nao duplica
		_ = existingURL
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
	server.presence = newPilotoPresence(false,
		opts.presenceGrace, opts.presenceLimit)
	// sempre segundo plano aguardando: fechar o navegador volta
	// a aguardar, nunca encerra o agente
	server.keepAlive.Store(true)
	// sempre ligado: registra o iniciar junto com o sistema a
	// cada subida, sem opcao de desativar na interface
	if err := pilotoAutostartSetFunc(true); err != nil {
		diagEvent("piloto: nao consegui registrar iniciar com o sistema: %v", err)
	}
	var shutdownOnce sync.Once
	server.onShutdown = func() {
		shutdownOnce.Do(func() {
			diagEvent("piloto unificado: encerrando pelo Suporte/bandeja")
			cancel()
			dynShutdown()
			_ = srv.Close()
		})
	}
	go server.filaEnvioWorker(ctx)
	go func() { _ = srv.Serve(ln) }()
	go server.watchPilotoPresence(ctx)
	diagEvent("piloto unificado em segundo plano em %s, sem janela/navegador", url)

	// agente interno: pareamento automatico com o token do proprio
	// servidor, sem a pessoa ver nem colar nada. So comeca quando o
	// cliente loga no site: ai detecta/calibra o aparelho. Ao
	// fechar o navegador no modo aguardando, o agente para e o
	// programa volta a esperar a proxima abertura/login.
	var agentMu sync.Mutex
	var agentCancel context.CancelFunc
	agentGen := 0
	startAgentLocked := func() {
		actx, cancel := context.WithCancel(ctx)
		agentCancel = cancel
		go pilotoUnifiedAgent(actx, opts, server, url)
	}
	server.onClientLogin = func() {
		agentMu.Lock()
		defer agentMu.Unlock()
		if agentCancel != nil {
			return // ja conectado nesta abertura do site
		}
		startAgentLocked()
	}
	server.onBrowserClosed = func() {
		agentMu.Lock()
		agentGen++
		cancel := agentCancel
		agentCancel = nil
		agentMu.Unlock()
		if cancel != nil {
			cancel()
		}
		dynShutdown() // libera o aparelho ate a proxima abertura
		diagEvent("piloto unificado: navegador fechado, programa aguardando em segundo plano")
	}
	// reiniciar so a conexao/agente em caso de erro: nao desliga o
	// sistema, nao apaga exame enviado; quem chama segura se
	// estiver gravando (endpoint/bandeja conferem pilotoBusy)
	server.onRestartConnection = func() {
		agentMu.Lock()
		agentGen++
		gen := agentGen
		cancel := agentCancel
		agentCancel = nil
		agentMu.Unlock()
		if cancel != nil {
			cancel()
		}
		dynShutdown() // solta o aparelho para reconectar limpo
		diagEvent("piloto unificado: reiniciando a conexao com o aparelho")
		go func() {
			select {
			case <-ctx.Done():
				return
			case <-time.After(400 * time.Millisecond):
			}
			agentMu.Lock()
			defer agentMu.Unlock()
			if gen == agentGen && agentCancel == nil && ctx.Err() == nil {
				startAgentLocked()
			}
		}()
	}
	// bandeja do Windows (icone perto do relogio, menu minimo);
	// nos outros sistemas nao mostra nada
	stopTray := pilotoTrayStart(url, server)
	defer stopTray()
	if opts.onStarted != nil {
		opts.onStarted(server)
	}
	<-ctx.Done()
	_ = srv.Close()
	return nil
}

func pilotoUnifiedAgent(ctx context.Context, opts pilotoUnifiedOptions, server *pilotoServer, url string) {
	simulated := pilotoUnifiedSimulated(opts)
	captureStarted := false
	if !simulated {
		// aparelho real sempre: sem aparelho, a captura fica em
		// erro com nova tentativa automatica e o exame travado,
		// sem cair em tracado sintetico
		startPilotoRealCapture()
		captureStarted = true
	}
	name := "aparelho deste computador"
	if simulated {
		name = "simulador interno de desenvolvimento (teste, sem aparelho)"
	}
	for ctx.Err() == nil {
		_ = runPilotoAgentCtx(ctx, pilotoAgentOptions{
			ServerURL:      strings.TrimRight(url, "/"),
			Token:          server.pairingToken,
			Name:           name,
			Simulated:      simulated,
			captureStarted: captureStarted,
			quiet:          true, // nenhuma informacao fora do site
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
		"app": "ecg-piloto", "version": appVersion,
		"build": pilotoBuild, "unified": s.unified})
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

// volta a aguardar: nenhuma pagina aberta, sem encerrar o
// programa (modo segundo plano / iniciar com o computador)
func (p *pilotoPresence) reset(now time.Time) {
	p.mu.Lock()
	p.startedAt = now
	p.browserLaunched = false
	p.seen = false
	p.lastPing = time.Time{}
	p.closedAt = time.Time{}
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

// vigia: navegador fechado volta a aguardar em segundo plano
// (o executavel e so agente; sair e pela bandeja/Suporte).
// Gravando exame
// (ou registro nao salvo), segura o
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
					s.closeWarning = "O navegador foi fechado com um exame registrando. O programa foi mantido aberto para nao perder o exame; confira o resultado em Meus exames antes de fechar de novo."
					diagEvent("piloto unificado: fechamento segurado, exame registrando")
				}
				s.mu.Unlock()
				continue
			}
			if s.keepAlive.Load() {
				// iniciar com o computador ligado: nao mata o
				// programa; para o agente/aparelho e volta a
				// aguardar a proxima abertura do site
				s.presence.reset(now)
				if s.onBrowserClosed != nil {
					s.onBrowserClosed()
				}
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

// reiniciar a conexao pelo site (erro/sem aparelho) ou suporte:
// so a conexao/agente, sem desligar o sistema e sem perder exame
// ja enviado. Gravando, segura e avisa.
func (s *pilotoServer) handlePilotoReiniciarConexao(w http.ResponseWriter, r *http.Request) {
	if !s.unified || r.Method != http.MethodPost {
		writeJSON(w, 404, map[string]string{"error": "endereco nao encontrado"})
		return
	}
	if s.pilotoBusy() {
		writeJSON(w, 409, map[string]string{"error": "ha um exame registrando ou registro nao salvo. Aguarde terminar antes de reiniciar a conexao."})
		return
	}
	if s.onRestartConnection == nil {
		writeJSON(w, 409, map[string]string{"error": "programa local ainda nao esta pronto para reiniciar a conexao."})
		return
	}
	s.onRestartConnection()
	writeJSON(w, 200, map[string]any{"ok": true,
		"mensagem": "Reiniciando a conexao com o aparelho. Aguarde detectar, calibrar e aparecer Aparelho pronto para o exame."})
}
