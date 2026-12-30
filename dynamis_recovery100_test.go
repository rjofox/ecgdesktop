package main

import (
	"math"
	"testing"
	"time"
)

// v0.10.0 — diagnostico de 29/12/2026 (v0.9.9, V3 solta): o reset
// curto unico disparou 5 s apos soltar, com flags anormais e V3
// saturada durante toda a avaliacao (cabo ainda fora); as flags so
// normalizaram depois da avaliacao vencida e o programa fechou a
// porta 0-1 s depois, sem novo reset curto com o cabo de volta e
// sem dar tempo a plausibilidade. Correcao: reset curto repetido
// com pausas crescentes (500 ms, 1 s, 2 s), proxima tentativa
// imediata ao vencer a avaliacao e carencia com flags/saturacao
// limpas antes de confirmar solto/escalar.

func esperaResetTerminar(t *testing.T, c *dynCapture, fake *fakeDynSerial, escritas int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		fake.mu.Lock()
		n := len(fake.writes)
		fake.mu.Unlock()
		c.mu.Lock()
		done := !c.shortResetting
		c.mu.Unlock()
		if n >= escritas && done {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("reset curto nao terminou (escritas esperadas %d)", escritas)
}

func TestResetCurtoRepeteComPausasCrescentesAntesDoFallback(t *testing.T) {
	if appVersion != "0.19.11" {
		t.Errorf("appVersion = %q, quer 0.19.11", appVersion)
	}
	esperado := []time.Duration{500 * time.Millisecond, time.Second, 2 * time.Second}
	if len(dynShortResetPauses) != len(esperado) {
		t.Fatalf("pausas = %v, quer %v", dynShortResetPauses, esperado)
	}
	for i, p := range esperado {
		if dynShortResetPauses[i] != p {
			t.Fatalf("pausas = %v, quer %v", dynShortResetPauses, esperado)
		}
	}
	fake := &fakeDynSerial{}
	c := &dynCapture{
		state: dynStateRunning, device: deviceDynamis, port: "COM9",
		serial: fake, looseLatched: true, looseLeadNames: []string{"V3"},
	}
	// tres tentativas curtas na mesma ocorrencia, sem fechar a porta
	for tentativa := 1; tentativa <= 3; tentativa++ {
		if !c.tryShortReset(tentativa, false) {
			t.Fatalf("tentativa curta %d nao disparou", tentativa)
		}
		esperaResetTerminar(t, c, fake, 2*tentativa)
		c.mu.Lock()
		stage := c.recoveryStage
		c.mu.Unlock()
		if stage != tentativa {
			t.Fatalf("recoveryStage = %d, quer %d", stage, tentativa)
		}
	}
	// esgotadas: quem chama segue para fechar/reabrir (fallback)
	if c.tryShortReset(4, false) {
		t.Fatal("reset curto disparou apos esgotar as tentativas; esperado fallback")
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.closed {
		t.Fatal("reset curto fechou a porta; nao deveria")
	}
	if len(fake.writes) != 6 {
		t.Fatalf("escritas = %d, esperado 6 (parar/iniciar x3)", len(fake.writes))
	}
}

// Avaliacao vencida com solto ainda confirmado: o vigia dispara a
// proxima tentativa curta na hora, sem esperar outro ciclo de 5 s.
func TestVigiaRepeteResetCurtoAoVencerAvaliacao(t *testing.T) {
	fake := &fakeDynSerial{}
	c := &dynCapture{
		state: dynStateRunning, device: deviceDynamis, port: "COM9",
		serial: fake, looseLatched: true, looseLeadNames: []string{"V3"},
		recoveryStage: 1, shortResetEvalUntil: time.Now().Add(-time.Second),
	}
	c.resetLocked()
	// V3 saturada com flags de solto (cabo ainda fora apos a 1a tentativa)
	saturadas := make([]dynParsed, 0, 2400)
	for i := 0; i < 2400; i++ {
		var s dynSample
		s.flags = 0x6D
		s.sat = 1 << 8 // V3
		s.leads[8] = 2047
		saturadas = append(saturadas, dynParsed{sample: s})
	}
	c.appendParsed(saturadas, nil)
	c.autoTick(time.Now())
	c.mu.Lock()
	stage := c.recoveryStage
	resetting := c.shortResetting
	c.mu.Unlock()
	if stage != 2 || !resetting {
		t.Fatalf("vigia nao repetiu o reset curto ao vencer a avaliacao (stage=%d resetting=%v)", stage, resetting)
	}
	esperaResetTerminar(t, c, fake, 2)
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.closed {
		t.Fatal("vigia fechou a porta em vez de repetir o reset curto")
	}
}

// Flags/saturacao limpas (cabo de volta) com plausibilidade ainda
// assentando: nao confirma solto nem escala durante a carencia;
// vencida a carencia sem plausibilidade, confirma.
func TestCarenciaComFlagsLimpasAntesDeConfirmarSolto(t *testing.T) {
	c := &dynCapture{state: dynStateRunning, device: deviceDynamis, port: "COM9"}
	c.resetLocked()
	// V3 saturada: trava liga e confirma
	saturadas := make([]dynParsed, 0, 2400)
	for i := 0; i < 2400; i++ {
		var s dynSample
		s.flags = 0x6D
		s.sat = 1 << 8
		s.leads[8] = 2047
		saturadas = append(saturadas, dynParsed{sample: s})
	}
	c.appendParsed(saturadas, nil)
	t0 := time.Now()
	if !c.looseLocked(t0) || !c.looseConfirmed {
		t.Fatal("pre-condicao: V3 saturada deveria confirmar solto")
	}
	// cabo de volta: flags normais, sem saturacao, mas sinal ainda
	// nao plausivel (linha quase reta assentando)
	c.mu.Lock()
	c.noteSessionStartedLocked()
	c.mu.Unlock()
	limpas := make([]dynParsed, 0, 3600)
	for i := 0; i < 3600; i++ {
		var s dynSample
		s.flags = 0x2D
		s.leads[8] = 10
		limpas = append(limpas, dynParsed{sample: s})
	}
	c.appendParsed(limpas, nil)
	if !c.looseLocked(t0.Add(time.Second)) {
		t.Fatal("trava limpou sem plausibilidade")
	}
	if c.looseConfirmed {
		t.Fatal("confirmou solto com flags limpas durante a carencia; escalaria para fechar a porta")
	}
	// carencia vencida sem plausibilidade: confirma de novo
	if !c.looseLocked(t0.Add(time.Second + dynShortResetEvalGrace + time.Second)) {
		t.Fatal("trava sumiu sem plausibilidade")
	}
	if !c.looseConfirmed {
		t.Fatal("nao confirmou solto apos a carencia vencer sem plausibilidade")
	}
	// sinal plausivel estavel limpa a trava e zera as tentativas
	c.mu.Lock()
	c.noteSessionStartedLocked()
	c.recoveryStage = 2
	c.mu.Unlock()
	boas := make([]dynParsed, 0, 3600)
	for i := 0; i < 3600; i++ {
		var s dynSample
		s.flags = 0x2D
		s.leads[8] = int16(200 * math.Sin(2*math.Pi*float64(i)/1200))
		if i%1200 == 0 {
			s.leads[8] = 600
		}
		boas = append(boas, dynParsed{sample: s})
	}
	c.appendParsed(boas, nil)
	t1 := time.Now()
	c.looseLocked(t1)
	if c.looseLocked(t1.Add(dynLooseRecoveredStableFor + time.Second)) {
		t.Fatal("trava nao limpou com sinal plausivel e estavel")
	}
	c.mu.Lock()
	stage := c.recoveryStage
	c.mu.Unlock()
	if stage != 0 {
		t.Errorf("recoveryStage = %d, quer 0 apos recuperar", stage)
	}
}
