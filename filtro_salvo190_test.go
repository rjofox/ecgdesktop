package main

import (
	"strings"
	"testing"
)

// v0.19.0: visualizar o tracado salvo tambem com filtro, com
// opcao dentro da visualizacao do exame registrado para
// desmarcar os filtros e ver o bruto. So visualizacao: o
// arquivo .ecgpack continua bruto.
func TestFiltroExameRegistrado190(t *testing.T) {
	ui := string(uiHTML)
	for _, trecho := range []string{
		`id="examFilter60" checked onchange="drawRecordedExam()"`,
		`id="examFilterMuscular" onchange="drawRecordedExam()"`,
		`id="saveFilter60" checked onchange="drawSaveSheet()"`,
		"filterSavedLead(rec.leads[name]",
		"Desmarque os dois para ver o traçado bruto",
		"if(!f60&&!fMuscular)return vals; // bruto, como registrado",
	} {
		if !strings.Contains(ui, trecho) {
			t.Errorf("ui.html sem filtro do exame registrado %q", trecho)
		}
	}
	piloto := string(pilotoHTML)
	for _, trecho := range []string{
		`id="detailFilter60" checked onchange="redesenharExame()"`,
		`id="detailFilterMuscular" onchange="redesenharExame()"`,
		"filterSavedLead(rec.leads[lead]",
	} {
		if !strings.Contains(piloto, trecho) {
			t.Errorf("piloto.html sem filtro do exame registrado %q", trecho)
		}
	}
	gestao := string(gestaoHTML)
	for _, trecho := range []string{
		`id="gestaoFilter60" checked onchange="redesenharExameGestao()"`,
		`id="gestaoFilterMuscular" onchange="redesenharExameGestao()"`,
		"filterSavedLead(rec.leads[nome]",
	} {
		if !strings.Contains(gestao, trecho) {
			t.Errorf("gestao.html sem filtro do exame registrado %q", trecho)
		}
	}
}
