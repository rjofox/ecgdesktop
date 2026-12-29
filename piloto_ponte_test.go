package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func ponteReq(t *testing.T, h http.Handler, method, path, origin, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	var rd *strings.Reader
	if body != "" {
		rd = strings.NewReader(body)
	} else {
		rd = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, rd)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if token != "" {
		req.Header.Set("X-Ponte-Token", token)
	}
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestPilotoPonteSitePublico(t *testing.T) {
	s, err := newPilotoServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.unified = true
	h := s.handler()
	const demo = "https://muse.ai"

	// preflight com Private Network Access
	req := httptest.NewRequest(http.MethodOptions, "/api/ponte/ao-vivo", nil)
	req.Header.Set("Origin", demo)
	req.Header.Set("Access-Control-Request-Method", "GET")
	req.Header.Set("Access-Control-Request-Private-Network", "true")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 204 || rec.Header().Get("Access-Control-Allow-Origin") != demo ||
		rec.Header().Get("Access-Control-Allow-Private-Network") != "true" {
		t.Fatalf("preflight: %d %v", rec.Code, rec.Header())
	}

	// origem estranha recusada
	if rec := ponteReq(t, h, "GET", "/api/ponte/status", "https://site-malvado.example", "", ""); rec.Code != 403 {
		t.Fatalf("origem estranha: %d", rec.Code)
	}

	// status sem aparelho: travado, sem tracado sintetico
	rec = ponteReq(t, h, "GET", "/api/ponte/status", demo, "", "")
	var st map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil || rec.Code != 200 {
		t.Fatalf("status: %d %v", rec.Code, err)
	}
	if st["pronto"] != false || st["aparelho_online"] != false {
		t.Fatalf("sem aparelho devia estar travado: %v", st)
	}

	// sem token nao comanda
	if rec := ponteReq(t, h, "POST", "/api/ponte/conectar", demo, "", "{}"); rec.Code != 401 {
		t.Fatalf("conectar sem token: %d", rec.Code)
	}

	// sessao da ponte para origem permitida
	rec = ponteReq(t, h, "POST", "/api/ponte/sessao", demo, "", "{}")
	var sess map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &sess); err != nil {
		t.Fatal(err)
	}
	token, _ := sess["token"].(string)
	if token == "" {
		t.Fatalf("sessao sem token: %v", sess)
	}

	// conectar dispara o agente; ao vivo sem aparelho segue travado
	connected := false
	s.onClientLogin = func() { connected = true }
	if rec := ponteReq(t, h, "POST", "/api/ponte/conectar", demo, token, "{}"); rec.Code != 200 {
		t.Fatalf("conectar: %d %s", rec.Code, rec.Body.String())
	}
	// onClientLogin roda em goroutine no handler; aqui chamamos direto
	// a verificacao do estado travado pelo ao-vivo
	rec = ponteReq(t, h, "GET", "/api/ponte/ao-vivo", demo, token, "")
	var live map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &live)
	if live["ready"] != false || live["online"] != false {
		t.Fatalf("ao vivo sem aparelho: %v", live)
	}
	_ = connected

	// criar exame sem aparelho: 409 travado
	rec = ponteReq(t, h, "POST", "/api/ponte/exames", demo, token,
		`{"patient":{"name":"Paciente de teste"}}`)
	if rec.Code != 409 {
		t.Fatalf("exame sem aparelho: %d %s", rec.Code, rec.Body.String())
	}
}
