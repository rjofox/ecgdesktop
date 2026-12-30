package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

//go:embed ui.html
var uiHTML []byte

// icone do programa (quadrado preto com pulso branco): favicon
// da tela; no exe Windows vai embutido via resource_windows_amd64.syso
//
//go:embed icone.ico
var iconICO []byte

var leadOrder = []string{"DI", "DII", "DIII", "aVR", "aVL", "aVF", "V1", "V2", "V3", "V4", "V5", "V6"}

type Config struct {
	WinCardioExe    string `json:"wincardio_exe"`
	WinCardioFolder string `json:"wincardio_folder"`
	DynamisExe      string `json:"dynamis_exe"`
	DynamisFolder   string `json:"dynamis_folder"`
	DynamisPort     string `json:"dynamis_port"`
	// aparelho da captura direta: "dynamis", "wincardio-v5",
	// "wincardio-v6", "wincardio-rev2" ou "auto" (detectar sozinho)
	Device string `json:"device,omitempty"`
	// ultimo aparelho que funcionou: desempata o automatico quando
	// os dois estao conectados
	LastDevice    string `json:"last_device,omitempty"`
	WinCardioPort string `json:"wincardio_port,omitempty"`
	// nil = ligado (padrao); a tela pode desligar a reconexao automatica
	DynamisAutoReconnect *bool `json:"dynamis_auto_reconnect,omitempty"`
	// filtros da tela ao vivo: nil = ligado (padrao, igual WinCardio)
	Filter60Hz     *bool `json:"filter_60hz,omitempty"`
	FilterMuscular *bool `json:"filter_muscular,omitempty"`
	// ganho da tela ao vivo (0,5/1/2), salvo pelo botao
	// Salvar configuracoes da Configuracao em abas
	LiveGain     float64 `json:"live_gain,omitempty"`
	OutputFolder string  `json:"output_folder"`
	// formato do exame salvo: sempre "ecgpack" (v0.10.9;
	// .WXML/.FWC suspensos, valores antigos sao normalizados)
	ExamFormat        string `json:"exam_format,omitempty"`
	APIURL            string `json:"api_url,omitempty"`
	APITokenProtected string `json:"api_token_protected,omitempty"`
	APIAutoSend       bool   `json:"api_auto_send,omitempty"`
	// somente resposta da tela: nunca grava token em claro
	APITokenSet   bool   `json:"api_token_set,omitempty"`
	APIToken      string `json:"api_token,omitempty"`
	APIClearToken bool   `json:"api_clear_token,omitempty"`
	// backup automatico do .ecgpack ao salvar (v0.12.0):
	// nil = ligado; pasta vazia = Documents/ECGDesktop/backup
	BackupEnabled *bool  `json:"backup_enabled,omitempty"`
	BackupFolder  string `json:"backup_folder,omitempty"`
	// v0.13.0: unidade, impressora da unidade e modo quiosque
	UnitName string `json:"unit_name,omitempty"`
	// v0.19.2: logotipo opcional da unidade (data URL PNG/JPG
	// pequeno), mostrado no topo e na impressao; vazio = sem logo.
	// Na resposta da tela vai so unit_logo_set (sem a imagem).
	UnitLogoDataURL string `json:"unit_logo_data_url,omitempty"`
	UnitLogoSet     bool   `json:"unit_logo_set,omitempty"`
	UnitLogoClear   bool   `json:"unit_logo_clear,omitempty"`
	PrinterName     string `json:"printer_name,omitempty"`
	KioskEnabled    *bool  `json:"kiosk_enabled,omitempty"`
	KioskPINHash    string `json:"kiosk_pin_hash,omitempty"`
	KioskPIN        string `json:"kiosk_pin,omitempty"` // so entrada da tela, nunca gravado
	// v0.16.0 layout exato da imagem: medico responsavel exibido no
	// topo (configurado pelo operador, nunca inventado) e parametros
	// de exibicao/filtros do rodape, persistidos
	DoctorName       string  `json:"doctor_name,omitempty"`
	DoctorCRM        string  `json:"doctor_crm,omitempty"`
	DisplaySpeedMMs  float64 `json:"display_speed_mm_s,omitempty"`
	DisplayGainMMmV  float64 `json:"display_gain_mm_mv,omitempty"`
	DisplayFormat    string  `json:"display_format,omitempty"`
	FilterRedeHz     *int    `json:"filter_rede_hz,omitempty"`
	FilterMuscularHz *int    `json:"filter_muscular_hz,omitempty"`
	BaselineHz       float64 `json:"baseline_hz,omitempty"`
	NotchEnabled     *bool   `json:"notch_enabled,omitempty"`
	AutoFilter       *bool   `json:"auto_filter,omitempty"`
	GridEnabled      *bool   `json:"grid_enabled,omitempty"`
	ZoomPct          int     `json:"zoom_pct,omitempty"`
	// painel Qualidade do Sinal: so mostra se habilitado em
	// Configuracao (nil = habilitado, como na imagem); persistido
	SignalQualityEnabled *bool `json:"signal_quality_enabled,omitempty"`
	// modo basico (v0.19.3): esconde painel lateral e rodape de
	// medidas/filtros; o tracado cobre toda a area. nil = desligado
	BasicModeEnabled *bool `json:"basic_mode_enabled,omitempty"`
	// teste de cabo (v0.19.4): layout lateral Qualidade/cabo,
	// sem FC lateral, Dispositivo/Parametros no rodape. nil=off
	CableTestEnabled *bool `json:"cable_test_enabled,omitempty"`
	// aparencia (v0.19.7): "escuro" = azul atual (padrao),
	// "claro" = fundo claro; persistido, desktop e web
	ThemeMode string `json:"theme_mode,omitempty"`
}

