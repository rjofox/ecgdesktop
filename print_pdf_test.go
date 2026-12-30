package main

// v0.6.0: impressao como PDF de 1 pagina A4 paisagem gerado no
// programa (o CSS @page paisagem nao foi respeitado no navegador
// do usuario: 3 folhas em retrato). Prova com a captura real do
// v5 assentada (110214): folha desenhada a partir das amostras
// reais, PDF conferido programaticamente (1 pagina, MediaBox
// paisagem, imagem embutida com grade rosa e tracado, cabecalho).

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// desenha uma folha 3000x2080 parecida com a da tela (fundo
// #fff7f7, grade rosa, 12 derivacoes 3x4) a partir de valores
// reais, so para alimentar o gerador de PDF no teste. No programa,
// quem desenha a folha e a tela (canvas) e manda o PNG.
func sheetPNGFromValues(t *testing.T, values [][]float64) []byte {
	t.Helper()
	const W, H = 3000, 2080
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	bg := color.RGBA{255, 255, 255, 255}
	fine := color.RGBA{244, 194, 194, 255}
	strong := color.RGBA{232, 130, 130, 255}
	ink := color.RGBA{20, 20, 20, 255}
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			img.Set(x, y, bg)
		}
	}
	for x := 0; x < W; x += 12 {
		c := fine
		if x%60 == 0 {
			c = strong
		}
		for y := 0; y < H; y++ {
			img.Set(x, y, c)
		}
	}
	for y := 0; y < H; y += 12 {
		c := fine
		if y%60 == 0 {
			c = strong
		}
		for x := 0; x < W; x++ {
			img.Set(x, y, c)
		}
	}
	// 3 colunas x 4 linhas, 10 s por derivacao, 200 contagens/mV,
	// ganho 10 mm/mV ~ 0,5 px por contagem nesta folha de teste
	for lead := 0; lead < 12; lead++ {
		col, row := lead%3, lead/3
		x0, y0 := col*(W/3), row*(H/4)
		vals := values[lead]
		prevY := -1
		for x := 0; x < W/3; x++ {
			i := x * len(vals) / (W / 3)
			y := y0 + H/8 - int(vals[i]*0.5)
			if y < y0+2 {
				y = y0 + 2
			}
			if y > y0+H/4-3 {
				y = y0 + H/4 - 3
			}
			if prevY >= 0 {
				lo, hi := prevY, y
				if lo > hi {
					lo, hi = hi, lo
				}
				for yy := lo; yy <= hi; yy++ {
					img.Set(x0+x, yy, ink)
					img.Set(x0+x, yy+1, ink)
				}
			}
			prevY = y
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func realV5Record(t *testing.T) *pendingRecord {
	t.Helper()
	cal := wcCalFromReal(t, "captura-wincardio-v5-calibracao-20261228-110214")
	data := readReal(t, "captura-wincardio-v5-calibracao-20261228-110214.bin")
	p := &wcParser{cal: cal}
	parsed := p.feed(data, true)
	if len(parsed) < 3000 {
		t.Fatalf("pacotes %d, esperado >=3000", len(parsed))
	}
	parsed = parsed[:3000] // 10 s a 300 Hz, como um registro
	values := make([][]float64, 12)
	for i := range values {
		values[i] = make([]float64, len(parsed))
		for j, pk := range parsed {
			values[i][j] = float64(pk.sample.leads[i])
		}
	}
	return &pendingRecord{
		id: 777, number: 1, capturedAt: time.Date(2026, 12, 28, 12, 29, 28, 0, time.Local),
		seconds: 10, samples: len(parsed), values: values,
		device: deviceWinCardio, rate: wcSampleRateHz, calibration: &cal,
	}
}

// extrai e descomprime os streams do PDF, na ordem em que aparecem
func pdfStreams(t *testing.T, pdf []byte) [][]byte {
	t.Helper()
	var out [][]byte
	rest := pdf
	for {
		i := bytes.Index(rest, []byte("\nstream\n"))
		if i < 0 {
			break
		}
		rest = rest[i+len("\nstream\n"):]
		j := bytes.Index(rest, []byte("\nendstream"))
		if j < 0 {
			t.Fatal("stream sem endstream")
		}
		r, err := zlib.NewReader(bytes.NewReader(rest[:j]))
		if err != nil {
			t.Fatalf("stream nao e zlib (FlateDecode do PDF): %v", err)
		}
		raw, err := io.ReadAll(r)
		if err != nil {
			t.Fatalf("stream nao descomprime: %v", err)
		}
		out = append(out, raw)
		rest = rest[j:]
	}
	return out
}

func TestPrintPDFUmaPaginaPaisagemRealV5(t *testing.T) {
	rec := realV5Record(t)
	sheet := sheetPNGFromValues(t, rec.values)
	if folha := os.Getenv("ECG_PRINT_SHEET_PNG"); folha != "" {
		// folha real desenhada pela tela (conferencia visual)
		raw, err := os.ReadFile(folha)
		if err != nil {
			t.Fatal(err)
		}
		sheet = raw
	}

	pending.mu.Lock()
	old := pending.records
	pending.records = []*pendingRecord{rec}
	pending.mu.Unlock()
	defer func() {
		pending.mu.Lock()
		pending.records = old
		pending.mu.Unlock()
	}()

	body, _ := json.Marshal(map[string]any{
		"patient": map[string]string{
			"name": "Paciente Teste", "cpf": "529.982.247-25",
			"birth_date": "1990-10-10", "sex": "Masculino", "note": "nota de teste",
		},
		"record_id":        rec.id,
		"image_png_base64": "data:image/png;base64," + base64.StdEncoding.EncodeToString(sheet),
	})
	req := httptest.NewRequest("POST", "/api/print/pdf", bytes.NewReader(body))
	w := httptest.NewRecorder()
	handlePrintPDF(w, req)
	if w.Code != 200 {
		t.Fatalf("status %d: %s", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/pdf" {
		t.Errorf("Content-Type %q", ct)
	}
	cd := w.Header().Get("Content-Disposition")
	if !strings.Contains(cd, "inline") || !strings.Contains(cd, "ECG-Paciente-Teste-20261228-1229.pdf") {
		t.Errorf("Content-Disposition %q", cd)
	}
	pdf := w.Body.Bytes()
	if out := os.Getenv("ECG_PRINT_PDF_OUT"); out != "" {
		if err := os.WriteFile(out, pdf, 0644); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-1.4")) {
		t.Fatal("nao comeca com %PDF-1.4")
	}
	if n := bytes.Count(pdf, []byte("/Type /Page ")); n != 1 {
		t.Errorf("%d objetos /Type /Page, esperado 1", n)
	}
	if !bytes.Contains(pdf, []byte("/Count 1")) {
		t.Error("sem /Count 1")
	}
	if !bytes.Contains(pdf, []byte("/MediaBox [0 0 841.89 595.28]")) {
		t.Error("MediaBox nao e A4 paisagem (841.89 x 595.28)")
	}
	if !bytes.Contains(pdf, []byte("/Subtype /Image /Width 3000 /Height 2080")) {
		t.Error("imagem da folha nao embutida em 3000x2080")
	}
	streams := pdfStreams(t, pdf)
	if len(streams) != 2 {
		t.Fatalf("%d streams, esperado 2 (imagem + conteudo)", len(streams))
	}
	// imagem: RGB cru 1500x1040 com grade rosa e tracado escuro
	rgb := streams[0]
	if len(rgb) != 3000*2080*3 {
		t.Fatalf("imagem crua %d bytes, esperado %d", len(rgb), 3000*2080*3)
	}
	rosa, escuro := 0, 0
	for i := 0; i+2 < len(rgb); i += 3 {
		r, g, b := int(rgb[i]), int(rgb[i+1]), int(rgb[i+2])
		if r > 200 && g < 210 && b < 210 && r-g > 40 {
			rosa++
		}
		if r < 80 && g < 80 && b < 80 {
			escuro++
		}
	}
	if rosa < 100000 {
		t.Errorf("grade rosa fraca na imagem embutida: %d pixels", rosa)
	}
	if escuro < 6000 {
		t.Errorf("tracado fraco na imagem embutida: %d pixels escuros", escuro)
	}
	// conteudo: cabecalho + desenho da imagem numa pagina so
	content := string(streams[1])
	for _, want := range []string{
		"(ECG)", "Paciente Teste", "CPF: 529.982.247-25",
		"Nascimento: 10/10/1990", "Sexo: Masculino", "Registro 1",
		"FC 60 bpm", "25 mm/s", "10 mm/mV", "28/12/2026 - 12:29:28",
		"Nota: nota de teste", "/Im1 Do",
	} {
		if !strings.Contains(content, want) {
			t.Errorf("conteudo do PDF sem %q", want)
		}
	}
	t.Logf("PDF %d bytes, grade rosa %d px, tracado %d px", len(pdf), rosa, escuro)
}

func TestPrintPDFErrosEmPortugues(t *testing.T) {
	rec := realV5Record(t)
	pending.mu.Lock()
	old := pending.records
	pending.records = []*pendingRecord{rec}
	pending.mu.Unlock()
	defer func() {
		pending.mu.Lock()
		pending.records = old
		pending.mu.Unlock()
	}()

	casos := []struct {
		nome string
		body map[string]any
	}{
		{"registro sumiu", map[string]any{"patient": map[string]string{}, "record_id": 999999,
			"image_png_base64": base64.StdEncoding.EncodeToString(sheetPNGFromValues(t, rec.values))}},
		{"imagem invalida", map[string]any{"patient": map[string]string{}, "record_id": rec.id,
			"image_png_base64": "data:image/png;base64,aGVsbG8="}},
		{"cpf invalido", map[string]any{"patient": map[string]string{"cpf": "111.111.111-11"},
			"record_id":        rec.id,
			"image_png_base64": base64.StdEncoding.EncodeToString(sheetPNGFromValues(t, rec.values))}},
	}
	for _, c := range casos {
		body, _ := json.Marshal(c.body)
		req := httptest.NewRequest("POST", "/api/print/pdf", bytes.NewReader(body))
		w := httptest.NewRecorder()
		handlePrintPDF(w, req)
		if w.Code == 200 {
			t.Errorf("%s: status 200, esperado erro", c.nome)
		}
		var j map[string]string
		if err := json.Unmarshal(w.Body.Bytes(), &j); err != nil || j["error"] == "" {
			t.Errorf("%s: sem erro em portugues no JSON: %s", c.nome, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "%PDF") {
			t.Errorf("%s: devolveu PDF mesmo com erro", c.nome)
		}
	}
}

func TestPrintPDFNomeArquivoEAcentos(t *testing.T) {
	rec := &pendingRecord{number: 2, capturedAt: time.Date(2026, 12, 28, 9, 5, 0, 0, time.Local)}
	if got := printPDFFileName(Patient{Name: "José Açúcar / Silva"}, rec); got != "ECG-Jose-Acucar-Silva-20261228-0905.pdf" {
		t.Errorf("nome %q", got)
	}
	if got := printPDFFileName(Patient{}, rec); got != "ECG-20261228-0905.pdf" {
		t.Errorf("nome sem paciente %q", got)
	}
	// cabecalho mantem acentos em WinAnsi e escapa parenteses
	if got := pdfText("José (teste) · FC"); !strings.Contains(got, "Jos\xe9 (teste)") && !strings.Contains(got, `\(teste\)`) {
		t.Errorf("pdfText %q", got)
	}
}
