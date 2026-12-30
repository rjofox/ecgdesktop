package main

import (
	"os"
	"strings"
	"testing"
)

// v0.19.7: Teste de cabo sem o boneco de posicao do corpo.
// Teste de cabo opcional em Configuracao, junto ao modo
// basico. Habilitado: lateral Qualidade/cabo, sem FC lateral,
// Dispositivo/Parametros no rodape. Desabilitado: layout principal.
func TestTesteCabo194(t *testing.T) {
	if appVersion != "0.19.7" {
		t.Fatalf("appVersion=%s", appVersion)
	}
	js := string(layoutExatoJS)
	for _, want := range []string{
		"cable:false", "ecg-cable", "cable_test_enabled",
		"Cabo danificado", "Contato de eletrodos",
		"ecgFCPanel", "ecgDevicePanel", "ecgParamsPanel",
		"footer.appendChild(dev)", "side.appendChild(fcP)",
		"cfg_cable_test_enabled",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("layout_exato.js sem %q", want)
		}
	}
	for _, gone := range []string{"ecgBodyMap", "ecg-body", "Posição dos eletrodos"} {
		if strings.Contains(js, gone) {
			t.Errorf("layout_exato.js ainda tem boneco %q", gone)
		}
	}
	ui, _ := os.ReadFile("ui.html")
	for _, want := range []string{"cable_test_enabled", "Teste de cabo",
		"Habilitar o Teste de cabo"} {
		if !strings.Contains(string(ui), want) {
			t.Errorf("ui sem %q", want)
		}
	}
	web, _ := os.ReadFile("piloto.html")
	for _, want := range []string{"cfg_cable_test_enabled", "Teste de cabo",
		"cable_test_enabled:P.cable"} {
		if !strings.Contains(string(web), want) {
			t.Errorf("web sem %q", want)
		}
	}
	oldCfg, oldPath := cfg, configPath
	defer func() { cfg, configPath = oldCfg, oldPath }()
	configPath = ""
	on := true
	applyDisplayParams(&Config{CableTestEnabled: &on})
	if cfg.CableTestEnabled == nil || !*cfg.CableTestEnabled {
		t.Errorf("teste de cabo nao aplicado: %+v", cfg.CableTestEnabled)
	}
	applyDisplayParams(&Config{})
	if cfg.CableTestEnabled == nil || !*cfg.CableTestEnabled {
		t.Errorf("teste de cabo apagado sem pedido: %+v", cfg.CableTestEnabled)
	}
	off := false
	applyDisplayParams(&Config{CableTestEnabled: &off})
	if cfg.CableTestEnabled == nil || *cfg.CableTestEnabled {
		t.Errorf("teste de cabo nao desligado: %+v", cfg.CableTestEnabled)
	}
	// sem sinal: nao inventa cabo danificado
	q := signalQuality()
	if q["cable_status"] != "indisponivel" {
		t.Errorf("cable_status sem sinal = %v", q["cable_status"])
	}
}
