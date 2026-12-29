package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// v0.5.7: handler que entra em panic nao derruba o processo;
// responde 500 em portugues e o programa segue vivo.
func TestRecoverHandlerNaoDerrubaProcesso(t *testing.T) {
	h := recoverHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("falha simulada ao salvar")
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/api/dynamis/records/save", nil))
	if rec.Code != 500 || !strings.Contains(rec.Body.String(), "continua aberto") {
		t.Fatalf("recover = %d: %s", rec.Code, rec.Body.String())
	}
}

// v0.5.7: com registro capturado nao salvo (busy), heartbeat velho
// nao encerra o programa — era a causa do "Failed to fetch" ao
// salvar com a confirmacao aberta congelando o heartbeat.
func TestNaoEncerraComRegistroNaoSalvo(t *testing.T) {
	t0 := time.Now()
	p := &uiPresence{startedAt: t0}
	p.ping(t0)
	if p.shouldExit(t0.Add(10*time.Minute), true) {
		t.Fatal("encerrou com registro nao salvo e heartbeat velho")
	}
	if !p.shouldExit(t0.Add(uiHeartbeatTimeout+time.Second), false) {
		t.Fatal("sem registro pendente, heartbeat velho deveria encerrar")
	}
	if uiHeartbeatTimeout < 30*time.Second {
		t.Fatalf("timeout de heartbeat curto demais: %v", uiHeartbeatTimeout)
	}
}
