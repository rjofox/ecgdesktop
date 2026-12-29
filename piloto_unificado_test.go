package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPilotoUnificadoReconheceExeEArgumentos(t *testing.T) {
	if !pilotoUnifiedRequested(nil, `C:\ECG\ECGPiloto.exe`) {
		t.Error("dois cliques no ECGPiloto.exe devia abrir o sistema direto")
	}
	if pilotoUnifiedRequested(nil, `C:\ECG\ECGDesktop.exe`) {
		t.Error("ECG Desktop normal nao pode virar piloto sozinho")
	}
	if pilotoUnifiedRequested([]string{`C:\exames\teste.ecgpack`}, "ECGPiloto.exe") {
		t.Error("argumento de arquivo nao e abertura do piloto")
	}
	opts := pilotoUnifiedOptionsFromArgs([]string{"piloto", "--simulador"})
	if !opts.ForceSimulated {
		t.Errorf("opcoes do piloto: %+v", opts)
	}
}

func TestPilotoDecideSimuladorSoSemAparelho(t *testing.T) {
	cases := []struct {
		name   string
		status map[string]any
		want   bool
	}{
		{"rodando", map[string]any{"state": dynStateRunning}, false},
		{"nenhum aparelho", map[string]any{"state": dynStateError,
			"message": "nenhum aparelho encontrado para detectar."}, true},
		{"presente sem responder nao cai no simulador", map[string]any{"state": dynStateError,
			"message": "nenhum aparelho identificado (COM9)."}, false},
		{"outro erro continua real", map[string]any{"state": dynStateError,
			"message": "porta COM9 ocupada pelo programa do fabricante"}, false},
		{"conectando/calibrando", map[string]any{"state": dynStateConnecting}, false},
	}
	for _, tc := range cases {
		got := pilotoDecideSimulated(context.Background(), false,
			func() map[string]any { return tc.status }, 300*time.Millisecond)
		if got != tc.want {
			t.Errorf("%s: simulador=%v, quer %v", tc.name, got, tc.want)
		}
	}
	if !pilotoDecideSimulated(context.Background(), true,
		func() map[string]any { return map[string]any{"state": dynStateRunning} }, time.Second) {
		t.Error("--simulador forcado devia ligar o simulador")
	}
}

// presenca da pagina: login do cliente inicia o aparelho, fechar o
// navegador encerra, recarregar nao encerra, gravando nao encerra
// (segura e avisa ao reabrir)
func TestPilotoPresencaLoginEFechamento(t *testing.T) {
	server, err := newPilotoServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(server.handler())
	anon := pilotoTestClient(t)
	if code, _ := pilotoDo(t, anon, "POST", ts.URL+"/api/piloto-presenca", map[string]any{}); code != 404 {
		t.Errorf("presenca fora do unificado: %d, quer 404", code)
	}
	ts.Close()

	server.unified = true
	server.presence = newPilotoPresence(true, 300*time.Millisecond, 2*time.Second)
	started := make(chan struct{}, 2)
	server.onClientLogin = func() { started <- struct{}{} }
	closed := make(chan struct{}, 1)
	server.onShutdown = func() { closed <- struct{}{} }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go server.watchPilotoPresence(ctx)
	ts = httptest.NewServer(server.handler())
	defer ts.Close()

	// pagina aberta (heartbeat), medico loga: aparelho nao inicia
	if code, _ := pilotoDo(t, anon, "POST", ts.URL+"/api/piloto-presenca", map[string]any{}); code != 200 {
		t.Fatalf("heartbeat da pagina: %d", code)
	}
	_ = pilotoLogin(t, ts.URL, "medico", "medico123")
	select {
	case <-started:
		t.Fatal("aparelho iniciou no login do medico")
	case <-time.After(300 * time.Millisecond):
	}
	// cliente loga: aparelho inicia a conexao
	cliente := pilotoLogin(t, ts.URL, "cliente", "cliente123")
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("aparelho nao iniciou no login do cliente")
	}
	// ping identifica a instancia unificada (instancia unica)
	if code, ping := pilotoDo(t, anon, "GET", ts.URL+"/api/piloto-ping", nil); code != 200 ||
		ping["app"] != "ecg-piloto" || ping["unified"] != true {
		t.Errorf("ping do piloto: %d %v", code, ping)
	}

	// recarregar: beacon de fechamento + heartbeat novo na margem
	_, _ = pilotoDo(t, anon, "POST", ts.URL+"/api/piloto-fechou", map[string]any{})
	time.Sleep(100 * time.Millisecond)
	_, _ = pilotoDo(t, anon, "POST", ts.URL+"/api/piloto-presenca", map[string]any{})
	select {
	case <-closed:
		t.Fatal("encerrou ao recarregar a pagina")
	case <-time.After(700 * time.Millisecond):
	}

	// gravando: fechar o navegador nao encerra; avisa ao reabrir
	server.mu.Lock()
	server.exams["exame1"] = &pilotoExam{ID: "exame1", ClientUser: "cliente",
		Status: pilotoStatusRec, CreatedAt: time.Now().Format(time.RFC3339)}
	server.mu.Unlock()
	_, _ = pilotoDo(t, anon, "POST", ts.URL+"/api/piloto-fechou", map[string]any{})
	select {
	case <-closed:
		t.Fatal("encerrou no meio da gravacao")
	case <-time.After(900 * time.Millisecond):
	}
	_, pres := pilotoDo(t, anon, "POST", ts.URL+"/api/piloto-presenca", map[string]any{})
	if warn, _ := pres["close_warning"].(string); !strings.Contains(warn, "gravando") {
		t.Errorf("aviso ao reabrir sem mencionar gravacao: %v", pres)
	}
	// gravacao terminou e pagina fechou de vez: encerra
	server.mu.Lock()
	server.exams["exame1"].Status = pilotoStatusQueue
	server.mu.Unlock()
	_, _ = pilotoDo(t, cliente, "POST", ts.URL+"/api/piloto-fechou", map[string]any{})
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("fechar o navegador nao encerrou o programa")
	}
}

