package main

// Abrir exame registrado (.ecgpack) e ver o tracado na propria tela
// (v0.4.0). O arquivo e processado so neste computador: o navegador
// envia o .ecgpack para o servidor local (127.0.0.1), que le o
// manifest.json e os CSV de signals/ e devolve os dados para desenhar.
// Nada e enviado para fora, nada do paciente vai para log/config, e a
// captura ao vivo continua rodando enquanto o exame e visualizado.
//
// No topo da visualizacao vao nome do paciente, data de nascimento,
// sexo e nota do exame, acima dos tracados, como no site de leitura
// de tracado (visualizador WinCardio).

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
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
	"time"
)

const (
	// limites de tamanho para nao travar o programa com arquivo errado
	ecgpackMaxUploadBytes   = 64 << 20 // arquivo inteiro
	ecgpackMaxManifestBytes = 1 << 20
	ecgpackMaxCSVBytes      = 64 << 20 // por registro, descomprimido
	ecgpackMaxRecords       = 20
	// a tela desenha no maximo ~300 pontos/s por derivacao; o CSV
	// original (1200 Hz) continua intacto dentro do .ecgpack
	ecgpackViewRateHz    = 300
	ecgpackViewMaxPoints = 9000 // 30 s a 300 Hz
)

type ecgpackViewRecord struct {
	Index          int                  `json:"index"`
	SamplingRateHz int                  `json:"sampling_rate_hz"`
	SamplesPerLead int                  `json:"samples_per_lead"`
	DurationSecs   float64              `json:"duration_seconds"`
	HeartRate      string               `json:"heart_rate,omitempty"`
	SpeedMMs       string               `json:"speed_mm_s,omitempty"`
	Note           string               `json:"note,omitempty"`
	SignalStatus   string               `json:"signal_status"`
	Leads          map[string][]float64 `json:"leads"`
	LeadOrder      []string             `json:"lead_order"` // ordem da tela ao vivo
	ViewRateHz     float64              `json:"view_rate_hz"`
	CapturedAtBR   string               `json:"captured_at_br,omitempty"`
	Warnings       []string             `json:"warnings,omitempty"`
	// folha estilo WinCardio da janela de Salvar exame (v0.5.5):
	// aparelho de origem, se a escala esta calibrada em mV (v5/v6:
	// 200 contagens/mV; Rev 2: 384) e a FC do registro
	Device       string  `json:"device,omitempty"`
	Calibrated   bool    `json:"calibrated,omitempty"`
	CountsPerMV  int     `json:"counts_per_mv,omitempty"`
	HeartRateBPM float64 `json:"heart_rate_bpm,omitempty"`
}

type ecgpackView struct {
	// nome do arquivo na pasta de exames, so quando da para enviar
	// esse exame pela API configurada (v0.19.2); vazio = sem botao
	SendName     string              `json:"send_name,omitempty"`
	Patient      Patient             `json:"patient"`
	CreatedAt    string              `json:"created_at"`
	CreatedAtBR  string              `json:"created_at_br"`
	SourceSystem string              `json:"source_system"`
	CaptureMode  string              `json:"capture_mode"`
	Warnings     []string            `json:"warnings,omitempty"`
	Records      []ecgpackViewRecord `json:"records"`
}

// nomes aceitos no CSV/manifest -> nome canonico da tela ao vivo
var ecgpackLeadAliases = map[string]string{
	"D1": "D1", "DI": "D1", "I": "D1",
	"D2": "D2", "DII": "D2", "II": "D2",
	"D3": "D3", "DIII": "D3", "III": "D3",
	"AVR": "AVR", "AVL": "AVL", "AVF": "AVF",
	"V1": "V1", "V2": "V2", "V3": "V3", "V4": "V4", "V5": "V5", "V6": "V6",
}

func canonicalLeadName(s string) string {
	return ecgpackLeadAliases[strings.ToUpper(strings.TrimSpace(s))]
}

func handleOpenEcgpack(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, ecgpackMaxUploadBytes)
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		writeJSON(w, 400, map[string]string{"error": "nao consegui receber o arquivo. Escolha um exame .ecgpack registrado pelo ECG Desktop."})
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "escolha primeiro o arquivo do exame registrado (.ecgpack)."})
		return
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil || len(data) == 0 {
		writeJSON(w, 400, map[string]string{"error": "nao consegui ler o arquivo escolhido. Tente de novo."})
		return
	}
	view, err := parseEcgpackForView(data)
	if err != nil {
		// sem nome de arquivo no log: ele pode conter o nome do paciente
		diagEvent("abrir exame registrado FALHOU: %s", err.Error())
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	total := 0
	for _, rec := range view.Records {
		total += rec.SamplesPerLead
	}
	diagEvent("exame registrado aberto para visualizacao: %d registro(s), %d amostras por derivacao no total", len(view.Records), total)
	writeJSON(w, 200, map[string]any{"ok": "Exame aberto.", "exam": view})
}

