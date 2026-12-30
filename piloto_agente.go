package main

// Agente local do piloto: roda no computador do aparelho, detecta o
// aparelho com a logica existente (automatico), transmite o tracado
// ao vivo para o site e, ao receber o comando de gravar, captura o
// registro de 10 s, monta o .ecgpack (mesmo formato do programa) e
// envia ao servidor, onde o exame cai na fila do medico.
//
// Com --simulador, flag explicita so de desenvolvimento/teste,
// nenhum aparelho e usado: um tracado sintetico claramente
// marcado alimenta o mesmo caminho. Nunca e automatico: sem
// aparelho e sem a flag, o exame fica travado com nova tentativa.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type pilotoAgentOptions struct {
	ServerURL string
	Token     string
	Name      string
	Simulated bool
	// modo unificado: a captura ja foi iniciada pelo supervisor
	// (aparelho real, ou simulador so com flag de desenvolvimento)
	captureStarted bool
	quiet          bool // modo unificado: nenhuma informacao fora do site
}

type pilotoAgentClient struct {
	opts       pilotoAgentOptions
	http       *http.Client
	agentToken string
	agentID    string
	since      int64
	// cache do estado do servico (autostart/tela remota), v0.19.0
	servicoCacheEm time.Time
	servicoCache   map[string]any
}

func (a *pilotoAgentClient) postJSON(path string, payload any, out any) error {
	data, _ := json.Marshal(payload)
	req, err := http.NewRequest(http.MethodPost, a.opts.ServerURL+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if a.agentToken != "" {
		req.Header.Set("Authorization", "Bearer "+a.agentToken)
	}
	resp, err := a.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != 200 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(body, &e)
		if e.Error != "" {
			return fmt.Errorf("%s", e.Error)
		}
		return fmt.Errorf("servidor respondeu %d", resp.StatusCode)
	}
	if out != nil {
		return json.Unmarshal(body, out)
	}
	return nil
}

func (a *pilotoAgentClient) getJSON(path string, out any) error {
	req, err := http.NewRequest(http.MethodGet, a.opts.ServerURL+path, nil)
	if err != nil {
		return err
	}
	if a.agentToken != "" {
		req.Header.Set("Authorization", "Bearer "+a.agentToken)
	}
	resp, err := a.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != 200 {
		return fmt.Errorf("servidor respondeu %d", resp.StatusCode)
	}
	return json.Unmarshal(body, out)
}

func (a *pilotoAgentClient) logf(format string, args ...any) {
	if !a.opts.quiet {
		fmt.Printf(format+"\n", args...)
	}
}

func runPilotoAgent(opts pilotoAgentOptions) error {
	return runPilotoAgentCtx(context.Background(), opts)
}

func runPilotoAgentCtx(ctx context.Context, opts pilotoAgentOptions) error {
	if opts.Name == "" {
		host, _ := os.Hostname()
		opts.Name = "agente " + host
		if opts.Simulated {
			opts.Name = "agente simulador de desenvolvimento (teste, sem aparelho)"
		}
	}
	a := &pilotoAgentClient{opts: opts, http: &http.Client{Timeout: 30 * time.Second}}

	// pareamento (tenta de novo ate o servidor estar de pe)
	for {
		var out struct {
			AgentID    string `json:"agent_id"`
			AgentToken string `json:"agent_token"`
		}
		unidade := unidadeAtual()
		if unidade == "unidade nao informada" {
			unidade = ""
		}
		err := a.postJSON("/api/agente/parear", map[string]any{
			"token": opts.Token, "name": opts.Name, "unidade": unidade,
			"simulated": opts.Simulated,
		}, &out)
		if err == nil {
			a.agentID, a.agentToken = out.AgentID, out.AgentToken
			break
		}
		a.logf("Agente: nao pareou ainda (%s). Nova tentativa em 3 s…", err.Error())
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(3 * time.Second):
		}
	}
	a.logf("==================================================")
	a.logf(" ECG - AGENTE LOCAL DO PILOTO")
	a.logf("==================================================")
	a.logf(" Conectado ao servidor: %s", opts.ServerURL)
	if opts.Simulated {
		a.logf(" MODO SIMULADOR DE DESENVOLVIMENTO: tracado sintetico,")
		a.logf(" nenhum aparelho real esta sendo lido.")
		startPilotoSimulator(ctx)
	} else if !opts.captureStarted {
		a.logf(" Detectando o aparelho conectado (automatico)…")
		a.logf(" Feche o programa do fabricante antes, se estiver aberto.")
		startPilotoRealCapture()
	}
	// v0.19.0: area de trabalho inteira disponivel para o
	// suporte sempre que a unidade estiver online
	manterTelaRemotaAtiva()
	a.logf(" Deixe esta janela aberta durante o exame. Ctrl+C encerra.")
	a.logf("==================================================")

	liveTicker := time.NewTicker(200 * time.Millisecond)
	defer liveTicker.Stop()
	cmdTicker := time.NewTicker(500 * time.Millisecond)
	defer cmdTicker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-liveTicker.C:
			a.sendLive()
		case <-cmdTicker.C:
			a.pollCommands(ctx)
		}
	}
}

