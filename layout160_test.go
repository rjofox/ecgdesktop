package main

import (
	"os"
	"strings"
	"testing"
)

// v0.16.0: layout exatamente como a imagem, desktop e web, com
// todas as funcoes visiveis nela e qualidade configuravel.
func TestLayoutExato160(t *testing.T) {
	if appVersion != "0.19.9" {
		t.Fatalf("appVersion=%s", appVersion)
	}
	js := string(layoutExatoJS)
	for _, want := range []string{
		"ECG Manager — Eletrocardiograma de 12 Derivações",
		"Arquivo", "Editar", "Exame", "Dispositivo", "Relatórios", "Ajuda",
		"Novo Exame", "Registrar", "Salvar", "Imprimir", "Configuração", "Manual",
		"Dispositivo conectado", "Paciente:", "Data Nasc.:", "Idade:", "Sexo:",
		"Exame Nº:", "Data/Hora:", "Médico Solicitante:", "Indicação:",
		"Status:", "Em aquisição", "Registrando...",
		"Qualidade do Sinal",
		"Ruído de rede:", "Artefatos:", "Contato de eletrodos:",
		"FC (Frequência Cardíaca)", "Ritmo: não classificado", "Regularidade:",
		"Dispositivo", "Bateria", "indisponível", "Conexão USB", "Memória",
		"Calibração", "Parâmetros", "Velocidade:", "Ganho:", "Formato:",
		"3x4 + D2 Ritmo", "D2 Ritmo",
		"PR:", "QRS:", "QT:", "QTc:", "Eixo QRS:", "Eixo T:",
		"Filtro (rede):", "50 Hz", "60 Hz", "Muscular:", "35 Hz",
		"Filtro automático", "Baseline:", "0,05 Hz", "Notch:", "Ativado",
		"Pronto para registrar", "Software ECG v", "Modo: Aquisição contínua",
		"ecgMeasures", "signal_quality_enabled",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("layout_exato.js sem %q", want)
		}
	}
	// sem numero clinico inventado da imagem conceito
	for _, bad := range []string{"João Carlos", "Ricardo Almeida", "123456-SP",
		"2403187", "Sinusal", "87%", "1,2 GB"} {
		if strings.Contains(js, bad) {
			t.Errorf("layout com dado inventado da imagem: %q", bad)
		}
	}
	for _, f := range []string{"ui.html", "piloto.html"} {
		b, _ := os.ReadFile(f)
		s := string(b)
		for _, want := range []string{"/layout-exato.js", "#073763", "Manual"} {
			if !strings.Contains(s, want) {
				t.Errorf("%s sem %q", f, want)
			}
		}
	}
	ui, _ := os.ReadFile("ui.html")
	for _, want := range []string{"signal_quality_enabled",
		"Mostrar o painel Qualidade do Sinal", "edit_patient_id",
		"edit_patient_doctor", "edit_patient_indication", "doctor_name"} {
		if !strings.Contains(string(ui), want) {
			t.Errorf("ui sem %q", want)
		}
	}
	web, _ := os.ReadFile("piloto.html")
	for _, want := range []string{"cfg_signal_quality_enabled",
		"Mostrar o painel Qualidade do Sinal", "p-id", "p-doctor", "p-indication"} {
		if !strings.Contains(string(web), want) {
			t.Errorf("web sem %q", want)
		}
	}
}

func TestNormalizeDisplayConfig160(t *testing.T) {
	c := Config{}
	normalizeDisplayConfig(&c)
	if c.DisplaySpeedMMs != 25 || c.DisplayGainMMmV != 10 ||
		c.DisplayFormat != "3x4-d2" || intOr(c.FilterRedeHz, 0) != 60 ||
		intOr(c.FilterMuscularHz, 0) != 35 || c.BaselineHz != 0.05 || c.ZoomPct != 100 {
		t.Errorf("padroes da imagem errados: %+v", c)
	}
	off := false
	rede50, musc150 := 50, 150
	c = Config{DisplaySpeedMMs: 50, DisplayGainMMmV: 20, DisplayFormat: "6x2-d2",
		FilterRedeHz: &rede50, FilterMuscularHz: &musc150, BaselineHz: 0.5, ZoomPct: 150,
		SignalQualityEnabled: &off}
	normalizeDisplayConfig(&c)
	if c.DisplaySpeedMMs != 50 || intOr(c.FilterRedeHz, 0) != 50 || c.ZoomPct != 150 ||
		c.SignalQualityEnabled == nil || *c.SignalQualityEnabled {
		t.Errorf("valores validos nao mantidos: %+v", c)
	}
	rede33 := 33
	c = Config{DisplaySpeedMMs: 99, FilterRedeHz: &rede33, ZoomPct: 999}
	normalizeDisplayConfig(&c)
	if c.DisplaySpeedMMs != 25 || intOr(c.FilterRedeHz, 0) != 60 || c.ZoomPct != 100 {
		t.Errorf("valores invalidos nao normalizados: %+v", c)
	}
}

func TestQualidadeDetalhada160(t *testing.T) {
	q := signalQuality()
	for _, k := range []string{"overall", "label", "score", "electrodes",
		"network_noise", "artifacts", "contact"} {
		if _, ok := q[k]; !ok {
			t.Errorf("qualidade sem %q: %v", k, q)
		}
	}
}

func TestPacienteCamposImagem160(t *testing.T) {
	p := patientFromRequest(dynRecordPatient{
		ID: "00012345", RequestingDoctor: "Medico Teste",
		Indication: "Rotina", Name: "Paciente Teste"})
	if p.ID != "00012345" || p.RequestingDoctor != "Medico Teste" ||
		p.Indication != "Rotina" {
		t.Errorf("campos do paciente perdidos: %+v", p)
	}
}