// POST /api/ecgpack/open-saved {"name":"...ecgpack"}: abre um exame
// ja salvo na pasta de exames (lista de "Exames salvos" nas Opcoes
// avancadas, v0.6.0), sem precisar escolher o arquivo de novo. So o
// nome base, sempre dentro da pasta configurada.
func handleOpenSavedEcgpack(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req)
	name := filepath.Base(strings.TrimSpace(req.Name))
	if name == "" || name == "." || !strings.HasSuffix(strings.ToLower(name), ".ecgpack") {
		writeJSON(w, 400, map[string]string{"error": "nome de arquivo invalido. Atualize a lista de exames salvos e tente de novo."})
		return
	}
	data, err := os.ReadFile(filepath.Join(cfg.OutputFolder, name))
	if err != nil || len(data) == 0 || len(data) > ecgpackMaxUploadBytes {
		writeJSON(w, 404, map[string]string{"error": "esse exame salvo nao foi encontrado na pasta de exames. Atualize a lista e tente de novo."})
		return
	}
	view, err := parseEcgpackForView(data)
	if err != nil {
		diagEvent("abrir exame salvo FALHOU: %s", err.Error())
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	view.SendName = name
	diagEvent("exame salvo aberto para visualizacao: %d registro(s)", len(view.Records))
	writeJSON(w, 200, map[string]any{"ok": "Exame aberto.", "exam": view})
}

// parseEcgpackForView le manifest.json + signals/registro-XX.csv do
// pacote e prepara os dados da visualizacao. Erros em linguagem
// simples, sem dado de paciente.
func parseEcgpackForView(data []byte) (*ecgpackView, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("esse arquivo nao e um exame .ecgpack valido. Escolha o arquivo registrado pelo botao \"Salvar exame\" (termina em .ecgpack).")
	}
	entries := map[string]*zip.File{}
	for _, f := range zr.File {
		entries[f.Name] = f
	}
	manifestFile := entries["manifest.json"]
	if manifestFile == nil {
		return nil, fmt.Errorf("esse .ecgpack esta incompleto (sem manifest.json) e nao da para abrir. Grave o exame de novo ou escolha outro arquivo.")
	}
	manifestData, err := readZipEntry(manifestFile, ecgpackMaxManifestBytes)
	if err != nil {
		return nil, fmt.Errorf("nao consegui ler os dados do exame dentro do arquivo. Escolha outro .ecgpack.")
	}
	var manifest Manifest
	if err := json.Unmarshal(manifestData, &manifest); err != nil {
		return nil, fmt.Errorf("os dados do exame dentro do arquivo estao danificados e nao da para abrir. Escolha outro .ecgpack.")
	}
	if manifest.Format != "" && manifest.Format != "ecgpack" {
		return nil, fmt.Errorf("esse arquivo nao e um exame do ECG Desktop. Escolha um arquivo .ecgpack.")
	}
	if len(manifest.Records) == 0 {
		return nil, fmt.Errorf("esse exame nao tem nenhum registro de tracado para mostrar.")
	}
	if len(manifest.Records) > ecgpackMaxRecords {
		return nil, fmt.Errorf("esse exame tem registros demais para abrir aqui (%d).", len(manifest.Records))
	}

	// nota: a do cadastro do paciente; se so o registro tiver, usa ela
	patient := manifest.Patient
	patient.Name = cleanPatientField(patient.Name, 120)
	patient.CPF = cleanPatientField(patient.CPF, 14)
	patient.BirthDate = cleanPatientField(patient.BirthDate, 20)
	patient.Sex = cleanPatientField(patient.Sex, 20)
	patient.Note = cleanPatientField(patient.Note, 1000)
	if patient.Note == "" {
		for _, rec := range manifest.Records {
			if strings.TrimSpace(rec.Note) != "" {
				patient.Note = cleanPatientField(rec.Note, 1000)
				break
			}
		}
	}

	view := &ecgpackView{
		Patient:      patient,
		CreatedAt:    manifest.CreatedAt,
		CreatedAtBR:  formatCreatedAtBR(manifest.CreatedAt),
		SourceSystem: manifest.SourceSystem,
		CaptureMode:  manifest.CaptureMode,
		Warnings:     append([]string{}, manifest.Warnings...),
	}

	records := append([]Record{}, manifest.Records...)
	sort.Slice(records, func(i, j int) bool { return records[i].Index < records[j].Index })
	var firstErr error
	for _, rec := range records {
		vr, err := parseEcgpackRecord(entries, rec, manifest.SourceSystem)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		view.Records = append(view.Records, *vr)
	}
	if len(view.Records) == 0 {
		if firstErr != nil {
			return nil, firstErr
		}
		return nil, fmt.Errorf("esse exame nao tem tracado decodificado para mostrar (so o arquivo original preservado).")
	}
	if len(view.Records) < len(records) {
		view.Warnings = append(view.Warnings,
			fmt.Sprintf("Alguns registros nao puderam ser abertos (%d de %d mostrados).", len(view.Records), len(records)))
	}
	return view, nil
}

func readZipEntry(f *zip.File, maxBytes int64) ([]byte, error) {
	if f.UncompressedSize64 > uint64(maxBytes) {
		return nil, fmt.Errorf("arquivo grande demais dentro do pacote")
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, maxBytes+1))
}

