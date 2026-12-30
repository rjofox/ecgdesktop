package main

// v0.9.1 (pedido adicional a partir do print da janela propria):
// tela principal esticada enquadrando a janela toda, sem coluna
// central estreita; grade ao vivo aproveitando largura e altura,
// redimensionando junto com a janela, sem distorcer a escala.

import (
	"os"
	"strings"
	"testing"
)

func TestTelaEnquadrandoJanelaToda091(t *testing.T) {
	b, err := os.ReadFile("ui.html")
	if err != nil {
		t.Fatal(err)
	}
	ui := string(b)

	if strings.Contains(ui, "max-width:1160px") {
		t.Error("coluna central estreita voltou (max-width:1160px)")
	}
	for _, want := range []string{
		// conteudo na largura toda, margens minimas
		"main{flex:1 1 auto;min-height:0;width:100%;max-width:none;margin:0;padding:10px;display:flex;flex-direction:column;gap:10px;overflow:hidden}",
		"main>.card:first-child{flex:1 1 auto;display:flex;flex-direction:column;min-height:0;overflow:hidden}",
		"#liveCanvas{flex:1 1 0;min-height:0;height:0;width:100%}",
		"display:flex;flex-direction:column;height:100vh",
		// canvas segue o tamanho real exibido (sem distorcer)
		"function fitCanvasToDisplay(cv)",
		"cv.clientWidth",
		"cv.clientHeight",
		"window.devicePixelRatio",
		"const cv=$('liveCanvas');fitCanvasToDisplay(cv);",
		"const cv=$('leadZoomCanvas');fitCanvasToDisplay(cv);",
		// faixa de ritmo proporcional, mesma geometria no clique
		"function liveRhythmHeight(cv)",
		"const rhythmH=fmt.rhythm?liveRhythmHeight(cv):0,gridH=cv.height-rhythmH,cols=fmt.cols,rows=fmt.rows;",
		"const rhythmH=fmt.rhythm?liveRhythmHeight(cv):0,gridH=cv.height-rhythmH;",
		// maximizar/restaurar redesenha na hora
		"window.addEventListener('resize',()=>{drawLive();drawLeadZoom();});",
		// derivacao ampliada tambem na largura toda
		"#leadZoomPanel{background:var(--bg);height:calc(100dvh - 36px);border-radius:14px;width:100%",
		"#leadZoomCanvas{width:100%;flex:1 1 auto;min-height:55dvh;height:auto",
		// escala coerente a 25 mm/s e 10 mm/mV, janela preenchendo a largura
		"livePxPerMm=Math.min(96/25.4*dpr,ch/30)*(P.zoom/100)",
		// FC destacada e cartao central continuam
		`id="heartRateBox"`,
		"#deviceNotice{position:fixed;top:50%;left:50%",
	} {
		if !strings.Contains(ui, want) {
			t.Errorf("ui.html sem %q", want)
		}
	}
}
