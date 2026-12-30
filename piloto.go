package main

// Piloto da plataforma web de ECG (projeto piloto para apresentacao).
//
// A administracao quer: cliente loga no website, roda o exame direto
// dele, registra e envia; a fila e a conclusao do laudo ficam na
// plataforma que a empresa ja tem (esta versao e so do cliente, sem
// login/fila/laudo de medico). O navegador nao fala com
// os aparelhos, entao o desenho e:
//
//   site (este servidor)  <->  agente local (piloto-agente, no PC do
//   aparelho, captura com a logica existente do ECG Desktop)  <->
//   aparelho (Dynamis, WinCardio v5, v6/Rev1, Rev2)
//
// Modos novos do mesmo executavel, sem mudar o comportamento padrao:
//   ECGPiloto.exe piloto-servidor [--porta 8090] [--dados pasta]
//   ECGPiloto.exe piloto-agente --servidor http://... --token XXX
//                               [--simulador]  (so desenvolvimento/teste)
//
// Seguranca minima do piloto: senhas com hash salgado, sessao com
// cookie HttpOnly e expiracao, token de pareamento do agente, cliente
// so ve os proprios exames enviados, logs sem dado de
// paciente/CPF/senha/token. E PILOTO: nao substitui validacao
// clinica nem registro; nao usar com paciente real fora de teste
// controlado e autorizado.

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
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

//go:embed piloto.html
var pilotoHTML []byte

const (
	pilotoSessionTTL   = 2 * time.Hour
	pilotoAgentOnline  = 6 * time.Second
	pilotoLiveMaxPts   = 9000 // 30 s a 300 Hz, igual ao buffer da tela do executavel
	pilotoMaxUpload    = 64 << 20
	pilotoCookieName   = "ecg_piloto_sessao"
	pilotoStatusDraft  = "rascunho"
	pilotoStatusRec    = "gravando"
	pilotoStatusQueue  = "aguardando_laudo"
	pilotoStatusDone   = "laudado"
	pilotoRoleClient   = "unidade" // login da unidade (nome+senha da unidade), nao de funcionario
	pilotoLoginMaxFail = 5
)

type pilotoUser struct {
	Username string `json:"username"`
	Role     string `json:"role"`
	Unidade  string `json:"unidade,omitempty"`
	Salt     string `json:"salt"`
	Hash     string `json:"hash"`
}

type pilotoExam struct {
	ID         string  `json:"id"`
	ClientUser string  `json:"client_user"`
	Patient    Patient `json:"patient"`
	Status     string  `json:"status"`
	CreatedAt  string  `json:"created_at"`
	AgentID    string  `json:"agent_id,omitempty"`
	AgentName  string  `json:"agent_name,omitempty"`
	Simulated  bool    `json:"simulated,omitempty"`
	Ecgpack    string  `json:"ecgpack_file,omitempty"`
	Wxml       string  `json:"wxml_file,omitempty"`
	Fwc        string  `json:"fwc_file,omitempty"`
	Format     string  `json:"exam_format,omitempty"`
	// envio para a plataforma da empresa (piloto_integracao.go)
	EnvioStatus  string `json:"envio_status,omitempty"`
	EnvioDetalhe string `json:"envio_detalhe,omitempty"`
	EnviadoAt    string `json:"enviado_at,omitempty"`
	LastError    string `json:"last_error,omitempty"`
	// auditoria: unidade que criou/gravou e quando (login da unidade)
	Unidade    string `json:"unidade,omitempty"`
	CreatedBy  string `json:"created_by,omitempty"`
	RecordedBy string `json:"recorded_by,omitempty"`
	RecordedAt string `json:"recorded_at,omitempty"`
	// fila de envio offline: tentativas e proxima hora
	EnvioTentativas       int    `json:"envio_tentativas,omitempty"`
	ProximaTentativaEnvio string `json:"proxima_tentativa_envio,omitempty"`
	Seq                   int64  `json:"seq,omitempty"` // ordem de criacao (desempate)
}

type pilotoSession struct {
	Username string
	Role     string
	Expires  time.Time
}

type pilotoCommand struct {
	Type            string  `json:"type"`
	ExamID          string  `json:"exam_id"`
	Seconds         int     `json:"seconds"`
	Patient         Patient `json:"patient"`
	Filter60Hz      *bool   `json:"filter_60hz,omitempty"`
	FilterMuscular  *bool   `json:"filter_muscular,omitempty"`
	ExamFormat      string  `json:"exam_format,omitempty"`
	BackupEnabled   *bool   `json:"backup_enabled,omitempty"`
	PrinterName     *string `json:"printer_name,omitempty"`
	UnitName        *string `json:"unit_name,omitempty"`
	UnitLogoDataURL *string `json:"unit_logo_data_url,omitempty"`
	UnitLogoClear   bool    `json:"unit_logo_clear,omitempty"`
	UpdateVersion   string  `json:"update_version,omitempty"`
	UpdateURL       string  `json:"update_url,omitempty"`
	UpdateSHA256    string  `json:"update_sha256,omitempty"`
	Display         *Config `json:"display,omitempty"` // parametros/filtros da imagem
}

type pilotoAgent struct {
	ID        string
	Name      string
	Unidade   string // unidade deste servico em segundo plano (v0.19.0)
	TokenHash string
	LastSeen  time.Time
	Status    map[string]any
	Live      map[string][]int
	LiveTotal int64
	Simulated bool
	Commands  []pilotoCommand
}

type pilotoServer struct {
	dir          string
	mu           sync.Mutex
	users        map[string]*pilotoUser
	exams        map[string]*pilotoExam
	sessions     map[string]*pilotoSession // hash do token -> sessao
	agents       map[string]*pilotoAgent
	pairingHash  string
	pairingToken string // so para mostrar ao operador na subida
	envioURL     string // integracao: endereco da plataforma (env)
	envioToken   string
	loginFails   map[string][]time.Time
	// modo unificado (um exe so, apresentacao): libera os botoes
	// de iniciar com o Windows e fechar programa na pagina
	unified       bool
	onShutdown    func()
	onClientLogin func() // unificado: cliente logou, conectar aparelho
	// unificado em segundo plano (iniciar com o computador ligado):
	// fechar o navegador volta a aguardar, nao encerra o programa
	keepAlive           atomic.Bool
	onBrowserClosed     func()               // navegador fechou: parar agente e aguardar
	onRestartConnection func()               // reiniciar so a conexao/agente, sem desligar
	ponteSessions       map[string]time.Time // hash do token da ponte -> expiracao
	presence            *pilotoPresence
	closeWarning        string // fechamento segurado por gravacao, avisar ao reabrir
}

func pilotoHashPassword(salt, password string) string {
	h := sha256.Sum256([]byte(salt + ":" + password))
	for i := 0; i < 100000; i++ {
		h = sha256.Sum256(h[:])
	}
	return hex.EncodeToString(h[:])
}

func pilotoRandomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		// sem aleatoriedade nao ha sessao segura: melhor parar
		panic(err)
	}
	return hex.EncodeToString(b)
}

func pilotoHashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// contas piloto: unidades genericas (nome+senha da unidade,
// nao de funcionario) e perfis internos; senhas de demonstracao
// documentadas no LEIAME-PILOTO.txt, guardadas so com hash.
var pilotoSeedUsers = []struct{ user, role, password string }{
	{"unidade1", pilotoRoleClient, "unidade123"},
	{"unidade2", pilotoRoleClient, "unidade123"},
	{"medico", pilotoRoleMedico, "medico123"},
	{"suporte", pilotoRoleSuporte, "suporte123"},
	{"diretoria", pilotoRoleDiretoria, "diretoria123"},
}

