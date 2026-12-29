package main

import (
	"os"
	"strings"
	"testing"
)

func TestLayout150(t *testing.T) {
	if appVersion != "0.15.0" {
		t.Fatalf("appVersion=%s", appVersion)
	}
	for _, f := range []string{"ui.html", "piloto.html"} {
		b, _ := os.ReadFile(f)
		s := string(b)
		for _, want := range []string{"#073763", "cols=4,rows=3", "Qualidade do Sinal", "Manual"} {
			if !strings.Contains(s, want) {
				t.Errorf("%s sem %q", f, want)
			}
		}
	}
	web, _ := os.ReadFile("piloto.html")
	for _, want := range []string{"web igual ao desktop da imagem", "grid-template-columns:minmax(0,1fr) 292px", "#btn-record::before"} {
		if !strings.Contains(string(web), want) {
			t.Errorf("web sem %q", want)
		}
	}
	ui, _ := os.ReadFile("ui.html")
	for _, want := range []string{"grid-template-columns:minmax(0,1fr) 292px", "#liveCapture::before", "Formato 4×3 + D2 Ritmo"} {
		if !strings.Contains(string(ui), want) {
			t.Errorf("ui sem %q", want)
		}
	}
}
