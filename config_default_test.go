package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// v0.5.5: programa recem-baixado, sem configuracao salva, ja vem em
// "Automatico (detectar aparelho)". Quem ja tem escolha salva mantem
// a sua; configuracao antiga sem o campo device mantem o padrao
// historico (Dynamis), sem sobrescrever nada.
func TestPadraoAutomaticoSemConfiguracao(t *testing.T) {
	oldCfg, oldPath := cfg, configPath
	defer func() { cfg, configPath = oldCfg, oldPath }()

	casos := []struct {
		nome     string
		conteudo string // "" = arquivo inexistente
		querCfg  string
		querSel  string
	}{
		{"sem arquivo de configuracao", "", deviceAuto, deviceAuto},
		{"escolha salva dynamis", `{"device":"dynamis"}`, deviceDynamis, deviceDynamis},
		{"escolha salva wincardio", `{"device":"wincardio-v5"}`, deviceWinCardio, deviceWinCardio},
		{"escolha salva wincardio v6", `{"device":"wincardio-v6"}`, deviceWinCardioV6, deviceWinCardioV6},
		{"escolha salva automatico", `{"device":"auto"}`, deviceAuto, deviceAuto},
		{"config antiga sem device", `{"output_folder":"x"}`, "", deviceDynamis},
	}
	for _, c := range casos {
		path := filepath.Join(t.TempDir(), "ecgdesktop-config.json")
		if c.conteudo != "" {
			if err := os.WriteFile(path, []byte(c.conteudo), 0600); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("ECG_DESKTOP_CONFIG", path)
		loadConfig()
		if cfg.Device != c.querCfg {
			t.Errorf("%s: cfg.Device = %q, queria %q", c.nome, cfg.Device, c.querCfg)
		}
		if got := savedDevice(); got != c.querSel {
			t.Errorf("%s: savedDevice() = %q, queria %q", c.nome, got, c.querSel)
		}
	}
}

// Folha estilo WinCardio da janela de Salvar exame: a FC do registro
// sai do estimador de picos de D2 (simulador ~60 bpm).
func TestRecordHeartRateBPM(t *testing.T) {
	rate := 300
	vals := make([][]float64, 12)
	for i := range vals {
		vals[i] = make([]float64, 10*rate)
	}
	for beat := 0; beat < 10; beat++ {
		center := beat*rate + rate/2
		for j := -3; j <= 3; j++ {
			vals[1][center+j] = 150 // pico R de D2 a cada 1 s = 60 bpm
		}
	}
	p := &pendingRecord{values: vals, rate: rate, capturedAt: time.Now()}
	if hr := recordHeartRateBPM(p); hr < 58 || hr > 62 {
		t.Fatalf("FC do registro = %.1f, queria ~60", hr)
	}
	if hr := recordHeartRateBPM(&pendingRecord{rate: rate}); hr != 0 {
		t.Fatalf("registro vazio: FC = %.1f, queria 0", hr)
	}
}
