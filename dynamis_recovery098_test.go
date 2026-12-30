package main

import (
	"math"
	"testing"
	"time"
)

// v0.9.8: no aparelho real a v0.9.7 ainda fechava a porta. Causa:
// amostras saturadas anteriores ao reset curto continuavam no buffer
// e contaminavam saturacao/flags/plausibilidade; o vigia confirmava
// solto e disparava o fallback em ~5 s, antes de plausivel+3 s
// limpar a trava. Agora a avaliacao usa so amostras da sessao nova
// e o fallback fica proibido durante a janela de avaliacao.
func TestResetCurtoNaoCaiNoFallbackPorAmostrasAntigas(t *testing.T) {
	if appVersion != "0.19.14" {
		t.Errorf("appVersion = %q, quer 0.19.14", appVersion)
	}
	c := &dynCapture{state: dynStateRunning, device: deviceDynamis, port: "COM9"}
	c.resetLocked()
	// 5 s antigos saturados em V1 (indice 6) com flags de solto
	old := make([]dynParsed, 0, 6000)
	for i := 0; i < 6000; i++ {
		var s dynSample
		s.flags = 0x6D
		s.sat = 1 << 6
		s.leads[6] = 2047
		old = append(old, dynParsed{sample: s})
	}
	c.appendParsed(old, nil)
	t0 := time.Now()
	if !c.looseLocked(t0) || !c.looseConfirmed {
		t.Fatal("pre-condicao: V1 saturada deveria confirmar solto")
	}
	// reset curto: nova sessao, buffer antigo preservado
	c.mu.Lock()
	c.noteSessionStartedLocked()
	c.recoveryStage = 1
	c.shortResetEvalUntil = t0.Add(dynShortResetEvalFor)
	c.mu.Unlock()
	// 2 s novos plausiveis em V1, flags normais, sem saturacao
	fresh := make([]dynParsed, 0, 2400)
	for i := 0; i < 2400; i++ {
		var s dynSample
		s.flags = 0x2D
		s.leads[6] = int16(180 * math.Sin(2*math.Pi*float64(i)/1200))
		if i%1200 == 0 {
			s.leads[6] = 500
		}
		fresh = append(fresh, dynParsed{sample: s})
	}
	c.appendParsed(fresh, nil)
	if sat := func() []string { c.mu.Lock(); defer c.mu.Unlock(); return c.saturatedLeadsLocked() }(); len(sat) != 0 {
		t.Fatalf("saturadas apos reset = %v, esperado nenhuma (amostras antigas nao contam)", sat)
	}
	// durante a avaliacao nao confirma falha (vigia nao dispara fallback)
	if !c.looseLocked(t0.Add(time.Second)) {
		t.Fatal("trava limpou cedo demais, sem estabilidade")
	}
	if c.looseConfirmed {
		t.Fatal("confirmou solto durante a avaliacao do reset curto; fallback dispararia")
	}
	if !c.shortResetEvaluating() {
		t.Fatal("janela de avaliacao deveria estar ativa")
	}
	// plausivel estavel limpa a trava e zera a etapa
	c.looseLocked(t0.Add(2 * time.Second))
	if c.looseLocked(t0.Add(2*time.Second + dynLooseRecoveredStableFor)) {
		t.Fatal("trava nao limpou com sinal novo plausivel e estavel")
	}
	c.mu.Lock()
	stage := c.recoveryStage
	c.mu.Unlock()
	if stage != 0 {
		t.Errorf("recoveryStage = %d, quer 0 apos recuperar", stage)
	}
}
