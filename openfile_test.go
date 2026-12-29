package main

// v0.9.2: dois cliques num .ecgpack abrem o exame no programa
// (argumento), segunda abertura entrega para a instancia aberta e
// botao na Configuracao associa a extensao no HKCU.

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func resetPendingExam() {
	pendingExam.mu.Lock()
	pendingExam.seq = 0
	pendingExam.view = nil
	pendingExam.err = ""
	pendingExam.mu.Unlock()
}

func TestEcgpackArgPath(t *testing.T) {
	if got := ecgpackArgPath(nil); got != "" {
		t.Errorf("sem argumento: %q", got)
	}
	if got := ecgpackArgPath([]string{"--apply-latency", "COM2"}); got != "" {
		t.Errorf("argumento interno nao e exame: %q", got)
	}
	got := ecgpackArgPath([]string{`C:\Exames\Paciente_1_2026-12-28.ecgpack`})
	if !strings.HasSuffix(got, ".ecgpack") {
		t.Errorf("caminho clicado nao reconhecido: %q", got)
	}
	if got := ecgpackArgPath([]string{"exame.ECGPACK"}); got == "" {
		t.Error("extensao maiuscula deveria valer")
	}
}

func TestAbrirExamePeloArquivoValidoEInvalido(t *testing.T) {
	resetPendingExam()
	defer resetPendingExam()
	dir := t.TempDir()
	manifest := Manifest{Format: "ecgpack", SourceSystem: "wincardio-v5",
		Patient: Patient{Name: "Paciente Teste", Sex: "Feminino"},
		Records: []Record{{Index: 1, SamplingRateHz: 300}}}
	data := makeTestEcgpack(t, manifest, map[int]string{1: testSignalCSV(300)})
	good := filepath.Join(dir, "Paciente-Teste_1_2026-12-28.ecgpack")
	if err := os.WriteFile(good, data, 0600); err != nil {
		t.Fatal(err)
	}
	view, err := loadEcgpackPath(good)
	if err != nil {
		t.Fatalf("valido: %v", err)
	}
	if view.Patient.Name != "Paciente Teste" || len(view.Records) != 1 ||
		len(view.Records[0].Leads) != 12 {
		t.Fatalf("visualizacao incompleta: %+v", view.Patient)
	}

	bad := filepath.Join(dir, "quebrado.ecgpack")
	_ = os.WriteFile(bad, []byte("nao e zip"), 0600)
	if _, err := loadEcgpackPath(bad); err == nil {
		t.Error("invalido deveria dar erro claro")
	}
	if _, err := loadEcgpackPath(filepath.Join(dir, "sumiu.ecgpack")); err == nil {
		t.Error("inexistente deveria dar erro claro")
	}
	if _, err := loadEcgpackPath(filepath.Join(dir, "exame.pdf")); err == nil {
		t.Error("outra extensao deveria dar erro claro")
	}

	// fila para a tela: valido aparece uma vez pelo seq
	queuePendingExam(good)
	w := httptest.NewRecorder()
	handlePendingExam(w, httptest.NewRequest("GET", "/api/ecgpack/pending?since=0", nil))
	var resp struct {
		Seq  int          `json:"seq"`
		Exam *ecgpackView `json:"exam"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil || resp.Seq != 1 || resp.Exam == nil {
		t.Fatalf("pending valido: seq=%d exam=%v err=%v", resp.Seq, resp.Exam != nil, err)
	}
	w = httptest.NewRecorder()
	handlePendingExam(w, httptest.NewRequest("GET", "/api/ecgpack/pending?since=1", nil))
	if strings.Contains(w.Body.String(), `"exam"`) {
		t.Error("pending repetiu exame ja mostrado")
	}
	// invalido vira erro na fila, sem derrubar nada
	queuePendingExam(bad)
	w = httptest.NewRecorder()
	handlePendingExam(w, httptest.NewRequest("GET", "/api/ecgpack/pending?since=1", nil))
	if !strings.Contains(w.Body.String(), `"error"`) {
		t.Errorf("pending invalido sem erro: %s", w.Body.String())
	}
}

func TestInstanciaUnicaRecebeArquivo(t *testing.T) {
	resetPendingExam()
	defer resetPendingExam()
	dir := t.TempDir()
	manifest := Manifest{Format: "ecgpack", SourceSystem: "dynamis",
		Records: []Record{{Index: 1, SamplingRateHz: 1200}}}
	path := filepath.Join(dir, "exame.ecgpack")
	_ = os.WriteFile(path, makeTestEcgpack(t, manifest, map[int]string{1: testSignalCSV(600)}), 0600)

	shown := false
	registerShowWindow(func() bool { shown = true; return true })
	defer registerShowWindow(nil)
	body, _ := json.Marshal(map[string]string{"path": path})
	w := httptest.NewRecorder()
	handleOpenFile(w, httptest.NewRequest("POST", "/api/open-file", strings.NewReader(string(body))))
	if w.Code != 200 || !shown {
		t.Fatalf("open-file: codigo %d shown=%v corpo %s", w.Code, shown, w.Body.String())
	}
	pendingExam.mu.Lock()
	seq, view := pendingExam.seq, pendingExam.view
	pendingExam.mu.Unlock()
	if seq != 1 || view == nil || len(view.Records) != 1 {
		t.Fatalf("exame nao enfileirado para a tela: seq=%d", seq)
	}
}

func TestBotaoAssociacaoNaConfiguracao(t *testing.T) {
	b, err := os.ReadFile("ui.html")
	if err != nil {
		t.Fatal(err)
	}
	ui := string(b)
	for _, want := range []string{
		"Abrir arquivos .ecgpack com este programa",
		"associateEcgpack()",
		"/api/associate-ecgpack",
		"checkPendingExam",
		"/api/ecgpack/pending?since=",
	} {
		if !strings.Contains(ui, want) {
			t.Errorf("ui.html sem %q", want)
		}
	}
	// fora do Windows o erro e claro; no Windows grava HKCU
	if runtime.GOOS != "windows" {
		if err := associateEcgpack("ECGDesktop.exe"); err == nil {
			t.Error("fora do Windows deveria dar erro claro")
		}
	}
	if !strings.Contains(ui, "sem administrador") {
		t.Error("associacao sem orientacao na tela")
	}
}