func newPilotoServer(dir string) (*pilotoServer, error) {
	if err := os.MkdirAll(filepath.Join(dir, "exames"), 0755); err != nil {
		return nil, err
	}
	envioURL, envioToken := pilotoEnvioConfig()
	s := &pilotoServer{
		dir:        dir,
		envioURL:   envioURL,
		envioToken: envioToken,
		users:      map[string]*pilotoUser{},
		exams:      map[string]*pilotoExam{},
		sessions:   map[string]*pilotoSession{},
		agents:     map[string]*pilotoAgent{},
		loginFails: map[string][]time.Time{},
	}
	// usuarios
	usersPath := filepath.Join(dir, "usuarios.json")
	if data, err := os.ReadFile(usersPath); err == nil {
		var list []*pilotoUser
		if err := json.Unmarshal(data, &list); err != nil {
			return nil, fmt.Errorf("usuarios.json danificado: %v", err)
		}
		for _, u := range list {
			// migracao: login antigo de cliente/funcionario vira
			// login da unidade (nome+senha da unidade)
			switch u.Username {
			case "cliente":
				u.Username = "unidade1"
			case "cliente2":
				u.Username = "unidade2"
			case "enfermeiro":
				continue // nao ha login de funcionario
			}
			if u.Role == "cliente" || u.Role == "enfermeiro" {
				u.Role = pilotoRoleClient
			}
			switch u.Role {
			case pilotoRoleClient, pilotoRoleMedico, pilotoRoleSuporte, pilotoRoleDiretoria:
			default:
				continue
			}
			if u.Role == pilotoRoleClient && u.Unidade == "" {
				u.Unidade = u.Username
			}
			s.users[u.Username] = u
		}
	}
	if len(s.users) == 0 {
		list := []*pilotoUser{}
		for _, seed := range pilotoSeedUsers {
			salt := pilotoRandomHex(16)
			u := &pilotoUser{Username: seed.user, Role: seed.role, Salt: salt,
				Hash: pilotoHashPassword(salt, seed.password)}
			s.users[u.Username] = u
			list = append(list, u)
		}
		data, _ := json.MarshalIndent(list, "", "  ")
		if err := os.WriteFile(usersPath, data, 0600); err != nil {
			return nil, err
		}
	}
	// perfis novos em instalacao antiga: cria os que faltam
	for _, seed := range pilotoSeedUsers {
		if s.users[seed.user] == nil {
			salt := pilotoRandomHex(16)
			s.users[seed.user] = &pilotoUser{Username: seed.user, Role: seed.role, Salt: salt,
				Hash: pilotoHashPassword(salt, seed.password)}
		}
	}
	if err := s.applyRealUser(); err != nil {
		return nil, err
	}
	// token de pareamento do agente: hash guardado; o token em si fica
	// num arquivo so do operador (0600) e e mostrado na subida
	tokenPath := filepath.Join(dir, "token-agente.txt")
	if data, err := os.ReadFile(tokenPath); err == nil && len(strings.TrimSpace(string(data))) >= 16 {
		s.pairingToken = strings.TrimSpace(string(data))
	} else {
		s.pairingToken = pilotoRandomHex(12)
		if err := os.WriteFile(tokenPath, []byte(s.pairingToken+"\n"), 0600); err != nil {
			return nil, err
		}
	}
	s.pairingHash = pilotoHashToken(s.pairingToken)
	// exames persistidos
	examsPath := filepath.Join(dir, "exames.json")
	if data, err := os.ReadFile(examsPath); err == nil {
		var list []*pilotoExam
		if err := json.Unmarshal(data, &list); err == nil {
			for _, e := range list {
				if e.Status == pilotoStatusRec {
					e.Status = pilotoStatusDraft // servidor reiniciou no meio
				}
				s.exams[e.ID] = e
			}
		}
	}
	return s, nil
}

func (s *pilotoServer) saveExamsLocked() {
	list := make([]*pilotoExam, 0, len(s.exams))
	for _, e := range s.exams {
		list = append(list, e)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].CreatedAt < list[j].CreatedAt })
	data, _ := json.MarshalIndent(list, "", "  ")
	tmp := filepath.Join(s.dir, "exames.json.tmp")
	if os.WriteFile(tmp, data, 0600) == nil {
		_ = os.Rename(tmp, filepath.Join(s.dir, "exames.json"))
	}
}

// log do piloto: nunca dado de paciente, CPF, senha ou token.
// No modo unificado fica silencioso: nenhuma informacao fora
// do site (executavel e so servico em segundo plano).
var pilotoQuietLog atomic.Bool

func pilotoLog(format string, args ...any) {
	if pilotoQuietLog.Load() {
		return
	}
	fmt.Printf("[piloto %s] %s\n", time.Now().Format("15:04:05"), fmt.Sprintf(format, args...))
}

