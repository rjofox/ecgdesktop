package main

import (
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// v0.19.7: recalibracao curta entre pacientes (Novo Exame) e botao
// Troca de cabo no Teste de cabo, aviso so no rodape, liberacao por
// estabilidade sem esperar 35 s.
func TestRecalibracao195(t *testing.T) {
	if appVersion != "0.19.11" {
		t.Fatalf("appVersion=%s", appVersion)
	}
	js := string(layoutExatoJS)
	for _, want := range []string{
		"Troca de cabo", "ecgCableSwap", "ecgRecalibrar",
		"/api/dynamis/recalibrar", "/api/cliente/recalibrar",
		"troca-de-cabo", "Recalibrando…",
	} {
		if !strings.Contains(js, want) {
			t.Errorf("layout_exato.js sem %q", want)
		}
	}
	ui, _ := os.ReadFile("ui.html")
	for _, want := range []string{
		"ecgRecalibrar('novo-exame')",
		"if(st.recalibrating)return null; // recalibracao: aviso so no rodape",
	} {
		if !strings.Contains(string(ui), want) {
			t.Errorf("ui sem %q", want)
		}
	}
	web, _ := os.ReadFile("piloto.html")
	for _, want := range []string{
		`ecgRecalibrar("novo-exame")`, "recalibratingNow",
		"pode cadastrar enquanto recalibra",
	} {
		if !strings.Contains(string(web), want) {
			t.Errorf("web sem %q", want)
		}
	}

	// estado isolado do aparelho
	dynCap.mu.Lock()
	savedState, savedDevice, savedSelection := dynCap.state, dynCap.device, dynCap.selection
	savedPhase, savedReplay, savedRecal := dynCap.phase, dynCap.replay, dynCap.recalibrating
	savedStarted, savedReady := dynCap.startedAt, dynCap.readyAt
	dynCap.mu.Unlock()
	defer func() {
		dynCap.mu.Lock()
		dynCap.state, dynCap.device, dynCap.selection = savedState, savedDevice, savedSelection
		dynCap.phase, dynCap.replay, dynCap.recalibrating = savedPhase, savedReplay, savedRecal
		dynCap.startedAt, dynCap.readyAt = savedStarted, savedReady
		dynCap.recording = 0
		dynCap.clearBufferLocked()
		dynCap.mu.Unlock()
	}()
	oldMin, oldStable, oldPeriod := settleFastMin, settleStableFor, settleWatcherPeriod
	defer func() { settleFastMin, settleStableFor, settleWatcherPeriod = oldMin, oldStable, oldPeriod }()

	setup := func(fill func(i int, s *dynSample)) {
		dynCap.mu.Lock()
		defer dynCap.mu.Unlock()
		dynCap.state = dynStateRunning
		dynCap.device = deviceWinCardio
		dynCap.selection = deviceWinCardio
		dynCap.replay = false
		dynCap.phase = "assentando"
		dynCap.recalibrating = true
		dynCap.settleStableSince = time.Time{}
		dynCap.settleReleasedEarly = false
		dynCap.startedAt = time.Now().Add(-10 * time.Second)
		dynCap.readyAt = time.Now().Add(35 * time.Second)
		dynCap.clearBufferLocked()
		dynCap.bufferDevice = deviceWinCardio
		rate := wcSampleRateHz
		parsed := make([]dynParsed, 0, 2*rate)
		for i := 0; i < 2*rate; i++ {
			var s dynSample
			for lead := 0; lead < 12; lead++ {
				s.leads[lead] = int16(100 * math.Sin(float64(i)/float64(rate)*2*math.Pi))
			}
			if fill != nil {
				fill(i, &s)
			}
			parsed = append(parsed, dynParsed{sample: s})
		}
		// appendParsed pega o mutex: solta e retoma
		dynCap.mu.Unlock()
		dynCap.appendParsed(parsed, nil)
		dynCap.mu.Lock()
		dynCap.gapAtTotal = dynCap.total - int64(2*rate)
	}

	// tracado estavel: libera cedo, sem esperar 35 s
	setup(nil)
	dynCap.mu.Lock()
	stable := dynCap.settleStableLocked()
	dynCap.mu.Unlock()
	if !stable {
		t.Fatal("tracado estavel nao reconhecido")
	}
	settleFastMin, settleStableFor, settleWatcherPeriod = 0, 50*time.Millisecond, 10*time.Millisecond
	dynCap.mu.Lock()
	gen := dynCap.gen
	dynCap.mu.Unlock()
	go settleWatcher(gen, "WinCardio v5", "COM9", 200)
	deadline := time.Now().Add(2 * time.Second)
	for {
		dynCap.mu.Lock()
		ready := dynCap.phase == "pronto" && dynCap.settleReleasedEarly && !dynCap.recalibrating
		dynCap.mu.Unlock()
		if ready {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("nao liberou cedo com tracado estavel")
		}
		time.Sleep(10 * time.Millisecond)
	}

	// derivacao saturada (cabo ainda ruim): nao libera cedo
	setup(func(i int, s *dynSample) { s.sat = 1 << 8 }) // V3
	dynCap.mu.Lock()
	stable = dynCap.settleStableLocked()
	dynCap.mu.Unlock()
	if stable {
		t.Fatal("saturado nao pode contar como estavel")
	}
	// linha de base derivando: nao libera cedo
	setup(func(i int, s *dynSample) {
		for lead := 0; lead < 12; lead++ {
			s.leads[lead] += int16(i) // deriva forte
		}
	})
	dynCap.mu.Lock()
	stable = dynCap.settleStableLocked()
	dynCap.mu.Unlock()
	if stable {
		t.Fatal("deriva de linha de base nao pode contar como estavel")
	}

	// ja conectando/calibrando: marca recalibracao sem reiniciar
	dynCap.mu.Lock()
	dynCap.state = dynStateConnecting
	dynCap.recalibrating = false
	dynCap.recording = 0
	dynCap.replay = false
	genBefore := dynCap.gen
	dynCap.mu.Unlock()
	ok, _ := recalibrateBetweenPatients()
	dynCap.mu.Lock()
	marked, genAfter := dynCap.recalibrating, dynCap.gen
	dynCap.mu.Unlock()
	if !ok || !marked || genAfter != genBefore {
		t.Errorf("conectando: ok=%v marked=%v gen %d->%d", ok, marked, genBefore, genAfter)
	}
	// gravando: recusa
	dynCap.mu.Lock()
	dynCap.recording = 1
	dynCap.mu.Unlock()
	if ok, _ := recalibrateBetweenPatients(); ok {
		t.Error("gravando nao pode recalibrar")
	}
	dynCap.mu.Lock()
	dynCap.recording = 0
	dynCap.mu.Unlock()

	// endpoint do executavel responde e marca aviso no rodape
	req := httptest.NewRequest(http.MethodPost, "/api/dynamis/recalibrar",
		strings.NewReader(`{"motivo":"troca-de-cabo"}`))
	rec := httptest.NewRecorder()
	handleDynamisRecalibrar(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"recalibrating":true`) {
		t.Errorf("endpoint recalibrar: %d %s", rec.Code, rec.Body.String())
	}
	// status expoe recalibrating para o rodape
	if st := dynCap.status(); st["recalibrating"] != true {
		t.Errorf("status recalibrating=%v", st["recalibrating"])
	}
}
