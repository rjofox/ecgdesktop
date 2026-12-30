package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

// v0.19.12: contagem regressiva da calibracao/assentamento do
// WinCardio bate com a espera real. Antes o status mostrava o
// caminho rapido (minimo+estabilidade, ~7 s) e travava em 0
// enquanto o aviso so sumia no teto de 35 s sem estabilizar.
func TestContagemCalibracao1912(t *testing.T) {
	if appVersion != "0.19.12" {
		t.Fatalf("appVersion=%s", appVersion)
	}
	ui, _ := os.ReadFile("ui.html")
	web, _ := os.ReadFile("piloto.html")
	for _, txt := range []string{string(ui), string(web)} {
		if !strings.Contains(txt, "libera assim que estabilizar, no máximo quando a contagem zerar") {
			t.Error("tela sem texto da contagem real")
		}
		if strings.Contains(txt, "libera quando a contagem zerar") &&
			!strings.Contains(txt, "no máximo quando a contagem zerar") {
			t.Error("tela ainda promete liberar so ao zerar")
		}
	}

	dynCap.mu.Lock()
	savedState, savedDevice, savedSelection := dynCap.state, dynCap.device, dynCap.selection
	savedPhase, savedReplay := dynCap.phase, dynCap.replay
	savedStarted, savedReady, savedStable := dynCap.startedAt, dynCap.readyAt, dynCap.settleStableSince
	dynCap.mu.Unlock()
	defer func() {
		dynCap.mu.Lock()
		dynCap.state, dynCap.device, dynCap.selection = savedState, savedDevice, savedSelection
		dynCap.phase, dynCap.replay = savedPhase, savedReplay
		dynCap.startedAt, dynCap.readyAt, dynCap.settleStableSince = savedStarted, savedReady, savedStable
		dynCap.mu.Unlock()
	}()

	now := time.Now()
	setup := func(startedAgo, readyIn time.Duration, stableSince time.Time) {
		dynCap.mu.Lock()
		defer dynCap.mu.Unlock()
		dynCap.state = dynStateRunning
		dynCap.device = deviceWinCardio
		dynCap.selection = deviceWinCardio
		dynCap.replay = false
		dynCap.phase = "assentando"
		dynCap.startedAt = now.Add(-startedAgo)
		dynCap.readyAt = now.Add(readyIn)
		dynCap.settleStableSince = stableSince
	}
	left := func() int {
		dynCap.mu.Lock()
		defer dynCap.mu.Unlock()
		return dynCap.settleSecondsLeftLocked(now)
	}

	// comecou o assentamento, sem estabilizar: conta ate o teto
	// de 35 s (nao 7/8 s do caminho rapido)
	setup(0, 35*time.Second, time.Time{})
	if got := left(); got != 35 {
		t.Errorf("inicio sem estabilizar: %d s, quer 35", got)
	}
	// 20 s depois, ainda sem estabilizar: faltam 15 s reais
	// (antes mostrava 0 travado)
	setup(20*time.Second, 15*time.Second, time.Time{})
	if got := left(); got != 15 {
		t.Errorf("20 s sem estabilizar: %d s, quer 15", got)
	}
	// tracado estavel contando: libera em 2 s (estabilidade)
	setup(6*time.Second, 29*time.Second, now)
	if got := left(); got != 2 {
		t.Errorf("estavel contando: %d s, quer 2", got)
	}
	// estavel ha 1,5 s: falta 1 s (arredonda para cima)
	setup(7*time.Second, 28*time.Second, now.Add(-1500*time.Millisecond))
	if got := left(); got != 1 {
		t.Errorf("estavel ha 1,5 s: %d s, quer 1", got)
	}
	// desestabilizou: volta a contar ate o teto real
	setup(8*time.Second, 27*time.Second, time.Time{})
	if got := left(); got != 27 {
		t.Errorf("desestabilizou: %d s, quer 27", got)
	}
	// fora do assentamento: sem contagem
	dynCap.mu.Lock()
	dynCap.phase = "pronto"
	dynCap.mu.Unlock()
	if got := left(); got != -1 {
		t.Errorf("pronto: %d, quer -1", got)
	}

	// status expoe a contagem real para o aviso da tela
	setup(20*time.Second, 15*time.Second, time.Time{})
	if st := dynCap.status(); st["phase_seconds_left"] != 15 {
		t.Errorf("status phase_seconds_left=%v, quer 15", st["phase_seconds_left"])
	}
}