func (s *pilotoServer) handler() http.Handler {
	mux := http.NewServeMux()
	// dois programas separados (v0.17.0): Unidade faz o exame
	// (/ e /unidade); Gestao e do Suporte, Medico e Administracao
	// (/gestao), com painel, alertas, historico e perfis.
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		serveProgramaHTML(pilotoHTML)(w, r)
	})
	mux.HandleFunc("/unidade", serveProgramaHTML(pilotoHTML))
	mux.HandleFunc("/gestao", serveProgramaHTML(gestaoHTML))
	// suporte sem login: pacotes de drivers Windows/Linux separados,
	// servidos pelo proprio programa (piloto_suporte.go)
	mux.HandleFunc("/suporte/drivers-windows.zip",
		s.handleSuporteDownload("Drivers-ECG-Windows.zip", suportePacoteWindows()))
	mux.HandleFunc("/suporte/drivers-linux.zip",
		s.handleSuporteDownload("Drivers-ECG-Linux.zip", suportePacoteLinux()))
	// pacotes completos programa + drivers, separados por sistema
	mux.HandleFunc("/suporte/pacote-windows.zip",
		s.handleSuportePacote("ECG-Piloto-Windows-com-Drivers.zip", "application/zip",
			func() ([]byte, error) {
				arquivos, err := suportePacoteCompletoWindows()
				if err != nil {
					return nil, err
				}
				return suporteZip(arquivos)
			}))
	mux.HandleFunc("/suporte/pacote-linux.tar.gz",
		s.handleSuportePacote("ECG-Piloto-Linux-com-Drivers.tar.gz", "application/gzip",
			func() ([]byte, error) {
				arquivos, err := suportePacoteCompletoLinux()
				if err != nil {
					return nil, err
				}
				return suporteTarGz(arquivos)
			}))
	// iniciar junto com o computador, em segundo plano (Suporte,
	// so no modo unificado local): piloto_autostart.go
	mux.HandleFunc("/api/suporte/autostart", s.handlePilotoAutostart)
	// demonstracao com aparelho real + simulador SKX-2000C:
	// roteiro baixavel e conferencia pre-demonstracao, sem login
	// (so presenca/estado do aparelho, sem dado de paciente)
	mux.HandleFunc("/suporte/apresentacao.txt", s.handleApresentacao)
	mux.HandleFunc("/layout-exato.js", handleLayoutExatoJS)
	mux.HandleFunc("/api/conferencia", s.handleConferencia)
	mux.HandleFunc("/api/login", s.handleLogin)
	mux.HandleFunc("/api/logout", s.requireRole("", s.handleLogout))
	mux.HandleFunc("/api/eu", s.requireRole("", s.handleMe))
	mux.HandleFunc("/api/cliente/exames", s.requireRoles([]string{pilotoRoleClient, pilotoRoleEnfermeiro}, s.handleClientExams))
	mux.HandleFunc("/api/cliente/exames/", s.requireRoles([]string{pilotoRoleClient, pilotoRoleEnfermeiro}, s.handleClientExamAction))
	mux.HandleFunc("/api/ao-vivo", s.requireRoles([]string{pilotoRoleClient, pilotoRoleEnfermeiro}, s.handleLive))
	mux.HandleFunc("/api/cliente/recalibrar", s.requireRoles([]string{pilotoRoleClient, pilotoRoleEnfermeiro}, s.handleClientRecalibrar))
	mux.HandleFunc("/api/cliente/filtros", s.requireRoles([]string{pilotoRoleClient, pilotoRoleEnfermeiro}, s.handleClientFilters))
	mux.HandleFunc("/api/cliente/unidade/logo", s.requireRoles([]string{pilotoRoleClient, pilotoRoleEnfermeiro}, func(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
		handleUnitLogo(w, r)
	}))
	mux.HandleFunc("/api/cliente/impressoras", s.requireRoles([]string{pilotoRoleClient, pilotoRoleEnfermeiro}, func(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
		handlePrinters(w, r)
	}))
	mux.HandleFunc("/api/cliente/impressoras/testar", s.requireRoles([]string{pilotoRoleClient, pilotoRoleEnfermeiro}, func(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
		handlePrinterTest(w, r)
	}))
	mux.HandleFunc("/api/cliente/formato", s.requireRoles([]string{pilotoRoleClient, pilotoRoleEnfermeiro}, s.handleClientFormat))
	// Diagnostico dentro de Configuracao na web: mesma captura do
	// executavel, so para cliente logado; relatorio sanitizado
	mux.HandleFunc("/api/cliente/diagnostico/status", s.requireRoles([]string{pilotoRoleClient, pilotoRoleEnfermeiro}, func(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
		handleDiagnosticoStatus(w, r)
	}))
	mux.HandleFunc("/api/cliente/diagnostico/iniciar", s.requireRoles([]string{pilotoRoleClient, pilotoRoleEnfermeiro}, func(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
		handleDiagnosticoIniciar(w, r)
	}))
	mux.HandleFunc("/api/cliente/diagnostico/finalizar", s.requireRoles([]string{pilotoRoleClient, pilotoRoleEnfermeiro}, func(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
		handleDiagnosticoFinalizar(w, r)
	}))
	mux.HandleFunc("/api/cliente/diagnostico/ultimo.txt", s.requireRoles([]string{pilotoRoleClient, pilotoRoleEnfermeiro}, func(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
		handleDiagnosticoUltimo(w, r)
	}))
	mux.HandleFunc("/api/agente/parear", s.handleAgentPair)
	mux.HandleFunc("/api/agente/ao-vivo", s.requireAgent(s.handleAgentLive))
	mux.HandleFunc("/api/agente/comandos", s.requireAgent(s.handleAgentCommands))
	mux.HandleFunc("/api/agente/exame", s.requireAgent(s.handleAgentUpload))
	mux.HandleFunc("/api/agente/erro", s.requireAgent(s.handleAgentError))
	mux.HandleFunc("/manual", handleManual)
	mux.HandleFunc("/api/cliente/qualidade", s.requireRoles([]string{pilotoRoleClient, pilotoRoleEnfermeiro}, func(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
		handleSignalQuality(w, r)
	}))
	mux.HandleFunc("/api/atualizacao", s.requireRoles([]string{pilotoRoleClient, pilotoRoleEnfermeiro}, func(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
		writeJSON(w, 200, checkUpdate(nil, updateCheckURL()))
	}))
	mux.HandleFunc("/api/painel/resumo", s.requireRoles([]string{pilotoRoleDiretoria, pilotoRoleSuporte, pilotoRoleMedico}, s.handlePainel))
	mux.HandleFunc("/api/suporte/alertas", s.requireRoles([]string{pilotoRoleSuporte, pilotoRoleDiretoria}, s.handleAlertas))
	mux.HandleFunc("/api/suporte/atualizacao-massa", s.requireRoles([]string{pilotoRoleSuporte}, s.handleAtualizacaoMassa))
	mux.HandleFunc("/api/gestao/historico", s.requireRoles([]string{pilotoRoleDiretoria, pilotoRoleSuporte, pilotoRoleMedico}, s.handleGestaoHistorico))
	mux.HandleFunc("/api/gestao/exames/", s.requireRoles([]string{pilotoRoleMedico}, s.handleGestaoExameVer))
	mux.HandleFunc("/api/gestao/perfis", s.requireRoles([]string{pilotoRoleDiretoria, pilotoRoleSuporte, pilotoRoleMedico}, s.handleGestaoPerfis))
	// v0.18.0: acesso remoto integrado na Gestao (Suporte) e
	// relatorios da Administracao; motor remoto segue separado
	// (remoto180.go). Medico nao acessa nenhum dos dois.
	mux.HandleFunc("/api/gestao/remoto", s.requireRoles([]string{pilotoRoleSuporte}, s.handleGestaoRemoto))
	mux.HandleFunc("/api/gestao/remoto/unidades", s.requireRoles([]string{pilotoRoleSuporte}, s.handleGestaoRemotoUnidade))
	mux.HandleFunc("/api/gestao/remoto/solicitar", s.requireRoles([]string{pilotoRoleSuporte}, s.handleGestaoRemotoSolicitar))
	mux.HandleFunc("/api/gestao/remoto/conectar", s.requireRoles([]string{pilotoRoleSuporte}, s.handleGestaoRemotoConectar))
	mux.HandleFunc("/api/gestao/remoto/sessoes/", s.requireRoles([]string{pilotoRoleSuporte}, s.handleGestaoRemotoEncerrar))
	mux.HandleFunc("/api/gestao/relatorios", s.requireRoles([]string{pilotoRoleDiretoria, pilotoRoleSuporte}, s.handleGestaoRelatorios))
	mux.HandleFunc("/api/cliente/remoto", s.requireRoles([]string{pilotoRoleClient}, s.handleClienteRemoto))
	mux.HandleFunc("/api/cliente/remoto/decidir", s.requireRoles([]string{pilotoRoleClient}, s.handleClienteRemotoDecidir))
	mux.HandleFunc("/api/piloto-ping", s.handlePilotoPing)
	mux.HandleFunc("/api/piloto-substituir", s.handlePilotoSubstituir)
	mux.HandleFunc("/api/piloto-presenca", s.handlePilotoPresence)
	mux.HandleFunc("/api/piloto-fechou", s.handlePilotoClosed)
	mux.HandleFunc("/api/suporte/reiniciar-conexao", s.handlePilotoReiniciarConexao)
	// ponte site publico <-> servico local (piloto_ponte.go): a
	// pagina do site (demonstracao/website da empresa) detecta o
	// servico em 127.0.0.1, conecta no aparelho, ve o tracado ao
	// vivo e grava/envia o exame, sem abrir o site local.
	mux.HandleFunc("/api/ponte/sessao", s.ponte(s.handlePonteSessao, false))
	mux.HandleFunc("/api/ponte/status", s.ponte(s.handlePonteStatus, false))
	mux.HandleFunc("/api/ponte/conectar", s.ponte(s.handlePonteConectar, true))
	mux.HandleFunc("/api/ponte/ao-vivo", s.ponte(func(w http.ResponseWriter, r *http.Request) {
		s.handleLive(w, r, s.ponteSessaoCliente())
	}, true))
	mux.HandleFunc("/api/ponte/exames", s.ponte(func(w http.ResponseWriter, r *http.Request) {
		s.handleClientExams(w, r, s.ponteSessaoCliente())
	}, true))
	mux.HandleFunc("/api/ponte/exames/", s.ponte(func(w http.ResponseWriter, r *http.Request) {
		// reaproveita a acao do cliente trocando o prefixo
		r2 := r.Clone(r.Context())
		u := *r.URL
		u.Path = "/api/cliente/exames/" + strings.TrimPrefix(r.URL.Path, "/api/ponte/exames/")
		r2.URL = &u
		s.handleClientExamAction(w, r2, s.ponteSessaoCliente())
	}, true))
	mux.HandleFunc("/api/ponte/reiniciar-conexao", s.ponte(s.handlePilotoReiniciarConexao, true))
	mux.HandleFunc("/api/ponte/recalibrar", s.ponte(func(w http.ResponseWriter, r *http.Request) {
		s.handleClientRecalibrar(w, r, s.ponteSessaoCliente())
	}, true))
	mux.HandleFunc("/api/ponte/filtros", s.ponte(func(w http.ResponseWriter, r *http.Request) {
		s.handleClientFilters(w, r, s.ponteSessaoCliente())
	}, true))
	mux.HandleFunc("/api/ponte/formato", s.ponte(func(w http.ResponseWriter, r *http.Request) {
		s.handleClientFormat(w, r, s.ponteSessaoCliente())
	}, true))
	return mux
}

