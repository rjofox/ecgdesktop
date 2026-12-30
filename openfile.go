package main

// Abrir exame com dois cliques no arquivo .ecgpack (v0.9.2): o exe
// aceita o caminho do exame como argumento e ja abre mostrando a
// visualizacao (paciente no topo, 12 derivacoes, seletor se houver
// mais de um registro), sem impedir a leitura ao vivo. Se ja houver
// instancia aberta, o segundo clique entrega o arquivo para ela e
// traz a janela para frente, sem duplicar processo. A associacao no
// Windows e gravada so pelo botao na Configuracao (HKCU, sem
// administrador) — nunca em silencio.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// arquivo .ecgpack vindo do argumento (dois cliques) ou entregue
// pela segunda abertura para a instancia que ja esta rodando
var pendingExam struct {
	mu   sync.Mutex
	seq  int
	view *ecgpackView
	err  string
}

// ecgpackArgPath acha o arquivo .ecgpack nos argumentos (o Windows
// passa o caminho clicado como primeiro argumento). Argumentos
// internos (--apply-latency) sao tratados antes, no main.
func ecgpackArgPath(args []string) string {
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			continue
		}
		if strings.HasSuffix(strings.ToLower(a), ".ecgpack") {
			if abs, err := filepath.Abs(a); err == nil {
				return abs
			}
			return a
		}
	}
	return ""
}

// loadEcgpackPath le e prepara a visualizacao de um .ecgpack pelo
// caminho. Erros em portugues simples, sem nome de arquivo (pode
// conter o nome do paciente) em log.
func loadEcgpackPath(path string) (*ecgpackView, error) {
	if !strings.HasSuffix(strings.ToLower(path), ".ecgpack") {
		return nil, fmt.Errorf("esse arquivo nao e um exame .ecgpack. Clique num arquivo de exame registrado pelo ECG Desktop (termina em .ecgpack).")
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return nil, fmt.Errorf("nao encontrei esse arquivo de exame. Confira se ele ainda esta na pasta e clique de novo.")
	}
	if info.Size() == 0 || info.Size() > ecgpackMaxUploadBytes {
		return nil, fmt.Errorf("esse arquivo de exame esta vazio ou grande demais para abrir aqui.")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("nao consegui ler esse arquivo de exame. Confira se ele nao esta aberto em outro programa e tente de novo.")
	}
	return parseEcgpackForView(data)
}

// queuePendingExam guarda o exame (ou o erro) para a tela mostrar
// assim que abrir / no proximo ciclo de conferência.
func queuePendingExam(path string) {
	view, err := loadEcgpackPath(path)
	if err == nil && view != nil {
		// botao Enviar exame so se o arquivo esta na pasta de
		// exames (e de la que o envio pela API le o arquivo)
		if abs, e1 := filepath.Abs(filepath.Dir(path)); e1 == nil {
			if out, e2 := filepath.Abs(cfg.OutputFolder); e2 == nil && abs == out {
				view.SendName = filepath.Base(path)
			}
		}
	}
	pendingExam.mu.Lock()
	pendingExam.seq++
	pendingExam.view = view
	pendingExam.err = ""
	if err != nil {
		pendingExam.err = err.Error()
	}
	pendingExam.mu.Unlock()
	if err != nil {
		diagEvent("abrir exame pelo arquivo FALHOU: %s", err.Error())
	} else {
		diagEvent("exame aberto pelo arquivo (dois cliques): %d registro(s)", len(view.Records))
	}
}

// GET /api/ecgpack/pending?since=N: exame que chegou pelo arquivo
// (argumento/dois cliques) e a tela ainda nao mostrou.
func handlePendingExam(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	since := 0
	_, _ = fmt.Sscanf(r.URL.Query().Get("since"), "%d", &since)
	pendingExam.mu.Lock()
	seq, view, errText := pendingExam.seq, pendingExam.view, pendingExam.err
	pendingExam.mu.Unlock()
	if seq == 0 || seq <= since {
		writeJSON(w, 200, map[string]any{"seq": seq})
		return
	}
	if errText != "" {
		writeJSON(w, 200, map[string]any{"seq": seq, "error": errText})
		return
	}
	writeJSON(w, 200, map[string]any{"seq": seq, "exam": view})
}

// POST /api/open-file {"path":"...ecgpack"}: segunda abertura (dois
// cliques com o programa ja aberto) entrega o arquivo para esta
// instancia, que mostra o exame e vem para frente.
func handleOpenFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	var req struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil || strings.TrimSpace(req.Path) == "" {
		writeJSON(w, 400, map[string]string{"error": "caminho do exame invalido"})
		return
	}
	queuePendingExam(req.Path)
	// traz a janela para frente (se houver janela do programa)
	showWindowMu.Lock()
	fn := showWindowFn
	showWindowMu.Unlock()
	shown := fn != nil && fn()
	writeJSON(w, 200, map[string]any{"ok": true, "shown": shown})
}

// requestOpenFile entrega o .ecgpack clicado para a instancia que
// ja esta rodando. false = instancia antiga sem esse caminho.
func requestOpenFile(existingURL, path string) bool {
	body, _ := json.Marshal(map[string]string{"path": path})
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Post(existingURL+"api/open-file", "application/json", strings.NewReader(string(body)))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == 200
}

// POST /api/associate-ecgpack: botao da Configuracao. Grava a
// associacao .ecgpack -> este programa no registro do usuario
// atual (HKCU, sem administrador), com o icone do programa.
func handleAssociateEcgpack(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	exe, err := os.Executable()
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "nao consegui achar o caminho do programa para associar os arquivos .ecgpack."})
		return
	}
	if err := associateEcgpack(exe); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	diagEvent("associacao .ecgpack gravada no registro do usuario pelo botao da Configuracao")
	writeJSON(w, 200, map[string]any{
		"ok": true,
		"message": "Pronto: arquivos .ecgpack agora abrem com este programa, com o icone dele. " +
			"Se o Windows ainda perguntar com qual programa abrir, escolha o ECG Desktop e marque para usar sempre. " +
			"Se um dia mover o programa de pasta, clique neste botao de novo na pasta nova.",
	})
}
