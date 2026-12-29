package main

// Captura com varios registros estilo WinCardio: o enfermeiro
// clica em "Gravar registro" quantas vezes quiser (Registro 1, 2,
// 3...), confere na folha da janela de Salvar exame e escolhe UM
// registro no seletor: so esse entra no .ecgpack (v0.5.6). Os
// outros sao descartados apos salvar com sucesso; se salvar
// falhar, a lista e o cadastro ficam como estavam.
//
// Os registros capturados ficam so na memoria do programa (nada de
// paciente em log/config) ate salvar ou fechar. Fechar o programa
// com registros nao salvos pede confirmacao (ver handleShutdown).

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const dynMaxPendingRecords = 20 // mesmo teto da visualizacao do .ecgpack

// um registro capturado e ainda nao salvo
type pendingRecord struct {
	id          int
	number      int // Registro 1, 2, 3... na ordem da captura
	capturedAt  time.Time
	seconds     float64
	samples     int
	values      [][]float64 // 12 derivacoes, contagens
	raw         []byte      // pacotes brutos, como vieram do aparelho
	warnings    []string
	satNames    []string
	crossesGap  bool
	captureMode string
	device      string
	rate        int
	calibration *wcCalibration
}

var pending struct {
	mu      sync.Mutex
	records []*pendingRecord
	nextID  int
	nextNum int
}

// espelho atomico da quantidade, para status/fechamento lerem sem
// travar junto com o mutex da captura
var pendingCountAtomic atomic.Int64

func pendingCount() int { return int(pendingCountAtomic.Load()) }

func (p *pendingRecord) summary() map[string]any {
	warnings := p.warnings
	if warnings == nil {
		warnings = []string{}
	}
	sat := p.satNames
	if sat == nil {
		sat = []string{}
	}
	return map[string]any{
		"id":               p.id,
		"number":           p.number,
		"captured_at":      p.capturedAt.Format(time.RFC3339),
		"captured_at_br":   p.capturedAt.Format("02/01/2006 15:04:05"),
		"time_br":          p.capturedAt.Format("15:04:05"),
		"seconds":          p.seconds,
		"samples_per_lead": p.samples,
		"sampling_rate_hz": p.rate,
		"warnings":         warnings,
		"saturated_leads":  sat,
		"crosses_gap":      p.crossesGap,
	}
}

func pendingSummaries() []map[string]any {
	pending.mu.Lock()
	defer pending.mu.Unlock()
	out := []map[string]any{}
	for _, p := range pending.records {
		out = append(out, p.summary())
	}
	return out
}

func clearPending() {
	pending.mu.Lock()
	pending.records = nil
	pending.nextNum = 0
	pending.mu.Unlock()
	pendingCountAtomic.Store(0)
}

