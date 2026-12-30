package main

import (
	"os"
	"strings"
	"testing"
)

// v0.19.7: modo basico em Configuracao (executavel e web):
// esconde painel lateral e rodape de medidas/filtros e o
// tracado cobre toda a area. Desligado por padrao, persistido.
func TestModoBasico193(t *testing.T) {
	if appVersion != "0.19.8" {
		t.Fatalf("appVersion=%s", appVersion)
	}
	js := string(layoutExatoJS)
	for _, want := range []string{
		"basic:false", "ecg-basic", "basic_mode_enabled",
		"#ecgShell.ecg-basic .ecg-side,#ecgShell.ecg-basic .ecg-footer{display:none!important}",
		"#ecgShell.ecg-basic .ecg-content{grid-template-columns:minmax(0,1fr)}",
		"basic_mode_enabled", "cfg_basic_mode_enabled",
		"ecg-basic-fc", "ecgFCBasic", "Frequência cardíaca",
		"#ecgShell.ecg-basic .ecg-basic-fc{display:flex",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("layout_exato.js sem %q", want)
		}
	}
	ui, _ := os.ReadFile("ui.html")
	for _, want := range []string{"basic_mode_enabled", "Modo básico",
		"Habilitar o modo básico"} {
		if !strings.Contains(string(ui), want) {
			t.Errorf("ui sem %q", want)
		}
	}
	web, _ := os.ReadFile("piloto.html")
	for _, want := range []string{"cfg_basic_mode_enabled", "Modo básico",
		"Habilitar o modo básico", "basic_mode_enabled:P.basic"} {
		if !strings.Contains(string(web), want) {
			t.Errorf("web sem %q", want)
		}
	}
	// persistencia: aplicar parametros da web grava o modo basico
	oldCfg, oldPath := cfg, configPath
	defer func() { cfg, configPath = oldCfg, oldPath }()
	configPath = ""
	on := true
	applyDisplayParams(&Config{BasicModeEnabled: &on})
	if cfg.BasicModeEnabled == nil || !*cfg.BasicModeEnabled {
		t.Errorf("modo basico nao aplicado: %+v", cfg.BasicModeEnabled)
	}
	// sem o campo, nao mexe no que estava salvo
	applyDisplayParams(&Config{})
	if cfg.BasicModeEnabled == nil || !*cfg.BasicModeEnabled {
		t.Errorf("modo basico apagado sem pedido: %+v", cfg.BasicModeEnabled)
	}
	off := false
	applyDisplayParams(&Config{BasicModeEnabled: &off})
	if cfg.BasicModeEnabled == nil || *cfg.BasicModeEnabled {
		t.Errorf("modo basico nao desligado: %+v", cfg.BasicModeEnabled)
	}
}
