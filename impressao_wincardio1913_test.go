package main

// v0.19.14: impressao estilo WinCardio. A folha vai com escala
// fisica fixa no papel (258 mm de largura), grade pontilhada de
// 1 mm, rotulo simples sem caixa e um terco sequencial do
// registro por coluna, para 25 mm/s e 10 mm/mV valerem impressos.

import (
	"os"
	"strings"
	"testing"
)

func TestImpressaoEstiloWinCardio1913(t *testing.T) {
	if appVersion != "0.19.14" {
		t.Fatalf("appVersion=%s", appVersion)
	}
	ui, err := os.ReadFile("ui.html")
	if err != nil {
		t.Fatal(err)
	}
	piloto, err := os.ReadFile("piloto.html")
	if err != nil {
		t.Fatal(err)
	}
	for nome, conteudo := range map[string]string{"ui.html": string(ui), "piloto.html": string(piloto)} {
		for _, quer := range []string{
			`width="3000" height="2080"`,
			"pxPerMm=cv.width/258",
			"Math.floor(c*all.length/cols)",
			"ctx.lineWidth=2.3",
		} {
			if nome == "piloto.html" {
				quer = strings.Replace(quer, "cv.width", "W", 1)
				quer = strings.Replace(quer, "c*all.length/cols", "col*all.length/3", 1)
			}
			if !strings.Contains(conteudo, quer) {
				t.Errorf("%s sem %q", nome, quer)
			}
		}
	}
	// rotulo simples, sem caixa azul atras
	if strings.Contains(string(ui), "fillRect(ox+4,oy+4,calibrated?52:118,20)") {
		t.Error("ui.html voltou a caixa do rotulo na folha")
	}
	if !strings.Contains(string(ui), "sheetLabels[name]+(calibrated?'  10'") {
		t.Error("ui.html sem rotulo estilo WinCardio (DI  10)")
	}
	pdf, err := os.ReadFile("print_pdf.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, quer := range []string{"const sheetMMW = 258.0", "drawW := sheetMMW * 72 / 25.4"} {
		if !strings.Contains(string(pdf), quer) {
			t.Errorf("print_pdf.go sem %q", quer)
		}
	}
}