// captura os ultimos N segundos do buffer como um registro (sem
// salvar nada). Erro claro se ainda nao houver tracado suficiente.
func captureSnapshot(seconds int) (*pendingRecord, error) {
	if seconds <= 0 {
		seconds = 10
	}
	if seconds > dynBufferSecs {
		seconds = dynBufferSecs
	}
	dynCap.mu.Lock()
	device := dynCap.deviceLocked()
	rate := dynCap.sampleRateLocked()
	if dynCap.state == dynStateRunning && !dynCap.readyLocked() {
		left := int(time.Until(dynCap.readyAt).Seconds()) + 1
		dynCap.mu.Unlock()
		return nil, fmt.Errorf("o %s ainda esta preparando (assentando o tracado, faltam %d s). Espere ficar pronto e clique em Gravar registro de novo.", deviceDisplayName(device), left)
	}
	n := dynCap.count
	want := seconds * rate
	if n > want {
		n = want
	}
	// no v5/v6, so vale o tracado depois do assentamento
	if deviceCalibrated(device) && !dynCap.replay {
		avail := dynCap.total - dynCap.readyTotal
		if avail < int64(n) {
			n = int(avail)
		}
		if n < 0 {
			n = 0
		}
	}
	if n < rate {
		buffered := float64(n) / float64(rate)
		dynCap.mu.Unlock()
		return nil, fmt.Errorf("ainda nao ha tracado suficiente para gravar o registro (buffer com %.1f s). Espere a leitura rodar alguns segundos e clique de novo.", buffered)
	}
	samples, rawPkts := dynCap.lastLocked(n)
	port := dynCap.port
	replay := dynCap.replay
	lost := dynCap.lost
	windowStart := dynCap.total - int64(n)
	crossesGap := dynCap.gapSeconds > 0 && windowStart < dynCap.gapAtTotal && dynCap.gapAtTotal < dynCap.total
	gapSeconds := dynCap.gapSeconds
	calibration := dynCap.calibration
	dynCap.mu.Unlock()
	n = len(samples)
	if n < rate {
		return nil, fmt.Errorf("ainda nao ha tracado suficiente para gravar o registro. Espere a leitura rodar alguns segundos e clique de novo.")
	}
	secs := float64(n) / float64(rate)

	values := make([][]float64, 12)
	for i := range values {
		values[i] = make([]float64, n)
		for j, s := range samples {
			values[i][j] = float64(s.leads[i])
		}
	}
	var rawBuf bytes.Buffer
	for _, p := range rawPkts {
		rawBuf.Write(p)
	}

	satSeen := uint16(0)
	for _, s := range samples {
		satSeen |= s.sat
	}
	satNames := []string{}
	for i, name := range dynLeadNames {
		if satSeen&(1<<uint(i)) != 0 {
			satNames = append(satNames, name)
		}
	}

	mode := "direta: ECG Desktop conectado ao Dynamis pela porta " + port + " (460800 baud), sem o programa original"
	if device == deviceWinCardio {
		mode = "direta: ECG Desktop conectado ao WinCardio v5 pela porta " + port + " (57600 baud, calibracao completa e assentamento), sem o programa original"
	}
	if device == deviceWinCardioV6 {
		mode = "direta: ECG Desktop conectado ao WinCardio v6 pelo USB (calibracao completa e assentamento), sem o programa original"
	}
	if device == deviceWinCardioRev2 {
		mode = "direta: ECG Desktop conectado ao WinCardio Rev 2 pelo USB (calibracao e assentamento), sem o programa original"
	}
	if replay {
		mode = "reproducao de arquivo .bin para teste (" + port + "), sem aparelho"
	}
	warnings := []string{}
	if n < want {
		warnings = append(warnings, fmt.Sprintf("Registro mais curto que o pedido: %.1f s gravados de %d s (buffer ainda enchendo, ex.: logo apos abrir ou reconectar).", secs, seconds))
	}
	if crossesGap {
		warnings = append(warnings, fmt.Sprintf("O registro cruza uma reconexao do aparelho (cerca de %.0f s sem amostras no meio): o tracado tem descontinuidade nesse ponto.", gapSeconds))
	}
	if len(satNames) > 0 {
		warnings = append(warnings,
			"Derivacao(oes) saturada(s)/solta(s) em trecho do registro: "+strings.Join(satNames, ", ")+".")
	}
	if lost > 0 {
		warnings = append(warnings, fmt.Sprintf("Pacotes perdidos detectados pela sequencia durante a sessao: %d.", lost))
	}
	return &pendingRecord{
		capturedAt:  time.Now(),
		seconds:     secs,
		samples:     n,
		values:      values,
		raw:         rawBuf.Bytes(),
		warnings:    warnings,
		satNames:    satNames,
		crossesGap:  crossesGap,
		captureMode: mode,
		device:      device,
		rate:        rate,
		calibration: calibration,
	}, nil
}