type Patient struct {
	ID               string `json:"id,omitempty"` // ID do paciente na unidade (cadastro)
	RequestingDoctor string `json:"requesting_doctor,omitempty"`
	Indication       string `json:"indication,omitempty"`
	Name             string `json:"name,omitempty"`
	CPF              string `json:"cpf,omitempty"` // opcional, com mascara 000.000.000-00
	BirthDate        string `json:"birth_date,omitempty"`
	Sex              string `json:"sex,omitempty"`
	Note             string `json:"note,omitempty"` // nota do exame (medicacao/informacoes)
}

type Record struct {
	Index          int      `json:"index"`
	SamplingRateHz int      `json:"sampling_rate_hz,omitempty"`
	SamplesPerLead int      `json:"samples_per_lead,omitempty"`
	Leads          []string `json:"leads,omitempty"`
	HeartRate      string   `json:"heart_rate,omitempty"`
	SpeedMMs       string   `json:"speed_mm_s,omitempty"`
	Note           string   `json:"note,omitempty"`
	SignalStatus   string   `json:"signal_status"`
	// captura direta com varios registros (v0.4.1): hora da captura,
	// avisos do registro e o binario bruto dele em original/
	CapturedAt       string         `json:"captured_at,omitempty"`
	Warnings         []string       `json:"warnings,omitempty"`
	OriginalFileName string         `json:"original_file_name,omitempty"`
	OriginalSize     int64          `json:"original_size_bytes,omitempty"`
	OriginalSHA256   string         `json:"original_sha256,omitempty"`
	Calibration      *wcCalibration `json:"calibration,omitempty"`
	Values           [][]float64    `json:"-"`
}

type Manifest struct {
	Format       string   `json:"format"`
	Version      string   `json:"version"`
	CreatedAt    string   `json:"created_at"`
	SourceSystem string   `json:"source_system"`
	CaptureMode  string   `json:"capture_mode"`
	Patient      Patient  `json:"patient"`
	Records      []Record `json:"records"`
	Original     struct {
		FileName string `json:"file_name"`
		Size     int64  `json:"size_bytes"`
		SHA256   string `json:"sha256"`
	} `json:"original"`
	Warnings    []string       `json:"warnings,omitempty"`
	Calibration *wcCalibration `json:"calibration,omitempty"`
}

var configPath string
var cfg Config

func defaultOutput() string {
	home, _ := os.UserHomeDir()
	if home == "" {
		home = "."
	}
	return filepath.Join(home, "Documents", "ECGDesktop", "exames")
}

func loadConfig() {
	configPath = os.Getenv("ECG_DESKTOP_CONFIG")
	if configPath == "" {
		exe, err := os.Executable()
		dir := "."
		if err == nil {
			dir = filepath.Dir(exe)
		}
		configPath = filepath.Join(dir, "ecgdesktop-config.json")
	}
	cfg = Config{OutputFolder: defaultOutput()}
	data, err := os.ReadFile(configPath)
	if err == nil {
		_ = json.Unmarshal(data, &cfg)
	} else {
		// programa recem-baixado, sem configuracao salva: ja vem em
		// "Automatico (detectar aparelho)" e detecta sozinho ao abrir.
		// Quem ja tem configuracao salva mantem a escolha dela.
		cfg.Device = deviceAuto
	}
	if cfg.OutputFolder == "" {
		cfg.OutputFolder = defaultOutput()
	}
	cfg.ExamFormat = normalizeExamFormat(cfg.ExamFormat)
	normalizeDisplayConfig(&cfg)
}

