package main

// v0.11.0: eletrodo solto nomeado, busca de exames salvos,
// aviso de versao nova, preparacao da calibracao do Dynamis e
// da comparacao com os programas originais.

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---------- eletrodo solto por nome ----------

// eletrodos que formam cada derivacao (nomes usados na tela do
// WinCardio: BD/BE/PE/PD + precordiais V1-V6).
var leadElectrodes = map[string][]string{
	"DI":   {"BD (braço direito)", "BE (braço esquerdo)"},
	"D1":   {"BD (braço direito)", "BE (braço esquerdo)"},
	"DII":  {"BD (braço direito)", "PE (perna esquerda)"},
	"D2":   {"BD (braço direito)", "PE (perna esquerda)"},
	"DIII": {"BE (braço esquerdo)", "PE (perna esquerda)"},
	"D3":   {"BE (braço esquerdo)", "PE (perna esquerda)"},
	"aVR":  {"BD (braço direito)"},
	"AVR":  {"BD (braço direito)"},
	"aVL":  {"BE (braço esquerdo)"},
	"AVL":  {"BE (braço esquerdo)"},
	"aVF":  {"PE (perna esquerda)"},
	"AVF":  {"PE (perna esquerda)"},
	"V1":   {"V1"}, "V2": {"V2"}, "V3": {"V3"},
	"V4": {"V4"}, "V5": {"V5"}, "V6": {"V6"},
}

// looseElectrodes traduz derivacoes soltas/saturadas para os
// eletrodos a conferir, sem repetir. Precordial nomeia o proprio
// eletrodo; derivacao dos membros nomeia os dois eletrodos que a
// formam (nao da para saber qual dos dois soltou so pela derivacao).
func looseElectrodes(leads []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, lead := range leads {
		for _, e := range leadElectrodes[strings.TrimSpace(lead)] {
			if !seen[e] {
				seen[e] = true
				out = append(out, e)
			}
		}
	}
	return out
}

// looseMessage: aviso curto e acionavel para o rodape, ex.:
// "Confira o eletrodo V3" ou "Confira os eletrodos BD..., PE...".
func looseMessage(leads []string) string {
	e := looseElectrodes(leads)
	if len(e) == 0 {
		return ""
	}
	if len(e) == 1 {
		return "Confira o eletrodo " + e[0] + " (solto ou sem contato)"
	}
	return "Confira os eletrodos " + strings.Join(e, " e ") + " (solto ou sem contato)"
}

// ---------- busca de exames salvos (paciente/data) ----------

func normalizeSearch(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	repl := strings.NewReplacer("á", "a", "à", "a", "ã", "a", "â", "a",
		"é", "e", "ê", "e", "í", "i", "ó", "o", "ô", "o", "õ", "o",
		"ú", "u", "ç", "c", "_", " ", "-", " ", "/", " ")
	return strings.Join(strings.Fields(repl.Replace(s)), " ")
}

// examMatchesQuery casa nome do paciente (no nome do arquivo),
// data (2026-12-29, 29/12/2026 ou 29 12) e texto livre.
func examMatchesQuery(name, modTime, query string) bool {
	q := normalizeSearch(query)
	if q == "" {
		return true
	}
	hay := normalizeSearch(name + " " + modTime)
	// data no nome do arquivo: 2026 12 29 tambem casa 29 12 2026
	if t, err := time.Parse("02/01/2006 15:04:05", modTime); err == nil {
		hay += " " + t.Format("2006 01 02") + " " + t.Format("02 01 2006")
	}
	for _, term := range strings.Fields(q) {
		if !strings.Contains(hay, term) {
			return false
		}
	}
	return true
}

// ---------- aviso de versao nova ----------

const updateCheckURLDefault = "https://api.github.com/repos/rjofox/ecgdesktop/releases/latest"

func updateCheckURL() string {
	if u := strings.TrimSpace(os.Getenv("ECG_UPDATE_URL")); u != "" {
		return u
	}
	return updateCheckURLDefault
}

func parseVersion(v string) []int {
	v = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(v), "v"))
	parts := strings.Split(v, ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(strings.TrimRight(p, "abcdefghijklmnopqrstuvwxyz-"))
		if err != nil {
			return nil
		}
		out = append(out, n)
	}
	return out
}

// versionNewer: true se latest > current (semver simples x.y.z).
func versionNewer(latest, current string) bool {
	a, b := parseVersion(latest), parseVersion(current)
	if a == nil || b == nil {
		return false
	}
	for i := 0; i < len(a) || i < len(b); i++ {
		var x, y int
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			return x > y
		}
	}
	return false
}

type updateInfo struct {
	Current   string `json:"current"`
	Latest    string `json:"latest,omitempty"`
	Available bool   `json:"available"`
	URL       string `json:"url,omitempty"`
	Note      string `json:"note,omitempty"`
}

