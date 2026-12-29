package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestEletrodoSoltoPorNome(t *testing.T) {
	if got := looseMessage([]string{"V3"}); got != "Confira o eletrodo V3 (solto ou sem contato)" {
		t.Errorf("V3: %q", got)
	}
	got := looseMessage([]string{"DII", "aVF"})
	if !strings.Contains(got, "BD (braço direito)") || !strings.Contains(got, "PE (perna esquerda)") {
		t.Errorf("membros: %q", got)
	}
	if looseMessage(nil) != "" {
		t.Error("sem solto deveria ser vazio")
	}
	ui, _ := os.ReadFile("ui.html")
	piloto, _ := os.ReadFile("piloto.html")
	if !strings.Contains(string(ui), "st.loose_message") ||
		!strings.Contains(string(piloto), "s.loose_message") {
		t.Error("telas nao usam loose_message")
	}
}

func TestBuscaExamesPacienteData(t *testing.T) {
	if !examMatchesQuery("Maria-Silva_1_2026-12-29.ecgpack", "29/12/2026 10:00:00", "maria") {
		t.Error("nome nao casou")
	}
	if !examMatchesQuery("Maria-Silva_1_2026-12-29.ecgpack", "29/12/2026 10:00:00", "29/12/2026") {
		t.Error("data nao casou")
	}
	if examMatchesQuery("Maria-Silva_1_2026-12-29.ecgpack", "29/12/2026 10:00:00", "joao") {
		t.Error("casou quem nao devia")
	}
	ui, _ := os.ReadFile("ui.html")
	if !strings.Contains(string(ui), "recentSearch") || !strings.Contains(string(ui), "packageSearch") {
		t.Error("busca nao esta na tela do executavel")
	}
}

func TestAvisoVersaoNova(t *testing.T) {
	if !versionNewer("0.12.0", "0.11.0") || versionNewer("0.11.0", "0.11.0") ||
		versionNewer("0.10.9", "0.11.0") {
		t.Error("comparacao de versao errada")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"tag_name":"v99.0.0","html_url":"https://example.invalid/r"}`))
	}))
	defer srv.Close()
	info := checkUpdate(srv.Client(), srv.URL)
	if !info.Available || info.Latest != "99.0.0" {
		t.Errorf("update: %+v", info)
	}
}

func TestCalibracaoDynamisMedicao(t *testing.T) {
	vals := make([]float64, 1000)
	for i := range vals {
		vals[i] = float64(i%200) - 100 // triangular -100..99
	}
	pp := robustPeakToPeak(vals)
	if pp < 190 || pp > 200 {
		t.Errorf("pico a pico = %.1f", pp)
	}
	if _, err := os.Stat("docs/06-calibracao-comparacao-pc-limpo.md"); err != nil {
		t.Error("roteiro docs/06 ausente")
	}
	if _, err := os.Stat("Instalar-ECG-Desktop.bat"); err != nil {
		t.Error("instalador ausente")
	}
}
