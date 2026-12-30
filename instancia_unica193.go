package main

// Instancia unica reforcada (v0.19.3): abrir o programa de novo
// com ele ja aberto (inclusive minimizado, ocupando a porta local)
// NAO tenta abrir a porta de novo nem sobe segunda copia brigando
// pelo aparelho. A copia nova primeiro procura a instancia que ja
// esta rodando (arquivo de instancia ao lado da configuracao e,
// se nao achar, sondagem rapida das portas conhecidas), pede para
// ela trazer a janela existente para frente (restaurando se
// estiver minimizada), a janela avisa "ja esta aberto" e a copia
// nova sai. So se nenhuma instancia responder e que a porta local
// e aberta.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

type instanceInfo struct {
	App     string `json:"app"`
	Port    int    `json:"port"`
	PID     int    `json:"pid"`
	Version string `json:"version"`
}

func instanceFilePath() string {
	if v := os.Getenv("ECG_DESKTOP_INSTANCE_FILE"); v != "" {
		return v
	}
	if configPath != "" {
		return filepath.Join(filepath.Dir(configPath), "ecgdesktop-instancia.json")
	}
	return filepath.Join(os.TempDir(), "ecgdesktop-instancia.json")
}

func writeInstanceFile(port int) {
	data, err := json.Marshal(instanceInfo{
		App: "ecg-desktop", Port: port, PID: os.Getpid(), Version: appVersion,
	})
	if err != nil {
		return
	}
	_ = os.WriteFile(instanceFilePath(), data, 0644)
}

// remove so o nosso arquivo (nao apaga o de outra instancia que
// tenha assumido depois)
func removeInstanceFile() {
	data, err := os.ReadFile(instanceFilePath())
	if err != nil {
		return
	}
	var info instanceInfo
	if json.Unmarshal(data, &info) == nil && info.PID == os.Getpid() {
		_ = os.Remove(instanceFilePath())
	}
}

func readInstancePort() int {
	data, err := os.ReadFile(instanceFilePath())
	if err != nil {
		return 0
	}
	var info instanceInfo
	if json.Unmarshal(data, &info) != nil || info.App != "ecg-desktop" {
		return 0
	}
	if info.Port <= 0 || info.Port > 65535 {
		return 0
	}
	return info.Port
}

// uma sondagem rapida: e a nossa instancia respondendo nesta porta?
func instanceRunningOnce(port int) bool {
	client := &http.Client{Timeout: 350 * time.Millisecond}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/api/ping", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var body struct {
		App string `json:"app"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&body)
	return resp.StatusCode == 200 && body.App == "ecg-desktop"
}

// procura a instancia ja aberta SEM tentar abrir porta nenhuma:
// arquivo de instancia, porta do ambiente e faixa conhecida.
func findExistingInstance() string {
	seen := map[int]bool{}
	candidates := []int{}
	if p := readInstancePort(); p > 0 {
		candidates = append(candidates, p)
	}
	if v := os.Getenv("ECG_DESKTOP_PORT"); v != "" {
		if p, err := strconv.Atoi(v); err == nil && p > 0 {
			candidates = append(candidates, p)
		}
	}
	for p := defaultLocalPort; p < defaultLocalPort+localPortTries; p++ {
		candidates = append(candidates, p)
	}
	for _, port := range candidates {
		if seen[port] {
			continue
		}
		seen[port] = true
		if instanceRunningOnce(port) {
			return fmt.Sprintf("http://127.0.0.1:%d/", port)
		}
	}
	return ""
}

// aviso "ja esta aberto" mostrado na janela existente: a segunda
// abertura marca o instante e a tela pega no heartbeat seguinte.
var (
	alreadyOpenMu     sync.Mutex
	alreadyOpenNotice time.Time
)

func markAlreadyOpenNotice() {
	alreadyOpenMu.Lock()
	alreadyOpenNotice = time.Now()
	alreadyOpenMu.Unlock()
}

// devolve o aviso pendente (unix) uma unica vez
func takeAlreadyOpenNotice() int64 {
	alreadyOpenMu.Lock()
	defer alreadyOpenMu.Unlock()
	if alreadyOpenNotice.IsZero() {
		return 0
	}
	at := alreadyOpenNotice.Unix()
	alreadyOpenNotice = time.Time{}
	return at
}
