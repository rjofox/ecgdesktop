package main

// Janela propria do programa (v0.9.0, decisao dele em 28/12:
// "janela propria do programa, sem navegador"). No Windows a tela
// abre numa janela do programa (WebView2 embutido, nao e aba nem
// janela de navegador); fechar a janela encerra tudo. O servidor
// local continua o mesmo por baixo, so muda onde a tela aparece.
//
// Downloads na janela propria nao dependem de aba: exame salvo ja
// fica na pasta de exames (link abre a pasta com o arquivo
// selecionado), "Baixar" copia para a pasta Downloads, diagnostico
// grava em Downloads e o PDF de impressao e salvo na pasta de
// exames e aberto no visualizador padrao do Windows.

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// preenchido pela janela do Windows; nil sem janela (teste/headless)
var (
	showWindowMu sync.Mutex
	showWindowFn func() bool
)

func registerShowWindow(fn func() bool) {
	showWindowMu.Lock()
	showWindowFn = fn
	showWindowMu.Unlock()
}

// POST /api/show-window: segunda abertura traz a janela existente
// para frente em vez de duplicar a leitura.
func handleShowWindow(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	showWindowMu.Lock()
	fn := showWindowFn
	showWindowMu.Unlock()
	shown := fn != nil && fn()
	// sem janela propria, mas com a tela aberta no navegador: o
	// aviso aparece nela pelo heartbeat, sem abrir outra aba
	ui.mu.Lock()
	tabAlive := ui.seen && time.Since(ui.lastPing) < uiHeartbeatTimeout
	ui.mu.Unlock()
	if !shown && !tabAlive {
		writeJSON(w, 409, map[string]string{"error": "esta instancia nao tem janela do programa"})
		return
	}
	markAlreadyOpenNotice()
	diagEvent("segunda abertura: janela existente trazida para frente, aviso ja aberto")
	writeJSON(w, 200, map[string]bool{"ok": true})
}

// pasta Downloads do usuario (destino dos "Baixar" na janela propria)
func downloadsDir() string {
	if v := os.Getenv("ECG_DESKTOP_DOWNLOADS"); v != "" {
		return v
	}
	home, _ := os.UserHomeDir()
	if home == "" {
		return cfg.OutputFolder
	}
	return filepath.Join(home, "Downloads")
}

// substituiveis em teste
var (
	openPathDefault = func(path string) error {
		switch runtime.GOOS {
		case "windows":
			return exec.Command("rundll32", "url.dll,FileProtocolHandler", path).Start()
		case "darwin":
			return exec.Command("open", path).Start()
		default:
			return exec.Command("xdg-open", path).Start()
		}
	}
	revealPathDefault = func(path string) error {
		switch runtime.GOOS {
		case "windows":
			return exec.Command("explorer.exe", "/select,"+path).Start()
		case "darwin":
			return exec.Command("open", "-R", path).Start()
		default:
			return exec.Command("xdg-open", filepath.Dir(path)).Start()
		}
	}
)

// nome simples de .ecgpack dentro da pasta de exames, ou ""
func savedExamPath(name string) string {
	name = filepath.Base(strings.TrimSpace(name))
	if name == "" || name == "." || !(strings.HasSuffix(strings.ToLower(name), ".ecgpack") || strings.HasSuffix(strings.ToLower(name), ".wxml")) {
		return ""
	}
	return filepath.Join(cfg.OutputFolder, name)
}

type nameRequest struct {
	Name string `json:"name"`
}

func decodeNameRequest(w http.ResponseWriter, r *http.Request) (string, bool) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return "", false
	}
	var req nameRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, 400, map[string]string{"error": "pedido invalido"})
		return "", false
	}
	path := savedExamPath(req.Name)
	if path == "" {
		writeJSON(w, 400, map[string]string{"error": "nome de arquivo invalido"})
		return "", false
	}
	if info, err := os.Stat(path); err != nil || info.IsDir() {
		writeJSON(w, 404, map[string]string{"error": "arquivo do exame nao encontrado na pasta de exames"})
		return "", false
	}
	return path, true
}

// POST /api/download-to-downloads {"name": "...ecgpack"}: copia o
// exame salvo para a pasta Downloads (o "Baixar" da janela propria).
func handleDownloadToDownloads(w http.ResponseWriter, r *http.Request) {
	src, ok := decodeNameRequest(w, r)
	if !ok {
		return
	}
	dstDir := downloadsDir()
	if err := os.MkdirAll(dstDir, 0755); err != nil {
		writeJSON(w, 500, map[string]string{"error": "nao consegui acessar a pasta Downloads: " + err.Error()})
		return
	}
	dst := filepath.Join(dstDir, filepath.Base(src))
	in, err := os.Open(src)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "nao consegui abrir o exame salvo: " + err.Error()})
		return
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "nao consegui gravar na pasta Downloads: " + err.Error()})
		return
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		writeJSON(w, 500, map[string]string{"error": "nao consegui copiar o exame para Downloads: " + err.Error()})
		return
	}
	if err := out.Close(); err != nil {
		writeJSON(w, 500, map[string]string{"error": "nao consegui terminar a copia para Downloads: " + err.Error()})
		return
	}
	diagEvent("exame copiado para Downloads pela janela do programa")
	writeJSON(w, 200, map[string]any{"ok": true, "path": dst, "name": filepath.Base(dst)})
}

// POST /api/reveal {"name": "...ecgpack"}: abre a pasta de exames
// com o arquivo selecionado (link apos salvar, na janela propria).
func handleRevealSaved(w http.ResponseWriter, r *http.Request) {
	path, ok := decodeNameRequest(w, r)
	if !ok {
		return
	}
	if err := revealPathDefault(path); err != nil {
		writeJSON(w, 500, map[string]string{"error": "nao consegui abrir a pasta do exame: " + err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "path": path})
}