func parseEcgpackRecord(entries map[string]*zip.File, rec Record, sourceSystem string) (*ecgpackViewRecord, error) {
	name := fmt.Sprintf("signals/registro-%02d.csv", rec.Index)
	f := entries[name]
	if f == nil {
		return nil, fmt.Errorf("esse exame nao tem tracado decodificado para mostrar (so o arquivo original preservado).")
	}
	data, err := readZipEntry(f, ecgpackMaxCSVBytes)
	if err != nil || int64(len(data)) > ecgpackMaxCSVBytes {
		return nil, fmt.Errorf("o tracado dentro do arquivo esta grande ou danificado demais para abrir aqui.")
	}
	leads, samples, err := parseSignalCSV(data)
	if err != nil {
		return nil, err
	}
	rate := rec.SamplingRateHz
	if rate <= 0 {
		rate = dynSampleRateHz
	}
	// decima para a tela (~300 pontos/s), sem alterar o arquivo
	step := int(math.Ceil(float64(rate) / ecgpackViewRateHz))
	if step < 1 {
		step = 1
	}
	for samples/step > ecgpackViewMaxPoints {
		step++
	}
	viewLeads := map[string][]float64{}
	for _, lead := range dynLeadNames {
		vals := leads[lead]
		out := make([]float64, 0, samples/step+1)
		for i := 0; i < samples; i += step {
			out = append(out, vals[i])
		}
		viewLeads[lead] = out
	}
	note := cleanPatientField(rec.Note, 1000)
	return &ecgpackViewRecord{
		Index:          rec.Index,
		SamplingRateHz: rate,
		SamplesPerLead: samples,
		DurationSecs:   float64(samples) / float64(rate),
		HeartRate:      rec.HeartRate,
		SpeedMMs:       rec.SpeedMMs,
		Note:           note,
		SignalStatus:   rec.SignalStatus,
		Leads:          viewLeads,
		LeadOrder:      append([]string{}, liveViewOrder...),
		ViewRateHz:     float64(rate) / float64(step),
		CapturedAtBR:   formatCreatedAtBR(rec.CapturedAt),
		Warnings:       rec.Warnings,
		Device:         sourceSystem,
		Calibrated:     deviceCalibrated(sourceSystem) && rec.Calibration != nil,
		CountsPerMV:    countsPerMVOf(sourceSystem, rec.Calibration),
	}, nil
}

// ordem das celulas na tela ao vivo (grade 2x6)
var liveViewOrder = []string{"D1", "V1", "D2", "V2", "D3", "V3", "AVR", "V4", "AVL", "V5", "AVF", "V6"}

// parseSignalCSV le signals/registro-XX.csv (amostra,D1,D2,...) e
// devolve as 12 derivacoes canonicas. Erro claro se faltar derivacao
// ou se o conteudo nao for numero.
func parseSignalCSV(data []byte) (map[string][]float64, int, error) {
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	header, err := r.Read()
	if err != nil || len(header) < 2 {
		return nil, 0, fmt.Errorf("o tracado dentro do arquivo esta danificado e nao da para mostrar.")
	}
	colLead := map[int]string{}
	seen := map[string]bool{}
	for i, h := range header {
		if i == 0 && (strings.EqualFold(strings.TrimSpace(h), "amostra") ||
			strings.EqualFold(strings.TrimSpace(h), "sample")) {
			continue
		}
		if canon := canonicalLeadName(h); canon != "" && !seen[canon] {
			colLead[i] = canon
			seen[canon] = true
		}
	}
	for _, lead := range dynLeadNames {
		if !seen[lead] {
			return nil, 0, fmt.Errorf("esse exame nao tem as 12 derivacoes completas para mostrar (falta %s).", lead)
		}
	}
	leads := map[string][]float64{}
	for _, lead := range dynLeadNames {
		leads[lead] = []float64{}
	}
	samples := 0
	for {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, 0, fmt.Errorf("o tracado dentro do arquivo esta danificado e nao da para mostrar.")
		}
		if len(row) < len(header) {
			continue
		}
		bad := false
		for col, lead := range colLead {
			v, err := strconv.ParseFloat(strings.TrimSpace(row[col]), 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				bad = true
				break
			}
			leads[lead] = append(leads[lead], v)
		}
		if bad {
			// desfaz a linha parcial para as derivacoes nao dessincronizarem
			for _, lead := range dynLeadNames {
				if len(leads[lead]) > samples {
					leads[lead] = leads[lead][:samples]
				}
			}
			continue
		}
		samples++
	}
	if samples < 2 {
		return nil, 0, fmt.Errorf("esse exame nao tem amostras de tracado para mostrar.")
	}
	return leads, samples, nil
}

func formatCreatedAtBR(s string) string {
	if s == "" {
		return ""
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.Format("02/01/2006 15:04:05")
	}
	return s
}

// escala do registro aberto: a gravada na calibracao, ou a do
// aparelho de origem (pacotes antigos sem o campo)
func countsPerMVOf(device string, cal *wcCalibration) int {
	if cal != nil && cal.CountsPerMV > 0 {
		return cal.CountsPerMV
	}
	return deviceCountsPerMV(device)
}