// POST /api/dynamis/records/capture {"seconds":10}: grava um registro
// na lista (Registro 1, 2, 3...), sem ainda salvar o exame.
func handleCaptureRecord(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	var req struct {
		Seconds int `json:"seconds"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if pendingCount() >= dynMaxPendingRecords {
		writeJSON(w, 400, map[string]string{"error": fmt.Sprintf("ja ha %d registros capturados. Salve o exame ou exclua registros ruins antes de gravar outro.", dynMaxPendingRecords)})
		return
	}
	snap, err := captureSnapshot(req.Seconds)
	if err != nil {
		diagEvent("gravar registro FALHOU: %s", err.Error())
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	pending.mu.Lock()
	pending.nextID++
	pending.nextNum++
	snap.id = pending.nextID
	snap.number = pending.nextNum
	pending.records = append(pending.records, snap)
	count := len(pending.records)
	pending.mu.Unlock()
	pendingCountAtomic.Store(int64(count))
	diagEvent("registro %d capturado (%.1f s, %d amostras por derivacao); %d registro(s) aguardando salvar", snap.number, snap.seconds, snap.samples, count)
	writeJSON(w, 200, map[string]any{
		"ok":      fmt.Sprintf("Registro %d capturado (%.1f s). Grave outro registro ou clique em Salvar exame.", snap.number, snap.seconds),
		"record":  snap.summary(),
		"records": pendingSummaries(),
	})
}

// GET /api/dynamis/records: lista dos registros capturados (para a
// tela recuperar a lista ao recarregar a pagina).
func handleListRecords(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{"records": pendingSummaries()})
}

// POST /api/dynamis/records/clear: descarta os registros nao
// salvos (Novo Exame confirmado na tela, apos aviso).
func handleClearRecords(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	n := pendingCount()
	clearPending()
	diagEvent("registros nao salvos descartados para novo exame (%d)", n)
	writeJSON(w, 200, map[string]any{"ok": true, "discarded": n, "records": []map[string]any{}})
}

// POST /api/dynamis/records/delete {"id":N}
func handleDeleteRecord(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID int `json:"id"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	pending.mu.Lock()
	kept := pending.records[:0]
	removed := 0
	for _, p := range pending.records {
		if p.id == req.ID {
			removed = p.number
			continue
		}
		kept = append(kept, p)
	}
	pending.records = kept
	count := len(kept)
	pending.mu.Unlock()
	if removed == 0 {
		writeJSON(w, 404, map[string]string{"error": "esse registro nao esta mais na lista. Atualize a tela."})
		return
	}
	pendingCountAtomic.Store(int64(count))
	diagEvent("registro %d excluido da lista; %d registro(s) aguardando salvar", removed, count)
	writeJSON(w, 200, map[string]any{
		"ok":      fmt.Sprintf("Registro %d excluido.", removed),
		"records": pendingSummaries(),
	})
}

// FC do registro capturado (picos de D2, mesmo estimador da tela ao
// vivo), para a barra da folha estilo WinCardio. 0 = nao estimou.
func recordHeartRateBPM(p *pendingRecord) float64 {
	if p == nil || len(p.values) < 2 || p.rate <= 0 {
		return 0
	}
	vals := p.values[1] // D2
	samples := make([]dynSample, len(vals))
	for i, v := range vals {
		samples[i].leads[1] = int16(v)
	}
	hr := estimateHeartRateRate(samples, p.rate)
	if hr <= 0 {
		return 0
	}
	return float64(int(hr*10+0.5)) / 10
}

// GET /api/dynamis/records/view?id=N: tracado de um registro
// capturado, para ver antes de salvar (mesma visualizacao do exame
// gravado; o cadastro do paciente a tela preenche do formulario).
func handleViewRecord(w http.ResponseWriter, r *http.Request) {
	id, _ := strconv.Atoi(r.URL.Query().Get("id"))
	pending.mu.Lock()
	var snap *pendingRecord
	for _, p := range pending.records {
		if p.id == id {
			cp := *p
			snap = &cp
		}
	}
	pending.mu.Unlock()
	if snap == nil {
		writeJSON(w, 404, map[string]string{"error": "esse registro nao esta mais na lista. Atualize a tela."})
		return
	}
	step := snap.rate / ecgpackViewRateHz
	if step < 1 {
		step = 1
	}
	leads := map[string][]float64{}
	for i, name := range dynLeadNames {
		vals := snap.values[i]
		out := make([]float64, 0, len(vals)/step+1)
		for j := 0; j < len(vals); j += step {
			out = append(out, vals[j])
		}
		leads[name] = out
	}
	writeJSON(w, 200, map[string]any{
		"record": ecgpackViewRecord{
			Index:          snap.number,
			SamplingRateHz: snap.rate,
			SamplesPerLead: snap.samples,
			DurationSecs:   snap.seconds,
			SignalStatus:   "decodificado",
			Leads:          leads,
			LeadOrder:      append([]string{}, liveViewOrder...),
			ViewRateHz:     float64(snap.rate) / float64(step),
			CapturedAtBR:   snap.capturedAt.Format("02/01/2006 15:04:05"),
			Warnings:       snap.warnings,
			Device:         snap.device,
			Calibrated:     deviceCalibrated(snap.device) && snap.calibration != nil,
			CountsPerMV:    deviceCountsPerMV(snap.device),
			HeartRateBPM:   recordHeartRateBPM(snap),
		},
		"summary": snap.summary(),
	})
}

// CPF opcional: vazio vale; preenchido precisa ter 11 digitos com
// os dois digitos verificadores certos. Devolve a forma com
// mascara 000.000.000-00, ou "" se invalido.
func formatCPF(s string) string {
	digits := make([]byte, 0, 11)
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			digits = append(digits, s[i])
		}
	}
	if len(digits) != 11 {
		return ""
	}
	same := true
	for i := 1; i < 11; i++ {
		if digits[i] != digits[0] {
			same = false
		}
	}
	if same {
		return ""
	}
	check := func(n int) byte {
		sum := 0
		for i := 0; i < n; i++ {
			sum += int(digits[i]-'0') * (n + 1 - i)
		}
		r := (sum * 10) % 11
		if r == 10 {
			r = 0
		}
		return byte('0' + r)
	}
	if check(9) != digits[9] || check(10) != digits[10] {
		return ""
	}
	d := string(digits)
	return d[0:3] + "." + d[3:6] + "." + d[6:9] + "-" + d[9:11]
}

