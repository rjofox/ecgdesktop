package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAPIConfigNaoExpoeToken(t *testing.T) {
	oldCfg, oldPath := cfg, configPath
	defer func() { cfg, configPath = oldCfg, oldPath }()
	configPath = filepath.Join(t.TempDir(), "cfg.json")
	cfg = Config{OutputFolder: t.TempDir()}
	body := `{"output_folder":"` + cfg.OutputFolder + `","api_url":"https://exemplo.invalid/api/exames","api_token":"segredo-teste","api_auto_send":true}`
	rec := httptest.NewRecorder()
	handleConfig(rec, httptest.NewRequest("POST", "/api/config", strings.NewReader(body)))
	if rec.Code != 200 {
		t.Fatalf("config %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "segredo-teste") || strings.Contains(rec.Body.String(), cfg.APITokenProtected) {
		t.Fatal("token vazou na resposta")
	}
	data, _ := os.ReadFile(configPath)
	if strings.Contains(string(data), "segredo-teste") {
		t.Fatal("token em claro no config")
	}
	tok, err := unprotectAPIToken(cfg.APITokenProtected)
	if err != nil || tok != "segredo-teste" {
		t.Fatalf("token guardado nao volta: %v", err)
	}
	rec = httptest.NewRecorder()
	handleConfig(rec, httptest.NewRequest("GET", "/api/config", nil))
	if strings.Contains(rec.Body.String(), "segredo-teste") {
		t.Fatal("GET expoe token")
	}
}

func TestEnvioAPIEMultipartEReenvio(t *testing.T) {
	oldCfg, oldPath := cfg, configPath
	defer func() { cfg, configPath = oldCfg, oldPath }()
	dir := t.TempDir()
	configPath = filepath.Join(dir, "cfg.json")
	cfg = Config{OutputFolder: dir, APIAutoSend: true}
	var gotAuth, gotName, gotPatient string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_ = r.ParseMultipartForm(1 << 20)
		gotPatient = r.FormValue("paciente_nome")
		f, h, _ := r.FormFile("arquivo")
		if f != nil {
			gotName = h.Filename
			io.Copy(io.Discard, f)
			f.Close()
		}
		w.WriteHeader(201)
	}))
	defer srv.Close()
	cfg.APIURL = srv.URL
	protected, _ := protectAPIToken("chave-teste")
	cfg.APITokenProtected = protected
	// ecgpack minimo com manifest
	var buf bytes.Buffer
	// usa saveExamPackage desligado para gerar arquivo real
	cfg.APIAutoSend = false
	rec := &pendingRecord{number: 1, device: deviceDynamis, captureMode: "teste", rate: 300, samples: 3, seconds: 0.01, values: make([][]float64, 12), raw: []byte{1, 2, 3}}
	for i := range rec.values {
		rec.values[i] = []float64{0, 1, 0}
	}
	resp, err := saveExamPackage(Patient{Name: "Paciente Teste", CPF: "529.982.247-25"}, []*pendingRecord{rec})
	if err != nil {
		t.Fatal(err)
	}
	name := resp["package_name"].(string)
	_ = buf
	cfg.APIAutoSend = true
	enqueueAPIExam(name)
	if err := sendAPIExam(name); err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer chave-teste" || gotName != name || gotPatient != "Paciente Teste" {
		t.Fatalf("multipart errado auth=%q nome=%q paciente=%q", gotAuth, gotName, gotPatient)
	}
	if apiStatusFor(name) != apiStatusEnviado {
		t.Fatal("status nao enviado")
	}
	// falha guarda para reenviar
	cfg.APIURL = "http://127.0.0.1:1/api"
	enqueueAPIExam(name)
	// volta pendente manualmente
	updateAPIEntry(name, apiStatusPendente, "", false)
	if err := sendAPIExam(name); err == nil {
		t.Fatal("esperava falha")
	}
	if apiStatusFor(name) != apiStatusFalha {
		t.Fatal("falha nao registrada")
	}
	if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
		t.Fatal("exame sumiu apos falha")
	}
}

func TestAPITestEValidacao(t *testing.T) {
	if err := validateAPIURL("ftp://x"); err == nil {
		t.Fatal("aceitou ftp")
	}
	if err := validateAPIURL("https://ok.invalid/api"); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	defer srv.Close()
	body, _ := json.Marshal(map[string]string{"api_url": srv.URL})
	rec := httptest.NewRecorder()
	handleAPITest(rec, httptest.NewRequest("POST", "/api/api/test", bytes.NewReader(body)))
	if rec.Code != 200 {
		t.Fatalf("teste %d %s", rec.Code, rec.Body.String())
	}
}
