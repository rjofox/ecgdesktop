package main

// Impressao do tracado como PDF de UMA pagina A4 paisagem (v0.6.0).
//
// Nas v0.5.7-v0.5.9 a impressao era a propria pagina no navegador
// (CSS @media print + @page paisagem). No navegador/impressora do
// usuario o @page nao foi respeitado: a pre-visualizacao saiu em
// retrato, com "3 folhas de papel" (cabecalho numa pagina, folha
// quebrada nas seguintes). Em vez de insistir em CSS, o programa
// gera o PDF pronto no servidor local: a tela manda a imagem da
// folha ja desenhada (canvas 3000x2080, o mesmo desenho da
// janela de Salvar exame) e o servidor embute essa imagem numa
// pagina A4 paisagem com o cabecalho enxuto em texto. O botao abre
// o PDF numa nova aba (visualizador de PDF do navegador), onde a
// impressao sai em 1 folha paisagem.
//
// PDF minimo escrito a mao, so biblioteca padrao: Catalog/Pages/
// Page com MediaBox A4 paisagem, fontes Helvetica (WinAnsi) e a
// imagem como XObject RGB comprimido com FlateDecode. Nenhuma
// biblioteca externa nova.

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	_ "image/png" // decodifica o PNG da folha enviado pela tela
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// salva o PDF na pasta de exames e abre no visualizador padrao
func saveAndOpenPDF(name string, pdf []byte) (string, error) {
	if err := os.MkdirAll(cfg.OutputFolder, 0755); err != nil {
		return "", fmt.Errorf("nao consegui acessar a pasta de exames para salvar o PDF: %v", err)
	}
	path := filepath.Join(cfg.OutputFolder, filepath.Base(name))
	if err := os.WriteFile(path, pdf, 0644); err != nil {
		return "", fmt.Errorf("nao consegui salvar o PDF na pasta de exames: %v", err)
	}
	if err := openPathDefault(path); err != nil {
		return path, fmt.Errorf("o PDF foi salvo em %s, mas nao consegui abrir o visualizador padrao: %v. Abra o arquivo por la para imprimir.", path, err)
	}
	diagEvent("PDF de impressao salvo e aberto no visualizador padrao (janela do programa)")
	return path, nil
}

// A4 paisagem em pontos (1 pt = 1/72 pol): 297 x 210 mm.
const (
	pdfPageW = 841.89
	pdfPageH = 595.28
)

// limites da imagem da folha aceita da tela (canvas e 3000x2080)
const (
	printMaxImageBytes = 12 << 20 // PNG em base64 ja decodificado
	printMaxDimension  = 4000
	printMinDimension  = 200
)

type printPDFRequest struct {
	Patient  dynRecordPatient `json:"patient"`
	RecordID int              `json:"record_id"`
	// PNG da folha (canvas da janela de Salvar exame), base64 puro
	// ou data URL "data:image/png;base64,..."
	ImagePNGBase64 string `json:"image_png_base64"`
}

