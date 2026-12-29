package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// Arquivo real gravado com a v0.3.9 (referencia de formato). Confere
// os quatro campos do paciente presentes, sem expor os valores.
func TestAbrirEcgpackReferencia(t *testing.T) {
	data, err := os.ReadFile("../user/files/20261228-101624_Wesley_dynamis_captura-direta.ecgpack")
	if err != nil {
		t.Skipf("arquivo de referencia nao encontrado: %v", err)
	}
	view, err := parseEcgpackForView(data)
	if err != nil {
		t.Fatalf("abrir referencia: %v", err)
	}
	p := view.Patient
	if p.Name == "" || p.BirthDate == "" || p.Sex == "" || p.Note == "" {
		t.Fatal("referencia deveria ter nome, nascimento, sexo e nota preenchidos")
	}
	if view.CreatedAtBR == "" {
		t.Fatal("referencia sem data/hora de gravacao formatada")
	}
	if len(view.Records) != 1 {
		t.Fatalf("registros = %d, esperado 1", len(view.Records))
	}
	rec := view.Records[0]
	if rec.SamplesPerLead != 12000 || rec.SamplingRateHz != 1200 {
		t.Fatalf("amostras/taxa = %d/%d, esperado 12000/1200", rec.SamplesPerLead, rec.SamplingRateHz)
	}
	if len(rec.Leads) != 12 || len(rec.LeadOrder) != 12 {
		t.Fatalf("derivacoes = %d, ordem = %d, esperado 12/12", len(rec.Leads), len(rec.LeadOrder))
	}
	for _, lead := range dynLeadNames {
		vals := rec.Leads[lead]
		if len(vals) != 3000 { // 12000 amostras decimadas p/ 300 Hz
			t.Fatalf("%s com %d pontos na tela, esperado 3000", lead, len(vals))
		}
	}
	if len(view.Warnings) == 0 {
		t.Fatal("referencia deveria trazer os warnings do manifest (escala nao calibrada)")
	}
	t.Logf("referencia: 1 registro, %d amostras, 12 derivacoes, campos do paciente presentes", rec.SamplesPerLead)
}

func makeTestEcgpack(t *testing.T, manifest Manifest, csvByRecord map[int]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	manifestJSON, _ := json.Marshal(manifest)
	writeZip(zw, "manifest.json", manifestJSON)
	for idx, content := range csvByRecord {
		writeZip(zw, fmt.Sprintf("signals/registro-%02d.csv", idx), []byte(content))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func testSignalCSV(n int) string {
	var b strings.Builder
	b.WriteString("amostra," + strings.Join(dynLeadNames, ",") + "\n")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "%d", i)
		for j := range dynLeadNames {
			fmt.Fprintf(&b, ",%d", (i+j)%50-25)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// Pacote gerado com dois registros: seletor, paciente/nota e endpoint
// de abertura sem vazar dado de paciente no log de diagnostico.
func TestAbrirEcgpackGeradoEndpoint(t *testing.T) {
	manifest := Manifest{
		Format: "ecgpack", Version: "0.1",
		CreatedAt:    "2026-12-28T10:16:24-03:00",
		SourceSystem: "dynamis", CaptureMode: "direta",
		Patient: Patient{
			Name: "Paciente Sintetico XYZ", BirthDate: "01/02/1980",
			Sex: "Feminino", Note: "nota sintetica XYZ",
		},
		Records: []Record{
			{Index: 1, SamplingRateHz: 1200, SamplesPerLead: 2400, Leads: dynLeadNames, SignalStatus: "decodificado"},
			{Index: 2, SamplingRateHz: 600, SamplesPerLead: 1200, Leads: dynLeadNames, SignalStatus: "decodificado"},
		},
		Warnings: []string{"Valores em contagens do aparelho, escala em mV ainda nao calibrada."},
	}
	data := makeTestEcgpack(t, manifest, map[int]string{
		1: testSignalCSV(2400),
		2: testSignalCSV(1200),
	})

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "exame.ecgpack")
	_, _ = fw.Write(data)
	_ = mw.Close()
	req := httptest.NewRequest("POST", "/api/ecgpack/open", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	handleOpenEcgpack(rec, req)
	if rec.Code != 200 {
		t.Fatalf("abrir gerado = %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Exam ecgpackView `json:"exam"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("resposta invalida: %v", err)
	}
	ex := resp.Exam
	if ex.Patient.Name == "" || ex.Patient.BirthDate == "" || ex.Patient.Sex == "" || ex.Patient.Note == "" {
		t.Fatalf("paciente incompleto na resposta: %+v", ex.Patient)
	}
	if ex.CreatedAtBR != "28/12/2026 10:16:24" {
		t.Fatalf("created_at_br = %q", ex.CreatedAtBR)
	}
	if len(ex.Records) != 2 {
		t.Fatalf("registros = %d, esperado 2", len(ex.Records))
	}
	if ex.Records[0].SamplesPerLead != 2400 || len(ex.Records[0].Leads["D2"]) != 600 {
		t.Fatalf("registro 1: amostras %d, pontos D2 %d", ex.Records[0].SamplesPerLead, len(ex.Records[0].Leads["D2"]))
	}
	if ex.Records[1].SamplesPerLead != 1200 || len(ex.Records[1].Leads) != 12 {
		t.Fatalf("registro 2: amostras %d, derivacoes %d", ex.Records[1].SamplesPerLead, len(ex.Records[1].Leads))
	}
	dynCap.diagMu.Lock()
	logText := strings.Join(dynCap.diagLines, "\n")
	dynCap.diagMu.Unlock()
	if strings.Contains(logText, "Sintetico XYZ") || strings.Contains(logText, "nota sintetica") {
		t.Fatal("log de diagnostico vazou dado de paciente ao abrir exame")
	}
}

func TestAbrirEcgpackInvalido(t *testing.T) {
	cases := map[string][]byte{
		"nao e zip": []byte("isto nao e um exame"),
	}
	// zip sem manifest
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	writeZip(zw, "qualquer.txt", []byte("oi"))
	_ = zw.Close()
	cases["sem manifest"] = buf.Bytes()
	// manifest sem sinal decodificado
	cases["sem sinal"] = makeTestEcgpack(t, Manifest{
		Format: "ecgpack", Version: "0.1",
		Records: []Record{{Index: 1, SignalStatus: "original_preservado_tracado_ainda_nao_decodificado"}},
	}, nil)
	// CSV faltando derivacao
	cases["csv incompleto"] = makeTestEcgpack(t, Manifest{
		Format: "ecgpack", Version: "0.1",
		Records: []Record{{Index: 1, SamplingRateHz: 1200, SamplesPerLead: 3, SignalStatus: "decodificado"}},
	}, map[int]string{1: "amostra,D1,D2\n0,1,2\n1,2,3\n2,3,4\n"})

	for name, data := range cases {
		if _, err := parseEcgpackForView(data); err == nil {
			t.Errorf("%s: esperava erro claro, abriu", name)
		} else if len(err.Error()) < 20 {
			t.Errorf("%s: erro curto demais para o usuario: %q", name, err)
		}
	}
}
