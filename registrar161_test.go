package main

import (
	"os"
	"strings"
	"testing"
)

// v0.19.0: a funcao de capturar o tracado chama-se Registrar
// (antes Gravar), no desktop e na web, com atalho Ctrl+R.
func TestRegistrar161(t *testing.T) {
	if appVersion != "0.19.7" {
		t.Fatalf("appVersion=%s", appVersion)
	}
	for _, f := range []string{"ui.html", "piloto.html", "layout_exato.js", "manual-enfermeiro.html"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		for _, want := range []string{"Registrar", "Ctrl+R"} {
			if !strings.Contains(s, want) {
				t.Errorf("%s sem %q", f, want)
			}
		}
		for _, bad := range []string{">Gravar</button>", "'Gravar')", "Gravar registro", "Gravar exame", "Ctrl+G"} {
			if strings.Contains(s, bad) {
				t.Errorf("%s ainda tem %q", f, bad)
			}
		}
	}
	js := string(layoutExatoJS)
	for _, want := range []string{"Registrar traçado (10 s)", "Registrar traçado (10 s) e enviar", "Pronto para registrar"} {
		if !strings.Contains(js, want) {
			t.Errorf("layout_exato.js sem %q", want)
		}
	}
	// atalho novo funciona e o antigo continua como alias
	for _, f := range []string{"ui.html", "piloto.html"} {
		b, _ := os.ReadFile(f)
		if !strings.Contains(string(b), "k==='r'||k==='g'") && !strings.Contains(string(b), `k==="r"||k==="g"`) {
			t.Errorf("%s sem handler Ctrl+R/Ctrl+G", f)
		}
	}
}