func saveConfig() error {
	data, _ := json.MarshalIndent(cfg, "", "  ")
	return os.WriteFile(configPath, data, 0600)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func main() {
	// caminho elevado da latencia do v5: relancado como administrador
	// pelo botao da tela, grava so o LatencyTimer e sai (sem tela,
	// sem captura). Argumentos validados em writeLatencyTimer.
	if len(os.Args) == 5 && os.Args[1] == "--apply-latency" {
		ms, err := strconv.Atoi(os.Args[3])
		if err != nil || !comPortRe.MatchString(os.Args[2]) {
			os.Exit(2)
		}
		if err := writeLatencyTimer(os.Args[4], ms); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	// piloto simplificado (um exe so): ECGPiloto.exe e so agente
	// em segundo plano, sem janela e sem abrir navegador; toda
	// informacao aparece unicamente no site, que a pessoa abre
	// pelo atalho/endereco local. No Windows, icone na bandeja.
	// O demo com vencimento continua valendo tambem aqui.
	exeName, _ := os.Executable()
	if pilotoUnifiedRequested(os.Args[1:], exeName) {
		if !startupGate() {
			return
		}
		if err := runPilotoUnified(pilotoUnifiedOptionsFromArgs(os.Args[1:])); err != nil {
			diagEvent("piloto unificado encerrou com erro: %v", err)
			if runtime.GOOS == "windows" {
				notifyPilotoError(err)
			}
		}
		return
	}
	// piloto web (servidor da plataforma ou agente local): modos
	// separados, sem mudar o comportamento padrao do programa.
	if len(os.Args) > 1 && (os.Args[1] == "piloto-servidor" || os.Args[1] == "piloto-agente") {
		if !startupGate() {
			return
		}
		runPilotoMode(os.Args[1], os.Args[2:])
		return
	}
	loadConfig()
	_ = os.MkdirAll(cfg.OutputFolder, 0755)

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(serveUIHTML(uiHTML))
	})
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/x-icon")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(iconICO)
	})
	mux.HandleFunc("/layout-exato.js", handleLayoutExatoJS)
	mux.HandleFunc("/api/config", handleConfig)
	mux.HandleFunc("/api/unidade/logo", handleUnitLogo)
	mux.HandleFunc("/api/api/test", handleAPITest)
	mux.HandleFunc("/api/api/status", handleAPIStatus)
	mux.HandleFunc("/api/api/resend", handleAPIResend)
	mux.HandleFunc("/api/open", handleOpen)
	mux.HandleFunc("/api/pick", handlePick)
	mux.HandleFunc("/api/recent", handleRecent)
	mux.HandleFunc("/api/import", handleImport)
	mux.HandleFunc("/api/upload", handleUpload)
	mux.HandleFunc("/api/packages", handlePackages)
	mux.HandleFunc("/api/open-output", handleOpenOutput)
	mux.HandleFunc("/api/scan", handleScan)
	mux.HandleFunc("/api/dynamis/start", handleDynamisStart)
	mux.HandleFunc("/api/dynamis/stop", handleDynamisStop)
	mux.HandleFunc("/api/dynamis/reconnect", handleDynamisReconnect)
	mux.HandleFunc("/api/dynamis/recalibrar", handleDynamisRecalibrar)
	mux.HandleFunc("/api/dynamis/status", handleDynamisStatus)
	mux.HandleFunc("/api/dynamis/samples", handleDynamisSamples)
	mux.HandleFunc("/api/dynamis/record", handleDynamisRecord)
	mux.HandleFunc("/api/dynamis/records/capture", handleCaptureRecord)
	mux.HandleFunc("/api/dynamis/records", handleListRecords)
	mux.HandleFunc("/api/dynamis/records/clear", handleClearRecords)
	mux.HandleFunc("/api/dynamis/records/delete", handleDeleteRecord)
	mux.HandleFunc("/api/dynamis/records/view", handleViewRecord)
	mux.HandleFunc("/api/dynamis/records/save", handleSaveExam)
	mux.HandleFunc("/api/print/pdf", handlePrintPDF)
	mux.HandleFunc("/api/impressoras", handlePrinters)
	mux.HandleFunc("/api/impressoras/testar", handlePrinterTest)
	mux.HandleFunc("/api/dynamis/record/download", handleDynamisRecordDownload)
	mux.HandleFunc("/api/dynamis/replay", handleDynamisReplay)
	mux.HandleFunc("/api/dynamis/diaglog", handleDynamisDiagLog)
	mux.HandleFunc("/api/diagnostico/status", handleDiagnosticoStatus)
	mux.HandleFunc("/api/diagnostico/iniciar", handleDiagnosticoIniciar)
	mux.HandleFunc("/api/diagnostico/finalizar", handleDiagnosticoFinalizar)
	mux.HandleFunc("/api/diagnostico/ultimo.txt", handleDiagnosticoUltimo)
	mux.HandleFunc("/api/device", handleDeviceSwitch)
	mux.HandleFunc("/api/device/latency", handleApplyLatency)
	mux.HandleFunc("/api/ecgpack/open", handleOpenEcgpack)
	mux.HandleFunc("/api/ecgpack/open-saved", handleOpenSavedEcgpack)
	mux.HandleFunc("/api/ecgpack/pending", handlePendingExam)
	mux.HandleFunc("/api/open-file", handleOpenFile)
	mux.HandleFunc("/api/associate-ecgpack", handleAssociateEcgpack)
	mux.HandleFunc("/api/update/check", handleUpdateCheck)
	mux.HandleFunc("/api/qualidade", handleSignalQuality)
	mux.HandleFunc("/api/backup/status", handleBackupStatus)
	mux.HandleFunc("/api/quiosque/status", handleKioskStatus)
	mux.HandleFunc("/api/quiosque/sair", handleKioskExit)
	mux.HandleFunc("/manual", handleManual)
	mux.HandleFunc("/api/calibracao/dynamis/analisar", handleDynamisCalibrationAnalyze)
	mux.HandleFunc("/api/ping", handlePing)
	mux.HandleFunc("/api/show-window", handleShowWindow)
	mux.HandleFunc("/api/download-to-downloads", handleDownloadToDownloads)
	mux.HandleFunc("/api/reveal", handleRevealSaved)
	mux.HandleFunc("/api/heartbeat", handleHeartbeat)
	mux.HandleFunc("/api/ui-closed", handleUIClosed)
	mux.HandleFunc("/api/shutdown", handleShutdown)

	// versao de demonstracao (build -tags demo): vencido, nao abre
	// nem reaproveita instancia, inclusive clicando num .ecgpack.
	// Na versao completa isto e sempre true.
	if !startupGate() {
		return
	}
	// dois cliques num .ecgpack: o Windows passa o caminho clicado
	// como argumento; o exame abre ja na visualizacao
	examArg := ecgpackArgPath(os.Args[1:])
	// instancia unica: se ja estiver rodando (inclusive minimizado),
	// traz a janela existente para frente, avisa que ja esta aberto
	// e sai, sem tentar a porta de novo nem duplicar a leitura
	ln, existingURL, err := listenLocal()
	if existingURL != "" {
		diagEvent("segunda abertura: instancia existente reaproveitada em %s; esta copia sai sem duplicar", existingURL)
		if examArg != "" && requestOpenFile(existingURL, examArg) {
			return // exame entregue a instancia aberta, janela na frente
		}
		if os.Getenv("ECG_DESKTOP_NO_BROWSER") == "" && !requestShowWindow(existingURL) {
			// instancia de versao anterior, sem janela do programa
			if runtime.GOOS == "windows" && os.Getenv("ECG_DESKTOP_BROWSER") == "" {
				notifyOldInstance()
			} else {
				openBrowser(existingURL)
			}
		}
		return
	}
	if err != nil {
		fmt.Println("erro ao abrir porta local:", err)
		return
	}
	url := "http://" + ln.Addr().String() + "/"
	diagEvent("programa aberto (versao %s, tela em %s)", appVersion, url)
	fmt.Println("ECG Desktop rodando em", url)
	go watchUI() // fechar a tela encerra o programa por completo
	if examArg != "" {
		queuePendingExam(examArg) // exame clicado abre ja na tela
	}
	dynAutoStart()  // ja comeca a ler o aparelho, sem clique
	startAPIQueue() // reenvia exames pendentes se API estiver ligada
	go func() { _ = http.Serve(ln, recoverHandler(mux)) }()

	if os.Getenv("ECG_DESKTOP_NO_BROWSER") != "" {
		select {} // teste/headless: so o servidor local, sem tela
	}
	if os.Getenv("ECG_DESKTOP_BROWSER") == "" {
		// padrao (v0.9.0): janela propria do programa, sem navegador.
		// Bloqueia ate a janela fechar e encerra o processo.
		if ran, browserFallback := runAppWindow(url); ran {
			return
		} else if !browserFallback {
			shutdownProgram("janela do programa nao abriu e a pessoa nao quis o navegador")
			return
		}
		// runtime ausente e a pessoa escolheu o navegador desta vez
	}
	ui.mu.Lock()
	ui.browserLaunched = true
	ui.mu.Unlock()
	openBrowser(url)
	select {}
}