// ---------- autenticacao web ----------

func (s *pilotoServer) sessionOf(r *http.Request) *pilotoSession {
	cookie, err := r.Cookie(pilotoCookieName)
	if err != nil || cookie.Value == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.sessions[pilotoHashToken(cookie.Value)]
	if sess == nil || time.Now().After(sess.Expires) {
		return nil
	}
	return sess
}

func (s *pilotoServer) requireRole(role string, next func(http.ResponseWriter, *http.Request, *pilotoSession)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess := s.sessionOf(r)
		if sess == nil {
			writeJSON(w, 401, map[string]string{"error": "sessao expirada ou nao logado. Faca login de novo."})
			return
		}
		if role != "" && sess.Role != role {
			writeJSON(w, 403, map[string]string{"error": "seu usuario nao tem acesso a esta area."})
			return
		}
		// protecao CSRF simples: POST da tela sempre manda o cabecalho
		if r.Method == http.MethodPost && r.Header.Get("X-Piloto") != "1" {
			writeJSON(w, 403, map[string]string{"error": "pedido recusado (cabecalho de seguranca ausente). Recarregue a pagina."})
			return
		}
		next(w, r, sess)
	}
}

func (s *pilotoServer) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Programa string `json:"programa"` // "unidade" ou "gestao" (v0.17.0)
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req)
	username := strings.ToLower(strings.TrimSpace(req.Username))

	s.mu.Lock()
	now := time.Now()
	fails := s.loginFails[username][:0]
	for _, t := range s.loginFails[username] {
		if now.Sub(t) < time.Minute {
			fails = append(fails, t)
		}
	}
	s.loginFails[username] = fails
	blocked := len(fails) >= pilotoLoginMaxFail
	user := s.users[username]
	s.mu.Unlock()
	if blocked {
		writeJSON(w, 429, map[string]string{"error": "muitas tentativas erradas. Espere 1 minuto e tente de novo."})
		return
	}
	ok := false
	if user != nil {
		got := pilotoHashPassword(user.Salt, req.Password)
		ok = subtle.ConstantTimeCompare([]byte(got), []byte(user.Hash)) == 1
	}
	if ok {
		// separacao dos programas: unidade so no programa da
		// Unidade; suporte/medico/administracao so na Gestao
		if permitido, motivo := loginPermitidoNoPrograma(req.Programa, user.Role); !permitido {
			pilotoLog("login recusado: conta %q no programa errado", username)
			writeJSON(w, 403, map[string]string{"error": motivo})
			return
		}
	}
	if !ok {
		s.mu.Lock()
		s.loginFails[username] = append(s.loginFails[username], now)
		s.mu.Unlock()
		pilotoLog("login recusado para usuario %q", username)
		writeJSON(w, 401, map[string]string{"error": "usuario ou senha incorretos."})
		return
	}
	token := pilotoRandomHex(32)
	s.mu.Lock()
	s.sessions[pilotoHashToken(token)] = &pilotoSession{
		Username: user.Username, Role: user.Role, Expires: now.Add(pilotoSessionTTL)}
	delete(s.loginFails, username)
	s.mu.Unlock()
	secure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	http.SetCookie(w, &http.Cookie{
		Name: pilotoCookieName, Value: token, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: secure,
		Expires: now.Add(pilotoSessionTTL), MaxAge: int(pilotoSessionTTL.Seconds()),
	})
	pilotoLog("login ok: %s (%s)", user.Username, user.Role)
	if user.Role == pilotoRoleClient && s.onClientLogin != nil {
		go s.onClientLogin() // aparelho conecta assim que o cliente loga
	}
	writeJSON(w, 200, map[string]any{"username": user.Username, "role": user.Role})
}

func (s *pilotoServer) handleLogout(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
	if cookie, err := r.Cookie(pilotoCookieName); err == nil {
		s.mu.Lock()
		delete(s.sessions, pilotoHashToken(cookie.Value))
		s.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: pilotoCookieName, Value: "", Path: "/",
		HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: -1})
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *pilotoServer) agentOnlineLocked() *pilotoAgent {
	var best *pilotoAgent
	for _, a := range s.agents {
		if time.Since(a.LastSeen) <= pilotoAgentOnline {
			if best == nil || a.LastSeen.After(best.LastSeen) {
				best = a
			}
		}
	}
	return best
}

// aparelho pronto para exame: so depois de detectar, calibrar e
// assentar. Sem aparelho conectado/identificado, cadastro e
// registro ficam travados: demonstracao real nao usa tracado
// sintetico. Simulador interno so com a flag explicita de
// desenvolvimento --simulador, fora da experiencia normal. A
// trava vale no servidor, nao so nos botoes da pagina.
func pilotoAgentReady(agent *pilotoAgent) (bool, string) {
	if agent == nil {
		return false, "nenhum aparelho conectado/identificado ainda. Confira: aparelho conectado no USB e ligado, cabos no simulador de paciente, programa do fabricante fechado e drivers instalados (botao Suporte). Nova tentativa automatica em andamento; o exame so libera com o aparelho pronto."
	}
	if agent.Simulated {
		return true, ""
	}
	st := agent.Status
	state, _ := st["state"].(string)
	phase, _ := st["phase"].(string)
	name, _ := st["device_name"].(string)
	if name == "" {
		name = "aparelho"
	}
	ready, _ := st["ready"].(bool)
	if state == dynStateRunning && ready {
		return true, ""
	}
	if recal, _ := st["recalibrating"].(bool); recal {
		return false, "Recalibrando para o próximo paciente… libera assim que o traçado estabilizar."
	}
	switch {
	case phase == "calibrando":
		return false, "o " + name + " ainda esta calibrando. O exame libera somente apos o termino da calibracao e da preparacao."
	case state == dynStateRunning:
		left := pilotoStatusInt(st, "phase_seconds_left")
		if left > 0 {
			return false, "o " + name + " ainda esta preparando (assentando o tracado, faltam ate " + strconv.Itoa(left) + " s). O exame libera assim que o tracado estabilizar."
		}
		return false, "o " + name + " ainda esta preparando. O exame libera somente apos o termino da calibracao e da preparacao."
	case state == dynStateError:
		msg, _ := st["message"].(string)
		if msg == "" {
			msg = "aparelho nao encontrado. Confira: aparelho conectado no USB e ligado, cabos no simulador de paciente, programa do fabricante fechado e drivers instalados (botao Suporte)."
		}
		return false, msg + " O exame so libera com o aparelho pronto."
	default:
		return false, "detectando o aparelho conectado. O exame libera somente apos a deteccao, a calibracao e a preparacao."
	}
}

