package main

import (
	"os"
	"strings"
	"testing"
)

// v0.10.4: clicar em Salvar configuracoes salva e volta
// automaticamente para a tela principal (executavel e web).
func TestSalvarConfiguracoesVolta104(t *testing.T) {
	if appVersion != "0.19.12" {
		t.Errorf("appVersion = %q, quer 0.19.12", appVersion)
	}
	ui, err := os.ReadFile("ui.html")
	if err != nil {
		t.Fatal(err)
	}
	uiHTML := string(ui)
	for _, want := range []string{
		`onclick="saveConfig(true)">Salvar configurações</button>`,
		"async function saveConfig(voltar){",
		"if(voltar)closeConfig();",
	} {
		if !strings.Contains(uiHTML, want) {
			t.Errorf("ui.html sem %q", want)
		}
	}
	// chamadas internas (filtros, testar API, reenviar) nao fecham
	if strings.Count(uiHTML, "saveConfig(true)") != 1 {
		t.Errorf("saveConfig(true) deve ser so o botao Salvar configuracoes")
	}

	web, err := os.ReadFile("piloto.html")
	if err != nil {
		t.Fatal(err)
	}
	webHTML := string(web)
	i := strings.Index(webHTML, "async function salvarConfiguracoes(){")
	if i < 0 {
		t.Fatal("piloto.html sem salvarConfiguracoes")
	}
	body := webHTML[i:]
	body = body[:strings.Index(body, "\nfunction closeConfig(){")]
	if !strings.Contains(body, "closeConfig();") {
		t.Errorf("salvarConfiguracoes da web nao volta para a tela principal")
	}
}
