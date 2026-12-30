package main

// v0.10.4: salvar em .WXML (padrao WinCardio) com escolha em
// Configuracao -> Formato do exame, no executavel e na web.

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func wxmlTestRecord(device string, rate, samples int, base float64) *pendingRecord {
	values := make([][]float64, 12)
	for i := range values {
		values[i] = make([]float64, samples)
		for j := range values[i] {
			values[i][j] = base + float64(j%10)
		}
	}
	return &pendingRecord{
		number: 1, capturedAt: time.Date(2026, 12, 29, 13, 54, 0, 0, time.Local),
		seconds: float64(samples) / float64(rate), samples: samples,
		values: values, raw: []byte{1, 2, 3}, device: device, rate: rate,
	}
}

func TestBuildWXMLStructureAndConversion(t *testing.T) {
	// Rev 2: 600 Hz, 384 contagens/mV -> 200 no WXML
	rec := wxmlTestRecord(deviceWinCardioRev2, 600, 6000, 384)
	data, err := buildWXMLExam(Patient{
		Name: "Paciente Teste", CPF: "000.000.000-00",
		BirthDate: "01/02/1990", Sex: "Masculino", Note: "nota & teste",
	}, []*pendingRecord{rec}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	for _, want := range []string{
		`<?xml version="1.0" encoding="UTF-8"?>`,
		`<WinCardio Tipo="exame"><Versao>1.4</Versao>`,
		`<Exame Tipo="600Hz">`,
		`TaxaAmostragem="600 amostras por segundo" Sensibilidade="200/1mV" AmostrasPorBloco="6000"`,
		`<Velocidade>25</Velocidade>`, `<CanalRitmo>1</CanalRitmo>`,
		`<Canal Nome="DI"><Ganho>10</Ganho>`, `<Canal Nome="aVR">`,
		`<Canal Nome="V6">`, `<Sexo>M</Sexo>`,
		// v0.10.4: campos que faltavam vs WXML real 1.4 (erro
		// Null/String no WinCardio): serie presente, Amostras
		// em CDATA e ID da clinica hexadecimal de 32 caracteres
		`<NroDeSerieEcg></NroDeSerieEcg>`,
		`<Amostras><![CDATA[`, `]]></Amostras>`,
		`<Clinica><ID>00000000000000000000000000000000</ID>`,
		// v0.10.5: RR vazio (original Rev 2 384/1mV) por
		// completude estrutural; nao resolve o Security ausente
		`<RR Formato="csv"></RR>`,
		`nota &amp; teste`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("WXML sem %q", want)
		}
	}
	if strings.Contains(s, "Security=") {
		t.Errorf("Security nao deve ser inventado")
	}
	// XML bem formado e relido pelo nosso parser: 12 canais,
	// 6000 amostras, 384 contagens viram 200 (1 mV)
	var doc struct {
		XMLName xml.Name `xml:"WinCardio"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		t.Fatalf("XML invalido: %v", err)
	}
	patient, records, _ := parseWXML(data)
	if patient.Name != "Paciente Teste" || len(records) != 1 {
		t.Fatalf("releitura: paciente=%q registros=%d", patient.Name, len(records))
	}
	r := records[0]
	if r.SamplingRateHz != 600 || r.SamplesPerLead != 6000 || len(r.Leads) != 12 {
		t.Fatalf("releitura: taxa=%d amostras=%d canais=%d", r.SamplingRateHz, r.SamplesPerLead, len(r.Leads))
	}
	if r.Values[0][0] != 200 {
		t.Errorf("384 contagens Rev2 -> %v, quer 200", r.Values[0][0])
	}
}

func TestBuildWXMLResampleRates(t *testing.T) {
	// v5 300 Hz 10 s -> 6000 a 600 Hz, escala igual (200/mV)
	v5 := wxmlTestRecord(deviceWinCardio, 300, 3000, 200)
	data, err := buildWXMLExam(Patient{Name: "Teste"}, []*pendingRecord{v5}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	_, records, _ := parseWXML(data)
	if len(records) != 1 || records[0].SamplesPerLead != 6000 || records[0].Values[0][0] != 200 {
		t.Fatalf("v5: %+v", records)
	}
	// Dynamis 1200 Hz -> metade, contagens mantidas + aviso
	dyn := wxmlTestRecord(deviceDynamis, 1200, 12000, 100)
	data, err = buildWXMLExam(Patient{Name: "Teste"}, []*pendingRecord{dyn}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "escala em mV ainda nao calibrada") {
		t.Errorf("Dynamis sem aviso de escala nao calibrada")
	}
	_, records, _ = parseWXML(data)
	if len(records) != 1 || records[0].SamplesPerLead != 6000 || records[0].Values[0][0] != 100 {
		t.Fatalf("dynamis: amostras/valores errados")
	}
}

func TestSaveExamFormats(t *testing.T) {
	oldCfg, oldPath := cfg, configPath
	defer func() { cfg, configPath = oldCfg, oldPath }()
	dir := t.TempDir()
	configPath = filepath.Join(dir, "config.json")
	cfg.OutputFolder = filepath.Join(dir, "exames")
	cfg.APIAutoSend = false
	cfg.APIURL = ""

	for _, tc := range []struct {
		format string
		want   []string
	}{
		{examFormatEcgpack, []string{".ecgpack"}},
		// v0.10.9: .WXML/.FWC suspensos; configuracao antiga
		// ainda gravada nao gera mais esses arquivos.
		{examFormatWXML, []string{".ecgpack"}},
		{examFormatBoth, []string{".ecgpack"}},
		{examFormatFWC, []string{".ecgpack"}},
		{examFormatBothFWC, []string{".ecgpack"}},
		{"", []string{".ecgpack"}}, // padrao
	} {
		cfg.ExamFormat = tc.format
		rec := wxmlTestRecord(deviceWinCardioV6, 600, 600, 10)
		resp, err := saveExamPackage(Patient{Name: "Paciente Teste"}, []*pendingRecord{rec})
		if err != nil {
			t.Fatalf("formato %q: %v", tc.format, err)
		}
		files, _ := resp["files"].([]map[string]any)
		if len(files) != len(tc.want) {
			t.Fatalf("formato %q: %d arquivos, quer %d", tc.format, len(files), len(tc.want))
		}
		for i, ext := range tc.want {
			name := files[i]["name"].(string)
			if !strings.HasSuffix(name, ext) {
				t.Errorf("formato %q: arquivo %q sem extensao %s", tc.format, name, ext)
			}
			if _, err := os.Stat(files[i]["path"].(string)); err != nil {
				t.Errorf("formato %q: arquivo nao existe: %v", tc.format, err)
			}
		}
		// mesmo numeral nos dois formatos
		if len(files) == 2 {
			a := strings.TrimSuffix(files[0]["name"].(string), ".ecgpack")
			b := strings.TrimSuffix(strings.TrimSuffix(files[1]["name"].(string), ".WXML"), ".FWC")
			if a != b {
				t.Errorf("numeral diferente: %q x %q", a, b)
			}
			if tc.format == examFormatBoth && resp["wxml_name"] != files[1]["name"] {
				t.Errorf("wxml_name nao aponta para o .WXML")
			}
		}
	}
}

func TestExamFormatConfigAndUI(t *testing.T) {
	// v0.10.9: so .ecgpack; qualquer valor antigo normaliza.
	for _, in := range []string{"", "ecgpack", "WXML", "ambos", "FWC", "ambos_fwc", "outro"} {
		if normalizeExamFormat(in) != examFormatEcgpack {
			t.Errorf("normalizeExamFormat(%q) != ecgpack", in)
		}
	}
	if !examFormatIncludesEcgpack(examFormatWXML) ||
		examFormatIncludesWXML(examFormatWXML) ||
		examFormatIncludesFWC(examFormatFWC) ||
		examFormatLabel(examFormatFWC) != ".ecgpack" {
		t.Errorf("formatos suspensos ainda incluidos")
	}
	for nome, html := range map[string]string{
		"ui.html":     string(uiHTML),
		"piloto.html": string(pilotoHTML),
	} {
		for _, nao := range []string{
			`id="tab-formato"`, `id="pane-formato"`,
			`value="wxml"`, `value="ambos"`,
			`value="fwc"`, `value="ambos_fwc"`,
			"Formato do exame",
		} {
			if strings.Contains(html, nao) {
				t.Errorf("%s ainda tem opcao suspensa %q", nome, nao)
			}
		}
	}
	if !strings.Contains(string(uiHTML), "body.exam_format='ecgpack'") {
		t.Errorf("ui.html nao fixa exam_format em ecgpack")
	}
	// downloads de exames antigos ja gravados continuam na web
	web := string(pilotoHTML)
	for _, want := range []string{"has_wxml", "exame.wxml", "has_fwc", "exame.fwc"} {
		if !strings.Contains(web, want) {
			t.Errorf("piloto.html sem download legado %q", want)
		}
	}
	if appVersion != "0.19.11" {
		t.Errorf("appVersion = %q, quer 0.19.11", appVersion)
	}
}