var pilotoAutoTickOnce sync.Once

// captura real: mesma deteccao automatica e sessoes do programa
func startPilotoRealCapture() {
	dynCap.mu.Lock()
	dynCap.auto.reset()
	dynCap.wantRunning = true
	dynCap.retryAttempt = 0
	dynCap.retryAt = time.Time{}
	dynCap.mu.Unlock()
	gen := dynCap.beginTransitionDevice("", false, deviceAuto)
	if gen != 0 {
		go startSessionForDevice(gen, "")
	}
	// reconexao automatica/retentativas, como na tela do programa
	// (um vigia so, mesmo com o agente parando e voltando a aguardar)
	pilotoAutoTickOnce.Do(func() {
		go func() {
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for range ticker.C {
				dynCap.autoTick(time.Now())
			}
		}()
	})
}

func (a *pilotoAgentClient) sendLive() {
	snap := samplesSince(a.since)
	if total, ok := snap["total"].(int64); ok {
		a.since = total
	}
	status, _ := snap["status"].(map[string]any)
	// status enxuto para o site (sem porta/hex internos)
	lean := map[string]any{}
	for _, k := range []string{"state", "running", "ready", "phase", "message",
		"device", "device_name", "detected_auto", "heart_rate", "loose",
		"loose_leads", "loose_electrodes", "loose_message", "counts_per_mv", "sample_rate_hz", "buffered_seconds",
		"phase_seconds_left", "retry_in_seconds", "replay", "want_running",
		"auto_reconnect_in_seconds", "auto_reconnect_enabled",
		"auto_reconnect_attempt", "next_discharge_pause_seconds",
		"saturated_leads", "loose_confirmed",
		"dynamis_recovery_stage", "dynamis_short_resetting",
		"dynamis_short_reset_evaluating", "recalibrating", "settle_released_early", "port", "version",
		"disk_free_bytes", "output_folder", "unit_name",
		"doctor_name", "doctor_crm"} {
		if v, ok := status[k]; ok {
			lean[k] = v
		}
	}
	// v0.19.0: presenca do servico em segundo plano para a
	// Gestao mostrar online/offline, iniciar com o Windows e
	// tela remota disponivel (cache de 30 s)
	if time.Since(a.servicoCacheEm) > 30*time.Second || a.servicoCache == nil {
		iniciar, errIniciar := pilotoAutostartStatusFunc()
		a.servicoCache = map[string]any{
			"servico_segundo_plano":  true,
			"iniciar_com_windows":    errIniciar == nil && iniciar,
			"tela_remota_disponivel": caminhoRustDesk() != "",
		}
		a.servicoCacheEm = time.Now()
	}
	for k, v := range a.servicoCache {
		lean[k] = v
	}
	lean["filter_60hz"] = cfg.Filter60Hz == nil || *cfg.Filter60Hz
	lean["filter_muscular"] = cfg.FilterMuscular == nil || *cfg.FilterMuscular
	if a.opts.Simulated {
		lean["device_name"] = "Simulador interno do piloto (teste)"
		lean["simulated"] = true
	}
	_ = a.postJSON("/api/agente/ao-vivo", map[string]any{
		"status": lean, "total": snap["total"], "leads": snap["leads"],
	}, nil)
}

func (a *pilotoAgentClient) pollCommands(ctx context.Context) {
	var out struct {
		Commands []pilotoCommand `json:"commands"`
	}
	if err := a.getJSON("/api/agente/comandos", &out); err != nil {
		return
	}
	for _, cmd := range out.Commands {
		if cmd.Type == "gravar" {
			go a.executeRecord(ctx, cmd)
		}
		if cmd.Type == "recalibrar" {
			recalibrateBetweenPatients()
		}
		if cmd.Type == "filtros" {
			applyLiveFilters(cmd.Filter60Hz, cmd.FilterMuscular)
			applyBackupEnabled(cmd.BackupEnabled)
			if cmd.PrinterName != nil {
				cfg.PrinterName = strings.TrimSpace(*cmd.PrinterName)
				if configPath != "" {
					_ = saveConfig()
				}
			}
			if cmd.UnitName != nil {
				cfg.UnitName = strings.TrimSpace(*cmd.UnitName)
			}
			if cmd.UnitLogoClear {
				cfg.UnitLogoDataURL = ""
			} else if cmd.UnitLogoDataURL != nil && strings.TrimSpace(*cmd.UnitLogoDataURL) != "" {
				if _, _, _, err := decodeUnitLogo(*cmd.UnitLogoDataURL); err == nil {
					cfg.UnitLogoDataURL = strings.TrimSpace(*cmd.UnitLogoDataURL)
				}
			}
			if (cmd.UnitName != nil || cmd.UnitLogoClear || cmd.UnitLogoDataURL != nil) && configPath != "" {
				_ = saveConfig()
			}
			applyDisplayParams(cmd.Display)
		}
		if cmd.Type == "formato" {
			applyExamFormat(cmd.ExamFormat)
		}
		if cmd.Type == "atualizar_servico" {
			aplicarComandoAtualizacao(cmd)
		}
	}
}

