package main

import (
	"strings"
	"testing"
)

// v0.19.1: topo mostra Unidade (nao "Medico nao configurado"),
// tracado salvo abre so com filtro 60Hz (muscular desativado),
// clique numa derivacao amplia ao vivo (passando) e no salvo, e
// Configuracao lista/escolhe/testa a impressora do tracado.
func TestUnidadeFiltroZoomImpressora191(t *testing.T) {
	if appVersion != "0.19.12" {
		t.Fatalf("appVersion=%s", appVersion)
	}
	layout := string(layoutExatoJS)
	for _, trecho := range []string{
		`id="ecgUnitName">Unidade não configurada`,
		"'Unidade: '+unit",
	} {
		if !strings.Contains(layout, trecho) {
			t.Errorf("layout_exato.js sem %q", trecho)
		}
	}
	if strings.Contains(layout, "Médico não configurado") {
		t.Error("layout ainda mostra Médico não configurado no topo")
	}

	ui := string(uiHTML)
	for _, trecho := range []string{
		// padrao do salvo: 60Hz sim, muscular nao
		`id="examFilter60" checked onchange="drawRecordedExam()"`,
		`id="examFilterMuscular" onchange="drawRecordedExam()"`,
		`id="saveFilter60" checked onchange="drawSaveSheet()"`,
		`id="saveFilterMuscular" onchange="drawSaveSheet()"`,
		"$('examFilter60').checked=true;",
		"$('examFilterMuscular').checked=false;",
		"$('saveFilter60').checked=true;",
		"$('saveFilterMuscular').checked=false;",
		// clique amplia: ao vivo passando + salvo
		"function startLeadZoomLiveLoop()",
		"ao vivo, passando",
		"function openSavedLeadZoom(name,rec,filter60Id,filterMuscularId)",
		"$('examViewCanvas').addEventListener('click'",
		"$('saveSheetCanvas').addEventListener('click'",
		"const P=window.ECG_PARAMS||{gain:10};",
		// impressora em Configuracao
		`id="printer_name"`,
		"Impressora que vai imprimir o traçado",
		"function loadPrinters()",
		"function testPrinter()",
		"/api/impressoras",
		"/api/impressoras/testar",
	} {
		if !strings.Contains(ui, trecho) {
			t.Errorf("ui.html sem %q", trecho)
		}
	}
	if strings.Contains(ui, `id="examFilterMuscular" checked`) ||
		strings.Contains(ui, `id="saveFilterMuscular" checked`) {
		t.Error("muscular do salvo nao pode vir marcado")
	}

	piloto := string(pilotoHTML)
	for _, trecho := range []string{
		`id="detailFilter60" checked onchange="redesenharExame()"`,
		`id="detailFilterMuscular" onchange="redesenharExame()"`,
		`document.getElementById("detailFilter60").checked=true;`,
		`document.getElementById("detailFilterMuscular").checked=false;`,
		"function startLeadZoomLiveLoop()",
		"ao vivo, passando",
		"function openSavedLeadZoom(name)",
		`document.getElementById("sheet").addEventListener("click"`,
		`id="cfg_printer_name"`,
		"Impressora que vai imprimir o traçado",
		"/api/cliente/impressoras",
		"/api/cliente/impressoras/testar",
		"printer_name:document.getElementById(\"cfg_printer_name\").value",
	} {
		if !strings.Contains(piloto, trecho) {
			t.Errorf("piloto.html sem %q", trecho)
		}
	}

	gestao := string(gestaoHTML)
	for _, trecho := range []string{
		`id="gestaoFilter60" checked onchange="redesenharExameGestao()"`,
		`id="gestaoFilterMuscular" onchange="redesenharExameGestao()"`,
		`document.getElementById("gestaoFilter60").checked=true;`,
		`document.getElementById("gestaoFilterMuscular").checked=false;`,
		"function openSavedLeadZoom(nome)",
		`document.getElementById("exameCanvas").addEventListener("click"`,
	} {
		if !strings.Contains(gestao, trecho) {
			t.Errorf("gestao.html sem %q", trecho)
		}
	}
}

func TestParsePrinters191(t *testing.T) {
	win, err := parsePrintersWindows([]byte(
		`[{"Name":"HP Recepcao","Default":true,"WorkOffline":false},{"Name":"Epson Sala 2","Default":false,"WorkOffline":true}]`))
	if err != nil || len(win) != 2 || !win[0].Default || !win[1].Offline {
		t.Fatalf("windows: %+v err=%v", win, err)
	}
	one, err := parsePrintersWindows([]byte(`{"Name":"Unica","Default":true}`))
	if err != nil || len(one) != 1 || one[0].Name != "Unica" {
		t.Fatalf("windows unica: %+v err=%v", one, err)
	}
	lin := parsePrintersLinux("printer HP_Recepcao is idle.  enabled since today\n" +
		"printer Epson_Sala2 disabled since today\n" +
		"system default destination: HP_Recepcao\n")
	if len(lin) != 2 || !lin[0].Default || !lin[1].Offline {
		t.Fatalf("linux: %+v", lin)
	}
	pdf, err := printerTestPDF("HP Recepcao")
	if err != nil || !strings.HasPrefix(string(pdf), "%PDF") {
		t.Fatalf("pdf de teste: err=%v", err)
	}
	if out, code := testPrinter(""); code != 400 || out["error"] == nil {
		// sem impressora escolhida/configurada nao testa nada
		if strings.TrimSpace(cfg.PrinterName) == "" {
			t.Fatalf("testPrinter vazio: code=%d out=%v", code, out)
		}
	}
}
