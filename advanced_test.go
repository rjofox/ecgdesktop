package main

// v0.6.0: "Opcoes avancadas" — as secoes Exames recentes,
// Resultado e Exames salvos saem da tela principal e so aparecem
// na janela sobreposta, com as funcoes funcionando la dentro
// (importar recente/manual, ver resultado, baixar/abrir .ecgpack
// salvo). A confirmacao de exame salvo continua na tela principal.

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestOpcoesAvancadasEscondeSecoesDaTelaPrincipal(t *testing.T) {
	b, err := os.ReadFile("ui.html")
	if err != nil {
		t.Fatal(err)
	}
	ui := string(b)

	// v0.10.2: Opcoes avancadas e aba dentro de Configuracao,
	// fora da tela principal
	cfgBtn := strings.Index(ui, `onclick="openConfig()">Configuração</button>`)
	advBtn := strings.Index(ui, `onclick="showConfigTab('avancadas')">Opções avançadas</button>`)
	if cfgBtn < 0 || advBtn < 0 || advBtn < cfgBtn {
		t.Errorf("aba Opcoes avancadas fora da Configuracao (config=%d avancadas=%d)", cfgBtn, advBtn)
	}
	for _, aba := range []string{"Aparelho", "API do site", "Opções avançadas",
		"Diagnóstico", "Pastas e modo assistido"} {
		if !strings.Contains(ui, ">"+aba+"</button>") &&
			!strings.Contains(ui, ">"+aba+"</span></button>") {
			t.Errorf("aba %q sumiu da Configuracao", aba)
		}
	}

	// as 3 secoes dentro da aba, comecando escondida
	overlay := strings.Index(ui, `<div class="config-pane hidden" id="pane-avancadas">`)
	if overlay < 0 {
		t.Fatal("sem aba #pane-avancadas escondida")
	}
	for _, secao := range []string{
		"<h2>Exames recentes nas pastas configuradas</h2>",
		"<h2>Resultado</h2>",
		"<h2>Exames salvos (.ecgpack e .WXML)</h2>",
		`id="recent"`, `id="status"`, `id="preview"`, `id="packages"`,
		`onclick="uploadManual()"`, // importar manual continua la dentro
	} {
		i := strings.Index(ui, secao)
		if i < 0 {
			t.Errorf("secao sumiu da tela: %q", secao)
		} else if i < overlay {
			t.Errorf("secao %q continua na tela principal (antes do overlay)", secao)
		}
	}
	// funcoes de dentro da janela: baixar e abrir exame salvo
	for _, want := range []string{
		"function openAdvanced()",
		"function closeAdvanced()",
		"/api/dynamis/record/download?name=",
		"openSavedExam('+i+')",
		"api('/api/ecgpack/open-saved'",
		"closeAdvanced();closeSaveExam();",
	} {
		if !strings.Contains(ui, want) {
			t.Errorf("ui.html sem %q", want)
		}
	}
	// confirmacao de exame salvo continua na tela principal
	recStatus := strings.Index(ui, `id="recordStatus"`)
	if recStatus < 0 || recStatus > overlay {
		t.Error("#recordStatus (confirmacao de exame salvo) saiu da tela principal")
	}
	if !strings.Contains(ui, "const main=$('recordStatus')") {
		t.Error("confirmacao de exame salvo nao vai mais para a tela principal")
	}
}

// Abrir exame salvo da pasta (botao Abrir nas Opcoes avancadas):
// salva um .ecgpack de verdade na pasta e abre pelo nome.
func TestAbrirExameSalvoDaPasta(t *testing.T) {
	oldOut := cfg.OutputFolder
	cfg.OutputFolder = t.TempDir()
	defer func() { cfg.OutputFolder = oldOut }()

	rec := realV5Record(t)
	rec.capturedAt = time.Now()
	resp, err := saveExamPackage(Patient{Name: "Paciente Teste"}, []*pendingRecord{rec})
	if err != nil {
		t.Fatal(err)
	}
	name, _ := resp["package_name"].(string)
	if name == "" {
		t.Fatalf("sem package_name: %v", resp)
	}

	body, _ := json.Marshal(map[string]string{"name": name})
	req := httptest.NewRequest("POST", "/api/ecgpack/open-saved", bytes.NewReader(body))
	w := httptest.NewRecorder()
	handleOpenSavedEcgpack(w, req)
	if w.Code != 200 {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	var j struct {
		Exam struct {
			Patient struct {
				Name string `json:"name"`
			} `json:"patient"`
			Records []struct {
				SamplesPerLead int `json:"samples_per_lead"`
			} `json:"records"`
		} `json:"exam"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &j); err != nil {
		t.Fatal(err)
	}
	if j.Exam.Patient.Name != "Paciente Teste" || len(j.Exam.Records) != 1 ||
		j.Exam.Records[0].SamplesPerLead != 3000 {
		t.Errorf("exame aberto inesperado: %+v", j.Exam)
	}

	// nome com caminho nao sai da pasta de exames
	for _, mau := range []string{"../segredo.ecgpack", "nao-existe.ecgpack", "arquivo.txt", ""} {
		body, _ := json.Marshal(map[string]string{"name": mau})
		req := httptest.NewRequest("POST", "/api/ecgpack/open-saved", bytes.NewReader(body))
		w := httptest.NewRecorder()
		handleOpenSavedEcgpack(w, req)
		if w.Code == 200 {
			t.Errorf("nome %q abriu, nao devia", mau)
		}
		var e map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &e); err != nil || e["error"] == "" {
			t.Errorf("nome %q sem erro em portugues: %s", mau, w.Body.String())
		}
	}
}