// trava no agente: gravar so com aparelho pronto (calibracao e
// assentamento terminados). Antes disso recusa na hora, sem esperar
// calibrar com o exame ja pedido. Simulador libera como teste.
func pilotoCaptureReady(simulated bool) (bool, string) {
	if simulated {
		return true, ""
	}
	dynCap.mu.Lock()
	defer dynCap.mu.Unlock()
	if dynCap.state == dynStateRunning && dynCap.readyLocked() {
		return true, ""
	}
	name := deviceDisplayName(dynCap.deviceLocked())
	switch {
	case dynCap.phase == "calibrando":
		return false, "o " + name + " ainda esta calibrando. O exame libera somente apos o termino da calibracao e da preparacao."
	case dynCap.state == dynStateRunning:
		left := int(time.Until(dynCap.readyAt).Seconds()) + 1
		if left > 0 {
			return false, "o " + name + " ainda esta preparando (assentando o tracado, faltam ate " + fmt.Sprint(left) + " s). O exame libera assim que o tracado estabilizar."
		}
		return false, "o " + name + " ainda esta preparando. O exame libera somente apos o termino da calibracao e da preparacao."
	case dynCap.state == dynStateError && dynCap.message != "":
		return false, dynCap.message + " O exame so libera com o aparelho pronto."
	default:
		return false, "detectando o aparelho conectado. O exame libera somente apos a deteccao, a calibracao e a preparacao."
	}
}

func (a *pilotoAgentClient) executeRecord(ctx context.Context, cmd pilotoCommand) {
	fail := func(msg string) {
		a.logf("Agente: registro falhou: %s", msg)
		_ = a.postJSON("/api/agente/erro", map[string]any{"exam_id": cmd.ExamID, "error": msg}, nil)
	}
	seconds := cmd.Seconds
	if seconds <= 0 {
		seconds = 10
	}
	// trava real: antes de pronto (calibrando/assentando) recusa
	if ready, reason := pilotoCaptureReady(a.opts.Simulated); !ready {
		fail(reason)
		return
	}
	// pronto: espera so o buffer encher os 10 s de tracado
	deadline := time.Now().Add(120 * time.Second)
	var snap *pendingRecord
	for {
		if ready, reason := pilotoCaptureReady(a.opts.Simulated); !ready {
			fail(reason)
			return
		}
		var err error
		snap, err = captureSnapshot(seconds)
		if err == nil && snap.seconds >= float64(seconds)-0.5 {
			break
		}
		if time.Now().After(deadline) {
			if err != nil {
				fail(err.Error())
			} else {
				fail("o tracado ainda nao encheu os 10 segundos. Confira o aparelho e tente registrar de novo.")
			}
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(500 * time.Millisecond):
		}
	}
	if a.opts.Simulated {
		snap.warnings = append([]string{
			"EXAME DE TESTE: tracado sintetico do simulador interno do piloto, sem aparelho real e sem paciente."},
			snap.warnings...)
	}
	snap.number = 1
	resp, err := saveExamPackage(cmd.Patient, []*pendingRecord{snap})
	if err != nil {
		fail("nao consegui montar o arquivo do exame: " + err.Error())
		return
	}
	// copia local fica na pasta de exames; o servidor recebe os
	// arquivo do exame novo: so .ecgpack (v0.10.9)
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("exam_id", cmd.ExamID)
	_ = mw.WriteField("exam_format", normalizeExamFormat(cfg.ExamFormat))
	totalBytes := 0
	files, _ := resp["files"].([]map[string]any)
	if len(files) == 0 {
		if pkgPath, _ := resp["package_path"].(string); pkgPath != "" {
			files = []map[string]any{{"format": examFormatEcgpack, "path": pkgPath}}
		}
	}
	for _, f := range files {
		path, _ := f["path"].(string)
		data, err := os.ReadFile(path)
		if err != nil {
			fail("nao consegui ler o arquivo do exame gerado.")
			return
		}
		field := "file"
		if f["format"] == examFormatWXML {
			field = "wxml"
		}
		if f["format"] == examFormatFWC {
			field = "fwc"
		}
		fw, _ := mw.CreateFormFile(field, filepath.Base(path))
		_, _ = fw.Write(data)
		totalBytes += len(data)
	}
	_ = mw.Close()
	req, err := http.NewRequest(http.MethodPost, a.opts.ServerURL+"/api/agente/exame", &body)
	if err != nil {
		fail(err.Error())
		return
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+a.agentToken)
	httpResp, err := a.http.Do(req)
	if err != nil {
		fail("nao consegui enviar o exame ao servidor: " + err.Error())
		return
	}
	defer httpResp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(httpResp.Body, 1<<20))
	if httpResp.StatusCode != 200 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(respBody, &e)
		fail("servidor recusou o exame: " + e.Error)
		return
	}
	a.logf("Agente: exame registrado e enviado (%d KB, formato %s).", totalBytes/1024, normalizeExamFormat(cfg.ExamFormat))
}

