package main

import (
	"bytes"
	"sync"
	"testing"
	"time"
)

// serial falsa que registra escritas/purge/fechamento
type fakeDynSerial struct {
	mu     sync.Mutex
	writes [][]byte
	purges int
	closed bool
}

func (f *fakeDynSerial) Read(buf []byte) (int, error) { return 0, nil }
func (f *fakeDynSerial) Write(data []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.writes = append(f.writes, append([]byte{}, data...))
	return len(data), nil
}
func (f *fakeDynSerial) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	return nil
}
func (f *fakeDynSerial) Purge() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.purges++
}
func (f *fakeDynSerial) Cancel()           {}
func (f *fakeDynSerial) DropControlLines() {}

// v0.9.8: recuperacao do Dynamis provada no simulador — derivacao
// solta nao voltou ao reconectar; parar, esperar 500 ms e iniciar sem
// fechar a porta recuperou. O reset curto e a primeira tentativa; se
// continuar solto, a proxima fecha e reabre (fallback).
func TestResetCurtoDynamisSemFecharPorta(t *testing.T) {
	if appVersion != "0.9.8" {
		t.Errorf("appVersion = %q, quer 0.9.8", appVersion)
	}
	if dynShortResetPause != 500*time.Millisecond {
		t.Fatalf("pausa do reset curto = %v, quer 500ms", dynShortResetPause)
	}
	fake := &fakeDynSerial{}
	c := &dynCapture{
		state: dynStateRunning, device: deviceDynamis, port: "COM9",
		serial: fake, looseLatched: true, looseLeadNames: []string{"V1"},
	}
	if !c.tryShortReset(1, false) {
		t.Fatal("reset curto nao disparou com derivacao solta")
	}
	// segunda tentativa na mesma ocorrencia nao repete o reset curto:
	// quem chama segue para fechar/reabrir (fallback)
	if c.tryShortReset(2, false) {
		t.Fatal("reset curto repetiu na mesma ocorrencia; esperado fallback")
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		fake.mu.Lock()
		n := len(fake.writes)
		fake.mu.Unlock()
		c.mu.Lock()
		done := !c.shortResetting
		c.mu.Unlock()
		if n >= 2 && done {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.closed {
		t.Fatal("reset curto fechou a porta; nao deveria")
	}
	if len(fake.writes) != 2 || !bytes.Equal(fake.writes[0], dynCmdStop) || !bytes.Equal(fake.writes[1], dynCmdStart) {
		t.Fatalf("escritas = %x, esperado parar depois iniciar", fake.writes)
	}
	if fake.purges == 0 {
		t.Error("reset curto nao fez purge antes de iniciar")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.recoveryStage != 1 {
		t.Errorf("recoveryStage = %d, quer 1 (proxima fecha/reabre)", c.recoveryStage)
	}
	if !c.looseLatched {
		t.Error("trava de solto caiu no reset; ela so limpa com sinal plausivel estavel")
	}
}