// um exe so: sobe servidor+agente simulador, segunda abertura
// reaproveita a instancia, fechar o navegador encerra o processo
func TestPilotoUnificadoSobeSozinhoEFecha(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	oldCfg := cfg
	defer func() { cfg = oldCfg }()
	done := make(chan error, 1)
	go func() {
		done <- runPilotoUnified(pilotoUnifiedOptions{
			ForceSimulated: true, NoBrowser: true,
			Port: port, DataDir: t.TempDir(),
			presenceGrace: 300 * time.Millisecond,
		})
	}()
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	deadline := time.Now().Add(15 * time.Second)
	for !pilotoInstanceRunning(port) {
		if time.Now().After(deadline) {
			t.Fatal("piloto unificado nao subiu")
		}
		time.Sleep(200 * time.Millisecond)
	}
	// pagina de login responde
	resp, err := http.Get(base + "/")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("pagina do sistema: %v %v", resp, err)
	}
	resp.Body.Close()

	// segunda abertura: reaproveita, nao duplica nem trava
	second := make(chan error, 1)
	go func() {
		second <- runPilotoUnified(pilotoUnifiedOptions{
			ForceSimulated: true, NoBrowser: true, Port: port, DataDir: t.TempDir()})
	}()
	select {
	case err := <-second:
		if err != nil {
			t.Fatalf("segunda abertura: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("segunda abertura travou em vez de reaproveitar a instancia")
	}

	// login e traçado do simulador chegando, sem token nenhum
	cliente := pilotoLogin(t, base, "cliente", "cliente123")
	deadline = time.Now().Add(15 * time.Second)
	for {
		_, live := pilotoDo(t, cliente, "GET", base+"/api/ao-vivo", nil)
		if live["online"] == true && live["simulated"] == true {
			if leads, ok := live["leads"].(map[string]any); ok {
				if d2, ok := leads["D2"].([]any); ok && len(d2) > 100 {
					break
				}
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("simulador do unificado nao ficou online: %v", live)
		}
		time.Sleep(200 * time.Millisecond)
	}

	// fechar o navegador (beacon, sem heartbeat novo) encerra
	if code, _ := pilotoDo(t, cliente, "POST", base+"/api/piloto-presenca",
		map[string]any{}); code != 200 {
		t.Fatalf("presenca da pagina: %d", code)
	}
	if code, _ := pilotoDo(t, cliente, "POST", base+"/api/piloto-fechou",
		map[string]any{}); code != 200 {
		t.Fatalf("beacon de fechamento: %d", code)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("piloto unificado encerrou com erro: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("programa nao encerrou ao fechar o navegador")
	}
	if pilotoInstanceRunning(port) {
		t.Error("instancia continuou respondendo depois de fechar")
	}
}
