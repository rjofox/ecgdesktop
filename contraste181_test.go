package main

import (
	"strings"
	"testing"
)

// v0.19.0: o tema escuro trocou o texto para branco e botoes
// secundarios/campos claros antigos ficaram com texto branco em
// fundo claro (Cancelar, Voltar, Imprimir tracado e os dados do
// paciente em Salvar exame invisiveis). Este teste trava as
// regras de contraste em todas as janelas.
func TestContraste181(t *testing.T) {
	if appVersion != "0.19.12" {
		t.Errorf("appVersion = %q, quer 0.19.12", appVersion)
	}
	ui := string(uiHTML)
	for _, trecho := range []string{
		"button.secondary{background:linear-gradient(180deg,#124f84,#09345f);color:#fff",
		".exam-patient .field{background:#041e3d",
		".exam-patient .field strong{color:#fff}",
		"#advancedPanel,#diagPanel,#confirmPanel{",
		"#updateBanner{color:#664d03!important}",
		"#heartRateBox.empty{background:rgba(3,24,49,.65)}",
		"color-scheme:dark",
		"input::placeholder,textarea::placeholder{color:#8fb0d1",
	} {
		if !strings.Contains(ui, trecho) {
			t.Errorf("ui.html sem regra de contraste %q", trecho)
		}
	}
	// botoes relatados continuam existindo com a classe corrigida
	for _, trecho := range []string{
		`class="secondary" onclick="closePatient()">Cancelar</button>`,
		`class="secondary" onclick="closeSaveExam()">Voltar</button>`,
		`class="secondary" onclick="printSaveSheet()">Imprimir traçado</button>`,
	} {
		if !strings.Contains(ui, trecho) {
			t.Errorf("ui.html sem botao %q", trecho)
		}
	}
	piloto := string(pilotoHTML)
	for _, trecho := range []string{
		"#updateBanner{color:#664d03!important}",
		".badge.queue,.badge.done,.badge.rec{color:#102a43}",
		".piloto{color:#231a00}",
		"color-scheme:dark",
	} {
		if !strings.Contains(piloto, trecho) {
			t.Errorf("piloto.html sem regra de contraste %q", trecho)
		}
	}
	gestao := string(gestaoHTML)
	for _, trecho := range []string{
		"color-scheme:dark",
		"input::placeholder,textarea::placeholder{color:#8fb0d1",
		"button.sec,nav.tabs button{color:#fff",
	} {
		if !strings.Contains(gestao, trecho) {
			t.Errorf("gestao.html sem regra de contraste %q", trecho)
		}
	}
}