// pede para a instancia existente trazer a janela para frente
func requestShowWindow(existingURL string) bool {
	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Post(existingURL+"api/show-window", "application/json", strings.NewReader("{}"))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == 200
}

// recoverHandler: nenhum handler derruba o processo. Se algo der
// panic (ex.: salvar exame), registra no diagnostico sem dado de
// paciente, responde erro claro em portugues e o programa segue
// vivo com os registros capturados intactos.
func recoverHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				diagEvent("erro interno recuperado em %s %s: %v (programa continua aberto, registros mantidos)", r.Method, r.URL.Path, rec)
				writeJSON(w, 500, map[string]string{"error": "deu um erro interno no programa, mas ele continua aberto e os registros foram mantidos. Tente de novo; se repetir, baixe o diagnostico na Configuracao."})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func openBrowser(url string) {
	switch runtime.GOOS {
	case "windows":
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		_ = exec.Command("open", url).Start()
	default:
		_ = exec.Command("xdg-open", url).Start()
	}
}

func publicConfig() Config {
	out := cfg
	out.APIToken = ""
	out.APITokenProtected = ""
	out.APIClearToken = false
	out.APITokenSet = cfg.APITokenProtected != ""
	out.KioskPIN = ""
	out.KioskPINHash = ""
	out.UnitLogoSet = unitLogoSet()
	out.UnitLogoDataURL = ""
	out.UnitLogoClear = false
	return out
}

func handleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		writeJSON(w, 200, publicConfig())
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	var next Config
	if err := json.NewDecoder(r.Body).Decode(&next); err != nil {
		writeJSON(w, 400, map[string]string{"error": "configuracao invalida"})
		return
	}
	if next.LastDevice == "" {
		next.LastDevice = cfg.LastDevice
	}
	if next.Device == "" {
		next.Device = cfg.Device
	}
	if strings.TrimSpace(next.ExamFormat) == "" {
		next.ExamFormat = cfg.ExamFormat
	}
	next.ExamFormat = normalizeExamFormat(next.ExamFormat)
	next.APIURL = strings.TrimSpace(next.APIURL)
	if next.APIURL != "" {
		if err := validateAPIURL(next.APIURL); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
	}
	token := strings.TrimSpace(next.APIToken)
	next.APIToken = ""
	next.APITokenSet = false
	if next.APIClearToken {
		next.APITokenProtected = ""
	} else if token != "" {
		protected, err := protectAPIToken(token)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": "nao consegui guardar a chave da API com seguranca"})
			return
		}
		next.APITokenProtected = protected
	} else {
		next.APITokenProtected = cfg.APITokenProtected
	}
	next.APIClearToken = false
	if next.LiveGain != 0.5 && next.LiveGain != 1 && next.LiveGain != 2 {
		next.LiveGain = cfg.LiveGain // valor fora da lista: mantem o salvo
	}
	if strings.TrimSpace(next.KioskPIN) != "" {
		next.KioskPINHash = kioskPINHash(strings.TrimSpace(next.KioskPIN))
	} else if next.KioskPINHash == "" {
		next.KioskPINHash = cfg.KioskPINHash
	}
	next.KioskPIN = ""
	// logotipo da unidade: vazio mantem o guardado, clear remove,
	// data URL novo e validado (PNG/JPG ate 512 KB)
	if next.UnitLogoClear {
		next.UnitLogoDataURL = ""
	} else if strings.TrimSpace(next.UnitLogoDataURL) != "" {
		if _, _, _, err := decodeUnitLogo(next.UnitLogoDataURL); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
	} else {
		next.UnitLogoDataURL = cfg.UnitLogoDataURL
	}
	next.UnitLogoClear = false
	next.UnitLogoSet = false
	next.UnitName = strings.TrimSpace(next.UnitName)
	normalizeDisplayConfig(&next)
	cfg = next
	if cfg.OutputFolder == "" {
		cfg.OutputFolder = defaultOutput()
	}
	_ = os.MkdirAll(cfg.OutputFolder, 0755)
	if err := saveConfig(); err != nil {
		writeJSON(w, 500, map[string]string{"error": "nao consegui salvar a configuracao: " + err.Error()})
		return
	}
	diagEvent("configuracao salva (formato do exame=%s, API automatica=%v, endereco configurado=%v, chave configurada=%v)", cfg.ExamFormat, cfg.APIAutoSend, cfg.APIURL != "", cfg.APITokenProtected != "")
	writeJSON(w, 200, publicConfig())
}

