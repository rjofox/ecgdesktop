package main

// v0.9.0: janela propria do programa, sem navegador. A janela em
// si (WebView2) so roda no Windows dele; aqui provamos o que a
// janela usa: trazer a instancia existente para frente, downloads
// gravando em pasta (Downloads/pasta de exames) e PDF salvo e
// aberto no visualizador padrao, sem aba.

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindow090VersaoETela(t *testing.T) {
	if appVersion != "0.19.14" {
		t.Errorf("appVersion = %q, quer 0.19.14", appVersion)
	}
	ui := string(uiHTML)
	for _, want := range []string{
		"const APP_WINDOW=!!window.__ecgDesktopApp;",
		"/api/download-to-downloads",
		"/api/dynamis/diaglog?save=1",
		"/api/reveal",
		"'/api/print/pdf'+(APP_WINDOW?'?open=1':'')",
		"Abrir a pasta do arquivo salvo",
		// comportamento no navegador continua existindo
		"window.open('','_blank')",
	} {
		if !strings.Contains(ui, want) {
			t.Errorf("ui.html sem %q", want)
		}
	}
}

func TestWindow090ShowWindow(t *testing.T) {
	registerShowWindow(nil)
	// sem janela e sem tela viva no navegador: 409 (v0.19.7: com a
	// tela viva, o aviso ja aberto aparece nela e responde 200)
	ui.mu.Lock()
	ui.seen = false
	ui.mu.Unlock()
	req := httptest.NewRequest("POST", "/api/show-window", strings.NewReader("{}"))
	w := httptest.NewRecorder()
	handleShowWindow(w, req)
	if w.Code != 409 {
		t.Fatalf("sem janela: status %d, quer 409", w.Code)
	}
	called := false
	registerShowWindow(func() bool { called = true; return true })
	defer registerShowWindow(nil)
	w = httptest.NewRecorder()
	handleShowWindow(w, httptest.NewRequest("POST", "/api/show-window", strings.NewReader("{}")))
	if w.Code != 200 || !called {
		t.Fatalf("com janela: status %d called=%v", w.Code, called)
	}
}

func TestWindow090DownloadsEReveal(t *testing.T) {
	out := t.TempDir()
	down := t.TempDir()
	oldOut := cfg.OutputFolder
	cfg.OutputFolder = out
	defer func() { cfg.OutputFolder = oldOut }()
	t.Setenv("ECG_DESKTOP_DOWNLOADS", down)

	name := "20261228-1400_teste_wincardio-rev2_captura-direta.ecgpack"
	if err := os.WriteFile(filepath.Join(out, name), []byte("pacote"), 0644); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"name": name})
	w := httptest.NewRecorder()
	handleDownloadToDownloads(w, httptest.NewRequest("POST", "/api/download-to-downloads", bytes.NewReader(body)))
	if w.Code != 200 {
		t.Fatalf("download-to-downloads: %d %s", w.Code, w.Body.String())
	}
	if data, err := os.ReadFile(filepath.Join(down, name)); err != nil || string(data) != "pacote" {
		t.Fatalf("copia em Downloads: %q err=%v", data, err)
	}
	// caminho fora da pasta de exames nao passa
	body, _ = json.Marshal(map[string]string{"name": "../segredo.ecgpack"})
	w = httptest.NewRecorder()
	handleDownloadToDownloads(w, httptest.NewRequest("POST", "/api/download-to-downloads", bytes.NewReader(body)))
	if w.Code == 200 {
		t.Fatal("nome com caminho foi aceito")
	}

	var revealed string
	oldReveal := revealPathDefault
	revealPathDefault = func(p string) error { revealed = p; return nil }
	defer func() { revealPathDefault = oldReveal }()
	body, _ = json.Marshal(map[string]string{"name": name})
	w = httptest.NewRecorder()
	handleRevealSaved(w, httptest.NewRequest("POST", "/api/reveal", bytes.NewReader(body)))
	if w.Code != 200 || revealed != filepath.Join(out, name) {
		t.Fatalf("reveal: %d revealed=%q", w.Code, revealed)
	}

	// diagnostico gravado em Downloads
	w = httptest.NewRecorder()
	handleDynamisDiagLog(w, httptest.NewRequest("GET", "/api/dynamis/diaglog?save=1", nil))
	if w.Code != 200 {
		t.Fatalf("diaglog save: %d %s", w.Code, w.Body.String())
	}
	if _, err := os.Stat(filepath.Join(down, "ecg-desktop-diagnostico.log")); err != nil {
		t.Fatal("diagnostico nao gravou em Downloads:", err)
	}
}

func TestWindow090PrintPDFSalvaEAbre(t *testing.T) {
	out := t.TempDir()
	oldOut := cfg.OutputFolder
	cfg.OutputFolder = out
	defer func() { cfg.OutputFolder = oldOut }()

	var opened string
	oldOpen := openPathDefault
	openPathDefault = func(p string) error { opened = p; return nil }
	defer func() { openPathDefault = oldOpen }()

	rec := realV5Record(t)
	sheet := sheetPNGFromValues(t, rec.values)
	pending.mu.Lock()
	old := pending.records
	pending.records = []*pendingRecord{rec}
	pending.mu.Unlock()
	defer func() {
		pending.mu.Lock()
		pending.records = old
		pending.mu.Unlock()
	}()

	body, _ := json.Marshal(map[string]any{
		"patient":          map[string]string{"name": "Paciente Teste"},
		"record_id":        rec.id,
		"image_png_base64": "data:image/png;base64," + base64.StdEncoding.EncodeToString(sheet),
	})
	w := httptest.NewRecorder()
	handlePrintPDF(w, httptest.NewRequest("POST", "/api/print/pdf?open=1", bytes.NewReader(body)))
	if w.Code != 200 {
		t.Fatalf("print open: %d %s", w.Code, w.Body.String())
	}
	var resp struct {
		Path string `json:"path"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if opened == "" || opened != resp.Path || filepath.Dir(resp.Path) != out {
		t.Fatalf("opened=%q path=%q", opened, resp.Path)
	}
	pdf, err := os.ReadFile(resp.Path)
	if err != nil || !bytes.HasPrefix(pdf, []byte("%PDF-1.4")) {
		t.Fatalf("PDF salvo invalido: err=%v", err)
	}
}
