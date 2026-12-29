package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func pilotoTestClient(t *testing.T) *http.Client {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, Timeout: 10 * time.Second}
}

func pilotoDo(t *testing.T, c *http.Client, method, url string, body any) (int, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		reader = bytes.NewReader(data)
	}
	req, _ := http.NewRequest(method, url, reader)
	req.Header.Set("X-Piloto", "1")
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	out := map[string]any{}
	_ = json.Unmarshal(data, &out)
	return resp.StatusCode, out
}

func pilotoLogin(t *testing.T, base, user, pass string) *http.Client {
	t.Helper()
	c := pilotoTestClient(t)
	code, out := pilotoDo(t, c, "POST", base+"/api/login",
		map[string]string{"username": user, "password": pass})
	if code != 200 {
		t.Fatalf("login %s: %d %v", user, code, out)
	}
	return c
}

// fluxo completo do piloto com o simulador interno (sem aparelho e
// sem paciente real): login so cliente, pareamento, gravar e
// enviar, aguardando laudo na plataforma, baixar .ecgpack,
// isolamento entre clientes. Sem medico: fila/laudo sao da
// plataforma da empresa.
func TestPilotoFluxoCompleto(t *testing.T) {
	dir := t.TempDir()
	server, err := newPilotoServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(server.handler())
	defer ts.Close()

	// sem login nao entra; senha errada nao entra
	anon := pilotoTestClient(t)
	if code, _ := pilotoDo(t, anon, "GET", ts.URL+"/api/cliente/exames", nil); code != 401 {
		t.Errorf("sem login: %d, quer 401", code)
	}
	if code, _ := pilotoDo(t, anon, "POST", ts.URL+"/api/login",
		map[string]string{"username": "cliente", "password": "errada"}); code != 401 {
		t.Errorf("senha errada: %d, quer 401", code)
	}
	// perfis v0.14.0: medico loga e ve painel, nao faz exame
	cliente := pilotoLogin(t, ts.URL, "unidade1", "unidade123")
	cliente2 := pilotoLogin(t, ts.URL, "unidade2", "unidade123")
	medico := pilotoLogin(t, ts.URL, "medico", "medico123")
	if code, _ := pilotoDo(t, medico, "GET", ts.URL+"/api/painel/resumo", nil); code != 200 {
		t.Errorf("painel do medico: %d, quer 200", code)
	}
	if code, _ := pilotoDo(t, medico, "GET", ts.URL+"/api/cliente/exames", nil); code != 403 {
		t.Errorf("medico fazendo exame: %d, quer 403", code)
	}
	if code, _ := pilotoDo(t, cliente, "GET", ts.URL+"/api/medico/exames", nil); code != 404 {
		t.Errorf("rota do medico: %d, quer 404", code)
	}

	// CPF invalido recusado; cadastro valido cria rascunho
	if code, _ := pilotoDo(t, cliente, "POST", ts.URL+"/api/cliente/exames",
		map[string]any{"patient": map[string]string{"name": "Paciente Teste", "cpf": "111.111.111-11"}}); code != 400 {
		t.Errorf("CPF invalido: %d, quer 400", code)
	}
	// trava: sem aparelho pronto, nem cadastrar libera
	if code, out := pilotoDo(t, cliente, "POST", ts.URL+"/api/cliente/exames",
		map[string]any{"patient": map[string]string{
			"name": "Paciente Teste", "birth_date": "1990-01-15",
			"sex": "Feminino", "note": "exame de teste do piloto"}}); code != 409 {
		t.Fatalf("cadastrar sem aparelho pronto: %d %v, quer 409", code, out)
	}
	// pareamento com token errado recusado
	if code, _ := pilotoDo(t, anon, "POST", ts.URL+"/api/agente/parear",
		map[string]any{"token": "token-errado", "name": "x"}); code != 401 {
		t.Errorf("pareamento errado: %d, quer 401", code)
	}

	// agente simulador de verdade, contra o servidor de teste
	oldOutput := cfg.OutputFolder
	cfg.OutputFolder = t.TempDir()
	defer func() { cfg.OutputFolder = oldOutput }()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		_ = runPilotoAgentCtx(ctx, pilotoAgentOptions{
			ServerURL: ts.URL, Token: server.pairingToken, Simulated: true})
	}()
	// espera o agente ficar online e o ao vivo chegar
	deadline := time.Now().Add(15 * time.Second)
	for {
		_, live := pilotoDo(t, cliente, "GET", ts.URL+"/api/ao-vivo", nil)
		if live["online"] == true && live["ready"] == true {
			if leads, ok := live["leads"].(map[string]any); ok {
				if d2, ok := leads["D2"].([]any); ok && len(d2) > 100 {
					break
				}
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("agente simulador nao ficou online com tracado ao vivo")
		}
		time.Sleep(200 * time.Millisecond)
	}

	// aparelho (simulador) pronto: cadastrar libera
	code, out := pilotoDo(t, cliente, "POST", ts.URL+"/api/cliente/exames",
		map[string]any{"patient": map[string]string{
			"name": "Paciente Teste", "birth_date": "1990-01-15",
			"sex": "Feminino", "note": "exame de teste do piloto"}})
	if code != 200 {
		t.Fatalf("criar exame com aparelho pronto: %d %v", code, out)
	}
	examID := out["exam"].(map[string]any)["id"].(string)

	// gravar e enviar: comando vai ao agente, exame fica
	// aguardando laudo na plataforma da empresa
	if code, out := pilotoDo(t, cliente, "POST",
		ts.URL+"/api/cliente/exames/"+examID+"/gravar", map[string]any{}); code != 200 {
		t.Fatalf("gravar: %d %v", code, out)
	}
	deadline = time.Now().Add(30 * time.Second)
	for {
		_, lista := pilotoDo(t, cliente, "GET", ts.URL+"/api/cliente/exames", nil)
		exams, _ := lista["exams"].([]any)
		if len(exams) == 1 && exams[0].(map[string]any)["status"] == pilotoStatusQueue {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("exame nao ficou aguardando laudo na plataforma: %v", lista)
		}
		time.Sleep(300 * time.Millisecond)
	}

	// outro cliente nao ve o exame nem baixa o arquivo dele
	_, list2 := pilotoDo(t, cliente2, "GET", ts.URL+"/api/cliente/exames", nil)
	if exams, _ := list2["exams"].([]any); len(exams) != 0 {
		t.Errorf("cliente2 viu exame de outro cliente: %v", exams)
	}
	if code, _ := pilotoDo(t, cliente2, "GET",
		ts.URL+"/api/cliente/exames/"+examID+"/exame.ecgpack", nil); code != 404 {
		t.Errorf("cliente2 baixando exame alheio: %d, quer 404", code)
	}
	// sem URL de integracao configurada: reenvio explica, sem perder exame
	if code, out := pilotoDo(t, cliente, "POST",
		ts.URL+"/api/cliente/exames/"+examID+"/reenviar", map[string]any{}); code != 409 ||
		!strings.Contains(out["error"].(string), "INTEGRACAO-PLATAFORMA") {
		t.Errorf("reenvio sem integracao configurada: %d %v, quer 409 explicando", code, out)
	}

	// cliente ve a folha do exame enviado e baixa o .ecgpack
	code, view := pilotoDo(t, cliente, "GET", ts.URL+"/api/cliente/exames/"+examID+"/ver", nil)
	if code != 200 || view["view"] == nil {
		t.Fatalf("cliente abrir exame enviado: %d %v", code, view)
	}
	records := view["view"].(map[string]any)["records"].([]any)
	if len(records) != 1 {
		t.Fatalf("registros na folha: %d, quer 1", len(records))
	}
	leads := records[0].(map[string]any)["leads"].(map[string]any)
	if len(leads) != 12 {
		t.Errorf("derivacoes na folha: %d, quer 12", len(leads))
	}
	resp, err := cliente.Get(ts.URL + "/api/cliente/exames/" + examID + "/exame.ecgpack")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	pack, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || len(pack) == 0 {
		t.Fatalf("baixar .ecgpack: status %d, %d bytes", resp.StatusCode, len(pack))
	}
	if _, err := parseEcgpackForView(pack); err != nil {
		t.Errorf(".ecgpack baixado invalido: %v", err)
	}

	// persistencia: servidor novo na mesma pasta mantem o exame
	// aguardando laudo na plataforma
	server2, err := newPilotoServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	if e := server2.exams[examID]; e == nil || e.Status != pilotoStatusQueue || e.Ecgpack == "" {
		t.Errorf("exame enviado nao persistiu: %+v", e)
	}
	// senhas nunca em texto claro no disco
	if e := server2.users["unidade1"]; e == nil || strings.Contains(e.Hash, "unidade123") {
		t.Error("senha do cliente nao esta guardada so com hash")
	}
}
