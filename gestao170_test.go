package main

// v0.17.0: dois programas separados (Unidade x Gestao).

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func loginPrograma(t *testing.T, h http.Handler, user, pass, programa string) (int, string) {
	t.Helper()
	body := `{"username":"` + user + `","password":"` + pass + `","programa":"` + programa + `"}`
	req := httptest.NewRequest(http.MethodPost, "/api/login", strings.NewReader(body))
	req.Header.Set("X-Piloto", "1")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	cookie := ""
	for _, c := range rec.Result().Cookies() {
		if c.Name == pilotoCookieName {
			cookie = c.Value
		}
	}
	return rec.Code, cookie
}

func TestDoisProgramasLoginSeparado170(t *testing.T) {
	s, err := newPilotoServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := s.handler()
	casos := []struct {
		user, pass, programa string
		quer                 int
	}{
		{"unidade1", "unidade123", "unidade", 200},
		{"unidade1", "unidade123", "gestao", 403},
		{"suporte", "suporte123", "gestao", 200},
		{"suporte", "suporte123", "unidade", 403},
		{"medico", "medico123", "gestao", 200},
		{"medico", "medico123", "unidade", 403},
		{"diretoria", "diretoria123", "gestao", 200},
		{"diretoria", "diretoria123", "unidade", 403},
		{"unidade1", "unidade123", "", 200}, // pedido antigo
	}
	for _, c := range casos {
		code, _ := loginPrograma(t, h, c.user, c.pass, c.programa)
		if code != c.quer {
			t.Errorf("login %s no programa %q: %d, quer %d", c.user, c.programa, code, c.quer)
		}
	}
}

func TestGestaoPaginasEHistoricoSemPaciente170(t *testing.T) {
	s, err := newPilotoServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s.exams["e1"] = &pilotoExam{ID: "e1", ClientUser: "unidade1", Unidade: "unidade1",
		Status: pilotoStatusQueue, CreatedAt: "2026-12-30T08:00:00Z",
		Patient: Patient{Name: "Paciente Teste", CPF: "000.000.000-00"}}
	s.exams["e2"] = &pilotoExam{ID: "e2", ClientUser: "unidade1", Unidade: "unidade1",
		Status: pilotoStatusDraft, CreatedAt: "2026-12-30T09:00:00Z"}
	h := s.handler()

	for _, path := range []string{"/", "/unidade", "/gestao"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != 200 {
			t.Errorf("GET %s: %d", path, rec.Code)
		}
	}
	// programa da Unidade nao tem mais o painel dentro dele
	if strings.Contains(string(pilotoHTML), "view-painel") ||
		strings.Contains(string(pilotoHTML), "carregarPainel") {
		t.Error("piloto.html (Unidade) ainda contem o painel da gestao")
	}
	if !strings.Contains(string(gestaoHTML), "ECG Gestão") ||
		!strings.Contains(string(gestaoHTML), "Histórico") {
		t.Error("gestao.html sem titulo/historico")
	}

	_, cookie := loginPrograma(t, h, "diretoria", "diretoria123", "gestao")
	req := httptest.NewRequest(http.MethodGet, "/api/gestao/historico", nil)
	req.AddCookie(&http.Cookie{Name: pilotoCookieName, Value: cookie})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("historico: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "Paciente Teste") ||
		strings.Contains(rec.Body.String(), "000.000.000-00") {
		t.Error("historico vazou dado de paciente")
	}
	var j struct {
		Exames []map[string]any `json:"exames"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &j); err != nil {
		t.Fatal(err)
	}
	if len(j.Exames) != 1 || j.Exames[0]["unidade"] != "unidade1" {
		t.Errorf("historico = %+v, quer 1 exame da unidade1 (rascunho fora)", j.Exames)
	}

	// unidade nao acessa a gestao nem com sessao valida
	_, cookieUnidade := loginPrograma(t, h, "unidade1", "unidade123", "unidade")
	req = httptest.NewRequest(http.MethodGet, "/api/gestao/historico", nil)
	req.AddCookie(&http.Cookie{Name: pilotoCookieName, Value: cookieUnidade})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Errorf("unidade no historico da gestao: %d, quer 403", rec.Code)
	}
	// suporte nao ve tracado (so medico)
	_, cookieSuporte := loginPrograma(t, h, "suporte", "suporte123", "gestao")
	req = httptest.NewRequest(http.MethodGet, "/api/gestao/exames/e1/ver", nil)
	req.AddCookie(&http.Cookie{Name: pilotoCookieName, Value: cookieSuporte})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 403 {
		t.Errorf("suporte vendo tracado: %d, quer 403", rec.Code)
	}
	// perfis: medico nao ve lista de contas; suporte ve, sem hash
	_, cookieMedico := loginPrograma(t, h, "medico", "medico123", "gestao")
	for nome, ck := range map[string]string{"medico": cookieMedico, "suporte": cookieSuporte} {
		req = httptest.NewRequest(http.MethodGet, "/api/gestao/perfis", nil)
		req.AddCookie(&http.Cookie{Name: pilotoCookieName, Value: ck})
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("perfis %s: %d", nome, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "salt") || strings.Contains(rec.Body.String(), "hash") {
			t.Errorf("perfis %s vazou hash/salt", nome)
		}
		var pj struct {
			Contas []map[string]any `json:"contas"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &pj)
		if nome == "medico" && len(pj.Contas) != 0 {
			t.Error("medico viu lista de contas")
		}
		if nome == "suporte" && len(pj.Contas) == 0 {
			t.Error("suporte nao viu lista de contas")
		}
	}
}