func pilotoStatusInt(st map[string]any, key string) int {
	switch v := st[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	case json.Number:
		n, _ := v.Int64()
		return int(n)
	}
	return -1
}

func (s *pilotoServer) handleMe(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
	s.mu.Lock()
	agent := s.agentOnlineLocked()
	agentInfo := map[string]any{"online": false}
	if agent != nil {
		agentInfo = map[string]any{"online": true, "name": agent.Name,
			"simulated": agent.Simulated, "status": agent.Status}
	}
	s.mu.Unlock()
	writeJSON(w, 200, map[string]any{"username": sess.Username, "role": sess.Role, "agent": agentInfo})
}

// ---------- cliente ----------

func pilotoExamSummary(e *pilotoExam) map[string]any {
	return map[string]any{
		"id": e.ID, "patient": e.Patient, "status": e.Status,
		"created_at": e.CreatedAt, "agent_name": e.AgentName,
		"simulated": e.Simulated, "last_error": e.LastError,
		"envio_status": e.EnvioStatus, "envio_detalhe": e.EnvioDetalhe,
		"enviado_at":  e.EnviadoAt,
		"client_user": e.ClientUser, "seq": e.Seq,
		"created_by": e.CreatedBy, "recorded_by": e.RecordedBy,
		"recorded_at":             e.RecordedAt,
		"envio_tentativas":        e.EnvioTentativas,
		"proxima_tentativa_envio": e.ProximaTentativaEnvio,
		"exam_format":             storedExamFormat(e),
		"has_ecgpack":             e.Ecgpack != "", "has_wxml": e.Wxml != "", "has_fwc": e.Fwc != "",
	}
}

// storedExamFormat rotula exame ja gravado, inclusive legado
// .WXML/.FWC anterior a suspensao da v0.10.9. Exame novo e
// sempre .ecgpack (normalizeExamFormat).
func storedExamFormat(e *pilotoExam) string {
	switch {
	case e.Ecgpack != "" && e.Fwc != "":
		return examFormatBothFWC
	case e.Fwc != "":
		return examFormatFWC
	case e.Ecgpack != "" && e.Wxml != "":
		return examFormatBoth
	case e.Wxml != "":
		return examFormatWXML
	default:
		return examFormatEcgpack
	}
}

// mais recentes em cima, mais antigos descendo
func sortPilotoExamsRecentFirst(out []map[string]any) {
	sort.Slice(out, func(i, j int) bool {
		if out[i]["created_at"] != out[j]["created_at"] {
			return out[i]["created_at"].(string) > out[j]["created_at"].(string)
		}
		si, _ := out[i]["seq"].(int64)
		sj, _ := out[j]["seq"].(int64)
		return si > sj
	})
}

