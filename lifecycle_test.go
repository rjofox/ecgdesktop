package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// Fechar a tela encerra o programa; F5 nao mata; gravacao adia.
func TestUIPresenceShouldExit(t *testing.T) {
	t0 := time.Date(2026, 12, 28, 10, 0, 0, 0, time.Local)

	// tela viva mandando heartbeat: nao encerra
	p := &uiPresence{startedAt: t0, browserLaunched: true}
	p.ping(t0)
	if p.shouldExit(t0.Add(2*time.Second), false) {
		t.Fatal("encerrou com heartbeat recente")
	}
	// heartbeat sumiu (aba fechada sem beacon): encerra apos o limite
	if p.shouldExit(t0.Add(uiHeartbeatTimeout-time.Second), false) {
		t.Fatal("encerrou antes do limite de heartbeat")
	}
	if !p.shouldExit(t0.Add(uiHeartbeatTimeout+time.Second), false) {
		t.Fatal("nao encerrou sem heartbeat")
	}
	// gravacao em andamento adia o encerramento
	if p.shouldExit(t0.Add(time.Hour), true) {
		t.Fatal("encerrou no meio de uma gravacao")
	}

	// beacon de fechamento: encerra apos a tolerancia, sem esperar o
	// limite inteiro de heartbeat
	p2 := &uiPresence{startedAt: t0, browserLaunched: true}
	p2.ping(t0)
	p2.closed(t0.Add(time.Second))
	if p2.shouldExit(t0.Add(2*time.Second), false) {
		t.Fatal("encerrou dentro da tolerancia pos-fechamento")
	}
	if !p2.shouldExit(t0.Add(time.Second+uiCloseGrace+time.Second), false) {
		t.Fatal("nao encerrou apos fechar a aba")
	}
	if p2.shouldExit(t0.Add(time.Hour), true) {
		t.Fatal("encerrou no meio de uma gravacao apos fechar a aba")
	}

	// F5: beacon do fechamento, mas a pagina nova manda heartbeat logo
	// em seguida -> nao encerra
	p3 := &uiPresence{startedAt: t0, browserLaunched: true}
	p3.ping(t0)
	p3.closed(t0.Add(time.Second))
	p3.ping(t0.Add(2 * time.Second))
	if p3.shouldExit(t0.Add(3*time.Second), false) {
		t.Fatal("F5 matou o programa")
	}

	// navegador lancado e nenhuma tela apareceu: encerra apos a espera
	p4 := &uiPresence{startedAt: t0, browserLaunched: true}
	if p4.shouldExit(t0.Add(time.Minute), false) {
		t.Fatal("encerrou cedo demais sem tela")
	}
	if !p4.shouldExit(t0.Add(uiNeverSeenTimeout+time.Second), false) {
		t.Fatal("ficou rodando escondido sem tela nenhuma")
	}
	// sem navegador lancado (headless/teste): nao encerra sozinho
	p5 := &uiPresence{startedAt: t0}
	if p5.shouldExit(t0.Add(time.Hour), false) {
		t.Fatal("encerrou sem navegador lancado")
	}
}

func TestHandlePingIdentificaInstancia(t *testing.T) {
	rec := httptest.NewRecorder()
	handlePing(rec, httptest.NewRequest("GET", "/api/ping", nil))
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["app"] != "ecg-desktop" || body["version"] != appVersion {
		t.Fatalf("ping = %v", body)
	}
}

// Inicio automatico: erro com wantRunning agenda e dispara nova
// tentativa; Parar (wantRunning=false) nao reinicia sozinho.
func TestRetryAutomaticoInicio(t *testing.T) {
	t0 := time.Date(2026, 12, 28, 10, 0, 0, 0, time.Local)
	c := &dynCapture{state: dynStateError, port: "COM9", wantRunning: true}

	// sem agendamento ainda: agenda para daqui a pouco, nao dispara ja
	if fire, _, _ := c.retryDueLocked(t0); fire {
		t.Fatal("disparou nova tentativa sem agendamento")
	}
	if c.retryAt.IsZero() {
		t.Fatal("nao agendou nova tentativa")
	}
	// antes do prazo: nao dispara
	if fire, _, _ := c.retryDueLocked(t0.Add(time.Second)); fire {
		t.Fatal("disparou antes do prazo")
	}
	// no prazo: dispara, entra em conectando na porta salva
	fire, gen, port := c.retryDueLocked(c.retryAt)
	if !fire || gen == 0 || port != "COM9" {
		t.Fatalf("nao disparou no prazo: fire=%v gen=%d port=%q", fire, gen, port)
	}
	if c.state != dynStateConnecting {
		t.Fatalf("estado = %q, esperado conectando", c.state)
	}
	// erro de novo agenda a proxima, contando a tentativa
	c.fail(gen, "o aparelho nao respondeu na COM9")
	if c.state != dynStateError || c.retryAttempt != 1 || c.retryAt.IsZero() {
		t.Fatalf("erro nao reagendou: estado=%q tentativa=%d retryAt=%v",
			c.state, c.retryAttempt, c.retryAt)
	}
	st := c.status()
	if st["want_running"] != true || st["retry_attempt"] != 1 {
		t.Fatalf("status want_running=%v retry_attempt=%v", st["want_running"], st["retry_attempt"])
	}
	if secs, _ := st["retry_in_seconds"].(int); secs <= 0 {
		t.Fatalf("retry_in_seconds = %v, esperado contagem positiva", st["retry_in_seconds"])
	}

	// Parar: wantRunning desligado, nunca reinicia sozinho
	c.wantRunning = false
	c.retryAt = t0 // prazo vencido de proposito
	if fire, _, _ := c.retryDueLocked(t0.Add(time.Hour)); fire {
		t.Fatal("reiniciou sozinho depois do Parar")
	}
	// rodando normalmente: nada a tentar
	c2 := &dynCapture{state: dynStateRunning, port: "COM9", wantRunning: true, retryAt: t0}
	if fire, _, _ := c2.retryDueLocked(t0.Add(time.Hour)); fire {
		t.Fatal("tentou reconectar com a captura rodando")
	}
	// reproducao de .bin: sem inicio automatico
	c3 := &dynCapture{state: dynStateError, replay: true, wantRunning: true, retryAt: t0}
	if fire, _, _ := c3.retryDueLocked(t0.Add(time.Hour)); fire {
		t.Fatal("tentou inicio automatico na reproducao")
	}
}

