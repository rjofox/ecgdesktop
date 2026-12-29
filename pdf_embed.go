package main

// Prototipo (28/12/2026): PDF de impressao com o .ecgpack embutido
// como arquivo anexado (Filespec + EmbeddedFile + /AF + XMP,
// estilo PDF/A-3), para a plataforma que so aceita PDF nao perder
// os metadados/sinal. Isolado: nada na tela chama isto ainda; o
// PDF normal (buildPrintPDF) continua identico. Nao e PDF/A-3
// certificado/conforme (sem OutputIntent, fontes nao embutidas);
// e o mecanismo de anexo do padrao, recuperavel por qualquer
// leitor que mostre anexos (Adobe, pdfdetach) e pela funcao
// extractPDFAttachment abaixo.

import (
	"bytes"
	"compress/zlib"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"image"
	"io"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type pdfAttachment struct {
	Name        string // nome do arquivo anexado, ex. exame.ecgpack
	Description string
	Data        []byte
}

// PDF de 1 folha paisagem igual ao de impressao, com o .ecgpack
// do mesmo exame embutido como anexo.
func buildPrintPDFWithEcgpack(patient Patient, rec *pendingRecord, img image.Image, ecgpackName string, ecgpack []byte) ([]byte, error) {
	if len(ecgpack) == 0 {
		return nil, fmt.Errorf("ecgpack vazio para embutir no PDF")
	}
	name := filepath.Base(strings.TrimSpace(ecgpackName))
	if name == "" || name == "." {
		name = "exame.ecgpack"
	}
	att := &pdfAttachment{
		Name:        name,
		Description: "Pacote de exame ECG (.ecgpack): metadados, sinal bruto e traçado decodificado do mesmo exame desta folha.",
		Data:        ecgpack,
	}
	return buildPrintPDFInternal(patient, rec, img, att)
}

// objetos 8, 9 e 10 do PDF com anexo: Filespec, EmbeddedFile
// (FlateDecode, com Size/CheckSum) e metadados XMP.
func pdfAttachmentObjects(att *pdfAttachment) ([]pdfObject, error) {
	stream, err := flateCompress(att.Data)
	if err != nil {
		return nil, err
	}
	sum := md5.Sum(att.Data)
	modDate := time.Now().Format("D:20060102150405")
	filespec := fmt.Sprintf(
		"<< /Type /Filespec /F (%s) /UF (%s) /Desc (%s) /AFRelationship /Source "+
			"/EF << /F 9 0 R /UF 9 0 R >> >>",
		pdfText(att.Name), pdfText(att.Name), pdfText(att.Description))
	embedded := pdfObject{
		dict: fmt.Sprintf(
			"<< /Type /EmbeddedFile /Subtype /application#2Fzip /Length %d /Filter /FlateDecode "+
				"/Params << /Size %d /ModDate (%s) /CheckSum <%s> >> >>",
			len(stream), len(att.Data), modDate, hex.EncodeToString(sum[:])),
		stream: stream,
	}
	xmp := pdfXMPMetadata(att)
	return []pdfObject{
		{body: []byte(filespec)},
		embedded,
		{dict: fmt.Sprintf("<< /Type /Metadata /Subtype /XML /Length %d >>", len(xmp)), stream: xmp},
	}, nil
}

func pdfXMPMetadata(att *pdfAttachment) []byte {
	esc := func(s string) string {
		r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
		return r.Replace(s)
	}
	return []byte(fmt.Sprintf(`<?xpacket begin="" id="W5M0MpCehiHzreSzNTczkc9d"?>
<x:xmpmeta xmlns:x="adobe:ns:meta/">
 <rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#">
  <rdf:Description rdf:about=""
    xmlns:dc="http://purl.org/dc/elements/1.1/"
    xmlns:xmp="http://ns.adobe.com/xap/1.0/"
    xmlns:pdf="http://ns.adobe.com/pdf/1.3/">
   <dc:title><rdf:Alt><rdf:li xml:lang="x-default">ECG com pacote de exame embutido</rdf:li></rdf:Alt></dc:title>
   <dc:description><rdf:Alt><rdf:li xml:lang="x-default">%s Anexo: %s</rdf:li></rdf:Alt></dc:description>
   <xmp:CreateDate>%s</xmp:CreateDate>
   <xmp:CreatorTool>ECG Desktop v%s</xmp:CreatorTool>
   <pdf:Producer>ECG Desktop</pdf:Producer>
  </rdf:Description>
 </rdf:RDF>
</x:xmpmeta>
<?xpacket end="w"?>`, esc(att.Description), esc(att.Name),
		time.Now().Format("2006-01-02T15:04:05"), appVersion))
}

var (
	pdfFilespecNameRe = regexp.MustCompile(`/Type /Filespec /F \(((?:\\.|[^()\\])*)\)`)
	pdfLengthRe       = regexp.MustCompile(`/Length (\d+)`)
	pdfCheckSumRe     = regexp.MustCompile(`/CheckSum <([0-9a-fA-F]+)>`)
)

// Recupera o arquivo embutido de um PDF gerado aqui, conferindo o
// CheckSum MD5 gravado nos Params. Serve de prova de ida e volta
// e de base para o leitor abrir o exame a partir do PDF.
func extractPDFAttachment(pdf []byte) (name string, data []byte, err error) {
	if m := pdfFilespecNameRe.FindSubmatch(pdf); m != nil {
		name = strings.ReplaceAll(string(m[1]), `\(`, "(")
		name = strings.ReplaceAll(name, `\)`, ")")
		name = strings.ReplaceAll(name, `\\`, `\`)
	}
	i := bytes.Index(pdf, []byte("/Type /EmbeddedFile"))
	if i < 0 {
		return "", nil, fmt.Errorf("esse PDF nao tem arquivo embutido")
	}
	rest := pdf[i:]
	j := bytes.Index(rest, []byte("\nstream\n"))
	if j < 0 {
		return "", nil, fmt.Errorf("anexo embutido sem stream")
	}
	dict := rest[:j]
	lm := pdfLengthRe.FindSubmatch(dict)
	if lm == nil {
		return "", nil, fmt.Errorf("anexo embutido sem Length")
	}
	length, convErr := strconv.Atoi(string(lm[1]))
	if convErr != nil || length < 0 {
		return "", nil, fmt.Errorf("Length do anexo invalido")
	}
	start := j + len("\nstream\n")
	if start+length > len(rest) {
		return "", nil, fmt.Errorf("anexo embutido truncado")
	}
	r, zerr := zlib.NewReader(bytes.NewReader(rest[start : start+length]))
	if zerr != nil {
		return "", nil, fmt.Errorf("anexo embutido nao descomprime: %w", zerr)
	}
	data, err = io.ReadAll(r)
	if err != nil {
		return "", nil, fmt.Errorf("anexo embutido nao descomprime: %w", err)
	}
	if cm := pdfCheckSumRe.FindSubmatch(dict); cm != nil {
		sum := md5.Sum(data)
		if !strings.EqualFold(hex.EncodeToString(sum[:]), string(cm[1])) {
			return "", nil, fmt.Errorf("checksum do anexo nao confere")
		}
	}
	if name == "" {
		name = "exame.ecgpack"
	}
	return name, data, nil
}
