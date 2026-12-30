package main

// Cadastro da unidade em Configuracao (v0.19.2): nome da unidade
// (ja existia) e logotipo opcional, se a unidade tiver. O logo
// fica guardado na configuracao deste computador como data URL
// PNG/JPG pequeno, aparece no topo da tela (ao lado do nome da
// unidade) e no cabecalho da impressao (PDF do executavel e folha
// da web). Sem logotipo, nada muda: so o nome da unidade.

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"strings"
)

const unitLogoMaxBytes = 512 << 10 // arquivo do logo, no maximo 512 KB

// valida o data URL do logo e devolve tipo, bytes e imagem.
func decodeUnitLogo(dataURL string) (string, []byte, image.Image, error) {
	dataURL = strings.TrimSpace(dataURL)
	var mime, b64 string
	switch {
	case strings.HasPrefix(dataURL, "data:image/png;base64,"):
		mime, b64 = "image/png", strings.TrimPrefix(dataURL, "data:image/png;base64,")
	case strings.HasPrefix(dataURL, "data:image/jpeg;base64,"):
		mime, b64 = "image/jpeg", strings.TrimPrefix(dataURL, "data:image/jpeg;base64,")
	default:
		return "", nil, nil, fmt.Errorf("logotipo invalido: escolha uma imagem PNG ou JPG da unidade.")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil || len(raw) == 0 {
		return "", nil, nil, fmt.Errorf("logotipo invalido: nao consegui ler a imagem escolhida.")
	}
	if len(raw) > unitLogoMaxBytes {
		return "", nil, nil, fmt.Errorf("logotipo grande demais (%d KB). Escolha uma imagem de ate 512 KB.", len(raw)/1024)
	}
	img, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil || (format != "png" && format != "jpeg") {
		return "", nil, nil, fmt.Errorf("logotipo invalido: escolha uma imagem PNG ou JPG da unidade.")
	}
	b := img.Bounds()
	if b.Dx() < 8 || b.Dy() < 8 || b.Dx() > 2000 || b.Dy() > 2000 {
		return "", nil, nil, fmt.Errorf("logotipo fora do tamanho esperado (%dx%d). Use uma imagem de ate 2000x2000.", b.Dx(), b.Dy())
	}
	return mime, raw, img, nil
}

func unitLogoSet() bool { return strings.TrimSpace(cfg.UnitLogoDataURL) != "" }

// versao curta do logo para a tela recarregar quando trocar.
func unitLogoVersion() string {
	if !unitLogoSet() {
		return ""
	}
	sum := sha256.Sum256([]byte(cfg.UnitLogoDataURL))
	return hex.EncodeToString(sum[:6])
}

func unitLogoImage() (image.Image, bool) {
	if !unitLogoSet() {
		return nil, false
	}
	_, _, img, err := decodeUnitLogo(cfg.UnitLogoDataURL)
	if err != nil {
		return nil, false
	}
	return img, true
}

// GET /api/unidade/logo (executavel) e /api/cliente/unidade/logo
// (web da Unidade): serve o logotipo cadastrado, se houver.
func handleUnitLogo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	mime, raw, _, err := decodeUnitLogo(cfg.UnitLogoDataURL)
	if err != nil {
		writeJSON(w, 404, map[string]string{"error": "nenhum logotipo cadastrado para a unidade."})
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", fmt.Sprint(len(raw)))
	_, _ = w.Write(raw)
}
