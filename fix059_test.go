package main

import (
	"os"
	"strings"
	"testing"
)

// v0.6.0: a impressao nao e mais a pagina no navegador (CSS
// @page paisagem nao foi respeitado: 3 folhas em retrato). O botao
// manda a folha desenhada para o programa gerar o PDF de 1 pagina
// paisagem e abre em nova aba; erro fecha a aba e avisa na tela,
// sem aba em branco e sem window.print().
func TestImpressaoViaPDFDoPrograma(t *testing.T) {
	b, err := os.ReadFile("ui.html")
	if err != nil {
		t.Fatal(err)
	}
	ui := string(b)
	for _, proibido := range []string{"window.print(", "#printArea", "@media print"} {
		if strings.Contains(ui, proibido) {
			t.Errorf("ui.html voltou a imprimir a pagina (%q)", proibido)
		}
	}
	for _, want := range []string{
		"sheetCanvasHasInk",
		"fetch('/api/print/pdf'",
		"image_png_base64:cv.toDataURL('image/png')",
		"window.open('','_blank')",
		"if(tab)tab.close()",
		"URL.createObjectURL(blob)",
	} {
		if !strings.Contains(ui, want) {
			t.Errorf("ui.html sem %q", want)
		}
	}
}

// v0.5.9: aviso de detectando/calibrando centralizado no meio da
// tela, sem bloquear cliques.
func TestAvisoAparelhoCentralizado(t *testing.T) {
	b, err := os.ReadFile("ui.html")
	if err != nil {
		t.Fatal(err)
	}
	ui := string(b)
	i := strings.Index(ui, "#deviceNotice{")
	if i < 0 {
		t.Fatal("sem #deviceNotice")
	}
	rule := ui[i:min(i+220, len(ui))]
	for _, want := range []string{"top:50%", "left:50%", "translate(-50%,-50%)", "pointer-events:none"} {
		if !strings.Contains(rule, want) {
			t.Errorf("aviso sem %q: %s", want, rule)
		}
	}
}