func handleOpen(w http.ResponseWriter, r *http.Request) {
	app := r.URL.Query().Get("app")
	var exe, name string
	switch app {
	case "wincardio":
		exe, name = cfg.WinCardioExe, "WinCardio"
	case "dynamis":
		exe, name = cfg.DynamisExe, "Dynamis ECG"
	default:
		writeJSON(w, 400, map[string]string{"error": "programa desconhecido"})
		return
	}
	if strings.TrimSpace(exe) == "" {
		writeJSON(w, 400, map[string]string{"error": "configure primeiro o caminho do " + name + " (botao Procurar)"})
		return
	}
	if _, err := os.Stat(exe); err != nil {
		writeJSON(w, 400, map[string]string{"error": "nao achei o executavel configurado do " + name})
		return
	}
	cmd := exec.Command(exe)
	cmd.Dir = filepath.Dir(exe)
	if err := cmd.Start(); err != nil {
		writeJSON(w, 500, map[string]string{"error": "nao consegui abrir o " + name + ": " + err.Error()})
		return
	}
	writeJSON(w, 200, map[string]string{"ok": name + " aberto. Capture o exame nele; eu fico de olho na pasta configurada."})
}

func handlePick(w http.ResponseWriter, r *http.Request) {
	if runtime.GOOS != "windows" {
		writeJSON(w, 400, map[string]string{"error": "seletor disponivel no Windows; cole o caminho manualmente"})
		return
	}
	kind := r.URL.Query().Get("type")
	var script string
	if kind == "folder" {
		script = `Add-Type -AssemblyName System.Windows.Forms; $d=New-Object System.Windows.Forms.FolderBrowserDialog; if($d.ShowDialog() -eq 'OK'){[Console]::Out.Write($d.SelectedPath)}`
	} else {
		script = `Add-Type -AssemblyName System.Windows.Forms; $d=New-Object System.Windows.Forms.OpenFileDialog; $d.Filter='Programas (*.exe)|*.exe|Todos (*.*)|*.*'; if($d.ShowDialog() -eq 'OK'){[Console]::Out.Write($d.FileName)}`
	}
	out, err := exec.Command("powershell", "-NoProfile", "-STA", "-Command", script).Output()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "nao consegui abrir o seletor"})
		return
	}
	writeJSON(w, 200, map[string]string{"path": strings.TrimSpace(string(out))})
}

type RecentFile struct {
	Source  string `json:"source"`
	Path    string `json:"path"`
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	ModTime string `json:"mod_time"`
	Stable  bool   `json:"stable"`
	Ext     string `json:"ext"`
}

func scanFolder(source, folder string, out *[]RecentFile) { scanFolderDays(source, folder, 30, out) }
func scanFolderDays(source, folder string, days int, out *[]RecentFile) {
	if strings.TrimSpace(folder) == "" {
		return
	}
	cutoff := time.Now().AddDate(0, 0, -days)
	_ = filepath.WalkDir(folder, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != folder && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil || info.ModTime().Before(cutoff) {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		switch ext {
		case ".exe", ".dll", ".ini", ".log", ".tmp", ".db", ".sqlite", ".mdb":
			return nil
		}
		*out = append(*out, RecentFile{
			Source: source, Path: path, Name: d.Name(), Size: info.Size(),
			ModTime: info.ModTime().Format("02/01/2006 15:04:05"),
			Stable:  time.Since(info.ModTime()) > 2*time.Second,
			Ext:     ext,
		})
		return nil
	})
}

func handleRecent(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	days := 30
	if q != "" {
		days = 3650 // busca por paciente/data alcanca exames antigos
	}
	files := []RecentFile{}
	scanFolderDays("wincardio", cfg.WinCardioFolder, days, &files)
	scanFolderDays("dynamis", cfg.DynamisFolder, days, &files)
	if q != "" {
		kept := files[:0]
		for _, f := range files {
			if examMatchesQuery(f.Name, f.ModTime, q) {
				kept = append(kept, f)
			}
		}
		files = kept
	}
	sort.Slice(files, func(i, j int) bool { return files[i].ModTime > files[j].ModTime })
	// ordena de verdade por data (o formato acima nao ordena entre meses)
	sort.Slice(files, func(i, j int) bool {
		ti, _ := time.Parse("02/01/2006 15:04:05", files[i].ModTime)
		tj, _ := time.Parse("02/01/2006 15:04:05", files[j].ModTime)
		return ti.After(tj)
	})
	if len(files) > 50 {
		files = files[:50]
	}
	writeJSON(w, 200, map[string]any{"files": files})
}

