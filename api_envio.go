package main

// Envio automatico do exame salvo para a API do site (v0.9.3).
// Configuracao fica dentro do botao Configuracao. Sem endereco
// inventado: so envia se a pessoa configurar a API e ligar o envio.
// Falha/sem internet: exame continua guardado e entra na fila de
// reenvio. Logs nunca levam paciente, CPF ou token.

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	apiStatusPendente = "pendente"
	apiStatusEnviando = "enviando"
	apiStatusEnviado  = "enviado"
	apiStatusFalha    = "falha"
)

type apiQueueEntry struct {
	Name      string `json:"name"`
	Status    string `json:"status"`
	Attempts  int    `json:"attempts"`
	UpdatedAt string `json:"updated_at"`
	Detail    string `json:"detail,omitempty"`
}

var apiQueueMu sync.Mutex
var apiHTTPClient = &http.Client{Timeout: 60 * time.Second}
var apiQueueOnce sync.Once

func validateAPIURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return fmt.Errorf("endereco da API invalido. Cole o endereco completo, comecando com https://")
	}
	if u.User != nil {
		return fmt.Errorf("endereco da API nao deve conter usuario/senha. Use o campo chave/token.")
	}
	return nil
}

func apiQueuePath() string {
	dir := filepath.Dir(configPath)
	if dir == "" || dir == "." {
		dir = cfg.OutputFolder
	}
	return filepath.Join(dir, "ecgdesktop-api-envios.json")
}

func loadAPIQueueLocked() []apiQueueEntry {
	data, err := os.ReadFile(apiQueuePath())
	if err != nil {
		return nil
	}
	var entries []apiQueueEntry
	_ = json.Unmarshal(data, &entries)
	return entries
}

func saveAPIQueueLocked(entries []apiQueueEntry) {
	data, _ := json.MarshalIndent(entries, "", "  ")
	_ = os.MkdirAll(filepath.Dir(apiQueuePath()), 0755)
	_ = os.WriteFile(apiQueuePath(), data, 0600)
}

func enqueueAPIExam(name string) apiQueueEntry {
	apiQueueMu.Lock()
	defer apiQueueMu.Unlock()
	entries := loadAPIQueueLocked()
	for i := range entries {
		if entries[i].Name == name {
			if entries[i].Status != apiStatusEnviado {
				entries[i].Status = apiStatusPendente
				entries[i].Detail = ""
				entries[i].UpdatedAt = time.Now().Format(time.RFC3339)
				saveAPIQueueLocked(entries)
			}
			return entries[i]
		}
	}
	e := apiQueueEntry{Name: name, Status: apiStatusPendente, UpdatedAt: time.Now().Format(time.RFC3339)}
	entries = append(entries, e)
	saveAPIQueueLocked(entries)
	return e
}

func apiQueueEntries() []apiQueueEntry {
	apiQueueMu.Lock()
	defer apiQueueMu.Unlock()
	entries := loadAPIQueueLocked()
	sort.Slice(entries, func(i, j int) bool { return entries[i].UpdatedAt > entries[j].UpdatedAt })
	return entries
}

func apiStatusFor(name string) string {
	for _, e := range apiQueueEntries() {
		if e.Name == name {
			return e.Status
		}
	}
	return ""
}

func startAPIQueue() {
	apiQueueOnce.Do(func() {
		go func() {
			processAPIQueue()
			t := time.NewTicker(time.Minute)
			defer t.Stop()
			for range t.C {
				processAPIQueue()
			}
		}()
	})
}

func processAPIQueue() {
	if !cfg.APIAutoSend || cfg.APIURL == "" {
		return
	}
	for _, e := range apiQueueEntries() {
		if e.Status == apiStatusPendente || e.Status == apiStatusFalha {
			_ = sendAPIExam(e.Name)
		}
	}
}

func updateAPIEntry(name, status, detail string, attempt bool) {
	apiQueueMu.Lock()
	defer apiQueueMu.Unlock()
	entries := loadAPIQueueLocked()
	found := false
	for i := range entries {
		if entries[i].Name == name {
			entries[i].Status = status
			entries[i].Detail = detail
			entries[i].UpdatedAt = time.Now().Format(time.RFC3339)
			if attempt {
				entries[i].Attempts++
			}
			found = true
		}
	}
	if !found {
		entries = append(entries, apiQueueEntry{Name: name, Status: status, Detail: detail, UpdatedAt: time.Now().Format(time.RFC3339)})
	}
	saveAPIQueueLocked(entries)
}

func readManifestFromEcgpack(data []byte) Manifest {
	var m Manifest
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return m
	}
	for _, f := range zr.File {
		if f.Name != "manifest.json" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return m
		}
		defer rc.Close()
		_ = json.NewDecoder(io.LimitReader(rc, 1<<20)).Decode(&m)
		return m
	}
	return m
}

