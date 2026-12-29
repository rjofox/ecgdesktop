package main

// Folha do exame e PDF do laudo do piloto, gerados no servidor a
// partir do .ecgpack guardado: grade rosa 3 colunas x 4 linhas
// (segmentos de 2,5 s, como a folha estilo WinCardio), cabecalho do
// paciente e texto do laudo do medico. Reaproveita o montador de PDF
// da impressao (print_pdf.go), sem biblioteca nova.

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var (
	pilotoGridLight  = color.RGBA{0xF6, 0xC9, 0xD4, 0xFF}
	pilotoGridStrong = color.RGBA{0xEE, 0x8F, 0xA8, 0xFF}
	pilotoTraceColor = color.RGBA{0x11, 0x11, 0x11, 0xFF}
	pilotoWhite      = color.RGBA{0xFF, 0xFF, 0xFF, 0xFF}
)

var pilotoSheetLabels = map[string]string{
	"D1": "DI", "D2": "DII", "D3": "DIII", "AVR": "aVR", "AVL": "aVL",
	"AVF": "aVF", "V1": "V1", "V2": "V2", "V3": "V3", "V4": "V4",
	"V5": "V5", "V6": "V6",
}

// celulas da folha: [linha][coluna] derivacao, com a coluna
// mostrando o segmento de tempo correspondente
var pilotoSheetCells = [4][3]string{
	{"D1", "AVR", "V1"},
	{"D2", "AVL", "V2"},
	{"D3", "AVF", "V3"},
	{"V4", "V5", "V6"},
}

func pilotoDrawLine(img *image.RGBA, x0, y0, x1, y1 int, c color.RGBA) {
	dx := x1 - x0
	if dx < 0 {
		dx = -dx
	}
	dy := y1 - y0
	if dy < 0 {
		dy = -dy
	}
	steps := dx
	if dy > steps {
		steps = dy
	}
	if steps == 0 {
		img.SetRGBA(x0, y0, c)
		return
	}
	for i := 0; i <= steps; i++ {
		x := x0 + (x1-x0)*i/steps
		y := y0 + (y1-y0)*i/steps
		if image.Pt(x, y).In(img.Bounds()) {
			img.SetRGBA(x, y, c)
		}
	}
}

