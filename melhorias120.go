package main

// v0.12.0: backup automatico, qualidade do sinal antes de
// gravar, manual do enfermeiro e video de treinamento dentro
// do programa, assinatura digital preparada (script + docs).
// Atalhos de teclado e modo apresentacao ficam na tela
// (ui.html/piloto.html). Exame novo continua so .ecgpack.

import (
	_ "embed"
	"fmt"
	"bytes"
	"encoding/base64"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

//go:embed manual-enfermeiro.html
var manualEnfermeiroHTML []byte

// Video guardado em base64 no repositorio (push so aceita
// texto); decodificado uma vez ao abrir.
//
//go:embed treinamento.mp4.b64
var treinamentoMP4B64 string

var treinamentoMP4 = func() []byte {
	data, err := base64.StdEncoding.DecodeString(
		strings.ReplaceAll(treinamentoMP4B64, "\n", ""))
	if err != nil {
		return nil
	}
	return data
}()

// ---------- backup automatico ----------

func defaultBackupFolder() string {
	home, _ := os.UserHomeDir()
	if home == "" {
		home = "."
	}
	return filepath.Join(home, "Documents", "ECGDesktop", "backup")
}

func backupEnabled() bool {
	return cfg.BackupEnabled == nil || *cfg.BackupEnabled
}

func backupFolder() string {
	if strings.TrimSpace(cfg.BackupFolder) != "" {
		return cfg.BackupFolder
	}
	if v := strings.TrimSpace(os.Getenv("ECG_BACKUP_DIR")); v != "" {
		return v
	}
	return defaultBackupFolder()
}

// copyExamToBackup copia o .ecgpack salvo para a pasta de
// backup (com subpasta ano-mes), sem sobrescrever copia
// existente de mesmo nome e tamanho. Falha de backup nao
// desfaz o exame salvo: volta como aviso.
func copyExamToBackup(srcPath string) (string, error) {
	if !backupEnabled() {
		return "", nil
	}
	dstDir := filepath.Join(backupFolder(), time.Now().Format("2006-01"))
	if err := os.MkdirAll(dstDir, 0755); err != nil {
		return "", err
	}
	dst := filepath.Join(dstDir, filepath.Base(srcPath))
	if st, err := os.Stat(dst); err == nil {
		if src, err2 := os.Stat(srcPath); err2 == nil && st.Size() == src.Size() {
			return dst, nil
		}
		dst = filepath.Join(dstDir, strings.TrimSuffix(filepath.Base(srcPath), ".ecgpack")+
			"-"+time.Now().Format("150405")+".ecgpack")
	}
	in, err := os.Open(srcPath)
	if err != nil {
		return "", err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(dst)
		return "", err
	}
	if err := out.Close(); err != nil {
		os.Remove(dst)
		return "", err
	}
	return dst, nil
}

// backupExamBytes: versao para a web/piloto, onde o exame
// chega em memoria. name e so o nome do arquivo .ecgpack.
// applyBackupEnabled persiste a escolha (Configuracao do
// executavel e da web): desabilitar fica salvo e vale nos
// proximos exames, ate religar.
func applyBackupEnabled(v *bool) bool {
	if v != nil {
		cfg.BackupEnabled = v
		if configPath != "" {
			_ = saveConfig()
		}
	}
	return backupEnabled()
}

func backupExamBytes(name string, data []byte) (string, error) {
	if !backupEnabled() || os.Getenv("ECG_BACKUP_OFF") == "1" {
		return "", nil
	}
	base := filepath.Base(name)
	if !strings.HasSuffix(strings.ToLower(base), ".ecgpack") {
		return "", fmt.Errorf("backup so de .ecgpack")
	}
	dstDir := filepath.Join(backupFolder(), time.Now().Format("2006-01"))
	if err := os.MkdirAll(dstDir, 0755); err != nil {
		return "", err
	}
	dst := filepath.Join(dstDir, base)
	if st, err := os.Stat(dst); err == nil && st.Size() == int64(len(data)) {
		return dst, nil
	} else if err == nil {
		dst = filepath.Join(dstDir, strings.TrimSuffix(base, ".ecgpack")+
			"-"+time.Now().Format("150405")+".ecgpack")
	}
	if err := os.WriteFile(dst, data, 0600); err != nil {
		return "", err
	}
	return dst, nil
}

func handleBackupStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"enabled": backupEnabled(),
		"folder":  backupFolder(),
		"note":    "Ao salvar, uma copia do .ecgpack vai para a pasta de backup (subpasta ano-mes).",
	})
}

