package main

// Prototipo PDF com .ecgpack embutido: ida e volta com hash
// identico, PDF normal sem anexo intacto e gerador da amostra
// (ECG_PROTOTYPE_OUT=<pasta> go test -run TestPrototipoPDFAmostra).

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// registro sintetico de simulador: 10 s a 1200 Hz, FC 60, sem
// paciente real. Valores em contagens, escala do Dynamis ainda
// sem calibracao em mV (como no aparelho hoje).
func syntheticSimRecord() *pendingRecord {
	const rate, secs = 1200, 10
	n := rate * secs
	amp := []float64{60, 150, 90, -100, 20, 120, -80, -120, 40, 110, 130, 140}
	values := make([][]float64, 12)
	for lead := 0; lead < 12; lead++ {
		values[lead] = make([]float64, n)
		for i := 0; i < n; i++ {
			t := float64(i) / rate
			phase := math.Mod(t, 1.0) // 1 batimento por segundo
			v := 4 * math.Sin(2*math.Pi*t/4)
			switch {
			case phase > 0.18 && phase < 0.22: // onda P
				v += amp[lead] * 0.12 * math.Sin(math.Pi*(phase-0.18)/0.04)
			case phase >= 0.24 && phase < 0.255: // QRS subindo
				v += amp[lead] * (phase - 0.24) / 0.015
			case phase >= 0.255 && phase < 0.28: // QRS descendo
				v += amp[lead] * (1 - (phase-0.255)/0.025*1.25)
			case phase >= 0.28 && phase < 0.30:
				v += amp[lead] * -0.25 * (1 - (phase-0.28)/0.02)
			case phase > 0.42 && phase < 0.56: // onda T
				v += amp[lead] * 0.22 * math.Sin(math.Pi*(phase-0.42)/0.14)
			}
			values[lead][i] = math.Round(v)
		}
	}
	raw := make([]byte, 0, n*21)
	for i := 0; i < n; i++ {
		pkt := make([]byte, 21)
		pkt[0], pkt[1] = 0x14, 0x2D
		for k := 2; k < 20; k++ {
			pkt[k] = byte((i*31 + k*17) % 251)
		}
		raw = append(raw, pkt...)
	}
	return &pendingRecord{
		id: 1, number: 1,
		capturedAt:  time.Date(2026, 12, 28, 21, 10, 0, 0, time.Local),
		seconds:     secs,
		samples:     n,
		values:      values,
		raw:         raw,
		device:      deviceDynamis,
		rate:        rate,
		captureMode: "captura direta (prototipo, sinal sintetico de simulador)",
	}
}

func prototypePatient() Patient {
	return Patient{
		Name: "Paciente de teste simulador",
		Note: "Exame de teste sem paciente real - prototipo de PDF com dados embutidos",
	}
}

// monta o .ecgpack pelo caminho real (saveExamPackage) numa pasta
// temporaria e devolve nome+bytes.
func prototypeEcgpack(t *testing.T, patient Patient, rec *pendingRecord) (string, []byte) {
	t.Helper()
	old := cfg.OutputFolder
	cfg.OutputFolder = t.TempDir()
	defer func() { cfg.OutputFolder = old }()
	res, err := saveExamPackage(patient, []*pendingRecord{rec})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(res["package_path"].(string))
	if err != nil {
		t.Fatal(err)
	}
	return res["package_name"].(string), data
}

