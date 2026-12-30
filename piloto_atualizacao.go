package main

// Atualizacao segura do servico sempre ligado.
//
// Abrir um executavel mais novo detecta o servico antigo nosso na
// porta local e pede a substituicao (endpoint interno, so processo
// local com cabecalho proprio; navegador de outro site nao passa
// no preflight). Gravando exame, a substituicao e recusada e nada
// e encerrado. Versoes antigas sem este endpoint sao trocadas pelo
// atualizador do pacote (Atualizar-Servico-ECG.bat/.sh), que encerra
// so o processo ECGPiloto antigo e sobe o novo em segundo plano.
// No uso normal continua sem botao desligar/sair.

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"time"
)

// versao do servico piloto; comparar como texto (data + sufixo)
const pilotoBuild = "2026-12-29.2"

type pilotoInstanceInfo struct {
	App     string `json:"app"`
	Version string `json:"version"`
	Build   string `json:"build"`
	Unified bool   `json:"unified"`
	port    int
}

func pilotoProbeInstance(client *http.Client, port int) (pilotoInstanceInfo, bool) {
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/api/piloto-ping", port))
	if err != nil {
		return pilotoInstanceInfo{}, false
	}
	defer resp.Body.Close()
	var info pilotoInstanceInfo
	if resp.StatusCode != 200 || json.NewDecoder(resp.Body).Decode(&info) != nil {
		return pilotoInstanceInfo{}, false
	}
	if info.App != "ecg-piloto" || !info.Unified {
		return pilotoInstanceInfo{}, false
	}
	info.port = port
	return info, true
}

// pede ao servico antigo nosso para encerrar e dar lugar ao novo.
// true = aceitou (ou ja saiu); false = gravando/recusou/sem endpoint
// (versao antiga demais: usar o atualizador do pacote).
func pilotoRequestReplace(client *http.Client, port int) bool {
	req, err := http.NewRequest(http.MethodPost,
		fmt.Sprintf("http://127.0.0.1:%d/api/piloto-substituir", port), nil)
	if err != nil {
		return false
	}
	req.Header.Set("X-ECG-Atualizar", pilotoBuild)
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == 200
}

func pilotoWaitPortFree(port int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			_ = ln.Close()
			return true
		}
		time.Sleep(150 * time.Millisecond)
	}
	return false
}

// decide o que fazer com instancias nossas ja rodando nas portas
// candidatas: mesma versao -> nao duplicar; versao diferente ->
// substituir e assumir a porta; antiga sem endpoint -> nao mata
// nada por conta propria, sobe na proxima porta livre e o
// atualizador do pacote faz a troca completa.
func pilotoReplaceOlderInstances(ports []int) (sameBuild bool) {
	client := &http.Client{Timeout: 700 * time.Millisecond}
	for _, p := range ports {
		info, ok := pilotoProbeInstance(client, p)
		if !ok {
			continue
		}
		if info.Build == pilotoBuild {
			return true
		}
		if pilotoRequestReplace(client, p) {
			pilotoWaitPortFree(p, 5*time.Second)
		}
	}
	return false
}

// endpoint interno de substituicao: so POST local com cabecalho
// proprio (preflight barra pagina de outro site), recusado com
// exame registrando/registro nao salvo. Nao e botao de desligar:
// nao aparece na interface nem no menu da bandeja.
func (s *pilotoServer) handlePilotoSubstituir(w http.ResponseWriter, r *http.Request) {
	if !s.unified || r.Method != http.MethodPost ||
		r.Header.Get("X-ECG-Atualizar") == "" {
		writeJSON(w, 404, map[string]string{"error": "endereco nao encontrado"})
		return
	}
	if s.pilotoBusy() {
		writeJSON(w, 409, map[string]string{"error": "exame registrando: atualizacao adiada"})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "build": pilotoBuild})
	if s.onShutdown != nil {
		go func() {
			time.Sleep(100 * time.Millisecond)
			s.onShutdown()
		}()
	}
}
