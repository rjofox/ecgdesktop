package main

// v0.10.9: .WXML (e .FWC) suspensos. A investigacao concluiu
// que o .WXML gerado nao abre no WinCardio original por falta
// da assinatura Security; a opcao saiu da Configuracao do
// executavel e da web e exame novo sai so em .ecgpack.
// Nenhuma assinatura e inventada/copiada.

import (
	"strings"
	"testing"
	"time"
)

func TestWXMLNotice105UI(t *testing.T) {
	if appVersion != "0.19.11" {
		t.Errorf("appVersion = %q, quer 0.19.11", appVersion)
	}
	for nome, html := range map[string]string{
		"ui.html":     string(uiHTML),
		"piloto.html": string(pilotoHTML),
	} {
		for _, nao := range []string{
			`id="tab-formato"`, `id="pane-formato"`,
			`value="wxml"`, `value="ambos"`,
			`value="fwc"`, `value="ambos_fwc"`,
			"A opção .WXML continua disponível",
		} {
			if strings.Contains(html, nao) {
				t.Errorf("%s ainda oferece formato suspenso %q", nome, nao)
			}
		}
	}
	// nenhuma assinatura inventada/copiada no arquivo gerado
	rec := wxmlTestRecord(deviceWinCardioV6, 600, 6000, 200)
	data, err := buildWXMLExam(Patient{Name: "Teste"}, []*pendingRecord{rec}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "Security=") {
		t.Errorf("Security nao deve ser inventado nem copiado")
	}
	// RR vazio dentro de Exame, por completude estrutural
	// (original Rev 2); sem prometer que resolve o bloqueio
	s := string(data)
	iExame := strings.Index(s, "<Exame ")
	iRR := strings.Index(s, `<RR Formato="csv"></RR>`)
	iFim := strings.Index(s, "</Exame>")
	if iRR < 0 || iExame < 0 || iFim < 0 || !(iExame < iRR && iRR < iFim) {
		t.Errorf("RR vazio fora de Exame ou ausente: exame=%d rr=%d fim=%d", iExame, iRR, iFim)
	}
}
