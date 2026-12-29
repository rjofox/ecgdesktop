package main

import (
	"bytes"
	"encoding/binary"
	"math"
	"strings"
	"testing"
	"time"
)

func TestBuildFWCStructureAndConversion(t *testing.T) {
	rec := wxmlTestRecord(deviceWinCardioRev2, 600, 6000, 384)
	for i := range rec.values {
		for j := range rec.values[i] {
			rec.values[i][j] = 384 + float64((j%100)-50)*2
		}
	}
	data, err := buildFWCExam(Patient{
		Name: "Paciente Teste", BirthDate: "01/02/1990",
		Sex: "Masculino", Note: "nota teste",
	}, []*pendingRecord{rec}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("Security")) {
		t.Errorf("FWC nao deve conter Security")
	}
	patient, records, _ := parseFWC(data)
	if patient.Name != "Paciente Teste" || patient.Sex != "M" || len(records) != 1 {
		t.Fatalf("releitura: paciente=%q sexo=%q registros=%d", patient.Name, patient.Sex, len(records))
	}
	r := records[0]
	if r.SamplingRateHz != 300 || r.SamplesPerLead != 2200 || len(r.Leads) != 12 {
		t.Fatalf("releitura: taxa=%d amostras=%d canais=%d", r.SamplingRateHz, r.SamplesPerLead, len(r.Leads))
	}
	if r.Values[0][25] != 200 {
		t.Errorf("384 contagens Rev2 -> %v, quer 200", r.Values[0][25])
	}
	if !strings.Contains(r.Note, "formato antigo .FWC") {
		t.Errorf("nota sem identificacao do formato: %q", r.Note)
	}
}

// Regressao da v0.10.7: o numero de registros fica no int32
// em post+78 (post = bloco de 394 bytes apos o nome), com o
// byte post+77 zerado, como nos .FWC reais. A v0.10.6
// escrevia em post+77, zerando o int32 em post+78, e o
// WinCardio 6.0.1.1 respondia "Stream read error".
func TestFWCRecordCountOffset78(t *testing.T) {
	rec := wxmlTestRecord(deviceWinCardioRev2, 600, 6000, 384)
	patient := Patient{
		Name: "Paciente Teste", BirthDate: "01/02/1990",
		Sex: "Masculino", Note: "nota teste",
	}
	data, err := buildFWCExam(patient, []*pendingRecord{rec}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	// post comeca apos: ID clinica (4+33) + pre-nome (32) +
	// nome length-prefixed (4+14+1)
	post := 4 + 33 + 32 + 4 + len(patient.Name) + 1
	if len(fwcTemplate(fwcPostNameHex)) != 394 {
		t.Fatalf("post tem %d bytes, quer 394", len(fwcTemplate(fwcPostNameHex)))
	}
	if data[post+77] != 0 {
		t.Errorf("byte post+77 = %d, quer 0", data[post+77])
	}
	if n := int32(binary.LittleEndian.Uint32(data[post+78:])); n != 1 {
		t.Errorf("int32 em post+78 = %d, quer 1 (numero de registros)", n)
	}
	// samplecount logo apos o post: 12 x 2200
	if n := int32(binary.LittleEndian.Uint32(data[post+394:])); n != 12*2200 {
		t.Errorf("samplecount em post+394 = %d, quer %d", n, 12*2200)
	}
	// FC do primeiro registro em post+223, como nos reais
	wantHR := int32(math.Round(recordHeartRateBPM(rec)))
	if hr := int32(binary.LittleEndian.Uint32(data[post+223:])); hr != wantHR {
		t.Errorf("FC em post+223 = %d, quer %d", hr, wantHR)
	}
	// tamanho exato com 1 registro: cabecalho ate o fim do
	// post + samplecount + 12x2200 int16 + nota RTF
	// length-prefixed (188 + zero final) + tail final de 149
	if len(data) != 53628 {
		t.Errorf("tamanho com 1 registro = %d, quer 53628", len(data))
	}
	// nota em RTF simples no invólucro length-prefixed, e a
	// releitura devolve o texto sem o RTF cru
	noteOff := post + 394 + 4 + 12*2200*2
	noteLen := int(int32(binary.LittleEndian.Uint32(data[noteOff:])))
	noteRaw := string(data[noteOff+4 : noteOff+4+noteLen-1])
	if !strings.HasPrefix(noteRaw, `{\rtf1`) ||
		!strings.Contains(noteRaw, "formato antigo .FWC") {
		t.Errorf("nota nao esta em RTF simples: %q", noteRaw)
	}
	if _, records, _ := parseFWC(data); len(records) != 1 ||
		!strings.Contains(records[0].Note, "nota teste") ||
		strings.Contains(records[0].Note, `\rtf`) {
		t.Errorf("releitura da nota RTF errada: %+v", records)
	}
	// com 2 registros o int32 em post+78 acompanha
	rec2 := wxmlTestRecord(deviceWinCardioRev2, 600, 6000, 384)
	data2, err := buildFWCExam(patient, []*pendingRecord{rec, rec2}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if data2[post+77] != 0 ||
		int32(binary.LittleEndian.Uint32(data2[post+78:])) != 2 {
		t.Errorf("2 registros: byte77=%d int32@78=%d, quer 0 e 2",
			data2[post+77], int32(binary.LittleEndian.Uint32(data2[post+78:])))
	}
}

func TestFWCFormatConfigAndUI(t *testing.T) {
	if normalizeExamFormat("FWC") != examFormatFWC ||
		normalizeExamFormat("ambos_fwc") != examFormatBothFWC ||
		!examFormatIncludesFWC(examFormatBothFWC) ||
		examFormatIncludesWXML(examFormatBothFWC) {
		t.Errorf("formato FWC errado")
	}
	for _, ui := range []string{string(uiHTML), string(pilotoHTML)} {
		for _, want := range []string{`value="fwc"`, `value="ambos_fwc"`, ".FWC antigo"} {
			if !strings.Contains(ui, want) {
				t.Errorf("tela sem %q", want)
			}
		}
	}
	if !strings.Contains(string(pilotoHTML), "has_fwc") ||
		!strings.Contains(string(pilotoHTML), "exame.fwc") {
		t.Errorf("web sem download FWC")
	}
	if appVersion != "0.10.7" {
		t.Errorf("appVersion = %q, quer 0.10.7", appVersion)
	}
}
