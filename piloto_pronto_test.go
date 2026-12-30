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
	cliente := pilotoLogin(t, ts.URL, "unidade1", "unidade123")

	// rascunho pre-existente para testar a trava do gravar
	draft := &pilotoExam{ID: "rascunho1", ClientUser: "unidade1",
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

	// erro/sem aparelho: cadastro e gravar travados, sem tracado
	// sintetico, com o que conferir e contagem da nova tentativa
	setStatus(map[string]any{"state": "erro", "phase": "",
		"message": "nenhum aparelho encontrado para detectar. Confira: aparelho conectado no USB e programa original fechado.", "ready": false,
		"retry_in_seconds": 9})
	if code, out := pilotoDo(t, cliente, "POST", ts.URL+"/api/cliente/exames", patient); code != 409 ||
		!strings.Contains(out["error"].(string), "nenhum aparelho encontrado") {
		t.Errorf("cadastrar sem aparelho: %d %v, quer 409 sem aparelho", code, out)
	}
	if code, _ := pilotoDo(t, cliente, "POST",
		ts.URL+"/api/cliente/exames/"+draft.ID+"/gravar", map[string]any{}); code != 409 {
		t.Errorf("gravar em erro: %d, quer 409", code)
	}
	_, live = pilotoDo(t, cliente, "GET", ts.URL+"/api/ao-vivo", nil)
	if live["ready"] != false || live["simulated"] != false {
		t.Errorf("ao-vivo sem aparelho: ready=%v simulated=%v, quer false/false", live["ready"], live["simulated"])
	}
	if st := live["status"].(map[string]any); st["retry_in_seconds"].(float64) != 9 {
		t.Errorf("nova tentativa nao chegou a pagina: %v", st)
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

	// simulador so com flag de desenvolvimento libera como teste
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
		strings.Contains(html, "Fechar programa") {
		t.Error("pagina ainda tem o cartao Programa neste computador")
	}
	// sempre ligado: sem botao de desligar/desativar na pagina;
	// estado do segundo plano so no Suporte
	if strings.Contains(html, `id="btn-autostart"`) ||
		strings.Contains(html, "alternarAutostart") ||
		strings.Contains(html, "Desligar iniciar") {
		t.Error("pagina oferece desligar/desativar o sistema")
	}
	suporte := strings.Index(html, `id="view-support"`)
	estado := strings.Index(html, `id="autostart-estado"`)
	cliente := strings.Index(html, `id="view-client"`)
	if !(suporte >= 0 && estado > suporte && estado < cliente) {
		t.Error("estado do segundo plano fora do Suporte")
	}
	if !strings.Contains(html, `id="btn-restart-conn"`) ||
		!strings.Contains(html, "Reiniciar conexão") {
		t.Error("pagina sem botao Reiniciar conexao no erro")
	}
	order := []string{"Exame Eletrocardiograma", "Aparelho:</strong>", `id="btn-record"`,
		"Exames enviados", `id="client-search"`}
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
		"examMatches", "recentFirst",
		"piloto-presenca", "piloto-fechou", "close-warning",
		"O exame libera somente após o término da calibração",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("pagina do piloto sem %q", want)
		}
	}
}

// lista de exames enviados: mais recentes em cima
func TestPilotoListasRecentesPrimeiro(t *testing.T) {
	server, err := newPilotoServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(server.handler())
	defer ts.Close()
	cliente := pilotoLogin(t, ts.URL, "unidade1", "unidade123")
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
	// todos aguardando laudo na plataforma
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

// reiniciar conexao: so a conexao/agente, sem desligar; gravando,
// segura e avisa; fora do unificado nao existe
func TestPilotoReiniciarConexao(t *testing.T) {
	server, err := newPilotoServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(server.handler())
	anon := pilotoTestClient(t)
	if code, _ := pilotoDo(t, anon, "POST", ts.URL+"/api/suporte/reiniciar-conexao", map[string]any{}); code != 404 {
		t.Errorf("reiniciar fora do unificado: %d, quer 404", code)
	}
	ts.Close()

	server.unified = true
	reiniciou := make(chan struct{}, 2)
	server.onRestartConnection = func() { reiniciou <- struct{}{} }
	ts = httptest.NewServer(server.handler())
	defer ts.Close()
	if code, out := pilotoDo(t, anon, "POST", ts.URL+"/api/suporte/reiniciar-conexao", map[string]any{}); code != 200 || out["ok"] != true {
		t.Fatalf("reiniciar conexao: %d %v", code, out)
	}
	select {
	case <-reiniciou:
	case <-time.After(2 * time.Second):
		t.Fatal("reiniciar nao chamou a conexao/agente")
	}
	// gravando: segura, nao reinicia
	server.mu.Lock()
	server.exams["gravando1"] = &pilotoExam{ID: "gravando1", ClientUser: "unidade1",
		Status: pilotoStatusRec, CreatedAt: time.Now().Format(time.RFC3339)}
	server.mu.Unlock()
	if code, out := pilotoDo(t, anon, "POST", ts.URL+"/api/suporte/reiniciar-conexao", map[string]any{}); code != 409 ||
		!strings.Contains(out["error"].(string), "registrando") {
		t.Errorf("reiniciar registrando: %d %v, quer 409 registrando", code, out)
	}
	select {
	case <-reiniciou:
		t.Error("reiniciou no meio da gravacao")
	case <-time.After(300 * time.Millisecond):
	}
}