// Motivo do encerramento automatico vai para o log de diagnostico.
func TestExitReasonMotivos(t *testing.T) {
	t0 := time.Date(2026, 12, 28, 10, 0, 0, 0, time.Local)

	p := &uiPresence{startedAt: t0, browserLaunched: true}
	p.ping(t0)
	if r := p.exitReason(t0.Add(uiHeartbeatTimeout+time.Second), false); !strings.Contains(r, "heartbeat") {
		t.Fatalf("motivo sem heartbeat = %q", r)
	}
	p2 := &uiPresence{startedAt: t0, browserLaunched: true}
	p2.ping(t0)
	p2.closed(t0.Add(time.Second))
	if r := p2.exitReason(t0.Add(time.Second+uiCloseGrace+time.Second), false); !strings.Contains(r, "aba fechada") {
		t.Fatalf("motivo aba fechada = %q", r)
	}
	// F5: heartbeat novo depois do beacon, sem motivo para encerrar
	p2.ping(t0.Add(2 * time.Second))
	if r := p2.exitReason(t0.Add(3*time.Second), false); r != "" {
		t.Fatalf("F5 gerou motivo de encerramento: %q", r)
	}
}

// Botao "Fechar programa": endpoint encerra o processo (capturado em
// teste); gravando exame, so fecha com force apos confirmacao na tela.
func TestHandleShutdown(t *testing.T) {
	oldExit, oldDelay := exitProcess, shutdownDelay
	defer func() { exitProcess, shutdownDelay = oldExit, oldDelay }()
	shutdownDelay = 0
	exited := make(chan int, 4)
	exitProcess = func(code int) { exited <- code }

	post := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handleShutdown(rec, httptest.NewRequest("POST", "/api/shutdown", strings.NewReader(body)))
		return rec
	}

	// metodo errado nao fecha nada
	rec := httptest.NewRecorder()
	handleShutdown(rec, httptest.NewRequest("GET", "/api/shutdown", nil))
	if rec.Code != 405 {
		t.Fatalf("GET /api/shutdown = %d, esperado 405", rec.Code)
	}

	// gravando exame e sem force: 409, processo continua
	shutdownOnce = sync.Once{}
	dynCap.mu.Lock()
	dynCap.recording = 1
	dynCap.mu.Unlock()
	defer func() {
		dynCap.mu.Lock()
		dynCap.recording = 0
		dynCap.mu.Unlock()
	}()
	if rec := post(`{"force":false}`); rec.Code != 409 {
		t.Fatalf("shutdown gravando sem force = %d, esperado 409", rec.Code)
	}
	select {
	case code := <-exited:
		t.Fatalf("encerrou gravando sem confirmacao (codigo %d)", code)
	case <-time.After(100 * time.Millisecond):
	}

	// com force (confirmado na tela): encerra
	if rec := post(`{"force":true}`); rec.Code != 200 {
		t.Fatalf("shutdown com force = %d, esperado 200", rec.Code)
	}
	select {
	case code := <-exited:
		if code != 0 {
			t.Fatalf("codigo de saida = %d", code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown nao encerrou o processo")
	}

	// sem gravacao: fecha direto, sem precisar de force
	shutdownOnce = sync.Once{}
	dynCap.mu.Lock()
	dynCap.recording = 0
	dynCap.mu.Unlock()
	if rec := post(`{}`); rec.Code != 200 {
		t.Fatalf("shutdown simples = %d, esperado 200", rec.Code)
	}
	select {
	case <-exited:
	case <-time.After(2 * time.Second):
		t.Fatal("shutdown simples nao encerrou o processo")
	}
}
