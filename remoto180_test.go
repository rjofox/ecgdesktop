package main

// v0.19.0: acesso remoto integrado na Gestao (Suporte, com senha
// nao supervisionada ou aprovacao da unidade, tudo registrado) e
// relatorios da Administracao. Motor remoto segue separado.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func remotoDo(t *testing.T, h http.Handler, cookie, method, path, body string) (int, map[string]any) {
	t.Helper()
	var rd *strings.Reader
	if body != "" {
		rd = strings.NewReader(body)
	} else {
		rd = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set("X-Piloto", "1")
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: pilotoCookieName, Value: cookie})
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	out := map[string]any{}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestRemotoGestao180(t *testing.T) {
	if appVersion != "0.19.11" {
		t.Errorf("appVersion = %q, quer 0.19.11", appVersion)
	}
	s, err := newPilotoServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := s.handler()
	_, suporte := loginPrograma(t, h, "suporte", "suporte123", "gestao")
	_, diretoria := loginPrograma(t, h, "diretoria", "diretoria123", "gestao")
	_, medico := loginPrograma(t, h, "medico", "medico123", "gestao")
	_, unidade1 := loginPrograma(t, h, "unidade1", "unidade123", "unidade")

	// tela da Gestao tem as abas novas
	if !strings.Contains(string(gestaoHTML), "Acesso Remoto") ||
		!strings.Contains(string(gestaoHTML), "Relatórios") ||
		!strings.Contains(string(gestaoHTML), "Senha não supervisionada") {
		t.Error("gestao.html sem Acesso Remoto/Relatorios")
	}

	// so o Suporte ve/cadastra unidades de acesso remoto
	if code, _ := remotoDo(t, h, diretoria, "GET", "/api/gestao/remoto", ""); code != 403 {
		t.Errorf("diretoria no remoto: %d, quer 403", code)
	}
	if code, _ := remotoDo(t, h, medico, "GET", "/api/gestao/remoto", ""); code != 403 {
		t.Errorf("medico no remoto: %d, quer 403", code)
	}
	code, j := remotoDo(t, h, suporte, "GET", "/api/gestao/remoto", "")
	if code != 200 || len(j["unidades"].([]any)) != 2 {
		t.Fatalf("remoto suporte: %d %+v", code, j)
	}
	raw, _ := json.Marshal(j)
	if strings.Contains(string(raw), "remoto123") || strings.Contains(string(raw), "hash") {
		t.Error("lista de unidades vazou senha/hash")
	}

	// nao supervisionado: senha errada recusa e registra
	code, j = remotoDo(t, h, suporte, "POST", "/api/gestao/remoto/solicitar",
		`{"unidade":"unidade2","senha":"errada","motivo":"teste"}`)
	if code != 403 {
		t.Errorf("senha errada: %d, quer 403", code)
	}
	// senha certa autoriza e registra (sem afirmar tela aberta)
	code, j = remotoDo(t, h, suporte, "POST", "/api/gestao/remoto/solicitar",
		`{"unidade":"unidade2","senha":"remoto123","motivo":"aparelho offline"}`)
	if code != 200 || j["sessao"].(map[string]any)["status"] != remotoStatusAutorizada {
		t.Fatalf("senha certa: %d %+v", code, j)
	}
	sessaoID := j["sessao"].(map[string]any)["id"].(string)
	// encerrar registra o fim
	code, j = remotoDo(t, h, suporte, "POST",
		"/api/gestao/remoto/sessoes/"+sessaoID+"/encerrar", `{}`)
	if code != 200 || j["sessao"].(map[string]any)["status"] != remotoStatusEncerrada {
		t.Errorf("encerrar: %d %+v", code, j)
	}

	// aprovacao: suporte pede, unidade aprova na tela dela
	code, j = remotoDo(t, h, suporte, "POST", "/api/gestao/remoto/solicitar",
		`{"unidade":"unidade1","motivo":"conferir driver"}`)
	if code != 200 || j["sessao"].(map[string]any)["status"] != remotoStatusAguardando {
		t.Fatalf("pedido aprovacao: %d %+v", code, j)
	}
	pedidoID := j["sessao"].(map[string]any)["id"].(string)
	code, j = remotoDo(t, h, unidade1, "GET", "/api/cliente/remoto", "")
	if code != 200 || len(j["pendentes"].([]any)) != 1 {
		t.Fatalf("pendentes da unidade: %d %+v", code, j)
	}
	code, j = remotoDo(t, h, unidade1, "POST", "/api/cliente/remoto/decidir",
		`{"id":"`+pedidoID+`","aprovar":true}`)
	if code != 200 || j["sessao"].(map[string]any)["status"] != remotoStatusAutorizada {
		t.Errorf("aprovar: %d %+v", code, j)
	}
	// decidir de novo nao vale
	if code, _ := remotoDo(t, h, unidade1, "POST", "/api/cliente/remoto/decidir",
		`{"id":"`+pedidoID+`","aprovar":false}`); code != 409 {
		t.Errorf("decidir de novo: %d, quer 409", code)
	}
	// unidade nao pede acesso; suporte nao aprova por ela
	if code, _ := remotoDo(t, h, unidade1, "POST", "/api/gestao/remoto/solicitar",
		`{"unidade":"unidade1"}`); code != 403 {
		t.Errorf("unidade solicitando remoto: %d, quer 403", code)
	}

	// cadastro novo nao supervisionado exige senha
	if code, _ := remotoDo(t, h, suporte, "POST", "/api/gestao/remoto/unidades",
		`{"unidade":"unidade3","endereco":"unidade3.ecg.local","modo":"nao_supervisionado"}`); code != 400 {
		t.Errorf("cadastro sem senha: %d, quer 400", code)
	}
	if code, _ := remotoDo(t, h, suporte, "POST", "/api/gestao/remoto/unidades",
		`{"unidade":"unidade3","endereco":"unidade3.ecg.local","modo":"nao_supervisionado","senha":"outra123"}`); code != 200 {
		t.Errorf("cadastro com senha: %d, quer 200", code)
	}

	// relatorios: Administracao e Suporte; Medico nao; sem paciente
	s.exams["e1"] = &pilotoExam{ID: "e1", ClientUser: "unidade1", Unidade: "unidade1",
		Status: pilotoStatusQueue, CreatedAt: "2026-12-30T08:00:00Z",
		Patient: Patient{Name: "Paciente Teste", CPF: "000.000.000-00"}}
	for nome, ck := range map[string]string{"diretoria": diretoria, "suporte": suporte} {
		code, j = remotoDo(t, h, ck, "GET", "/api/gestao/relatorios", "")
		if code != 200 || j["exames_total"].(float64) != 1 || j["remoto_total"].(float64) < 3 {
			t.Errorf("relatorios %s: %d %+v", nome, code, j)
		}
		raw, _ = json.Marshal(j)
		if strings.Contains(string(raw), "Paciente Teste") ||
			strings.Contains(string(raw), "000.000.000-00") {
			t.Errorf("relatorios %s vazou dado de paciente", nome)
		}
	}
	if code, _ := remotoDo(t, h, medico, "GET", "/api/gestao/relatorios", ""); code != 403 {
		t.Errorf("medico nos relatorios: %d, quer 403", code)
	}
	// CSV da Administracao
	req := httptest.NewRequest("GET", "/api/gestao/relatorios?formato=csv", nil)
	req.AddCookie(&http.Cookie{Name: pilotoCookieName, Value: diretoria})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "exames_por_unidade;unidade1;1") ||
		strings.Contains(rec.Body.String(), "Paciente Teste") {
		t.Errorf("csv: %d %s", rec.Code, rec.Body.String())
	}
}
