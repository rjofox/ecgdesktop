package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// trava do exame no piloto: cadastrar/gravar so depois de calibrar
// e assentar; fases e contagem chegam a pagina pelo /api/ao-vivo
func TestPilotoTravaAteAparelhoPronto(t *testing.T) {
	server, err := newPilotoServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(server.handler())
	defer ts.Close()
	cliente := pilotoLogin(t, ts.URL, "cliente", "cliente123")

	// rascunho pre-existente para testar a trava do gravar
	draft := &pilotoExam{ID: "rascunho1", ClientUser: "cliente",
		Status: pilotoStatusDraft, CreatedAt: time.Now().Format(time.RFC3339)}
	agent := &pilotoAgent{ID: "ag1", Name: "agente teste",
		LastSeen: time.Now(), Live: map[string][]int{}}
	server.mu.Lock()
	server.exams[draft.ID] = draft
	server.agents[agent.ID] = agent
	server.mu.Unlock()
	setStatus := func(st map[string]any) {
		server.mu.Lock()
		agent.Status = st
		agent.LastSeen = time.Now()
		server.mu.Unlock()
	}
	patient := map[string]any{"patient": map[string]string{"name": "Paciente Teste"}}

	// calibrando: cadastrar e gravar recusados, fase chega a pagina
	setStatus(map[string]any{"state": "conectando", "phase": "calibrando",
		"device_name": "WinCardio v6", "message": "Calibrando o WinCardio v6…",
		"ready": false, "phase_seconds_left": -1})
	if code, out := pilotoDo(t, cliente, "POST", ts.URL+"/api/cliente/exames", patient); code != 409 ||
		!strings.Contains(out["error"].(string), "calibrando") {
		t.Errorf("cadastrar calibrando: %d %v, quer 409 calibrando", code, out)
	}
	if code, _ := pilotoDo(t, cliente, "POST",
		ts.URL+"/api/cliente/exames/"+draft.ID+"/gravar", map[string]any{}); code != 409 {
		t.Errorf("gravar calibrando: %d, quer 409", code)
	}
	_, live := pilotoDo(t, cliente, "GET", ts.URL+"/api/ao-vivo", nil)
	if live["ready"] != false {
		t.Errorf("ao-vivo calibrando ready=%v, quer false", live["ready"])
	}
	if st := live["status"].(map[string]any); st["phase"] != "calibrando" {
		t.Errorf("fase nao chegou a pagina: %v", st)
	}

	// assentando com contagem: continua travado, contagem na pagina
	setStatus(map[string]any{"state": "rodando", "phase": "assentando",
		"device_name": "WinCardio v6", "ready": false, "phase_seconds_left": 12})
	if code, out := pilotoDo(t, cliente, "POST", ts.URL+"/api/cliente/exames", patient); code != 409 ||
		!strings.Contains(out["error"].(string), "12 s") {
		t.Errorf("cadastrar assentando: %d %v, quer 409 com contagem", code, out)
	}
	_, live = pilotoDo(t, cliente, "GET", ts.URL+"/api/ao-vivo", nil)
	if st := live["status"].(map[string]any); st["phase_seconds_left"].(float64) != 12 {
		t.Errorf("contagem nao chegou a pagina: %v", st)
	}

	// erro/sem aparelho: travado com motivo
	setStatus(map[string]any{"state": "erro", "phase": "",
		"message": "nenhum aparelho encontrado.", "ready": false,
		"retry_in_seconds": 9})
	if code, _ := pilotoDo(t, cliente, "POST",
		ts.URL+"/api/cliente/exames/"+draft.ID+"/gravar", map[string]any{}); code != 409 {
		t.Errorf("gravar em erro: %d, quer 409", code)
	}

	// pronto: cadastrar e gravar liberam, comando vai ao agente
	setStatus(map[string]any{"state": "rodando", "phase": "pronto",
		"device_name": "WinCardio v6", "ready": true, "phase_seconds_left": -1})
	_, live = pilotoDo(t, cliente, "GET", ts.URL+"/api/ao-vivo", nil)
	if live["ready"] != true {
		t.Fatalf("ao-vivo pronto ready=%v, quer true", live["ready"])
	}
	if code, out := pilotoDo(t, cliente, "POST", ts.URL+"/api/cliente/exames", patient); code != 200 {
		t.Fatalf("cadastrar pronto: %d %v", code, out)
	}
	if code, out := pilotoDo(t, cliente, "POST",
		ts.URL+"/api/cliente/exames/"+draft.ID+"/gravar", map[string]any{}); code != 200 {
		t.Fatalf("gravar pronto: %d %v", code, out)
	}
	server.mu.Lock()
	cmds := len(agent.Commands)
	server.mu.Unlock()
	if cmds != 1 {
		t.Errorf("comandos ao agente: %d, quer 1", cmds)
	}

	// simulador libera sem fingir calibracao
	server.mu.Lock()
	agent.Simulated = true
	agent.Status = map[string]any{"state": "rodando", "phase": "pronto", "ready": true}
	agent.LastSeen = time.Now()
	server.mu.Unlock()
	if code, _ := pilotoDo(t, cliente, "POST", ts.URL+"/api/cliente/exames", patient); code != 200 {
		t.Errorf("cadastrar no simulador: %d, quer 200", code)
	}
}