func patientFromRequest(p dynRecordPatient) Patient {
	patient := Patient{
		Name:      cleanPatientField(p.Name, 120),
		CPF:       formatCPF(p.CPF),
		BirthDate: cleanPatientField(p.BirthDate, 20),
		Sex:       cleanPatientField(p.Sex, 20),
		Note:      cleanPatientField(p.Note, 1000),
	}
	if t, err := time.Parse("2006-01-02", patient.BirthDate); err == nil {
		patient.BirthDate = t.Format("02/01/2006")
	}
	return patient
}

// Nome do arquivo do exame salvo (v0.9.1, pedido dele):
// NomeDoPaciente_N_AAAA-MM-DD.ecgpack, com N sequencial a partir
// de 1 para aquele paciente naquele dia na pasta de exames.
// Espacos viram "-"; acentos ficam; caracteres proibidos no
// Windows e pontos finais saem; nome vazio vira "Paciente".
func examPackageFileName(patientName string, now time.Time, n int) string {
	part := sanitizeFileNamePart(patientName)
	if part == "" {
		part = "Paciente"
	}
	return fmt.Sprintf("%s_%d_%s.ecgpack", part, n, now.Format("2006-01-02"))
}

// Grava o .ecgpack com o nome acima, escolhendo o proximo numeral
// livre. O_CREATE|O_EXCL garante nunca sobrescrever exame
// existente, mesmo se outro salvamento acontecer ao mesmo tempo.
func writeExamPackageFile(folder, patientName string, now time.Time, data []byte) (string, string, error) {
	if err := os.MkdirAll(folder, 0755); err != nil {
		return "", "", err
	}
	for n := 1; ; n++ {
		name := examPackageFileName(patientName, now, n)
		path := filepath.Join(folder, name)
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return "", "", err
		}
		if _, err := f.Write(data); err != nil {
			f.Close()
			os.Remove(path)
			return "", "", err
		}
		if err := f.Close(); err != nil {
			os.Remove(path)
			return "", "", err
		}
		return name, path, nil
	}
}