// desenha a folha rosa 1500x1040 do registro (mesmo tamanho do
// canvas da janela de Salvar exame do programa)
func pilotoSheetImage(rec *ecgpackViewRecord) *image.RGBA {
	const W, H = 1500, 1040
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	for y := 0; y < H; y++ {
		for x := 0; x < W; x++ {
			img.SetRGBA(x, y, pilotoWhite)
		}
	}
	// grade: 1 mm fino, 5 mm forte (25 mm/s, 10 mm/mV nominais)
	for x := 0; x < W; x += 6 {
		c := pilotoGridLight
		if x%30 == 0 {
			c = pilotoGridStrong
		}
		for y := 0; y < H; y++ {
			img.SetRGBA(x, y, c)
		}
	}
	for y := 0; y < H; y += 6 {
		c := pilotoGridLight
		if y%30 == 0 {
			c = pilotoGridStrong
		}
		for x := 0; x < W; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	countsPerMV := float64(rec.CountsPerMV)
	if countsPerMV <= 0 {
		countsPerMV = 200 // nominal; cabecalho avisa sem calibracao
	}
	rate := rec.ViewRateHz
	if rate <= 0 {
		rate = 300
	}
	cellW, cellH := W/3, H/4
	// 10 mm/mV: 1 mV = 60 px (10 mm na grade de 6 px/mm)
	pxPerCount := 60.0 / countsPerMV
	for row := 0; row < 4; row++ {
		for col := 0; col < 3; col++ {
			lead := pilotoSheetCells[row][col]
			vals := rec.Leads[lead]
			if len(vals) == 0 {
				continue
			}
			// segmento de tempo da coluna: 2,5 s por coluna quando
			// o registro tem 10 s; senao, o registro inteiro
			start, end := 0, len(vals)
			seg := int(2.5 * rate)
			if len(vals) >= seg*3 && seg > 0 {
				start = col * seg
				end = start + seg
				if end > len(vals) {
					end = len(vals)
				}
			}
			x0, y0 := col*cellW, row*cellH
			midY := y0 + cellH/2
			prevX, prevY := -1, -1
			for i := start; i < end; i++ {
				x := x0 + 8 + (i-start)*(cellW-16)/max(1, end-start-1)
				y := midY - int(vals[i]*pxPerCount)
				if y < y0+4 {
					y = y0 + 4
				}
				if y > y0+cellH-4 {
					y = y0 + cellH - 4
				}
				if prevX >= 0 {
					pilotoDrawLine(img, prevX, prevY, x, y, pilotoTraceColor)
					pilotoDrawLine(img, prevX, prevY+1, x, y+1, pilotoTraceColor)
				}
				prevX, prevY = x, y
			}
		}
	}
	return img
}

func pilotoWrapText(text string, maxChars int) []string {
	lines := []string{}
	for _, para := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			lines = append(lines, "")
			continue
		}
		line := ""
		for _, word := range words {
			if line == "" {
				line = word
			} else if len([]rune(line))+1+len([]rune(word)) <= maxChars {
				line += " " + word
			} else {
				lines = append(lines, line)
				line = word
			}
		}
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

// PDF do laudo: pagina 1 com cabecalho, folha do exame e inicio do
// laudo; paginas seguintes so com o restante do texto, se precisar.
func (s *pilotoServer) buildReportPDF(exam *pilotoExam) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(s.dir, "exames", filepath.Base(exam.Ecgpack)))
	if err != nil {
		return nil, err
	}
	view, err := parseEcgpackForView(data)
	if err != nil || len(view.Records) == 0 {
		return nil, fmt.Errorf("tracado ilegivel")
	}
	rec := view.Records[0]
	img := pilotoSheetImage(&rec)

	// imagem RGB comprimida
	b := img.Bounds()
	iw, ih := b.Dx(), b.Dy()
	rgb := make([]byte, 0, iw*ih*3)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			rgb = append(rgb, byte(r>>8), byte(g>>8), byte(bl>>8))
		}
	}
	imgStream, err := flateCompress(rgb)
	if err != nil {
		return nil, err
	}

	patient := exam.Patient
	header := []string{}
	name := patient.Name
	if name == "" {
		name = "Paciente não informado"
	}
	parts := []string{name}
	if patient.CPF != "" {
		parts = append(parts, "CPF: "+patient.CPF)
	}
	if patient.BirthDate != "" {
		parts = append(parts, "Nascimento: "+patient.BirthDate)
	}
	if patient.Sex != "" {
		parts = append(parts, "Sexo: "+patient.Sex)
	}
	if rec.HeartRateBPM > 0 {
		parts = append(parts, fmt.Sprintf("FC %d bpm", int(rec.HeartRateBPM+0.5)))
	}
	gain := "10 mm/mV"
	if !rec.Calibrated {
		gain = "escala em contagens, sem calibração em mV"
	}
	parts = append(parts, "25 mm/s · "+gain)
	header = append(header, strings.Join(parts, "  ·  "))
	if patient.Note != "" {
		header = append(header, "Nota: "+strings.Join(strings.Fields(patient.Note), " "))
	}
	if exam.Simulated {
		header = append(header, "EXAME DE TESTE: simulador interno do piloto, sem aparelho real.")
	}
	reportAt := exam.ReportAt
	if t, err := time.Parse(time.RFC3339, exam.ReportAt); err == nil {
		reportAt = t.Format("02/01/2006 - 15:04")
	}
	reportLines := pilotoWrapText(exam.Report, 105)

	const margin = 36.0
	// pagina 1: titulo, cabecalho, folha, laudo (o que couber)
	headerH := 30.0 + 14*float64(len(header))
	imgAvailH := 330.0
	scale := (pdfPageW - 2*margin) / float64(iw)
	if float64(ih)*scale > imgAvailH {
		scale = imgAvailH / float64(ih)
	}
	drawW, drawH := float64(iw)*scale, float64(ih)*scale
	drawX := margin + (pdfPageW-2*margin-drawW)/2

	type pageContent struct{ stream []byte }
	pages := []pageContent{}
	remaining := reportLines
	first := true
	for first || len(remaining) > 0 {
		var content bytes.Buffer
		y := pdfPageH - margin - 16
		title := "Laudo de ECG"
		if !first {
			title = "Laudo de ECG (continuação)"
		}
		fmt.Fprintf(&content, "BT /F2 16 Tf %.2f %.2f Td (%s) Tj ET\n", margin, y, pdfText(title))
		y -= 20
		if first {
			for _, line := range header {
				fmt.Fprintf(&content, "BT /F1 10.5 Tf %.2f %.2f Td (%s) Tj ET\n", margin, y, pdfText(line))
				y -= 14
			}
			y -= 4
			imgY := y - drawH
			fmt.Fprintf(&content, "q %.2f 0 0 %.2f %.2f %.2f cm /Im1 Do Q\n", drawW, drawH, drawX, imgY)
			y = imgY - 22
			_ = headerH
		}
		fmt.Fprintf(&content, "BT /F2 12 Tf %.2f %.2f Td (%s) Tj ET\n", margin, y, pdfText("Laudo"))
		y -= 18
		for len(remaining) > 0 && y > margin+30 {
			fmt.Fprintf(&content, "BT /F1 11 Tf %.2f %.2f Td (%s) Tj ET\n", margin, y, pdfText(remaining[0]))
			remaining = remaining[1:]
			y -= 15
		}
		// rodape
		footer := fmt.Sprintf("Médico responsável: %s  ·  %s  ·  Plataforma ECG (piloto)", exam.DoctorUser, reportAt)
		fmt.Fprintf(&content, "BT /F1 9 Tf %.2f %.2f Td (%s) Tj ET\n", margin, margin, pdfText(footer))
		stream, err := flateCompress(content.Bytes())
		if err != nil {
			return nil, err
		}
		pages = append(pages, pageContent{stream: stream})
		first = false
		if len(pages) > 10 {
			break
		}
	}

	// objetos: 1 catalogo, 2 paginas, 3.. paginas, depois fontes,
	// imagem, conteudos e info
	nPages := len(pages)
	fontF1 := 3 + nPages
	fontF2 := fontF1 + 1
	imgObj := fontF2 + 1
	contentStart := imgObj + 1
	kids := ""
	for i := 0; i < nPages; i++ {
		kids += fmt.Sprintf("%d 0 R ", 3+i)
	}
	objects := []pdfObject{
		{body: []byte("<< /Type /Catalog /Pages 2 0 R >>")},
		{body: []byte(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.TrimSpace(kids), nPages))},
	}
	for i := 0; i < nPages; i++ {
		objects = append(objects, pdfObject{body: []byte(fmt.Sprintf(
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] "+
				"/Resources << /Font << /F1 %d 0 R /F2 %d 0 R >> /XObject << /Im1 %d 0 R >> >> "+
				"/Contents %d 0 R >>", pdfPageW, pdfPageH, fontF1, fontF2, imgObj, contentStart+i))})
	}
	objects = append(objects,
		pdfObject{body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")},
		pdfObject{body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")},
		pdfObject{
			dict: fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d "+
				"/ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>",
				iw, ih, len(imgStream)),
			stream: imgStream,
		},
	)
	for _, p := range pages {
		objects = append(objects, pdfObject{
			dict:   fmt.Sprintf("<< /Length %d /Filter /FlateDecode >>", len(p.stream)),
			stream: p.stream,
		})
	}
	objects = append(objects, pdfObject{body: []byte(fmt.Sprintf(
		"<< /Title (%s) /Creator (ECG Desktop v%s - piloto) /Producer (ECG Desktop) /CreationDate (%s) >>",
		pdfText("Laudo de ECG"), appVersion, time.Now().Format("D:20060102150405")))})
	return assemblePDF(objects), nil
}
