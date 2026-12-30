package main

import (
	"os"
	"strings"
	"testing"
)

// v0.9.5: a leitura ao vivo preenche a largura toda e rola da
// esquerda para a direita (antes, com 5 s fixos e px/mm limitado
// pela altura, o traçado ocupava só um trecho à direita). Sem
// barra superior azul nem botão Fechar programa: fecha só pela
// janela, com confirmação se gravando/registro não salvo.
func TestLiveRolaPreenchendoLargura095(t *testing.T) {
	b, err := os.ReadFile("ui.html")
	if err != nil {
		t.Fatal(err)
	}
	ui := string(b)
	for _, nao := range []string{
		"<header>", "closeProgram", "Fechar programa", "Captura direta — tela ao vivo",
		"ox+w-(vals.length-1-i)", "w-(vals.length-1-i)",
		"pxPerMm=Math.min(w/(secs*25),h/60)",
	} {
		if strings.Contains(ui, nao) {
			t.Errorf("ui.html ainda tem %q", nao)
		}
	}
	for _, want := range []string{
		"liveBufferSecs=30",
		"const maxPts=liveBufferSecs*liveRate;",
		"const livePxPerMm=Math.min(96/25.4*dpr,ch/30)*(P.zoom/100);",
		"const secsVisible=w/(P.speed*livePxPerMm);",
		"i/liveRate*P.speed*pxPerMm; // rolando, encostado a direita",
		"const pxPerMm=h/60;",
		"const secsVisible=w/(25*pxPerMm); // janela que preenche a largura toda",
		"const x=Math.max(0,w-vals.length/liveRate*25*pxPerMm)+i/liveRate*25*pxPerMm; // rolando, encostado a direita",
		"function liveRhythmHeight(cv){return Math.round(cv.height/7);}",
		"Filtro 60Hz", "Filtro Muscular",
		`<h2>Exame Eletrocardiograma — <span id="examState">Parado</span></h2>`,
		"$('examState').textContent=(state==='rodando'||state==='conectando')?'Em Execução':'Parado';",
		"ctx.strokeStyle=(window.ecgThemeLight&&ecgThemeLight())?'#111':'#fff';ctx.lineWidth=1.4",
		// fechar a aba/janela do navegador pede confirmacao se
		// gravando ou com registro nao salvo
		"if(pendingRecords.length||capturingNow){ev.preventDefault();ev.returnValue='';}",
		// Novo Exame: parado inicia a leitura; ja lendo, so cadastro
		"if(liveState!=='rodando'&&liveState!=='conectando')liveStart();",
	} {
		if !strings.Contains(ui, want) {
			t.Errorf("ui.html sem %q", want)
		}
	}
	// Geometria do print (celula ~935x110 CSS, dpr 1): janela de
	// ~10 s preenchendo a largura, nao 5 s num trecho a direita.
	pxPerMm := 110.0 / 30
	if 96.0/25.4 < pxPerMm {
		pxPerMm = 96.0 / 25.4
	}
	secs := 935 / (25 * pxPerMm)
	if secs < 9 || secs > 11 {
		t.Errorf("janela da celula %.1f s, quer ~10 s preenchendo a largura", secs)
	}
	if ritmo := 1870 / (25 * pxPerMm); ritmo > 30 {
		t.Errorf("janela do ritmo %.1f s passa do buffer de 30 s", ritmo)
	}
}
