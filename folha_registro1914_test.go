package main

// v0.19.14: folha do registro antes de enviar/imprimir. O
// servidor reduz as amostras exibidas para ~300 Hz
// (view_rate_hz); a folha usava sampling_rate_hz (1200 no
// Dynamis) e o tracado ocupava so 1/4 da largura da celula,
// com o resto vazio. Agora usa a taxa exibida e o terco do
// registro preenche a celula a 25 mm/s.

import (
	"os"
	"strings"
	"testing"
)

func TestFolhaRegistroPreencheCelula1914(t *testing.T) {
	if appVersion != "0.19.14" {
		t.Fatalf("appVersion=%s", appVersion)
	}
	ui, err := os.ReadFile("ui.html")
	if err != nil {
		t.Fatal(err)
	}
	s := string(ui)
	// folha de Salvar exame, derivacao ampliada salva e filtro
	// do exame registrado: sempre a taxa das amostras exibidas
	for _, quer := range []string{
		"const rate=view.view_rate_hz||view.sampling_rate_hz||300;",
		"const rate=rec.view_rate_hz||rec.sampling_rate_hz||300;",
		"filterSavedLead(rec.leads[name]||[],rec.view_rate_hz||rec.sampling_rate_hz,",
	} {
		if !strings.Contains(s, quer) {
			t.Errorf("ui.html sem %q", quer)
		}
	}
	for _, nao := range []string{
		"view.sampling_rate_hz||view.view_rate_hz",
		"rec.sampling_rate_hz||rec.view_rate_hz",
	} {
		if strings.Contains(s, nao) {
			t.Errorf("ui.html voltou a taxa bruta antes da exibida: %q", nao)
		}
	}
	// geometria: celula de 1000 px (3000/3), terco de 10 s a
	// 25 mm/s com pxPerMm=3000/258 ocupa ~969 px da celula
	pxPerMm := 3000.0 / 258
	largura := (10.0 / 3) * 25 * pxPerMm
	if largura < 950 || largura > 1000 {
		t.Errorf("terco do registro ocupa %.0f px da celula de 1000", largura)
	}
}