// monta e salva o .ecgpack com os registros dados, renumerados na
// ordem (registro-01, registro-02...), cada um com seu binario bruto
// preservado em original/. Nao mexe na lista de pendentes.
func saveExamPackage(patient Patient, recs []*pendingRecord) (map[string]any, error) {
	now := time.Now()

	device := deviceDynamis
	if len(recs) > 0 && deviceCalibrated(recs[0].device) {
		device = recs[0].device
	}
	warnings := []string{
		"Valores em contagens do aparelho (centradas, +-2048), escala em mV ainda nao calibrada.",
	}
	if deviceCalibrated(device) {
		counts := deviceCountsPerMV(device)
		warnings = []string{
			fmt.Sprintf("Valores corrigidos pela calibracao do %s: %d contagens/mV (%.2f uV por contagem).",
				deviceDisplayName(device), counts, 1000/float64(counts)),
		}
	}
	if patient.Name == "" && patient.CPF == "" && patient.BirthDate == "" && patient.Sex == "" && patient.Note == "" {
		warnings = append(warnings, "Sem cadastro de paciente: campos nao preenchidos na tela ao salvar.")
	}
	modes := []string{}
	seenMode := map[string]bool{}
	for _, p := range recs {
		if !seenMode[p.captureMode] {
			seenMode[p.captureMode] = true
			modes = append(modes, p.captureMode)
		}
	}

	sourceSystem := "dynamis"
	if deviceCalibrated(device) {
		sourceSystem = device // wincardio-v5, wincardio-v6 ou wincardio-rev2
	}
	manifest := Manifest{
		Format: "ecgpack", Version: "0.1",
		CreatedAt:    now.Format(time.RFC3339),
		SourceSystem: sourceSystem,
		CaptureMode:  strings.Join(modes, "; "),
		Patient:      patient,
		Warnings:     warnings,
	}
	if len(recs) > 0 {
		manifest.Calibration = recs[0].calibration
	}
	for i, p := range recs {
		rawName := fmt.Sprintf("%s-registro-%02d-%s.bin", sourceSystem, i+1, p.capturedAt.Format("20060102-150405"))
		sum := sha256.Sum256(p.raw)
		rec := Record{
			Index: i + 1, SamplingRateHz: p.rate, SamplesPerLead: p.samples,
			Leads: append([]string{}, dynLeadNames...), SignalStatus: "decodificado",
			Note: patient.Note, Values: p.values,
			CapturedAt:       p.capturedAt.Format(time.RFC3339),
			Warnings:         p.warnings,
			OriginalFileName: rawName,
			OriginalSize:     int64(len(p.raw)),
			OriginalSHA256:   hex.EncodeToString(sum[:]),
			Calibration:      p.calibration,
		}
		manifest.Records = append(manifest.Records, rec)
		if i == 0 {
			// compatibilidade com leitores antigos do formato
			manifest.Original.FileName = rawName
			manifest.Original.Size = int64(len(p.raw))
			manifest.Original.SHA256 = rec.OriginalSHA256
		}
	}

	if err := os.MkdirAll(cfg.OutputFolder, 0755); err != nil {
		return nil, fmt.Errorf("nao consegui criar a pasta de exames (%s): %s", cfg.OutputFolder, err.Error())
	}

	patientLines := "Paciente: (nao informado)\r\n"
	if patient.Name != "" || patient.CPF != "" || patient.BirthDate != "" || patient.Sex != "" || patient.Note != "" {
		patientLines = "Paciente: " + patient.Name + "\r\n" +
			"CPF: " + patient.CPF + "\r\n" +
			"Nascimento: " + patient.BirthDate + "\r\n" +
			"Sexo: " + patient.Sex + "\r\n" +
			"Nota do exame: " + patient.Note + "\r\n"
	}
	var recLines strings.Builder
	for i, p := range recs {
		fmt.Fprintf(&recLines, "Registro %d: capturado em %s, %.1f s, %d amostras por derivacao a %d Hz.\r\n",
			i+1, p.capturedAt.Format("02/01/2006 15:04:05"), p.seconds, p.samples, p.rate)
		for _, wmsg := range p.warnings {
			recLines.WriteString("  Aviso: " + wmsg + "\r\n")
		}
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	manifestJSON, _ := json.MarshalIndent(manifest, "", "  ")
	writeZip(zw, "manifest.json", manifestJSON)
	for i, p := range recs {
		writeZip(zw, "original/"+manifest.Records[i].OriginalFileName, p.raw)
		writeZip(zw, fmt.Sprintf("signals/registro-%02d.csv", i+1), []byte(recordCSV(manifest.Records[i])))
	}
	leiaMe := "Pacote de exame ECG (.ecgpack) gerado pelo ECG Desktop v" + appVersion + ", captura direta do Dynamis.\r\n" +
		patientLines +
		fmt.Sprintf("Registros salvos: %d (o registro escolhido no seletor da tela).\r\n", len(recs)) +
		recLines.String() +
		"manifest.json: paciente, origem, modo de captura, registros (hora, taxa, amostras, avisos) e SHA-256 dos binarios brutos.\r\n" +
		"original/: pacotes brutos de cada registro, exatamente como vieram do aparelho (21 bytes cada).\r\n" +
		"signals/registro-XX.csv: 12 derivacoes em contagens do aparelho a 1200 Hz\r\n" +
		"(escala em mV ainda nao calibrada).\r\n" +
		"Confira o tracado antes de enviar para laudo. O laudo e responsabilidade do medico.\r\n"
	if deviceCalibrated(device) {
		frameBytes, rateHz := wcPacketSize, wcSampleRateHz
		if device == deviceWinCardioV6 {
			frameBytes, rateHz = v6FrameSize, v6SampleRateHz
		}
		if device == deviceWinCardioRev2 {
			frameBytes, rateHz = rev2FrameSize, rev2SampleRateHz
		}
		counts := deviceCountsPerMV(device)
		leiaMe = "Pacote de exame ECG (.ecgpack) gerado pelo ECG Desktop v" + appVersion + ", captura direta do " + deviceDisplayName(device) + ".\r\n" +
			patientLines +
			fmt.Sprintf("Registros salvos: %d (o registro escolhido no seletor da tela).\r\n", len(recs)) +
			recLines.String() +
			"manifest.json: paciente, origem, modo de captura, calibracao (offsets/ganhos/deltas), registros e SHA-256 dos binarios brutos.\r\n" +
			fmt.Sprintf("original/: pacotes brutos de cada registro, exatamente como vieram do aparelho (%d bytes cada).\r\n", frameBytes) +
			fmt.Sprintf("signals/registro-XX.csv: 12 derivacoes corrigidas a %d Hz, %d contagens/mV (%.2f uV por contagem).\r\n", rateHz, counts, 1000/float64(counts)) +
			"Confira o tracado antes de enviar para laudo. O laudo e responsabilidade do medico.\r\n"
	}
	writeZip(zw, "LEIAME.txt", []byte(leiaMe))
	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("nao consegui montar o arquivo do exame: %s", err.Error())
	}
	// formato escolhido em Configuracao -> Formato do exame
	// (v0.10.4): .ecgpack padrao, .WXML ou os dois, mesmo numeral
	format := normalizeExamFormat(cfg.ExamFormat)
	filesToWrite := []examFileToWrite{}
	if examFormatIncludesEcgpack(format) {
		filesToWrite = append(filesToWrite, examFileToWrite{
			Format: examFormatEcgpack, Ext: ".ecgpack", Data: buf.Bytes()})
	}
	if examFormatIncludesFWC(format) {
		fwcData, err := buildFWCExam(patient, recs, now)
		if err != nil {
			return nil, fmt.Errorf("nao consegui montar o arquivo .FWC do exame: %s", err.Error())
		}
		filesToWrite = append(filesToWrite, examFileToWrite{
			Format: examFormatFWC, Ext: ".FWC", Data: fwcData})
	}
	if examFormatIncludesWXML(format) {
		wxmlData, err := buildWXMLExam(patient, recs, now)
		if err != nil {
			return nil, fmt.Errorf("nao consegui montar o arquivo .WXML do exame: %s", err.Error())
		}
		filesToWrite = append(filesToWrite, examFileToWrite{
			Format: examFormatWXML, Ext: ".WXML", Data: wxmlData})
	}
	written, err := writeExamFiles(cfg.OutputFolder, patient.Name, now, filesToWrite)
	if err != nil {
		return nil, fmt.Errorf("nao consegui salvar o exame na pasta %s: %s", cfg.OutputFolder, err.Error())
	}
	for i := range written {
		written[i]["download_url"] = "/api/dynamis/record/download?name=" +
			url.QueryEscape(written[i]["name"].(string))
	}
	// arquivo principal: .ecgpack quando existe, senao o .WXML
	primary := written[0]
	totalBytes := 0
	for _, w := range written {
		totalBytes += w["bytes"].(int)
	}
	pkgName := primary["name"].(string)
	pkgPath := primary["path"].(string)

	preview := []map[string]any{}
	for i, p := range recs {
		leads := []map[string]any{}
		for j, vals := range p.values {
			leads = append(leads, map[string]any{"label": dynLeadNames[j], "values": downsample(vals, 1100)})
		}
		preview = append(preview, map[string]any{
			"index": i + 1, "sampling_rate_hz": p.rate, "samples_per_lead": p.samples, "leads": leads,
		})
	}
	totalSecs := 0.0
	for _, p := range recs {
		totalSecs += p.seconds
	}
	resp := map[string]any{
		"package_path":  pkgPath,
		"package_name":  pkgName,
		"download_url":  primary["download_url"],
		"exam_format":   format,
		"files":         written,
		"seconds":       totalSecs,
		"records_saved": len(recs),
		"manifest":      manifest,
		"preview":       preview,
		"package_bytes": totalBytes,
	}
	for _, w := range written {
		if w["format"] == examFormatWXML {
			resp["wxml_name"] = w["name"]
			resp["wxml_path"] = w["path"]
			resp["wxml_download_url"] = w["download_url"]
		}
		if w["format"] == examFormatFWC {
			resp["fwc_name"] = w["name"]
			resp["fwc_path"] = w["path"]
			resp["fwc_download_url"] = w["download_url"]
		}
	}
	if cfg.APIAutoSend && cfg.APIURL != "" {
		entry := enqueueAPIExam(pkgName)
		resp["api_status"] = entry.Status
		resp["api_message"] = "Envio automatico para a API iniciado. Se falhar, o exame fica guardado para reenviar."
		go processAPIQueue()
	} else {
		resp["api_status"] = "desligado"
	}
	return resp, nil
}