func insideFolder(path, folder string) bool {
	if strings.TrimSpace(folder) == "" {
		return false
	}
	absPath, err1 := filepath.Abs(path)
	absFolder, err2 := filepath.Abs(folder)
	if err1 != nil || err2 != nil {
		return false
	}
	rel, err := filepath.Rel(absFolder, absPath)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func handleImport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path   string `json:"path"`
		Source string `json:"source"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Path == "" {
		writeJSON(w, 400, map[string]string{"error": "arquivo nao informado"})
		return
	}
	if !insideFolder(req.Path, cfg.WinCardioFolder) && !insideFolder(req.Path, cfg.DynamisFolder) {
		writeJSON(w, 403, map[string]string{"error": "arquivo fora das pastas configuradas; use o envio manual se for de outro lugar"})
		return
	}
	data, err := os.ReadFile(req.Path)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "nao consegui ler o arquivo"})
		return
	}
	result, err := importExam(filepath.Base(req.Path), data, req.Source)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, result)
}

func handleUpload(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		writeJSON(w, 400, map[string]string{"error": "envio invalido"})
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "nenhum arquivo enviado"})
		return
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "nao consegui ler o arquivo enviado"})
		return
	}
	result, err := importExam(filepath.Base(header.Filename), data, r.FormValue("source"))
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, result)
}

func handlePackages(w http.ResponseWriter, r *http.Request) {
	entries, _ := os.ReadDir(cfg.OutputFolder)
	type pkg struct {
		Name    string `json:"name"`
		Path    string `json:"path"`
		Size    int64  `json:"size"`
		ModTime string `json:"mod_time"`
	}
	pkgs := []pkg{}
	for _, e := range entries {
		if e.IsDir() || !(strings.HasSuffix(strings.ToLower(e.Name()), ".ecgpack") ||
			strings.HasSuffix(strings.ToLower(e.Name()), ".wxml")) {
			continue
		}
		info, _ := e.Info()
		size := int64(0)
		if info != nil {
			size = info.Size()
		}
		modTime := ""
		if info != nil {
			modTime = info.ModTime().Format("02/01/2006 15:04:05")
		}
		if q := r.URL.Query().Get("q"); q != "" && !examMatchesQuery(e.Name(), modTime, q) {
			continue
		}
		pkgs = append(pkgs, pkg{Name: e.Name(), Path: filepath.Join(cfg.OutputFolder, e.Name()), Size: size, ModTime: modTime})
	}
	sort.Slice(pkgs, func(i, j int) bool { return pkgs[i].Name > pkgs[j].Name })
	writeJSON(w, 200, map[string]any{"packages": pkgs, "output_folder": cfg.OutputFolder})
}

func handleOpenOutput(w http.ResponseWriter, r *http.Request) {
	_ = os.MkdirAll(cfg.OutputFolder, 0755)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer", cfg.OutputFolder)
	case "darwin":
		cmd = exec.Command("open", cfg.OutputFolder)
	default:
		cmd = exec.Command("xdg-open", cfg.OutputFolder)
	}
	_ = cmd.Start()
	writeJSON(w, 200, map[string]string{"ok": cfg.OutputFolder})
}

// ---------- importacao e formato .ecgpack ----------

func importExam(name string, data []byte, source string) (map[string]any, error) {
	ext := strings.ToLower(filepath.Ext(name))
	if source == "" {
		if ext == ".fwc" || ext == ".wxml" {
			source = "wincardio"
		} else {
			source = "dynamis"
		}
	}
	manifest := Manifest{
		Format: "ecgpack", Version: "0.1",
		CreatedAt:    time.Now().Format(time.RFC3339),
		SourceSystem: source,
		CaptureMode:  "assistida: programa original captura e salva/exporta; ECG Desktop importa e converte",
	}
	sum := sha256.Sum256(data)
	manifest.Original.FileName = name
	manifest.Original.Size = int64(len(data))
	manifest.Original.SHA256 = hex.EncodeToString(sum[:])

	switch ext {
	case ".fwc":
		patient, records, warnings := parseFWC(data)
		manifest.Patient = patient
		manifest.Records = records
		manifest.Warnings = warnings
	case ".wxml", ".xml":
		patient, records, warnings := parseWXML(data)
		manifest.Patient = patient
		manifest.Records = records
		manifest.Warnings = warnings
	default:
		manifest.Records = []Record{{Index: 1, SignalStatus: "original_preservado_tracado_ainda_nao_decodificado"}}
		if source == "dynamis" {
			manifest.Warnings = append(manifest.Warnings,
				"Dynamis: arquivo original preservado, mas o tracado ainda nao foi decodificado. "+
					"Para decodificar, exporte pelo menu Exame > Exportar Exames e envie esse arquivo para estudo do formato. "+
					"Extrair tracado da imagem do PDF ja foi testado e deu leitura incorreta.")
		} else {
			manifest.Warnings = append(manifest.Warnings, "Formato nao decodificado; arquivo original preservado no pacote.")
		}
	}
	if len(manifest.Records) == 0 {
		manifest.Records = []Record{{Index: 1, SignalStatus: "nenhum_registro_decodificado"}}
		manifest.Warnings = append(manifest.Warnings, "Nao encontrei registros de tracado neste arquivo; o original foi preservado.")
	}

	if err := os.MkdirAll(cfg.OutputFolder, 0755); err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	manifestJSON, _ := json.MarshalIndent(manifest, "", "  ")
	writeZip(zw, "manifest.json", manifestJSON)
	writeZip(zw, "original/"+name, data)
	for _, rec := range manifest.Records {
		if len(rec.Values) == 0 {
			continue
		}
		writeZip(zw, fmt.Sprintf("signals/registro-%02d.csv", rec.Index), []byte(recordCSV(rec)))
	}
	writeZip(zw, "LEIAME.txt", []byte(
		"Pacote de exame ECG (.ecgpack) gerado pelo ECG Desktop v"+appVersion+".\r\n"+
			"manifest.json: dados do exame e do paciente lidos do arquivo original.\r\n"+
			"original/: arquivo exatamente como o WinCardio/Dynamis gerou.\r\n"+
			"signals/: amostras do tracado por derivacao, em CSV, quando decodificadas.\r\n"+
			"Confira o tracado antes de enviar para laudo. O laudo e responsabilidade do medico.\r\n"))
	if err := zw.Close(); err != nil {
		return nil, err
	}
	// mesmo nome da captura direta (v0.9.1): paciente, numeral do
	// dia e data de hoje; sem nome no arquivo original, "Paciente"
	pkgName, pkgPath, err := writeExamPackageFile(cfg.OutputFolder, manifest.Patient.Name, time.Now(), buf.Bytes())
	if err != nil {
		return nil, err
	}

	preview := []map[string]any{}
	for _, rec := range manifest.Records {
		if len(rec.Values) == 0 {
			continue
		}
		leads := []map[string]any{}
		for i, vals := range rec.Values {
			label := fmt.Sprintf("Canal %d", i+1)
			if i < len(rec.Leads) {
				label = rec.Leads[i]
			}
			leads = append(leads, map[string]any{"label": label, "values": downsample(vals, 1100)})
		}
		preview = append(preview, map[string]any{
			"index": rec.Index, "sampling_rate_hz": rec.SamplingRateHz,
			"samples_per_lead": rec.SamplesPerLead, "leads": leads,
		})
	}

	return map[string]any{
		"package_path": pkgPath,
		"package_name": pkgName,
		"manifest":     manifest,
		"preview":      preview,
	}, nil
}

func writeZip(zw *zip.Writer, name string, data []byte) {
	w, err := zw.Create(name)
	if err == nil {
		_, _ = w.Write(data)
	}
}

func recordCSV(rec Record) string {
	var b strings.Builder
	b.WriteString("amostra")
	for _, l := range rec.Leads {
		b.WriteString("," + l)
	}
	b.WriteString("\n")
	n := rec.SamplesPerLead
	for i := 0; i < n; i++ {
		b.WriteString(strconv.Itoa(i))
		for _, vals := range rec.Values {
			v := 0.0
			if i < len(vals) {
				v = vals[i]
			}
			b.WriteString("," + strconv.FormatFloat(v, 'f', -1, 64))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func downsample(vals []float64, max int) []float64 {
	if len(vals) <= max {
		return vals
	}
	out := make([]float64, max)
	for i := 0; i < max; i++ {
		out[i] = vals[i*(len(vals)-1)/(max-1)]
	}
	return out
}

// ---------- WinCardio .FWC (formato conferido FWC x WXML em 21/12/2026) ----------

type fwcString struct {
	pos  int
	text string
}

func fwcStrings(data []byte, from, to int) []fwcString {
	out := []fwcString{}
	for pos := from; pos+4 <= to && pos+4 <= len(data); pos++ {
		n := int(int32(binary.LittleEndian.Uint32(data[pos:])))
		if n < 2 || n > 2000 || pos+4+n > len(data) || data[pos+4+n-1] != 0 {
			continue
		}
		raw := data[pos+4 : pos+4+n-1]
		ok := true
		for _, c := range raw {
			if !((c >= 9 && c <= 126) || c >= 160) {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		out = append(out, fwcString{pos: pos, text: latin1(raw)})
		pos += 4 + n - 1
	}
	return out
}

func latin1(b []byte) string {
	runes := make([]rune, len(b))
	for i, c := range b {
		runes[i] = rune(c)
	}
	return string(runes)
}

func parseFWC(data []byte) (Patient, []Record, []string) {
	type block struct {
		countPos, end, notaEnd int
		rec                    Record
	}
	blocks := []block{}
	for pos := 0; pos+4 <= len(data); pos++ {
		count := int(int32(binary.LittleEndian.Uint32(data[pos:])))
		if count < 6000 || count > 240000 || count%12 != 0 {
			continue
		}
		per := count / 12
		start := pos + 4
		if per < 500 || per > 20000 || start+count*2 > len(data) {
			continue
		}
		if len(blocks) > 0 && start < blocks[len(blocks)-1].end {
			continue
		}
		bad := 0
		prev := math.NaN()
		for i := 0; i < count; i += 3 {
			v := float64(int16(binary.LittleEndian.Uint16(data[start+i*2:])))
			if math.Abs(v) > 2000 {
				bad++
			}
			if !math.IsNaN(prev) && math.Abs(v-prev) > 1500 {
				bad++
			}
			prev = v
		}
		if bad > 2 {
			continue
		}
		values := make([][]float64, 12)
		for k := 0; k < 12; k++ {
			values[k] = make([]float64, per)
			for i := 0; i < per; i++ {
				values[k][i] = float64(int16(binary.LittleEndian.Uint16(data[start+(k*per+i)*2:])))
			}
		}
		// FC e velocidade ficam antes da string fixa de 48 caracteres do cabecalho
		headerFrom := 0
		if len(blocks) > 0 {
			headerFrom = blocks[len(blocks)-1].notaEnd
		}
		fc, vel := "", ""
		for _, s := range fwcStrings(data, headerFrom, pos) {
			if len(s.text) == 48 && s.pos >= 12 {
				f := int(int16(binary.LittleEndian.Uint16(data[s.pos-12:])))
				v := int(int16(binary.LittleEndian.Uint16(data[s.pos-4:])))
				if f >= 20 && f <= 300 {
					fc = strconv.Itoa(f)
				}
				if v >= 5 && v <= 100 {
					vel = strconv.Itoa(v)
				}
			}
		}
		nota := ""
		notaEnd := start + count*2
		if notaEnd+4 <= len(data) {
			nn := int(int32(binary.LittleEndian.Uint32(data[notaEnd:])))
			if nn >= 2 && nn <= 5000 && notaEnd+4+nn <= len(data) && data[notaEnd+4+nn-1] == 0 {
				nota = fwcNotePlain(strings.ReplaceAll(latin1(data[notaEnd+4:notaEnd+4+nn-1]), "\r", ""))
				notaEnd = notaEnd + 4 + nn
			}
		}
		// exame sem registro: saltos absurdos ou amplitude quase nula
		jumps, total := 0, 0
		vmin, vmax := math.Inf(1), math.Inf(-1)
		for _, lead := range values {
			for i, v := range lead {
				if v < vmin {
					vmin = v
				}
				if v > vmax {
					vmax = v
				}
				if i > 0 {
					total++
					if math.Abs(v-lead[i-1]) > 200 {
						jumps++
					}
				}
			}
		}
		status := "decodificado"
		if (total > 0 && float64(jumps)/float64(total) > 0.01) || (vmax-vmin) < 30 {
			status = "sem_tracado_valido"
			for k := range values {
				for i := range values[k] {
					values[k][i] = 0
				}
			}
		}
		blocks = append(blocks, block{
			countPos: pos, end: start + count*2, notaEnd: notaEnd,
			rec: Record{
				Index: len(blocks) + 1, SamplingRateHz: 300, SamplesPerLead: per,
				Leads: append([]string{}, leadOrder...), HeartRate: fc, SpeedMMs: vel,
				Note: nota, SignalStatus: status, Values: values,
			},
		})
		pos = start + count*2 - 1
	}
	if len(blocks) == 0 {
		return Patient{}, nil, []string{"FWC sem bloco de tracado reconhecido."}
	}
	patient := Patient{}
	head := fwcStrings(data, 0, blocks[0].countPos)
	if len(head) > 1 {
		patient.Name = head[1].text
		nomeEnd := head[1].pos + 4 + len(head[1].text) + 1
		if nomeEnd+4 <= len(data) {
			dias := int(int32(binary.LittleEndian.Uint32(data[nomeEnd:])))
			if dias > 10000 && dias < 60000 {
				dt := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC).AddDate(0, 0, dias)
				patient.BirthDate = dt.Format("02/01/2006")
			}
		}
	}
	if len(head) > 2 && len(head[2].text) == 1 {
		patient.Sex = head[2].text
	}
	records := make([]Record, len(blocks))
	for i, b := range blocks {
		records[i] = b.rec
	}
	return patient, records, nil
}

// ---------- WinCardio .WXML ----------

func decodeText(data []byte) string {
	if len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFE {
		return decodeUTF16(data[2:], binary.LittleEndian)
	}
	if len(data) >= 2 && data[0] == 0xFE && data[1] == 0xFF {
		return decodeUTF16(data[2:], binary.BigEndian)
	}
	zeroOdd, n := 0, len(data)
	if n > 4000 {
		n = 4000
	}
	for i := 0; i < n; i++ {
		if data[i] == 0 && i%2 == 1 {
			zeroOdd++
		}
	}
	if n > 0 && float64(zeroOdd) > float64(n)*0.25 {
		return decodeUTF16(data, binary.LittleEndian)
	}
	return string(data)
}

func decodeUTF16(data []byte, order binary.ByteOrder) string {
	u := make([]uint16, len(data)/2)
	for i := range u {
		u[i] = order.Uint16(data[i*2:])
	}
	return string(utf16.Decode(u))
}

func tagValue(xml, tag string) string {
	re := regexp.MustCompile(`(?s)<` + tag + `>(.*?)</` + tag + `>`)
	m := re.FindStringSubmatch(xml)
	if m == nil {
		return ""
	}
	return strings.TrimSpace(m[1])
}

func parseWXML(data []byte) (Patient, []Record, []string) {
	xml := decodeText(data)
	// Nome/DataNascimento/Sexo sao do Paciente (a Clinica tambem
	// tem Nome, antes no arquivo)
	patientXML := xml
	if m := regexp.MustCompile(`(?s)<Paciente>(.*?)</Paciente>`).FindStringSubmatch(xml); m != nil {
		patientXML = m[1]
	}
	patient := Patient{
		Name:      tagValue(patientXML, "Nome"),
		CPF:       tagValue(patientXML, "CPF"),
		BirthDate: tagValue(patientXML, "DataNascimento"),
		Sex:       tagValue(patientXML, "Sexo"),
	}
	rate := 600
	if m := regexp.MustCompile(`TaxaAmostragem="(\d+)`).FindStringSubmatch(xml); m != nil {
		rate, _ = strconv.Atoi(m[1])
	}
	// cada <Registro ...>...</Registro>
	regRe := regexp.MustCompile(`(?s)<Registro[^>]*>(.*?)</Registro>`)
	canalRe := regexp.MustCompile(`(?s)<Canal Nome="([^"]+)">.*?<Amostras>(?:<!\[CDATA\[)?(.*?)(?:\]\]>)?</Amostras>`)
	records := []Record{}
	for _, rm := range regRe.FindAllStringSubmatch(xml, -1) {
		body := rm[1]
		leads := []string{}
		values := [][]float64{}
		per := 0
		for _, cm := range canalRe.FindAllStringSubmatch(body, -1) {
			nums := []float64{}
			for _, p := range strings.FieldsFunc(cm[2], func(r rune) bool { return r == ';' || r == ',' || r == ' ' || r == '\n' || r == '\r' || r == '\t' }) {
				if v, err := strconv.ParseFloat(strings.Replace(p, ",", ".", 1), 64); err == nil {
					nums = append(nums, v)
				}
			}
			if len(nums) == 0 {
				continue
			}
			leads = append(leads, cm[1])
			values = append(values, nums)
			per = len(nums)
		}
		if len(values) == 0 {
			continue
		}
		records = append(records, Record{
			Index: len(records) + 1, SamplingRateHz: rate, SamplesPerLead: per,
			Leads: leads, HeartRate: tagValue(body, "FrequenciaCardiaca"),
			SpeedMMs: tagValue(body, "Velocidade"), SignalStatus: "decodificado",
			Values: values,
		})
	}
	if len(records) == 0 {
		return patient, nil, []string{"WXML sem canais de amostras reconhecidos."}
	}
	return patient, records, nil
}