func (s *pilotoServer) handleClientExams(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
	if r.Method == http.MethodGet {
		s.mu.Lock()
		out := []map[string]any{}
		for _, e := range s.exams {
			if e.ClientUser == sess.Username {
				out = append(out, pilotoExamSummary(e))
			}
		}
		s.mu.Unlock()
		sortPilotoExamsRecentFirst(out)
		writeJSON(w, 200, map[string]any{"exams": out})
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	var req struct {
		Patient dynRecordPatient `json:"patient"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req)
	if strings.TrimSpace(req.Patient.Name) == "" {
		writeJSON(w, 400, map[string]string{"error": "informe o nome do paciente."})
		return
	}
	if strings.TrimSpace(req.Patient.CPF) != "" && formatCPF(req.Patient.CPF) == "" {
		writeJSON(w, 400, map[string]string{"error": "o CPF esta invalido. Confira os numeros ou apague o campo CPF."})
		return
	}
	s.mu.Lock()
	agent := s.agentOnlineLocked()
	ready, lockReason := pilotoAgentReady(agent)
	s.mu.Unlock()
	if !ready {
		writeJSON(w, 409, map[string]string{"error": lockReason})
		return
	}
	exam := &pilotoExam{
		ID:         pilotoRandomHex(8),
		ClientUser: sess.Username,
		Patient:    patientFromRequest(req.Patient),
		Status:     pilotoStatusDraft,
		CreatedAt:  time.Now().Format(time.RFC3339),
		Unidade:    sess.Username, // nome da unidade logada
		CreatedBy:  sess.Username,
	}
	s.mu.Lock()
	for _, e := range s.exams {
		if e.Seq >= exam.Seq {
			exam.Seq = e.Seq + 1
		}
	}
	s.exams[exam.ID] = exam
	s.saveExamsLocked()
	s.mu.Unlock()
	pilotoLog("exame %s criado pela unidade %s", exam.ID, sess.Username)
	writeJSON(w, 200, map[string]any{"exam": pilotoExamSummary(exam)})
}

// /api/cliente/exames/{id}/registrar (alias antigo /gravar) | /ver | /exame.ecgpack | /reenviar
func (s *pilotoServer) handleClientExamAction(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/cliente/exames/"), "/"), "/")
	if len(parts) != 2 {
		writeJSON(w, 404, map[string]string{"error": "endereco nao encontrado"})
		return
	}
	id, action := parts[0], parts[1]
	s.mu.Lock()
	exam := s.exams[id]
	s.mu.Unlock()
	if exam == nil || exam.ClientUser != sess.Username {
		// nao revela exame de outro cliente
		writeJSON(w, 404, map[string]string{"error": "exame nao encontrado."})
		return
	}
	switch action {
	case "registrar", "gravar":
		if r.Method != http.MethodPost {
			writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
			return
		}
		s.mu.Lock()
		agent := s.agentOnlineLocked()
		if agent == nil {
			s.mu.Unlock()
			writeJSON(w, 409, map[string]string{"error": "nenhum agente local conectado. Abra o programa do agente no computador do aparelho e tente de novo."})
			return
		}
		if ready, lockReason := pilotoAgentReady(agent); !ready {
			s.mu.Unlock()
			writeJSON(w, 409, map[string]string{"error": lockReason})
			return
		}
		if exam.Status == pilotoStatusRec {
			s.mu.Unlock()
			writeJSON(w, 409, map[string]string{"error": "este exame ja esta registrando. Aguarde terminar."})
			return
		}
		exam.Status = pilotoStatusRec
		exam.LastError = ""
		exam.AgentID = agent.ID
		exam.AgentName = agent.Name
		exam.Simulated = agent.Simulated
		agent.Commands = append(agent.Commands, pilotoCommand{
			Type: "gravar", ExamID: exam.ID, Seconds: 10, Patient: exam.Patient})
		s.saveExamsLocked()
		s.mu.Unlock()
		pilotoLog("exame %s: registro pedido ao agente %s", exam.ID, agent.Name)
		writeJSON(w, 200, map[string]any{"ok": "Registrando 10 segundos no aparelho e enviando o exame…",
			"exam": pilotoExamSummary(exam)})
	case "ver":
		s.writeExamView(w, exam)
	case "exame.ecgpack":
		s.mu.Lock()
		file := exam.Ecgpack
		s.mu.Unlock()
		if file == "" {
			writeJSON(w, 409, map[string]string{"error": "o exame ainda nao foi registrado."})
			return
		}
		data, err := os.ReadFile(filepath.Join(s.dir, "exames", filepath.Base(file)))
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "arquivo do exame nao encontrado."})
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="exame-ecg-`+exam.ID+`.ecgpack"`)
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		_, _ = w.Write(data)
	case "exame.wxml":
		s.mu.Lock()
		file := exam.Wxml
		s.mu.Unlock()
		if file == "" {
			writeJSON(w, 409, map[string]string{"error": "este exame antigo nao tem arquivo .WXML registrado."})
			return
		}
		data, err := os.ReadFile(filepath.Join(s.dir, "exames", filepath.Base(file)))
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "arquivo do exame nao encontrado."})
			return
		}
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="exame-ecg-`+exam.ID+`.WXML"`)
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		_, _ = w.Write(data)
	case "exame.fwc":
		s.mu.Lock()
		file := exam.Fwc
		s.mu.Unlock()
		if file == "" {
			writeJSON(w, 409, map[string]string{"error": "este exame antigo nao tem arquivo .FWC registrado."})
			return
		}
		data, err := os.ReadFile(filepath.Join(s.dir, "exames", filepath.Base(file)))
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "arquivo do exame nao encontrado."})
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", `attachment; filename="exame-ecg-`+exam.ID+`.FWC"`)
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		_, _ = w.Write(data)
	case "reenviar":
		if r.Method != http.MethodPost {
			writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
			return
		}
		if exam.Ecgpack == "" && exam.Wxml == "" && exam.Fwc == "" {
			writeJSON(w, 409, map[string]string{"error": "o exame ainda nao foi registrado."})
			return
		}
		if s.envioURL == "" {
			writeJSON(w, 409, map[string]string{"error": "envio automatico ainda nao configurado (ver INTEGRACAO-PLATAFORMA.txt). O exame esta guardado e baixavel em .ecgpack."})
			return
		}
		go s.enviarExamePlataforma(exam.ID)
		writeJSON(w, 200, map[string]any{"ok": "Reenviando o exame para a plataforma…"})
	default:
		writeJSON(w, 404, map[string]string{"error": "endereco nao encontrado"})
	}
}

// filtros da tela ao vivo (60 Hz/muscular, ligaveis igual ao
// WinCardio e ao executavel): aplica na configuracao deste
// processo (modo unificado/ponte, mesmo processo da captura) e
// manda comando ao agente, para o modo servidor+agente separado
// tambem trocar. So a tela muda; gravacao/.ecgpack continua bruto.
func applyLiveFilters(f60, fmusc *bool) {
	if f60 != nil {
		v := *f60
		cfg.Filter60Hz = &v
	}
	if fmusc != nil {
		v := *fmusc
		cfg.FilterMuscular = &v
	}
	if configPath != "" {
		_ = saveConfig()
	}
}

func (s *pilotoServer) handleClientFilters(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
	if r.Method == http.MethodGet {
		normalizeDisplayConfig(&cfg)
		writeJSON(w, 200, map[string]any{"ok": true,
			"filter_60hz":     cfg.Filter60Hz == nil || *cfg.Filter60Hz,
			"filter_muscular": cfg.FilterMuscular == nil || *cfg.FilterMuscular,
			"backup_enabled":  backupEnabled(), "printer_name": strings.TrimSpace(cfg.PrinterName), "display": publicConfig(),
			"unit_name": cfg.UnitName, "unit_logo_set": unitLogoSet(), "unit_logo_version": unitLogoVersion()})
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	var req struct {
		Filter60Hz      *bool   `json:"filter_60hz"`
		FilterMuscular  *bool   `json:"filter_muscular"`
		BackupEnabled   *bool   `json:"backup_enabled"`
		PrinterName     *string `json:"printer_name"`
		UnitName        *string `json:"unit_name"`
		UnitLogoDataURL *string `json:"unit_logo_data_url"`
		UnitLogoClear   bool    `json:"unit_logo_clear"`
		Display         *Config `json:"display"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "filtros invalidos"})
		return
	}
	applyLiveFilters(req.Filter60Hz, req.FilterMuscular)
	applyBackupEnabled(req.BackupEnabled)
	if req.PrinterName != nil {
		cfg.PrinterName = strings.TrimSpace(*req.PrinterName)
		if configPath != "" {
			_ = saveConfig()
		}
	}
	// cadastro da unidade (nome + logotipo opcional, v0.19.2)
	if req.UnitLogoDataURL != nil && strings.TrimSpace(*req.UnitLogoDataURL) != "" {
		if _, _, _, err := decodeUnitLogo(*req.UnitLogoDataURL); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
	}
	if req.UnitName != nil {
		cfg.UnitName = strings.TrimSpace(*req.UnitName)
	}
	if req.UnitLogoClear {
		cfg.UnitLogoDataURL = ""
	} else if req.UnitLogoDataURL != nil && strings.TrimSpace(*req.UnitLogoDataURL) != "" {
		cfg.UnitLogoDataURL = strings.TrimSpace(*req.UnitLogoDataURL)
	}
	if (req.UnitName != nil || req.UnitLogoClear || req.UnitLogoDataURL != nil) && configPath != "" {
		_ = saveConfig()
	}
	if req.Display == nil {
		// tela antiga so manda liga/desliga: deriva Hz dos booleanos
		cfg.FilterRedeHz = nil
		cfg.FilterMuscularHz = nil
	}
	if req.Display != nil {
		applyDisplayParams(req.Display)
	}
	s.mu.Lock()
	if agent := s.agentOnlineLocked(); agent != nil {
		agent.Commands = append(agent.Commands, pilotoCommand{
			Type: "filtros", Filter60Hz: req.Filter60Hz, FilterMuscular: req.FilterMuscular, BackupEnabled: req.BackupEnabled, PrinterName: req.PrinterName, UnitName: req.UnitName, UnitLogoDataURL: req.UnitLogoDataURL, UnitLogoClear: req.UnitLogoClear, Display: req.Display})
	}
	s.mu.Unlock()
	normalizeDisplayConfig(&cfg)
	writeJSON(w, 200, map[string]any{"ok": true,
		"filter_60hz":     cfg.Filter60Hz == nil || *cfg.Filter60Hz,
		"filter_muscular": cfg.FilterMuscular == nil || *cfg.FilterMuscular,
		"backup_enabled":  backupEnabled(), "printer_name": strings.TrimSpace(cfg.PrinterName), "display": publicConfig(),
		"version": appVersion, "disk_free_bytes": diskFreeBytes(),
		"output_folder": cfg.OutputFolder, "unit_name": cfg.UnitName,
		"unit_logo_set": unitLogoSet(), "unit_logo_version": unitLogoVersion(),
		"doctor_name": cfg.DoctorName, "doctor_crm": cfg.DoctorCRM})
}

// formato do exame salvo (web): v0.10.9 sempre .ecgpack;
// endpoint mantido para compatibilidade e normaliza qualquer
// valor antigo enviado por uma tela velha.
func applyExamFormat(format string) string {
	cfg.ExamFormat = normalizeExamFormat(format)
	if configPath != "" {
		_ = saveConfig()
	}
	return cfg.ExamFormat
}