// ---------- qualidade do sinal antes de gravar ----------

type leadQuality struct {
	Lead       string  `json:"lead"`
	Status     string  `json:"status"` // bom | atencao | solto | sem_sinal
	Saturation float64 `json:"saturation_pct"`
	Noise      float64 `json:"noise"`
	Amplitude  float64 `json:"amplitude"`
}

// signalQuality avalia os ultimos ~3 s do buffer: saturacao,
// linha reta e ruido (diferenca media entre amostras).
// Nao interpreta o ECG: so contato/ruido/saturacao.
func signalQuality() map[string]any {
	dynCap.mu.Lock()
	rate := dynCap.sampleRateLocked()
	total, count := dynCap.total, dynCap.count
	state := dynCap.state
	looseNames := append([]string{}, dynCap.looseLeadNames...)
	want := int64(3 * rate)
	if want > int64(count) {
		want = int64(count)
	}
	vals := make([][]float64, 12)
	satCount := make([]int, 12)
	n := 0
	for idx := total - want; idx < total; idx++ {
		s, _, ok := dynCap.atLocked(idx)
		if !ok {
			continue
		}
		n++
		for i := range dynLeadNames {
			vals[i] = append(vals[i], float64(s.leads[i]))
			if s.sat&(1<<uint(i)) != 0 {
				satCount[i]++
			}
		}
	}
	dynCap.mu.Unlock()

	looseSet := map[string]bool{}
	for _, name := range looseNames {
		looseSet[name] = true
	}
	leads := []leadQuality{}
	overall := "bom"
	if state != dynStateRunning || n < rate/2 {
		overall = "sem_sinal"
	}
	for i, name := range dynLeadNames {
		q := leadQuality{Lead: name, Status: "bom"}
		if n > 0 {
			q.Saturation = 100 * float64(satCount[i]) / float64(n)
			lo, hi, diff := math.Inf(1), math.Inf(-1), 0.0
			for j, v := range vals[i] {
				if v < lo {
					lo = v
				}
				if v > hi {
					hi = v
				}
				if j > 0 {
					diff += math.Abs(v - vals[i][j-1])
				}
			}
			q.Amplitude = hi - lo
			if len(vals[i]) > 1 {
				q.Noise = diff / float64(len(vals[i])-1)
			}
		}
		switch {
		case overall == "sem_sinal":
			q.Status = "sem_sinal"
		case looseSet[name] || q.Saturation > 20:
			q.Status = "solto"
		case q.Amplitude < 5 || q.Noise > 25 || q.Saturation > 2:
			q.Status = "atencao"
		}
		if q.Status == "solto" {
			overall = "solto"
		} else if q.Status == "atencao" && overall == "bom" {
			overall = "atencao"
		}
		leads = append(leads, q)
	}
	msg := map[string]string{
		"bom":       "Qualidade boa: pode gravar.",
		"atencao":   "Qualidade com atencao: confira contato, pele e ruido antes de gravar.",
		"solto":     "Eletrodo solto ou saturado: confira o eletrodo indicado antes de gravar.",
		"sem_sinal": "Sem sinal suficiente para avaliar a qualidade.",
	}[overall]
	if m := looseMessage(looseNames); m != "" && overall == "solto" {
		msg = m + ". Nao grave assim."
	}
	return map[string]any{
		"overall": overall, "message": msg, "leads": leads,
		"seconds": float64(n) / float64(rate),
	}
}

func handleSignalQuality(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, signalQuality())
}

// ---------- manual e video de treinamento ----------

func handleManual(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(manualEnfermeiroHTML)
}

func handleTreinamento(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeContent(w, r, "treinamento.mp4", time.Time{},
		bytes.NewReader(treinamentoMP4))
}
