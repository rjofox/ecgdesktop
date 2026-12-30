package main

import (
	"os"
	"strings"
	"testing"
)

// v0.9.8: rotulos D1..V6 e D2 ritmo solidos e firmes captando
// normal (desenhados depois da grade/tracado); solto desbotado.
func TestLiveRotuloSolido096(t *testing.T) {
	b, err := os.ReadFile("ui.html")
	if err != nil {
		t.Fatal(err)
	}
	ui := string(b)
	for _, want := range []string{
		"ctx.globalAlpha=saturated?0.65:1",
		"--bg:#0d5aa6",
		"#leadZoomPanel{background:var(--bg);height:calc(100dvh - 36px);",
		"min-height:55dvh",
		"requestAnimationFrame(drawLeadZoom)",
		"saturated?'#aa0000':((window.ecgThemeLight&&ecgThemeLight())?'#ffffff':'#073763')",
		"ctx.stroke();ctx.restore();drawLabel();",
		"if(vals.length<2){drawLabel();return;}",
	} {
		if !strings.Contains(ui, want) {
			t.Errorf("ui.html sem %q", want)
		}
	}
	if appVersion != "0.19.14" {
		t.Errorf("appVersion = %q, quer 0.19.14", appVersion)
	}
}