func postExamToAPI(apiURL, token, name string, data []byte) error {
	if err := validateAPIURL(apiURL); err != nil {
		return err
	}
	m := readManifestFromEcgpack(data)
	formato := "ecgpack"
	if strings.HasSuffix(strings.ToLower(name), ".wxml") {
		formato = "wxml"
		patient, _, _ := parseWXML(data)
		m.Patient = patient
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("arquivo", filepath.Base(name))
	if err != nil {
		return err
	}
	if _, err := part.Write(data); err != nil {
		return err
	}
	fields := map[string]string{
		"exame_id":            filepath.Base(name),
		"arquivo_nome":        filepath.Base(name),
		"formato":             formato,
		"paciente_nome":       m.Patient.Name,
		"paciente_cpf":        m.Patient.CPF,
		"paciente_nascimento": m.Patient.BirthDate,
		"paciente_sexo":       m.Patient.Sex,
		"nota":                m.Patient.Note,
		"criado_em":           m.CreatedAt,
		"origem":              m.SourceSystem,
		"modo_captura":        m.CaptureMode,
	}
	for k, v := range fields {
		if err := mw.WriteField(k, v); err != nil {
			return err
		}
	}
	if err := mw.Close(); err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, apiURL, &buf)
	if err != nil {
		return fmt.Errorf("endereco da API invalido")
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("User-Agent", "ECGDesktop/"+appVersion)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("X-API-Key", token)
	}
	resp, err := apiHTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("sem resposta da API")
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("API respondeu %d", resp.StatusCode)
	}
	return nil
}

func sendAPIExam(name string) error {
	name = filepath.Base(name)
	if cfg.APIURL == "" {
		updateAPIEntry(name, apiStatusFalha, "Endereco da API nao configurado.", false)
		return fmt.Errorf("endereco da API nao configurado")
	}
	data, err := os.ReadFile(filepath.Join(cfg.OutputFolder, name))
	if err != nil {
		updateAPIEntry(name, apiStatusFalha, "Arquivo do exame nao encontrado na pasta.", false)
		return err
	}
	token, err := unprotectAPIToken(cfg.APITokenProtected)
	if err != nil {
		updateAPIEntry(name, apiStatusFalha, "Nao consegui ler a chave guardada. Configure a chave de novo.", false)
		return err
	}
	updateAPIEntry(name, apiStatusEnviando, "", true)
	if err := postExamToAPI(cfg.APIURL, token, name, data); err != nil {
		updateAPIEntry(name, apiStatusFalha, "Nao consegui enviar agora. Exame guardado para reenviar.", false)
		diagEvent("envio API falhou para exame salvo (%v); exame guardado para reenvio", err)
		return err
	}
	updateAPIEntry(name, apiStatusEnviado, "", false)
	diagEvent("exame salvo enviado para a API com sucesso")
	return nil
}

func handleAPITest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	var req struct {
		APIURL   string `json:"api_url"`
		APIToken string `json:"api_token"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	apiURL := strings.TrimSpace(req.APIURL)
	if apiURL == "" {
		apiURL = cfg.APIURL
	}
	if err := validateAPIURL(apiURL); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	token := strings.TrimSpace(req.APIToken)
	if token == "" {
		token, _ = unprotectAPIToken(cfg.APITokenProtected)
	}
	httpReq, err := http.NewRequest(http.MethodGet, apiURL, nil)
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": "endereco da API invalido"})
		return
	}
	httpReq.Header.Set("User-Agent", "ECGDesktop/"+appVersion)
	if token != "" {
		httpReq.Header.Set("Authorization", "Bearer "+token)
		httpReq.Header.Set("X-API-Key", token)
	}
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil {
		writeJSON(w, 502, map[string]string{"error": "nao consegui conectar na API. Confira endereco e internet."})
		return
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		writeJSON(w, 502, map[string]string{"error": fmt.Sprintf("API respondeu %d: chave/token recusado.", resp.StatusCode)})
		return
	}
	if resp.StatusCode >= 500 {
		writeJSON(w, 502, map[string]string{"error": fmt.Sprintf("API respondeu %d: servidor com erro agora.", resp.StatusCode)})
		return
	}
	writeJSON(w, 200, map[string]string{"ok": fmt.Sprintf("Conexao com a API respondeu (HTTP %d). Ao salvar, o exame sera enviado por POST.", resp.StatusCode)})
}

func handleAPIStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"configured": cfg.APIURL != "",
		"auto_send":  cfg.APIAutoSend,
		"token_set":  cfg.APITokenProtected != "",
		"entries":    apiQueueEntries(),
	})
}

func handleAPIResend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if strings.TrimSpace(req.Name) == "" {
		// reenvia todos pendentes/falha
		go processAPIQueue()
		writeJSON(w, 200, map[string]string{"ok": "Reenvio dos exames pendentes iniciado."})
		return
	}
	name := filepath.Base(req.Name)
	enqueueAPIExam(name)
	go func() { _ = sendAPIExam(name) }()
	writeJSON(w, 200, map[string]string{"ok": "Reenvio iniciado. Confira o status nesta tela."})
}