func (s *pilotoServer) handleClientFormat(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
	if r.Method == http.MethodGet {
		writeJSON(w, 200, map[string]any{"ok": true,
			"exam_format": normalizeExamFormat(cfg.ExamFormat)})
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	var req struct {
		ExamFormat string `json:"exam_format"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "formato invalido"})
		return
	}
	format := applyExamFormat(req.ExamFormat)
	s.mu.Lock()
	if agent := s.agentOnlineLocked(); agent != nil {
		agent.Commands = append(agent.Commands, pilotoCommand{
			Type: "formato", ExamFormat: format})
	}
	s.mu.Unlock()
	writeJSON(w, 200, map[string]any{"ok": true, "exam_format": format})
}

func (s *pilotoServer) handleLive(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
	s.mu.Lock()
	agent := s.agentOnlineLocked()
	if agent == nil {
		s.mu.Unlock()
		_, lockReason := pilotoAgentReady(nil)
		writeJSON(w, 200, map[string]any{"online": false, "ready": false,
			"lock_reason": lockReason})
		return
	}
	live := make(map[string][]int, len(agent.Live))
	for k, v := range agent.Live {
		live[k] = append([]int{}, v...)
	}
	ready, lockReason := pilotoAgentReady(agent)
	out := map[string]any{"online": true, "name": agent.Name, "simulated": agent.Simulated,
		"status": agent.Status, "leads": live, "total": agent.LiveTotal,
		"ready": ready, "lock_reason": lockReason,
		"unit_name": cfg.UnitName, "unit_logo_set": unitLogoSet(), "unit_logo_version": unitLogoVersion(),
		"envio_configurado": s.envioURL != ""}
	s.mu.Unlock()
	writeJSON(w, 200, out)
}

func (s *pilotoServer) writeExamView(w http.ResponseWriter, exam *pilotoExam) {
	s.mu.Lock()
	file := exam.Ecgpack
	wxmlFile := exam.Wxml
	fwcFile := exam.Fwc
	s.mu.Unlock()
	if file == "" && wxmlFile != "" {
		data, err := os.ReadFile(filepath.Join(s.dir, "exames", filepath.Base(wxmlFile)))
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "arquivo do exame nao encontrado no servidor do piloto."})
			return
		}
		view, err := viewFromWXML(data, exam.Patient)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "nao consegui abrir o tracado deste exame."})
			return
		}
		writeJSON(w, 200, map[string]any{"exam": pilotoExamSummary(exam), "view": view})
		return
	}
	if file == "" && fwcFile != "" {
		data, err := os.ReadFile(filepath.Join(s.dir, "exames", filepath.Base(fwcFile)))
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "arquivo do exame nao encontrado no servidor do piloto."})
			return
		}
		view, err := viewFromFWC(data, exam.Patient)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "nao consegui abrir o tracado deste exame."})
			return
		}
		writeJSON(w, 200, map[string]any{"exam": pilotoExamSummary(exam), "view": view})
		return
	}
	if file == "" {
		writeJSON(w, 200, map[string]any{"exam": pilotoExamSummary(exam), "view": nil})
		return
	}
	data, err := os.ReadFile(filepath.Join(s.dir, "exames", filepath.Base(file)))
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "arquivo do exame nao encontrado no servidor do piloto."})
		return
	}
	view, err := parseEcgpackForView(data)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "nao consegui abrir o tracado deste exame."})
		return
	}
	writeJSON(w, 200, map[string]any{"exam": pilotoExamSummary(exam), "view": view})
}

// ---------- agente local ----------

func (s *pilotoServer) handleAgentPair(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	var req struct {
		Token     string `json:"token"`
		Name      string `json:"name"`
		Unidade   string `json:"unidade"`
		Simulated bool   `json:"simulated"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req)
	if subtle.ConstantTimeCompare([]byte(pilotoHashToken(strings.TrimSpace(req.Token))), []byte(s.pairingHash)) != 1 {
		pilotoLog("pareamento de agente recusado (token errado)")
		writeJSON(w, 401, map[string]string{"error": "token de pareamento incorreto. Confira o token mostrado na subida do servidor."})
		return
	}
	name := cleanPatientField(req.Name, 60)
	if name == "" {
		name = "agente local"
	}
	agentToken := pilotoRandomHex(32)
	agent := &pilotoAgent{
		ID: pilotoRandomHex(8), Name: name,
		Unidade:   strings.ToLower(cleanPatientField(req.Unidade, 60)),
		TokenHash: pilotoHashToken(agentToken),
		LastSeen:  time.Now(), Live: map[string][]int{}, Simulated: req.Simulated,
	}
	s.mu.Lock()
	s.agents[agent.ID] = agent
	s.mu.Unlock()
	pilotoLog("agente pareado: %s (simulador=%v)", name, req.Simulated)
	writeJSON(w, 200, map[string]any{"agent_id": agent.ID, "agent_token": agentToken})
}

func (s *pilotoServer) requireAgent(next func(http.ResponseWriter, *http.Request, *pilotoAgent)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		auth := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		s.mu.Lock()
		var found *pilotoAgent
		for _, a := range s.agents {
			if subtle.ConstantTimeCompare([]byte(pilotoHashToken(auth)), []byte(a.TokenHash)) == 1 {
				found = a
			}
		}
		if found != nil {
			found.LastSeen = time.Now()
		}
		s.mu.Unlock()
		if found == nil {
			writeJSON(w, 401, map[string]string{"error": "agente nao pareado. Reinicie o agente com o token certo."})
			return
		}
		next(w, r, found)
	}
}

