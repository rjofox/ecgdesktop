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
	// length-prefixed + bloco final de 1 registro (107 bytes:
	// 16 de cabecalho + 1 entrada de horario de 21 + 70 de fim)
	if len(data) != 53658 {
		t.Errorf("tamanho com 1 registro = %d, quer %d", len(data), 53658)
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
	// v0.10.9: .FWC suspenso junto com .WXML; so .ecgpack.
	if normalizeExamFormat("FWC") != examFormatEcgpack ||
		normalizeExamFormat("ambos_fwc") != examFormatEcgpack ||
		examFormatIncludesFWC(examFormatBothFWC) ||
		examFormatIncludesWXML(examFormatBoth) {
		t.Errorf("formato suspenso ainda ativo")
	}
	for _, ui := range []string{string(uiHTML), string(pilotoHTML)} {
		for _, nao := range []string{`value="fwc"`, `value="ambos_fwc"`, `id="tab-formato"`} {
			if strings.Contains(ui, nao) {
				t.Errorf("tela ainda tem %q", nao)
			}
		}
	}
	if !strings.Contains(string(pilotoHTML), "has_fwc") ||
		!strings.Contains(string(pilotoHTML), "exame.fwc") {
		t.Errorf("web sem download FWC legado")
	}
	if appVersion != "0.19.12" {
		t.Errorf("appVersion = %q, quer 0.19.12", appVersion)
	}
}

// Regressao da v0.10.8: o bloco final de metadados e
// dimensionado pelo numero de registros. Nos .FWC reais
// (3 registros) ele tem 149 bytes, contador 3 em tres campos
// e 3 entradas de horario apos "DH". A v0.10.7 gravava esse
// bloco fixo mesmo com 1 registro e o WinCardio respondia
// "Stream read error" de novo.
func TestFWCExamTailSizedByRecordCount(t *testing.T) {
	patient := Patient{Name: "Paciente Teste", Sex: "Feminino"}
	base := time.Date(2026, 12, 29, 15, 33, 0, 0, time.Local)
	mk := func(sec int) *pendingRecord {
		r := wxmlTestRecord(deviceWinCardioV6, 600, 6000, 200)
		r.capturedAt = base.Add(time.Duration(sec) * time.Second)
		return r
	}
	for _, n := range []int{1, 2, 3} {
		recs := make([]*pendingRecord, n)
		for i := range recs {
			recs[i] = mk(i)
		}
		data, err := buildFWCExam(patient, recs, base)
		if err != nil {
			t.Fatal(err)
		}
		tailLen := 16 + 21*n + 70
		tail := data[len(data)-tailLen:]
		if got := int32(binary.LittleEndian.Uint32(tail[9:])); got != int32(n) {
			t.Errorf("%d registros: contador DH = %d", n, got)
		}
		if string(tail[13:15]) != "DH" {
			t.Errorf("%d registros: marcador DH ausente", n)
		}
		for i := 0; i < n; i++ {
			entry := tail[16+21*i : 16+21*(i+1)]
			want := base.Add(time.Duration(i) * time.Second).Format("15:04:05")
			if string(entry[12:20]) != want {
				t.Errorf("%d registros: horario %d = %q, quer %q", n, i, entry[12:20], want)
			}
		}
		suffix := tail[16+21*n:]
		if got := int32(binary.LittleEndian.Uint32(suffix[0:])); got != int32(n) {
			t.Errorf("%d registros: contador TM = %d", n, got)
		}
		if string(suffix[4:6]) != "TM" || string(suffix[62:64]) != "BA" {
			t.Errorf("%d registros: marcadores TM/BA fora do lugar", n)
		}
		if got := int32(binary.LittleEndian.Uint32(suffix[58:])); got != int32(n) {
			t.Errorf("%d registros: contador BA = %d", n, got)
		}
		if n == 3 && tailLen != 149 {
			t.Errorf("3 registros: bloco final = %d bytes, quer 149 como nos reais", tailLen)
		}
		if _, records, _ := parseFWC(data); len(records) != n {
			t.Errorf("%d registros: releitura achou %d", n, len(records))
		}
	}
	// data do exame no int32 em post+39, como nos reais
	data, err := buildFWCExam(patient, []*pendingRecord{mk(0)}, base)
	if err != nil {
		t.Fatal(err)
	}
	post := 4 + 33 + 32 + 4 + len(patient.Name) + 1
	if got, want := int32(binary.LittleEndian.Uint32(data[post+39:])), fwcDateDays(base); got != want {
		t.Errorf("data em post+39 = %d, quer %d", got, want)
	}
	// nota RTF no envelope generico dos arquivos reais
	if !bytes.Contains(data, []byte(`\deflang1046`)) ||
		!bytes.Contains(data, []byte(`{\colortbl ;\red0\green0\blue0;}`)) {
		t.Errorf("nota RTF fora do envelope dos .FWC reais")
	}
}