func checkUpdate(client *http.Client, url string) updateInfo {
	info := updateInfo{Current: appVersion}
	if client == nil {
		client = &http.Client{Timeout: 6 * time.Second}
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		info.Note = "não consegui conferir agora"
		return info
	}
	req.Header.Set("User-Agent", "ECGDesktop/"+appVersion)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := client.Do(req)
	if err != nil {
		info.Note = "sem internet ou servidor indisponível; confiro de novo depois"
		return info
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		info.Note = "nenhuma versão publicada ainda no canal de atualização"
		return info
	}
	if resp.StatusCode != http.StatusOK {
		info.Note = "não consegui conferir agora"
		return info
	}
	var rel struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil || rel.TagName == "" {
		info.Note = "resposta de atualização não reconhecida"
		return info
	}
	info.Latest = strings.TrimPrefix(rel.TagName, "v")
	info.URL = rel.HTMLURL
	info.Available = versionNewer(info.Latest, appVersion)
	if !info.Available {
		info.Note = "você já está na versão mais nova publicada"
	}
	return info
}

func handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, checkUpdate(nil, updateCheckURL()))
}

// ---------- calibracao do Dynamis (preparacao) ----------

// robustPeakToPeak: amplitude pico a pico ignorando 1% das pontas
// (ruido/espicula), para a triangular do simulador.
func robustPeakToPeak(vals []float64) float64 {
	if len(vals) < 10 {
		return 0
	}
	sorted := append([]float64(nil), vals...)
	sort.Float64s(sorted)
	lo := sorted[len(sorted)/100]
	hi := sorted[len(sorted)-1-len(sorted)/100]
	return hi - lo
}

// POST /api/calibracao/dynamis/analisar {"amplitude_mv":1}
// Analisa o ultimo registro capturado (ainda nao salvo): mede a
// amplitude em contagens em DII e calcula contagens/mV. NAO aplica
// sozinho: o valor so entra no programa depois de conferir com o
// programa do fabricante no mesmo sinal (roteiro em docs/06).
func handleDynamisCalibrationAnalyze(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	var req struct {
		AmplitudeMV float64 `json:"amplitude_mv"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.AmplitudeMV <= 0 {
		req.AmplitudeMV = 1
	}
	pending.mu.Lock()
	var last *pendingRecord
	if len(pending.records) > 0 {
		last = pending.records[len(pending.records)-1]
	}
	pending.mu.Unlock()
	if last == nil {
		writeJSON(w, 400, map[string]string{"error": "registre um tracado primeiro (simulador forma 2, visor 2 075, amplitude 100 = 1 mV) e clique de novo, sem salvar ainda."})
		return
	}
	if last.device != deviceDynamis {
		writeJSON(w, 400, map[string]string{"error": "o ultimo registro nao e do Dynamis; os outros aparelhos ja saem calibrados."})
		return
	}
	// DII = indice 1 na ordem dynLeadNames
	pp := robustPeakToPeak(last.values[1])
	if pp <= 0 {
		writeJSON(w, 400, map[string]string{"error": "nao medi amplitude no registro; confira o simulador/cabos e registre de novo."})
		return
	}
	countsPerMV := pp / req.AmplitudeMV
	report := fmt.Sprintf("CALIBRACAO DO DYNAMIS - MEDICAO (ainda nao aplicada)\r\n"+
		"Data/hora: %s\r\nRegistro analisado: %d (%.1f s a %d Hz, derivacao DII)\r\n"+
		"Simulador: forma 2 (triangular), visor 2 075, amplitude informada: %.3f mV pico a pico\r\n"+
		"Amplitude medida no nosso programa: %.1f contagens pico a pico\r\n"+
		"Escala calculada: %.2f contagens/mV\r\n\r\n"+
		"PROXIMO PASSO (obrigatorio antes de aplicar):\r\n"+
		"1. Sem mexer no simulador nem nos cabos, feche o nosso programa,\r\n"+
		"   abra o programa do fabricante e faca o exame do mesmo sinal.\r\n"+
		"2. Confira se a amplitude la bate com %.3f mV e anote o valor.\r\n"+
		"3. Envie este relatorio e o exame do fabricante para conferir;\r\n"+
		"   so entao a escala entra no programa.\r\n",
		time.Now().Format("02/01/2006 15:04:05"), last.number, last.seconds, last.rate,
		req.AmplitudeMV, pp, countsPerMV, req.AmplitudeMV)
	name := "calibracao-dynamis-" + time.Now().Format("20060102-150405") + ".txt"
	_ = os.MkdirAll(cfg.OutputFolder, 0755)
	path := filepath.Join(cfg.OutputFolder, name)
	_ = os.WriteFile(path, []byte(report), 0600)
	writeJSON(w, 200, map[string]any{
		"ok": true, "peak_to_peak_counts": pp,
		"counts_per_mv": countsPerMV, "amplitude_mv": req.AmplitudeMV,
		"report_name": name, "report_path": path, "report": report,
		"applied": false,
	})
}