func (s *pilotoServer) handleAgentLive(w http.ResponseWriter, r *http.Request, agent *pilotoAgent) {
	var req struct {
		Status map[string]any   `json:"status"`
		Total  int64            `json:"total"`
		Leads  map[string][]int `json:"leads"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "dados ao vivo invalidos"})
		return
	}
	s.mu.Lock()
	agent.Status = req.Status
	agent.LiveTotal = req.Total
	for name, vals := range req.Leads {
		agent.Live[name] = append(agent.Live[name], vals...)
		if len(agent.Live[name]) > pilotoLiveMaxPts {
			agent.Live[name] = agent.Live[name][len(agent.Live[name])-pilotoLiveMaxPts:]
		}
	}
	s.mu.Unlock()
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *pilotoServer) handleAgentCommands(w http.ResponseWriter, r *http.Request, agent *pilotoAgent) {
	s.mu.Lock()
	cmds := agent.Commands
	agent.Commands = nil
	s.mu.Unlock()
	if cmds == nil {
		cmds = []pilotoCommand{}
	}
	writeJSON(w, 200, map[string]any{"commands": cmds})
}

func (s *pilotoServer) handleAgentUpload(w http.ResponseWriter, r *http.Request, agent *pilotoAgent) {
	r.Body = http.MaxBytesReader(w, r.Body, pilotoMaxUpload)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeJSON(w, 400, map[string]string{"error": "envio do exame invalido"})
		return
	}
	examID := r.FormValue("exam_id")
	readPart := func(field string) []byte {
		file, _, err := r.FormFile(field)
		if err != nil {
			return nil
		}
		defer file.Close()
		data, err := io.ReadAll(file)
		if err != nil || len(data) == 0 {
			return nil
		}
		return data
	}
	data := readPart("file")
	wxmlData := readPart("wxml")
	fwcData := readPart("fwc")
	if data == nil && wxmlData == nil && fwcData == nil {
		writeJSON(w, 400, map[string]string{"error": "arquivo do exame nao veio no envio"})
		return
	}
	if data != nil {
		if _, err := parseEcgpackForView(data); err != nil {
			writeJSON(w, 400, map[string]string{"error": "o arquivo enviado nao e um .ecgpack valido."})
			return
		}
	}
	if wxmlData != nil {
		if _, records, _ := parseWXML(wxmlData); len(records) == 0 {
			writeJSON(w, 400, map[string]string{"error": "o arquivo enviado nao e um .WXML valido."})
			return
		}
	}
	if fwcData != nil {
		if _, records, _ := parseFWC(fwcData); len(records) == 0 {
			writeJSON(w, 400, map[string]string{"error": "o arquivo enviado nao e um .FWC valido."})
			return
		}
	}
	s.mu.Lock()
	exam := s.exams[examID]
	if exam == nil || exam.AgentID != agent.ID || exam.Status != pilotoStatusRec {
		s.mu.Unlock()
		writeJSON(w, 409, map[string]string{"error": "este exame nao esta aguardando registro deste agente."})
		return
	}
	totalBytes := 0
	if data != nil {
		name := exam.ID + ".ecgpack"
		if err := os.WriteFile(filepath.Join(s.dir, "exames", name), data, 0600); err != nil {
			s.mu.Unlock()
			writeJSON(w, 500, map[string]string{"error": "nao consegui guardar o exame no servidor."})
			return
		}
		exam.Ecgpack = name
		totalBytes += len(data)
		_, _ = backupExamBytes(name, data) // copia de backup; falha nao desfaz o exame
	}
	if wxmlData != nil {
		name := exam.ID + ".WXML"
		if err := os.WriteFile(filepath.Join(s.dir, "exames", name), wxmlData, 0600); err != nil {
			s.mu.Unlock()
			writeJSON(w, 500, map[string]string{"error": "nao consegui guardar o exame no servidor."})
			return
		}
		exam.Wxml = name
		totalBytes += len(wxmlData)
	}
	if fwcData != nil {
		name := exam.ID + ".FWC"
		if err := os.WriteFile(filepath.Join(s.dir, "exames", name), fwcData, 0600); err != nil {
			s.mu.Unlock()
			writeJSON(w, 500, map[string]string{"error": "nao consegui guardar o exame no servidor."})
			return
		}
		exam.Fwc = name
		totalBytes += len(fwcData)
	}
	exam.Format = normalizeExamFormat(r.FormValue("exam_format"))
	if exam.Ecgpack != "" && exam.Fwc != "" {
		exam.Format = examFormatBothFWC
	} else if exam.Fwc != "" {
		exam.Format = examFormatFWC
	} else if exam.Ecgpack != "" && exam.Wxml != "" {
		exam.Format = examFormatBoth
	} else if exam.Wxml != "" {
		exam.Format = examFormatWXML
	} else {
		exam.Format = examFormatEcgpack
	}
	exam.Status = pilotoStatusQueue // aguardando laudo na plataforma
	exam.RecordedAt = time.Now().Format(time.RFC3339)
	if exam.RecordedBy == "" {
		exam.RecordedBy = exam.ClientUser
	}
	exam.LastError = ""
	s.saveExamsLocked()
	s.mu.Unlock()
	pilotoLog("exame %s recebido do agente (%d KB, formato %s), aguardando laudo na plataforma", exam.ID, totalBytes/1024, exam.Format)
	go s.enviarExamePlataforma(exam.ID)
	writeJSON(w, 200, map[string]any{"ok": true, "status": pilotoStatusQueue})
}

func (s *pilotoServer) handleAgentError(w http.ResponseWriter, r *http.Request, agent *pilotoAgent) {
	var req struct {
		ExamID string `json:"exam_id"`
		Error  string `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req)
	s.mu.Lock()
	if exam := s.exams[req.ExamID]; exam != nil && exam.AgentID == agent.ID && exam.Status == pilotoStatusRec {
		exam.Status = pilotoStatusDraft
		exam.LastError = cleanPatientField(req.Error, 300)
		s.saveExamsLocked()
		pilotoLog("exame %s: agente relatou erro no registro", exam.ID)
	}
	s.mu.Unlock()
	writeJSON(w, 200, map[string]any{"ok": true})
}

// ---------- subida dos modos ----------

func pilotoFlagValue(args []string, name, def string) string {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == name {
			return args[i+1]
		}
	}
	return def
}

func pilotoFlagBool(args []string, name string) bool {
	for _, a := range args {
		if a == name {
			return true
		}
	}
	return false
}

func runPilotoMode(mode string, args []string) {
	if mode == "piloto-servidor" {
		httpsVerificacao := pilotoFlagBool(args, "--https-verificacao")
		portaPadrao := "8090"
		if httpsVerificacao {
			portaPadrao = "8443"
		}
		port := pilotoFlagValue(args, "--porta", portaPadrao)
		dir := pilotoFlagValue(args, "--dados", "dados-piloto")
		server, err := newPilotoServer(dir)
		if err != nil {
			fmt.Println("Nao consegui subir o servidor do piloto:", err)
			os.Exit(1)
		}
		var loginFile string
		if httpsVerificacao {
			_, loginFile, err = server.applyHTTPSVerificacaoUser(dir)
			if err != nil {
				fmt.Println("Nao consegui preparar o login de teste HTTPS:", err)
				os.Exit(1)
			}
		}
		fmt.Println("==================================================")
		fmt.Println(" ECG - PLATAFORMA WEB (PILOTO PARA APRESENTACAO)")
		fmt.Println("==================================================")
		if httpsVerificacao {
			fmt.Print(httpsVerificacaoAviso(port, loginFile))
		} else {
			fmt.Printf(" Site:   http://localhost:%s\n", port)
			fmt.Println("         (de outro computador da rede: troque localhost")
			fmt.Println("          pelo IP deste computador)")
			fmt.Println(" Login piloto: unidade1 / unidade123 (nome e senha da unidade;")
			fmt.Println(" fila e laudo ficam na plataforma da empresa)")
		}
		fmt.Printf(" Token do agente local: %s\n", server.pairingToken)
		fmt.Printf(" Dados do piloto em: %s\n", dir)
		fmt.Println(" PILOTO: nao usar com paciente real fora de teste")
		fmt.Println(" controlado e autorizado. Nao substitui validacao")
		fmt.Println(" clinica nem registro. Ctrl+C encerra.")
		fmt.Println("==================================================")
		go server.filaEnvioWorker(context.Background())
		addr := ":" + port
		if httpsVerificacao {
			addr = "127.0.0.1:" + port // isolado: so neste computador
		}
		srv := &http.Server{Addr: addr, Handler: server.handler(),
			ReadHeaderTimeout: 10 * time.Second}
		cert, key := pilotoTLSConfig(args)
		if httpsVerificacao {
			cert, key, err = httpsVerificacaoCert(dir)
			if err != nil {
				fmt.Println("Nao consegui gerar o certificado local:", err)
				os.Exit(1)
			}
		}
		if cert != "" && key != "" {
			fmt.Printf(" HTTPS com o certificado informado (%s)\n", cert)
			err = srv.ListenAndServeTLS(cert, key)
		} else if cert != "" || key != "" {
			fmt.Println("HTTPS precisa de certificado E chave (--tls-cert e --tls-key).")
			os.Exit(2)
		} else {
			err = srv.ListenAndServe()
		}
		if err != nil {
			fmt.Println("Servidor do piloto encerrou:", err)
			os.Exit(1)
		}
		return
	}
	// piloto-agente
	opts := pilotoAgentOptions{
		ServerURL: strings.TrimRight(pilotoFlagValue(args, "--servidor", "http://localhost:8090"), "/"),
		Token:     pilotoFlagValue(args, "--token", ""),
		Name:      pilotoFlagValue(args, "--nome", ""),
		Simulated: pilotoFlagBool(args, "--simulador"),
	}
	if opts.Token == "" {
		fmt.Println("Falta o token de pareamento. Uso:")
		fmt.Println("  ECGPiloto.exe piloto-agente --servidor http://localhost:8090 --token TOKEN")
		fmt.Println("O token aparece na tela do servidor do piloto ao subir.")
		os.Exit(2)
	}
	loadConfig()
	_ = os.MkdirAll(cfg.OutputFolder, 0755)
	if err := runPilotoAgent(opts); err != nil {
		fmt.Println("Agente do piloto encerrou:", err)
		os.Exit(1)
	}
}
