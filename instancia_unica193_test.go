package main

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// v0.19.3: abrir de novo com o programa ja aberto (minimizado,
// ocupando a porta) nao tenta a porta de novo: acha a instancia
// existente, traz a janela para frente e avisa que ja esta aberto.
func TestInstanciaUnica193(t *testing.T) {
	// instancia existente respondendo numa porta qualquer
	mux := http.NewServeMux()
	mux.HandleFunc("/api/ping", handlePing)
	ts := httptest.NewServer(mux)
	defer ts.Close()
	port := ts.Listener.Addr().(*net.TCPAddr).Port

	dir := t.TempDir()
	t.Setenv("ECG_DESKTOP_INSTANCE_FILE", filepath.Join(dir, "instancia.json"))
	t.Setenv("ECG_DESKTOP_PORT", "")
	writeInstanceFile(port)
	if got := readInstancePort(); got != port {
		t.Fatalf("readInstancePort=%d, quer %d", got, port)
	}
	// acha a existente sem abrir porta nenhuma
	if url := findExistingInstance(); url != fmt.Sprintf("http://127.0.0.1:%d/", port) {
		t.Fatalf("findExistingInstance=%q", url)
	}
	// listenLocal reaproveita e nao entrega listener novo
	ln, existing, err := listenLocal()
	if err != nil || ln != nil || existing == "" {
		t.Fatalf("listenLocal com instancia aberta: ln=%v existing=%q err=%v", ln, existing, err)
	}
	// arquivo velho (instancia fechada) nao bloqueia abrir de novo
	removeInstanceFile()
	if _, err := os.Stat(instanceFilePath()); !os.IsNotExist(err) {
		t.Fatalf("arquivo de instancia nao removido: %v", err)
	}

	// segunda abertura: janela trazida para frente + aviso marcado
	shown := false
	registerShowWindow(func() bool { shown = true; return true })
	defer registerShowWindow(nil)
	w := httptest.NewRecorder()
	handleShowWindow(w, httptest.NewRequest("POST", "/api/show-window", strings.NewReader("{}")))
	if w.Code != 200 || !shown {
		t.Fatalf("show-window: status %d shown=%v", w.Code, shown)
	}
	// aviso chega na tela pelo heartbeat, uma unica vez
	w = httptest.NewRecorder()
	handleHeartbeat(w, httptest.NewRequest("POST", "/api/heartbeat", strings.NewReader("{}")))
	if !strings.Contains(w.Body.String(), `"already_open_notice":`) ||
		strings.Contains(w.Body.String(), `"already_open_notice":0`) {
		t.Fatalf("heartbeat sem aviso ja aberto: %s", w.Body.String())
	}
	w = httptest.NewRecorder()
	handleHeartbeat(w, httptest.NewRequest("POST", "/api/heartbeat", strings.NewReader("{}")))
	if !strings.Contains(w.Body.String(), `"already_open_notice":0`) {
		t.Fatalf("aviso repetido no heartbeat: %s", w.Body.String())
	}

	ui, _ := os.ReadFile("ui.html")
	for _, want := range []string{"alreadyOpenNotice", "já está aberto",
		"already_open_notice"} {
		if !strings.Contains(string(ui), want) {
			t.Errorf("ui sem %q", want)
		}
	}
	win, _ := os.ReadFile("window_windows.go")
	for _, want := range []string{"IsIconic", "swRestore", "BringWindowToTop",
		"SetForegroundWindow"} {
		if !strings.Contains(string(win), want) {
			t.Errorf("window_windows.go sem %q (restaurar minimizado)", want)
		}
	}
}