// ---------- simulador interno de teste ----------

// tracado sintetico de 60 bpm alimentando o mesmo buffer da captura
// real, marcado como reproducao/teste em todo o caminho.
func startPilotoSimulator(ctx context.Context) {
	gen := dynCap.beginTransitionDevice("simulador interno do piloto (teste, sem aparelho)", true, deviceDynamis)
	if gen == 0 {
		return
	}
	dynCap.stopPrevious()
	stopCh := make(chan struct{})
	doneCh := make(chan struct{})
	dynCap.mu.Lock()
	dynCap.clearBufferLocked()
	dynCap.bufferDevice = deviceDynamis
	dynCap.calibration = nil
	dynCap.state = dynStateRunning
	dynCap.phase = "pronto"
	dynCap.readyAt = time.Time{}
	dynCap.noteSessionStartedLocked()
	dynCap.readyTotal = dynCap.total
	dynCap.message = "Simulador interno do piloto (teste, sem aparelho)."
	dynCap.startedAt = time.Now()
	dynCap.stopCh, dynCap.doneCh = stopCh, doneCh
	dynCap.mu.Unlock()

	// preenche 11 s de uma vez para o Gravar funcionar logo na
	// apresentacao, depois segue em ritmo real
	pilotoSimFeed(0, 11*dynSampleRateHz)
	go func() {
		defer close(doneCh)
		idx := int64(11 * dynSampleRateHz)
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-stopCh:
				return
			case <-ticker.C:
				n := dynSampleRateHz / 10
				pilotoSimFeed(idx, n)
				idx += int64(n)
			}
		}
	}()
}

// forma de onda sintetica: P, QRS e T em 1 s, amplitudes por derivacao
// em contagens (D2 ~140, como o simulador de bancada calibrado)
func pilotoSimWave(phase float64) float64 {
	gauss := func(center, width, amp float64) float64 {
		d := phase - center
		return amp * math.Exp(-(d*d)/(2*width*width))
	}
	return gauss(0.16, 0.020, 0.12) + // P
		gauss(0.295, 0.006, -0.12) + // Q
		gauss(0.310, 0.007, 1.0) + // R
		gauss(0.325, 0.006, -0.22) + // S
		gauss(0.52, 0.035, 0.28) // T
}

var pilotoSimLeadScale = [12]float64{
	0.55, 1.0, 0.45, -0.75, 0.10, 0.75, // D1 D2 D3 AVR AVL AVF
	-0.45, -0.25, 0.25, 0.80, 1.05, 0.90, // V1..V6
}

func pilotoSimFeed(startIdx int64, count int) {
	parsed := make([]dynParsed, 0, count)
	for i := 0; i < count; i++ {
		t := float64(startIdx+int64(i)) / float64(dynSampleRateHz)
		phase := t - math.Floor(t) // 60 bpm
		base := pilotoSimWave(phase)
		var s dynSample
		s.flags = 0x2D
		for lead := 0; lead < 12; lead++ {
			v := base * pilotoSimLeadScale[lead] * 140
			// leve variacao de linha de base, como sinal de verdade
			v += 3 * math.Sin(2*math.Pi*0.25*t+float64(lead))
			s.leads[lead] = int16(math.Round(v))
		}
		// pacote bruto sintetico de 21 bytes, so para o .ecgpack de
		// teste ter o mesmo formato; o modo de captura avisa que e
		// simulador, sem aparelho
		raw := make([]byte, dynPacketSize)
		raw[0] = 0x14
		raw[1] = 0x2D
		parsed = append(parsed, dynParsed{sample: s, raw: raw})
	}
	dynCap.appendParsed(parsed, nil)
}

var _ = strings.TrimSpace
