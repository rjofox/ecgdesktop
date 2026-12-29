package main

// v0.9.2: ajuste automatico a resolucao/escala. Em outra CPU a tela
// esticou na largura mas estourou na altura (derivacoes de baixo
// cortadas, precisando rolar). A tela principal agora cabe inteira
// na janela: grade com a altura restante, sem altura minima do
// canvas, e compactacao em janela baixa.

import (
	"os"
	"strings"
	"testing"
)

func TestAjusteAutomaticoAltura092(t *testing.T) {
	b, err := os.ReadFile("ui.html")
	if err != nil {
		t.Fatal(err)
	}
	ui := string(b)

	for _, nao := range []string{
		"min-height:340px", // altura minima que estourava a janela
		"flex:1 0 auto;display:flex;flex-direction:column;min-height:0}\n  #liveCanvas",
		"const rhythmH=110", // ritmo fixo, fora da geometria do clique
	} {
		if strings.Contains(ui, nao) {
			t.Errorf("ui.html ainda tem %q", nao)
		}
	}
	for _, want := range []string{
		"height:100dvh;overflow:hidden",
		"main{flex:1 1 auto;min-height:0;width:100%;max-width:none;margin:0;padding:10px;display:flex;flex-direction:column;gap:10px;overflow:hidden}",
		"main>.card:first-child{flex:1 1 auto;display:flex;flex-direction:column;min-height:0;overflow:hidden}",
		"#liveCanvas{flex:1 1 0;min-height:0;height:0;width:100%}",
		"@media (max-height:900px)",
		"@media (max-height:700px)",
		"header p{display:none}",
		"#demoBanner{flex:0 0 auto}",
		"main.exam-open{overflow-y:auto}",
		"document.querySelector('main').classList.add('exam-open')",
		"document.querySelector('main').classList.remove('exam-open')",
		"function liveRhythmHeight(cv){return Math.max(44,Math.min(110,Math.round(cv.height*0.145)));}",
		"max-height:calc(100dvh - 48px);overflow:auto",
		"#leadZoomCanvas{width:100%;flex:1 1 0;min-height:0;height:0",
		`id="heartRateBox"`,
		"#deviceNotice{position:fixed;top:50%;left:50%",
	} {
		if !strings.Contains(ui, want) {
			t.Errorf("ui.html sem %q", want)
		}
	}

	// Orcamento de altura simulado (CSS px, ja com escala do
	// Windows aplicada): cabecalho + faixa demo + textos/botoes do
	// cartao, com a compactacao de cada faixa. A grade precisa
	// sobrar positiva e com as 6 linhas + ritmo cabendo nela.
	casos := []struct {
		janela string
		altura int
		chrome int // tudo fora do canvas, compactado
	}{
		{"1366x768 escala 150%", 512, 205},
		{"1366x768 escala 125%", 614, 225},
		{"1366x768", 768, 245},
		{"1600x900", 900, 250},
		{"1920x1080", 1080, 285},
		{"janela 700", 700, 235},
		{"janela 860", 860, 250},
	}
	for _, c := range casos {
		grade := c.altura - c.chrome
		if grade <= 0 {
			t.Errorf("%s: grade sem altura (%d)", c.janela, grade)
			continue
		}
		ritmo := grade * 145 / 1000
		if ritmo < 44 {
			ritmo = 44
		}
		if ritmo > 110 {
			ritmo = 110
		}
		linha := (grade - ritmo) / 6
		if linha < 30 {
			t.Errorf("%s: linha de derivacao baixa demais (%d px)", c.janela, linha)
		}
	}
}
