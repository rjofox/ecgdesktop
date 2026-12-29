package main

// v0.10.6: conclusao da investigacao WXML. O .WXML corrigido
// foi testado no WinCardio original e deu o mesmo erro
// Null/String; unica diferenca estrutural vs WXML real 1.4 e o
// atributo Security ausente. Aviso claro na tela (executavel e
// web, Configuracao -> Formato do exame): abre so no nosso
// leitor/programa, WinCardio original recusa, recomendado
// .ecgpack (padrao). Opcao .WXML continua disponivel e nenhuma
// assinatura e inventada/copiada.

import (
	"strings"
	"testing"
	"time"
)

func TestWXMLNotice105UI(t *testing.T) {
	if appVersion != "0.10.7" {
		t.Errorf("appVersion = %q, quer 0.10.7", appVersion)
	}
	for nome, html := range map[string]string{
		"ui.html":     string(uiHTML),
		"piloto.html": string(pilotoHTML),
	} {
		for _, want := range []string{
			"Aviso importante (confirmado em teste)",
			".WXML gerado aqui abre só no nosso leitor/programa",
			"WinCardio original recusa",
			"Could not convert variant of type (Null) into type (String)",
			"assinatura",
			"Security",
			"não inventamos nem copiamos assinatura",
			"recomendado é o .ecgpack (padrão)",
			"A opção .WXML continua disponível",
			`value="wxml"`,
			`value="ambos"`,
			`value="ecgpack"`,
		} {
			if !strings.Contains(html, want) {
				t.Errorf("%s sem aviso WXML %q", nome, want)
			}
		}
		for _, nao := range []string{
			"ainda precisa ser testado",
			"ainda a testar",
		} {
			if strings.Contains(html, nao) {
				t.Errorf("%s ainda afirma texto antigo %q", nome, nao)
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