// POST /api/print/pdf: devolve o PDF de uma pagina paisagem do
// registro escolhido, para abrir em nova aba e imprimir. Erro em
// portugues claro (JSON) se algo falhar; a tela nao abre aba em
// branco nesse caso.
func handlePrintPDF(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido."})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 20<<20)
	var req printPDFRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "nao consegui ler o pedido de impressao. Clique em Imprimir tracado de novo."})
		return
	}
	pending.mu.Lock()
	var snap *pendingRecord
	for _, p := range pending.records {
		if p.id == req.RecordID {
			cp := *p
			snap = &cp
		}
	}
	pending.mu.Unlock()
	if snap == nil {
		writeJSON(w, 404, map[string]string{"error": "esse registro nao esta mais na lista. Feche a janela, confira os registros e tente imprimir de novo."})
		return
	}
	patient := patientFromRequest(req.Patient)
	if strings.TrimSpace(req.Patient.CPF) != "" && patient.CPF == "" {
		writeJSON(w, 400, map[string]string{"error": "o CPF do cadastro esta invalido. Confira o CPF em Novo Exame e tente imprimir de novo."})
		return
	}
	img, err := decodeSheetPNG(req.ImagePNGBase64)
	if err != nil {
		diagEvent("impressao em PDF falhou: imagem da folha invalida (%v)", err)
		writeJSON(w, 400, map[string]string{"error": "a imagem da folha nao chegou pronta para imprimir. Espere o tracado aparecer na janela e clique em Imprimir tracado de novo."})
		return
	}
	pdf, err := buildPrintPDF(patient, snap, img)
	if err != nil {
		diagEvent("impressao em PDF falhou ao gerar: %v", err)
		writeJSON(w, 500, map[string]string{"error": "nao consegui gerar o PDF do tracado. Tente clicar em Imprimir tracado de novo; se repetir, baixe o diagnostico na Configuracao."})
		return
	}
	name := printPDFFileName(patient, snap)
	diagEvent("PDF de impressao gerado: registro %d, %d bytes, 1 pagina A4 paisagem", snap.number, len(pdf))
	if r.URL.Query().Get("open") == "1" {
		// janela propria do programa: salva na pasta de exames e
		// abre no visualizador padrao, sem aba de navegador
		path, err := saveAndOpenPDF(name, pdf)
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		imprimiu, aviso := printToConfiguredPrinter(path)
		writeJSON(w, 200, map[string]any{"ok": true, "path": path, "name": name,
			"impressora_unidade": imprimiu, "aviso_impressora": aviso,
			"unidade": unidadeAtual(), "assinatura": pdfSignatureStatus(pdf)})
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="`+name+`"`)
	w.Header().Set("Content-Length", fmt.Sprintf("%d", len(pdf)))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(pdf)
}

// nome amigavel do PDF: ECG-<paciente>-<data-hora>.pdf, sem
// caracteres invalidos no Windows e sem acentos (nome de arquivo).
func printPDFFileName(patient Patient, rec *pendingRecord) string {
	part := sanitizeFileNamePart(foldAccents(patient.Name))
	stamp := rec.capturedAt.Format("20060102-1504")
	if part == "" {
		return "ECG-" + stamp + ".pdf"
	}
	return "ECG-" + part + "-" + stamp + ".pdf"
}

// tira acentos para nome de arquivo (o cabecalho do PDF mantem os
// acentos; so o nome do arquivo vai sem).
func foldAccents(s string) string {
	repl := strings.NewReplacer(
		"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a",
		"é", "e", "è", "e", "ê", "e", "ë", "e",
		"í", "i", "ì", "i", "î", "i", "ï", "i",
		"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
		"ú", "u", "ù", "u", "û", "u", "ü", "u",
		"ç", "c", "ñ", "n",
		"Á", "A", "À", "A", "Â", "A", "Ã", "A", "Ä", "A",
		"É", "E", "È", "E", "Ê", "E", "Ë", "E",
		"Í", "I", "Ì", "I", "Î", "I", "Ï", "I",
		"Ó", "O", "Ò", "O", "Ô", "O", "Õ", "O", "Ö", "O",
		"Ú", "U", "Ù", "U", "Û", "U", "Ü", "U",
		"Ç", "C", "Ñ", "N",
	)
	return repl.Replace(s)
}

// decodifica o PNG da folha (base64 ou data URL) e confere tamanho.
func decodeSheetPNG(s string) (image.Image, error) {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, ";base64,"); i >= 0 {
		s = s[i+len(";base64,"):]
	}
	if s == "" {
		return nil, fmt.Errorf("imagem vazia")
	}
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("base64 invalido: %w", err)
	}
	if len(raw) > printMaxImageBytes {
		return nil, fmt.Errorf("imagem grande demais (%d bytes)", len(raw))
	}
	img, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("imagem nao decodifica: %w", err)
	}
	if format != "png" {
		return nil, fmt.Errorf("formato %q, esperado png", format)
	}
	b := img.Bounds()
	if b.Dx() < printMinDimension || b.Dy() < printMinDimension ||
		b.Dx() > printMaxDimension || b.Dy() > printMaxDimension {
		return nil, fmt.Errorf("imagem %dx%d fora do esperado", b.Dx(), b.Dy())
	}
	return img, nil
}

// linhas do cabecalho enxuto, iguais as da impressao anterior:
// nome, CPF, nascimento, sexo, registro, FC, 25 mm/s, ganho,
// data/hora; nota em linha propria se houver.
func printHeaderLines(patient Patient, rec *pendingRecord) (title string, lines []string) {
	name := patient.Name
	if name == "" {
		name = "Paciente não informado"
	}
	gain := "escala em contagens, sem calibração em mV"
	if deviceCalibrated(rec.device) && rec.calibration != nil {
		gain = "10 mm/mV"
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
	parts = append(parts, fmt.Sprintf("Registro %d", rec.number))
	if fc := recordHeartRateBPM(rec); fc > 0 {
		parts = append(parts, fmt.Sprintf("FC %d bpm", int(math.Round(fc))))
	}
	parts = append(parts, "25 mm/s · "+gain)
	parts = append(parts, rec.capturedAt.Format("02/01/2006 - 15:04:05"))
	lines = []string{strings.Join(parts, "  ·  ")}
	if patient.Note != "" {
		note := strings.Join(strings.Fields(patient.Note), " ")
		lines = append(lines, "Nota: "+note)
	}
	// cadastro da unidade no cabecalho da impressao (v0.19.2)
	if unit := strings.TrimSpace(cfg.UnitName); unit != "" {
		return "ECG — " + unit, lines
	}
	return "ECG", lines
}

// monta o PDF de uma pagina: cabecalho em texto no topo e a imagem
// da folha ocupando o resto da pagina, margens pequenas.
func buildPrintPDF(patient Patient, rec *pendingRecord, img image.Image) ([]byte, error) {
	return buildPrintPDFInternal(patient, rec, img, nil)
}

// att != nil: mesmo PDF, com o arquivo embutido como anexo
// (Filespec/EmbeddedFile, estilo PDF/A-3) — prototipo em
// pdf_embed.go, sem mudar o PDF normal quando att e nil.
func buildPrintPDFInternal(patient Patient, rec *pendingRecord, img image.Image, att *pdfAttachment) ([]byte, error) {
	title, lines := printHeaderLines(patient, rec)

	// imagem RGB crua, comprimida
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
	// logotipo da unidade, se cadastrado (v0.19.2): RGB sobre
	// fundo branco (transparencia do PNG nao vira preto)
	logoImg, hasLogo := unitLogoImage()
	var logoStream []byte
	var logoW, logoH int
	if hasLogo {
		lb := logoImg.Bounds()
		logoW, logoH = lb.Dx(), lb.Dy()
		lrgb := make([]byte, 0, logoW*logoH*3)
		for y := lb.Min.Y; y < lb.Max.Y; y++ {
			for x := lb.Min.X; x < lb.Max.X; x++ {
				r, g, bl, a := logoImg.At(x, y).RGBA()
				// compoe sobre branco usando o alfa
				inv := 0xffff - a
				lrgb = append(lrgb,
					byte(((r+inv)>>8)&0xff), byte(((g+inv)>>8)&0xff), byte(((bl+inv)>>8)&0xff))
			}
		}
		logoStream, err = flateCompress(lrgb)
		if err != nil {
			return nil, err
		}
	}
	// numero do objeto do logo: depois dos objetos do anexo
	// (8,9,10 quando ha anexo), antes do Info
	logoObj := 8
	if att != nil {
		logoObj = 11
	}

	// Geometria com escala fisica fixa (v0.19.13, estilo
	// WinCardio): a folha e desenhada com 258 mm de largura no
	// papel A4 paisagem, sempre no mesmo tamanho, para a grade
	// de 1 mm, os 25 mm/s e os 10 mm/mV desenhados na tela
	// (pxPerMm = largura/258) valerem na impressao. Antes a
	// imagem era encaixada no espaco que sobrava e cada celula
	// levava os 10 s inteiros: o tracado impresso saia bem
	// menor e mais apertado que o do WinCardio.
	const margin = 18.0 // ~6,4 mm
	const sheetMMW = 258.0
	drawW := sheetMMW * 72 / 25.4
	drawH := drawW * float64(ih) / float64(iw)
	if drawH > pdfPageH-2*margin-52 { // imagem fora do padrao: encaixa
		scale := math.Min((pdfPageW-2*margin)/float64(iw),
			(pdfPageH-2*margin-52)/float64(ih))
		drawW = float64(iw) * scale
		drawH = float64(ih) * scale
	}
	drawX := (pdfPageW - drawW) / 2
	drawY := margin // origem do PDF e embaixo

	var content bytes.Buffer
	// titulo + linhas do cabecalho (origem embaixo: y cresce p/ cima)
	y := pdfPageH - margin - 14
	fmt.Fprintf(&content, "BT /F2 14 Tf %.2f %.2f Td (%s) Tj ET\n", margin, y, pdfText(title))
	for _, line := range lines {
		y -= 12
		fmt.Fprintf(&content, "BT /F1 10 Tf %.2f %.2f Td (%s) Tj ET\n", margin, y, pdfText(line))
	}
	// linha fina separando cabecalho da folha
	y -= 6
	fmt.Fprintf(&content, "0.75 g %.2f %.2f m %.2f %.2f l 0.7 w S\n", margin, y, pdfPageW-margin, y)
	if hasLogo {
		// logo no topo direito do cabecalho, sem passar de
		// 150x46 pt, mantendo a proporcao
		ls := math.Min(150.0/float64(logoW), 46.0/float64(logoH))
		lw, lh := float64(logoW)*ls, float64(logoH)*ls
		fmt.Fprintf(&content, "q %.2f 0 0 %.2f %.2f %.2f cm /ImLogo Do Q\n",
			lw, lh, pdfPageW-margin-lw, pdfPageH-margin-lh)
	}
	// imagem da folha
	fmt.Fprintf(&content, "q %.2f 0 0 %.2f %.2f %.2f cm /Im1 Do Q\n", drawW, drawH, drawX, drawY)
	contentStream, err := flateCompress(content.Bytes())
	if err != nil {
		return nil, err
	}

	catalog := "<< /Type /Catalog /Pages 2 0 R >>"
	if att != nil {
		// objetos 8=Filespec, 9=EmbeddedFile, 10=XMP, 11=Info
		catalog = fmt.Sprintf("<< /Type /Catalog /Pages 2 0 R /PageMode /UseAttachments "+
			"/Names << /EmbeddedFiles << /Names [(%s) 8 0 R] >> >> "+
			"/AF [8 0 R] /Metadata 10 0 R >>", pdfText(att.Name))
	}
	objects := []pdfObject{
		{body: []byte(catalog)},
		{body: []byte("<< /Type /Pages /Kids [3 0 R] /Count 1 >>")},
		{body: []byte(fmt.Sprintf(
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.2f %.2f] "+
				"/Resources << /Font << /F1 4 0 R /F2 5 0 R >> /XObject << /Im1 6 0 R%s >> >> "+
				"/Contents 7 0 R >>", pdfPageW, pdfPageH,
			map[bool]string{true: fmt.Sprintf(" /ImLogo %d 0 R", logoObj), false: ""}[hasLogo]))},
		{body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")},
		{body: []byte("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")},
		{
			dict: fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d "+
				"/ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>",
				iw, ih, len(imgStream)),
			stream: imgStream,
		},
		{
			dict:   fmt.Sprintf("<< /Length %d /Filter /FlateDecode >>", len(contentStream)),
			stream: contentStream,
		},
	}
	if att != nil {
		attObjects, err := pdfAttachmentObjects(att)
		if err != nil {
			return nil, err
		}
		objects = append(objects, attObjects...)
	}
	if hasLogo {
		objects = append(objects, pdfObject{
			dict: fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d "+
				"/ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>",
				logoW, logoH, len(logoStream)),
			stream: logoStream,
		})
	}
	objects = append(objects,
		pdfObject{body: []byte(fmt.Sprintf(
			"<< /Title (%s) /Creator (ECG Desktop v%s) /Producer (ECG Desktop) /CreationDate (%s) >>",
			pdfText("ECG - Registro "+fmt.Sprint(rec.number)), appVersion,
			time.Now().Format("D:20060102150405")))})
	return assemblePDF(objects), nil
}

type pdfObject struct {
	body   []byte // objeto simples (dicionario)
	dict   string // objeto com stream: dicionario
	stream []byte // objeto com stream: conteudo
}

// junta os objetos com tabela xref e trailer corretos.
func assemblePDF(objects []pdfObject) []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	offsets := make([]int, len(objects)+1)
	for i, obj := range objects {
		offsets[i+1] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n", i+1)
		if obj.stream != nil {
			buf.WriteString(obj.dict)
			buf.WriteString("\nstream\n")
			buf.Write(obj.stream)
			buf.WriteString("\nendstream\n")
		} else {
			buf.Write(obj.body)
			buf.WriteByte('\n')
		}
		buf.WriteString("endobj\n")
	}
	xref := buf.Len()
	fmt.Fprintf(&buf, "xref\n0 %d\n", len(objects)+1)
	buf.WriteString("0000000000 65535 f \n")
	for i := 1; i <= len(objects); i++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R /Info %d 0 R >>\nstartxref\n%d\n%%%%EOF\n",
		len(objects)+1, len(objects), xref)
	return buf.Bytes()
}

// FlateDecode do PDF e zlib (RFC 1950), nao DEFLATE cru:
// compress/flate geraria stream que os visualizadores recusam
// ("unknown compression method" no pdftoppm).
func flateCompress(data []byte) ([]byte, error) {
	var buf bytes.Buffer
	zw, err := zlib.NewWriterLevel(&buf, zlib.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := zw.Write(data); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// texto para string literal do PDF em WinAnsi: acentos do portugues
// (latin-1) vao direto; pontuacao tipografica mapeada; o resto vira
// "?". Escapa ( ) e barra invertida.
func pdfText(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '(' || r == ')' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '·':
			b.WriteByte(0xB7) // middle dot no WinAnsi
		case r == '–':
			b.WriteByte(0x96) // en dash no WinAnsi
		case r == '—':
			b.WriteByte(0x97) // em dash no WinAnsi
		case r == '“' || r == '”':
			b.WriteByte('"')
		case r == '‘' || r == '’':
			b.WriteByte('\'')
		case r == '…':
			b.WriteString("...")
		case r >= 32 && r < 127:
			b.WriteRune(r)
		case r >= 0xA0 && r <= 0xFF:
			b.WriteByte(byte(r)) // latin-1 = WinAnsi nessa faixa
		default:
			b.WriteByte('?')
		}
	}
	return b.String()
}