// trava tambem no agente: comando de gravar antes de pronto e
// recusado na hora, sem esperar a calibracao terminar
func TestPilotoAgenteRecusaGravarAntesDePronto(t *testing.T) {
	errCh := make(chan string, 1)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if r.URL.Path == "/api/agente/erro" {
			errCh <- body["error"].(string)
		}
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer ts.Close()

	dynCap.mu.Lock()
	oldState, oldPhase, oldMsg := dynCap.state, dynCap.phase, dynCap.message
	dynCap.state, dynCap.phase = dynStateConnecting, "calibrando"
	dynCap.mu.Unlock()
	defer func() {
		dynCap.mu.Lock()
		dynCap.state, dynCap.phase, dynCap.message = oldState, oldPhase, oldMsg
		dynCap.mu.Unlock()
	}()

	a := &pilotoAgentClient{opts: pilotoAgentOptions{ServerURL: ts.URL},
		http: &http.Client{Timeout: 5 * time.Second}}
	done := make(chan struct{})
	go func() {
		a.executeRecord(context.Background(), pilotoCommand{Type: "gravar", ExamID: "x1", Seconds: 10})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("agente esperou a calibracao em vez de recusar")
	}
	select {
	case msg := <-errCh:
		if !strings.Contains(msg, "calibrando") {
			t.Errorf("erro do agente sem motivo de calibracao: %q", msg)
		}
	default:
		t.Error("agente nao relatou a recusa ao servidor")
	}
	if ready, _ := pilotoCaptureReady(true); !ready {
		t.Error("simulador deveria liberar como teste")
	}
}

// cartao de aviso na pagina, igual ao executavel
func TestPilotoPaginaAvisoCalibracao(t *testing.T) {
	html := string(pilotoHTML)
	// ordem da pagina: paciente no topo, aparelho/tracado e acoes
	// depois, lista de exames embaixo; sem cartao/botoes do programa
	if strings.Contains(html, "Programa neste computador") ||
		strings.Contains(html, "Iniciar com o computador") ||
		strings.Contains(html, "Fechar programa") {
		t.Error("pagina ainda tem o cartao Programa neste computador")
	}
	order := []string{"Novo exame", "Aparelho:</strong>", `id="btn-record"`,
		"Meus exames", `id="client-search"`}
	last := -1
	for _, want := range order {
		i := strings.Index(html, want)
		if i < 0 || i < last {
			t.Errorf("ordem da pagina errada em %q (pos %d, anterior %d)", want, i, last)
		}
		last = i
	}
	for _, want := range []string{
		`id="deviceNotice"`, "Detectando aparelho…", "calibrando…",
		"Preparando o aparelho para o exame", "Reconectando aparelho…",
		"Aparelho não encontrado", "Aparelho pronto para o exame",
		"deviceNoticeCount", "deviceNoticeBar", "pointer-events:none",
		"updateExamLock", "exam-lock-note", `id="client-search"`,
		`id="doctor-search"`, "examMatches", "recentFirst",
		"piloto-presenca", "piloto-fechou", "close-warning",
		"O exame libera somente após o término da calibração",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("pagina do piloto sem %q", want)
		}
	}
}

// listas de exames: mais recentes em cima (cliente e medico)
func TestPilotoListasRecentesPrimeiro(t *testing.T) {
	server, err := newPilotoServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(server.handler())
	defer ts.Close()
	cliente := pilotoLogin(t, ts.URL, "cliente", "cliente123")
	medico := pilotoLogin(t, ts.URL, "medico", "medico123")
	server.mu.Lock()
	server.agents["ag1"] = &pilotoAgent{ID: "ag1", Name: "simulador",
		Simulated: true, LastSeen: time.Now(), Live: map[string][]int{}}
	server.mu.Unlock()
	names := []string{"Primeiro Antigo", "Segundo Meio", "Terceiro Recente"}
	ids := []string{}
	for _, name := range names {
		code, out := pilotoDo(t, cliente, "POST", ts.URL+"/api/cliente/exames",
			map[string]any{"patient": map[string]string{"name": name}})
		if code != 200 {
			t.Fatalf("criar %s: %d %v", name, code, out)
		}
		ids = append(ids, out["exam"].(map[string]any)["id"].(string))
	}
	// todos na fila do medico
	server.mu.Lock()
	for _, id := range ids {
		server.exams[id].Status = pilotoStatusQueue
	}
	server.mu.Unlock()
	for _, tc := range []struct {
		name string
		c    interface {
			Do(*http.Request) (*http.Response, error)
		}
		url string
	}{
		{"cliente", cliente, ts.URL + "/api/cliente/exames"},
		{"medico", medico, ts.URL + "/api/medico/exames"},
	} {
		_, out := pilotoDo(t, tc.c.(*http.Client), "GET", tc.url, nil)
		exams := out["exams"].([]any)
		if len(exams) != 3 {
			t.Fatalf("%s: %d exames", tc.name, len(exams))
		}
		for i, want := range []string{"Terceiro Recente", "Segundo Meio", "Primeiro Antigo"} {
			got := exams[i].(map[string]any)["patient"].(map[string]any)["name"]
			if got != want {
				t.Errorf("%s posicao %d: %v, quer %s (recentes primeiro)", tc.name, i, got, want)
			}
		}
	}
}
