package main

// v0.12.0: backup automatico, qualidade do sinal antes de
// gravar e manual do enfermeiro dentro
// do programa, assinatura digital preparada (script + docs).
// Atalhos de teclado e modo apresentacao ficam na tela
// (ui.html/piloto.html). Exame novo continua so .ecgpack.

import (
	_ "embed"
	"fmt"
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

// ---------- qualidade do sinal antes de registrar ----------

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
		"bom":       "Qualidade boa: pode registrar.",
		"atencao":   "Qualidade com atencao: confira contato, pele e ruido antes de registrar.",
		"solto":     "Eletrodo solto ou saturado: confira o eletrodo indicado antes de registrar.",
		"sem_sinal": "Sem sinal suficiente para avaliar a qualidade.",
	}[overall]
	if m := looseMessage(looseNames); m != "" && overall == "solto" {
		msg = m + ". Nao registre assim."
	}
	// v0.16.0 painel da imagem: escore, eletrodos, ruido de rede,
	// artefatos e contato, tudo medido do buffer (sem inventar)
	score := 0
	if overall != "sem_sinal" {
		score = 100
		for _, q := range leads {
			switch q.Status {
			case "solto":
				score -= 18
			case "atencao":
				score -= 7
			}
			score -= int(q.Saturation / 5)
		}
		if score < 0 {
			score = 0
		}
	}
	label := map[string]string{"bom": "Excelente", "atencao": "Atenção",
		"solto": "Ruim", "sem_sinal": "Sem sinal"}[overall]
	if overall == "bom" && score < 85 {
		label = "Boa"
	}
	// eletrodos da imagem: RA LA LL RL + V1-V6; membro ruim se
	// derivacao que o usa esta solta/atencao
	leadStatus := map[string]string{}
	for _, q := range leads {
		leadStatus[q.Lead] = q.Status
	}
	worst := func(names ...string) string {
		out := "bom"
		if overall == "sem_sinal" {
			return "sem_sinal"
		}
		for _, nm := range names {
			switch leadStatus[nm] {
			case "solto":
				return "solto"
			case "atencao":
				out = "atencao"
			}
		}
		return out
	}
	electrodes := []map[string]any{
		{"name": "RA", "status": worst("D1", "D2", "AVR")},
		{"name": "LA", "status": worst("D1", "D3", "AVL")},
		{"name": "LL", "status": worst("D2", "D3", "AVF")},
		{"name": "RL", "status": worst("D1", "D2", "D3")},
	}
	for _, v := range []string{"V1", "V2", "V3", "V4", "V5", "V6"} {
		electrodes = append(electrodes, map[string]any{"name": v, "status": worst(v)})
	}
	// ruido de rede: energia 50/60 Hz (Goertzel) em D2 bruto
	// comparada ao RMS total; artefato: ruido medio das derivacoes
	networkRatio, artifactNoise := 0.0, 0.0
	if overall != "sem_sinal" && len(vals) > 1 && len(vals[1]) > rate {
		d2 := vals[1]
		mean := 0.0
		for _, v := range d2 {
			mean += v
		}
		mean /= float64(len(d2))
		rms := 0.0
		for _, v := range d2 {
			rms += (v - mean) * (v - mean)
		}
		rms = math.Sqrt(rms / float64(len(d2)))
		for _, f := range []float64{50, 60} {
			re, im := 0.0, 0.0
			for i, v := range d2 {
				a := 2 * math.Pi * f * float64(i) / float64(rate)
				re += (v - mean) * math.Cos(a)
				im -= (v - mean) * math.Sin(a)
			}
			amp := 2 * math.Hypot(re, im) / float64(len(d2))
			if rms > 0 && amp/rms > networkRatio {
				networkRatio = amp / rms
			}
		}
		for _, q := range leads {
			artifactNoise += q.Noise
		}
		artifactNoise /= float64(len(leads))
	}
	networkLevel, artifactLevel, contact := "Indisponível", "Indisponível", "Indisponível"
	if overall != "sem_sinal" {
		networkLevel = "Baixo"
		if networkRatio > 0.5 {
			networkLevel = "Alto"
		} else if networkRatio > 0.2 {
			networkLevel = "Médio"
		}
		artifactLevel = "Ausentes"
		if artifactNoise > 25 {
			artifactLevel = "Presentes"
		} else if artifactNoise > 10 {
			artifactLevel = "Leves"
		}
		contact = "Bom"
		if overall == "solto" {
			contact = "Ruim"
		} else if overall == "atencao" {
			contact = "Regular"
		}
	}
	// Teste de cabo: suspeita (nao confirmacao) quando poucas
	// derivacoes estao saturadas/planas/muito ruidosas e as demais
	// estao boas. Pode ser cabo, contato ou eletrodo.
	cableLeads := []string{}
	cableStatus := "indisponivel"
	if overall != "sem_sinal" {
		noises := []float64{}
		good := 0
		for _, q := range leads {
			noises = append(noises, q.Noise)
			if q.Status == "bom" { good++ }
		}
		for i := 0; i < len(noises); i++ {
			for j := i + 1; j < len(noises); j++ {
				if noises[j] < noises[i] { noises[i], noises[j] = noises[j], noises[i] }
			}
		}
		medNoise := noises[len(noises)/2]
		for _, q := range leads {
			isolated := q.Saturation > 20 || q.Amplitude < 5 ||
				(q.Noise > 25 && q.Noise > 3*math.Max(medNoise, 1))
			if isolated && good >= 8 { cableLeads = append(cableLeads, q.Lead) }
		}
		if len(cableLeads) > 0 { cableStatus = "suspeito" } else { cableStatus = "sem_suspeita" }
	}
	cableMessage := "Sem suspeita de cabo danificado nas derivações avaliadas."
	if cableStatus == "suspeito" {
		cableMessage = "Suspeita de cabo danificado ou mau contato: verificar cabo e eletrodo da derivação indicada. Não é confirmação."
	} else if cableStatus == "indisponivel" {
		cableMessage = "Sem sinal suficiente para testar o cabo."
	}
	return map[string]any{
		"overall": overall, "message": msg, "leads": leads,
		"cable_status": cableStatus, "cable_leads": cableLeads,
		"cable_message": cableMessage,
		"seconds": float64(n) / float64(rate),
		"score":   score, "label": label, "electrodes": electrodes,
		"network_noise": networkLevel, "network_ratio": networkRatio,
		"artifacts": artifactLevel, "contact": contact,
	}
}

func handleSignalQuality(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, signalQuality())
}

// ---------- manual do enfermeiro ----------

func handleManual(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(manualEnfermeiroHTML)
}