func TestPDFComEcgpackEmbutidoIdaEVolta(t *testing.T) {
	patient := prototypePatient()
	rec := syntheticSimRecord()
	packName, pack := prototypeEcgpack(t, patient, rec)
	sheet := sheetPNGFromValues(t, rec.values)
	img, err := decodeSheetPNG(base64.StdEncoding.EncodeToString(sheet))
	if err != nil {
		t.Fatal(err)
	}

	pdf, err := buildPrintPDFWithEcgpack(patient, rec, img, packName, pack)
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{
		"/Type /Filespec", "/Type /EmbeddedFile", "/AFRelationship /Source",
		"/EmbeddedFiles", "/AF [8 0 R]", "/Metadata 10 0 R",
		"/MediaBox [0 0 841.89 595.28]", "/Count 1",
	} {
		if !bytes.Contains(pdf, []byte(marker)) {
			t.Errorf("PDF sem %s", marker)
		}
	}
	name, back, err := extractPDFAttachment(pdf)
	if err != nil {
		t.Fatal(err)
	}
	if name != packName {
		t.Errorf("nome recuperado %q, quer %q", name, packName)
	}
	want := sha256.Sum256(pack)
	got := sha256.Sum256(back)
	if want != got || !bytes.Equal(pack, back) {
		t.Fatalf("embutido difere: sha256 %s != %s", hex.EncodeToString(got[:]), hex.EncodeToString(want[:]))
	}
	// o recuperado abre como .ecgpack de verdade
	view, err := parseEcgpackForView(back)
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Records) != 1 || view.Patient.Name != patient.Name {
		t.Errorf("ecgpack recuperado inesperado: %+v", view.Patient)
	}

	// PDF normal continua sem anexo e a extracao recusa
	plain, err := buildPrintPDF(patient, rec, img)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(plain, []byte("/EmbeddedFile")) {
		t.Error("PDF normal ganhou anexo")
	}
	if _, _, err := extractPDFAttachment(plain); err == nil {
		t.Error("extracao aceitou PDF sem anexo")
	}
}

// Gera a amostra do prototipo quando ECG_PROTOTYPE_OUT aponta
// para uma pasta; sem a variavel, nao faz nada.
func TestPrototipoPDFAmostra(t *testing.T) {
	out := os.Getenv("ECG_PROTOTYPE_OUT")
	if out == "" {
		t.Skip("defina ECG_PROTOTYPE_OUT para gerar a amostra")
	}
	if err := os.MkdirAll(out, 0755); err != nil {
		t.Fatal(err)
	}
	patient := prototypePatient()
	rec := syntheticSimRecord()
	packName, pack := prototypeEcgpack(t, patient, rec)
	sheet := sheetPNGFromValues(t, rec.values)
	img, err := decodeSheetPNG(base64.StdEncoding.EncodeToString(sheet))
	if err != nil {
		t.Fatal(err)
	}
	var _ image.Image = img
	pdf, err := buildPrintPDFWithEcgpack(patient, rec, img, packName, pack)
	if err != nil {
		t.Fatal(err)
	}
	pdfName := "ECG-teste-simulador-com-dados-embutidos.pdf"
	if err := os.WriteFile(filepath.Join(out, pdfName), pdf, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, packName), pack, 0644); err != nil {
		t.Fatal(err)
	}
	name, back, err := extractPDFAttachment(pdf)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "recuperado-"+name), back, 0644); err != nil {
		t.Fatal(err)
	}
	packSum := sha256.Sum256(pack)
	backSum := sha256.Sum256(back)
	pdfSum := sha256.Sum256(pdf)
	info := "Prototipo de PDF com dados embutidos (exame de teste, sem paciente real)\r\n" +
		"PDF: " + pdfName + " (" + protoItoa(len(pdf)) + " bytes, sha256 " + hex.EncodeToString(pdfSum[:]) + ")\r\n" +
		"Embutido: " + packName + " (" + protoItoa(len(pack)) + " bytes, sha256 " + hex.EncodeToString(packSum[:]) + ")\r\n" +
		"Recuperado do PDF: recuperado-" + name + " (" + protoItoa(len(back)) + " bytes, sha256 " + hex.EncodeToString(backSum[:]) + ")\r\n" +
		"Hash identico ao original: " + boolSimNao(packSum == backSum) + "\r\n\r\n" +
		"Como recuperar o embutido:\r\n" +
		"- Adobe Acrobat/Reader: painel de anexos (clipe) > salvar o .ecgpack.\r\n" +
		"- Linha de comando: pdfdetach -saveall " + pdfName + "\r\n" +
		"- Nosso programa: extractPDFAttachment (pdf_embed.go), com conferencia de checksum.\r\n\r\n" +
		"Limite: se a plataforma reprocessar o PDF no envio, o anexo pode se perder.\r\n" +
		"Teste decisivo: enviar este PDF de teste a plataforma, baixar de volta e\r\n" +
		"conferir se o anexo sobrevive (pdfdetach -list no arquivo baixado).\r\n"
	if err := os.WriteFile(filepath.Join(out, "LEIAME.txt"), []byte(info), 0644); err != nil {
		t.Fatal(err)
	}
	t.Log("\n" + info)
}

func protoItoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}

func boolSimNao(b bool) string {
	if b {
		return "sim"
	}
	return "NAO"
}