// POST /api/dynamis/records/save {"patient":{...},"record_id":N}
// Salva o exame (formato da Configuracao) so com o registro escolhido no seletor da
// janela de Salvar exame (v0.5.6). Apos salvar com sucesso, limpa
// a lista inteira (os outros registros sao descartados); se
// falhar, mantem tudo. selected_ids antigo so vale com 1 id.
func handleSaveExam(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	dynCap.mu.Lock()
	dynCap.recording++
	dynCap.mu.Unlock()
	defer func() {
		dynCap.mu.Lock()
		dynCap.recording--
		dynCap.mu.Unlock()
	}()
	diagEvent("salvar exame iniciado (%d registro(s) na lista)", pendingCount())
	fail := func(status int, msg string) {
		diagEvent("salvar exame FALHOU: %s", msg)
		writeJSON(w, status, map[string]string{"error": msg})
	}

	var req struct {
		Patient     dynRecordPatient `json:"patient"`
		RecordID    int              `json:"record_id"`
		SelectedIDs *[]int           `json:"selected_ids"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if strings.TrimSpace(req.Patient.CPF) != "" && formatCPF(req.Patient.CPF) == "" {
		fail(400, "o CPF do paciente esta invalido. Confira os numeros ou apague o campo CPF e salve de novo.")
		return
	}
	patient := patientFromRequest(req.Patient)

	wantID := req.RecordID
	if req.SelectedIDs != nil {
		if len(*req.SelectedIDs) > 1 {
			fail(400, "so um registro pode ser salvo: escolha o registro no seletor da janela de Salvar exame.")
			return
		}
		if len(*req.SelectedIDs) == 1 {
			wantID = (*req.SelectedIDs)[0]
		}
	}

	pending.mu.Lock()
	total := len(pending.records)
	var chosen *pendingRecord
	for _, p := range pending.records {
		if p.id == wantID {
			chosen = p
		}
	}
	if chosen == nil && wantID == 0 && total == 1 {
		chosen = pending.records[0]
	}
	pending.mu.Unlock()

	if total == 0 {
		fail(400, "ainda nao ha nenhum registro capturado. Clique em Gravar registro com o tracado bom e depois em Salvar exame.")
		return
	}
	if chosen == nil {
		fail(400, "escolha no seletor qual registro vai ser salvo e clique em Salvar exame de novo.")
		return
	}

	resp, err := saveExamPackage(patient, []*pendingRecord{chosen})
	if err != nil {
		fail(500, err.Error())
		return
	}
	discarded := total - 1
	clearPending()
	diagEvent("exame salvo com o registro %d escolhido, %d outro(s) descartado(s), %d KB na pasta de exames",
		chosen.number, discarded, resp["package_bytes"].(int)/1024)
	okMsg := fmt.Sprintf("Exame salvo com sucesso: Registro %d em %s.", chosen.number, examFormatLabel(normalizeExamFormat(cfg.ExamFormat)))
	if discarded > 0 {
		okMsg += fmt.Sprintf(" Os outros %d registro(s) foram descartados.", discarded)
	}
	resp["ok"] = okMsg
	resp["records"] = []map[string]any{}
	writeJSON(w, 200, resp)
}
