package main

import (
	"strings"
	"testing"
)

// v0.19.12: barra inferior do Teste de cabo com a mesma dimensao
// (altura) da barra do modo normal, Dispositivo/Parametros
// deitados na horizontal, luz verde alinhada com o texto e o
// estado renomeado para so "Pronto".
func TestBarraTesteCabo1910(t *testing.T) {
	if appVersion != "0.19.12" {
		t.Fatalf("appVersion=%s", appVersion)
	}
	js := string(layoutExatoJS)
	for _, want := range []string{
		"min-height:80px;box-sizing:border-box",
		"#ecgShell.ecg-cable .ecg-footer{height:80px;min-height:80px;max-height:80px",
		"overflow-x:auto;overflow-y:hidden",
		"#ecgShell.ecg-cable #ecgDevicePanel{display:grid",
		"grid-template-columns:auto max-content max-content",
		"#ecgShell.ecg-cable #ecgParamsPanel{display:flex;align-items:center",
		"#ecgShell.ecg-cable #ecgParamsPanel label{flex-direction:column",
		".ecg-ready .ecg-dot{flex:0 0 auto;margin:0;vertical-align:middle}",
		"readyNow?'Pronto':",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("layout_exato.js sem %q", want)
		}
	}
	if strings.Contains(js, "Pronto para registrar") {
		t.Errorf("layout_exato.js ainda tem Pronto para registrar")
	}
}
