package main

import (
	"strings"
	"testing"
)

// v0.19.14: ajuste fino so da barra inferior do Teste de cabo:
// grupos estreitos na horizontal, centrados na vertical, mesma
// altura do modo padrao, sem FC duplicada no rodape, aviso de
// registro sem sobrepor a barra, Parametros/Velocidade corretos
// e estado so "Pronto".
func TestBarraTesteCabo1911(t *testing.T) {
	if appVersion != "0.19.14" {
		t.Fatalf("appVersion=%s", appVersion)
	}
	js := string(layoutExatoJS)
	for _, want := range []string{
		"#ecgShell.ecg-cable .ecg-footer{height:80px;min-height:80px;max-height:80px",
		"#ecgShell.ecg-cable .ecg-footer .fcbox{display:none}",
		"#ecgShell.ecg-cable .ecg-measure{min-width:36px;padding:2px 4px;flex:0 0 auto;align-self:center}",
		"#ecgShell.ecg-cable #ecgParamsPanel select{min-width:0;width:92px",
		"rs.style.bottom=cableOn?'124px':'118px'",
		"<h3>Parâmetros</h3>",
		"<label>Velocidade: <select id=\"ecgParamSpeed\">",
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
