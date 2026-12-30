package main

import (
	"os"
	"strings"
	"testing"
)

// v0.8.1: ajuste de tela pedido a partir do print da v0.8.0 —
// sem o paragrafo explicativo abaixo de "Aparelho: ..." e com a
// FC destacada ao lado de "Opcoes avancadas", na mesma linha de
// botoes, mostrando "-- bpm" sem leitura valida.
func TestTela081SemParagrafoEComFCDestacada(t *testing.T) {
	b, err := os.ReadFile("ui.html")
	if err != nil {
		t.Fatal(err)
	}
	ui := string(b)

	if strings.Contains(ui, "Ao abrir o programa, a leitura do aparelho escolhido") {
		t.Error("paragrafo explicativo voltou para a tela ao vivo")
	}
	// aparelho e botoes continuam vizinhos, sem buraco no meio
	dev := strings.Index(ui, `id="deviceStatus"`)
	bar := strings.Index(ui, `<div class="livebar">`)
	if dev < 0 || bar < 0 || bar < dev || bar-dev > 300 {
		t.Errorf("livebar longe do deviceStatus (device=%d livebar=%d)", dev, bar)
	}

	// FC dentro da livebar; Opcoes avancadas virou aba da
	// Configuracao (v0.10.2), fora da tela principal
	fc := strings.Index(ui, `id="heartRateBox"`)
	barEnd := strings.Index(ui[bar:], "</div>") + bar
	if fc < 0 || fc < bar || fc > barEnd {
		t.Errorf("FC fora da livebar (fc=%d fimLivebar=%d)", fc, barEnd)
	}
	if strings.Contains(ui[bar:barEnd], "Opções avançadas") {
		t.Error("Opcoes avancadas voltou para a tela principal")
	}
	for _, want := range []string{
		`<span class="heart-rate-label">FC</span>`,
		`<span id="heartRateValue">--</span>`,
		`<span class="heart-rate-unit">bpm</span>`,
		"#heartRateValue{font-size:30px",
		"flex-wrap:wrap", // janela estreita: quebra sem sobrepor
		"function updateHeartRate(st)",
		"st.state==='rodando'&&st.ready",
		"st.heart_rate>0",
		"hr?String(hr):'--'",
		"updateHeartRate(st);",
		"updateHeartRate(null);",
	} {
		if !strings.Contains(ui, want) {
			t.Errorf("ui.html sem %q", want)
		}
	}
	if appVersion != "0.19.11" {
		t.Errorf("appVersion = %q, quer 0.19.11", appVersion)
	}
}

// v0.8.1 (pedido adicional): clicar numa derivacao da tela ao vivo
// abre janela sobreposta grande com ela ampliada e ao vivo, igual
// ao visualizador WinCardio; fecha com Voltar, clique fora ou Esc,
// sem interromper leitura/gravacao e sem abrir sozinha ao carregar.
func TestDerivacaoAmpliadaAoVivo081(t *testing.T) {
	b, err := os.ReadFile("ui.html")
	if err != nil {
		t.Fatal(err)
	}
	ui := string(b)

	// janela comeca escondida (nao abre sozinha ao carregar)
	if !strings.Contains(ui, `<div id="leadZoomOverlay" class="hidden"`) {
		t.Error("janela da derivacao ampliada nao comeca escondida")
	}
	for _, want := range []string{
		`id="leadZoomTitle"`,
		`id="leadZoomCanvas"`,
		`onclick="closeLeadZoom()">Voltar</button>`,
		`title="Clique numa derivação para ver maior"`,
		"cursor:zoom-in",
		"function openLeadZoom(name,secs)",
		"function closeLeadZoom()",
		"function drawLeadZoom()",
		"function liveLeadAt(clientX,clientY)",
		"$('liveCanvas').addEventListener('click'",
		"if(fmt.rhythm&&y>=gridH)return {name:'D2',secs:liveRhythmSecs};", // DII de ritmo clicavel
		"ev.target===$('leadZoomOverlay'))closeLeadZoom();",               // clique fora fecha
		"ev.key==='Escape'",                                               // Esc fecha
		"drawLeadZoom(); // derivacao ampliada acompanha ao vivo",
	} {
		if !strings.Contains(ui, want) {
			t.Errorf("ui.html sem %q", want)
		}
	}
	// fechar so esconde: nada de parar a captura na funcao de fechar
	i := strings.Index(ui, "function closeLeadZoom(){")
	j := strings.Index(ui[i:], "\n}")
	if i < 0 || j < 0 {
		t.Fatal("closeLeadZoom nao encontrada")
	}
	fechar := ui[i : i+j]
	if strings.Contains(fechar, "api(") || strings.Contains(fechar, "liveStop") {
		t.Errorf("closeLeadZoom mexe na captura: %s", fechar)
	}
}
