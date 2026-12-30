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

// sem aparelho nunca entra simulador sozinho: so a flag explicita
// de desenvolvimento liga o tracado sintetico
func TestPilotoSimuladorSoComFlagExplicita(t *testing.T) {
	if pilotoUnifiedSimulated(pilotoUnifiedOptions{}) {
		t.Error("sem flag, simulador nao pode ligar sozinho")
	}
	if !pilotoUnifiedSimulated(pilotoUnifiedOptions{ForceSimulated: true}) {
		t.Error("--simulador explicito devia ligar o simulador de desenvolvimento")
	}
	opts := pilotoUnifiedOptionsFromArgs([]string{"piloto"})
	if opts.ForceSimulated {
		t.Error("abertura normal nao pode forcar simulador")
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
	server.keepAlive.Store(true) // sempre segundo plano aguardando
	server.presence = newPilotoPresence(false, 300*time.Millisecond, 2*time.Second)
	started := make(chan struct{}, 2)
	server.onClientLogin = func() { started <- struct{}{} }
	closed := make(chan struct{}, 1)
	server.onShutdown = func() { closed <- struct{}{} }
	voltou := make(chan struct{}, 4)
	server.onBrowserClosed = func() { voltou <- struct{}{} }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go server.watchPilotoPresence(ctx)
	ts = httptest.NewServer(server.handler())
	defer ts.Close()

	// pagina aberta (heartbeat), sem login: aparelho nao inicia
	if code, _ := pilotoDo(t, anon, "POST", ts.URL+"/api/piloto-presenca", map[string]any{}); code != 200 {
		t.Fatalf("heartbeat da pagina: %d", code)
	}
	select {
	case <-started:
		t.Fatal("aparelho iniciou antes do login do cliente")
	case <-time.After(300 * time.Millisecond):
	}
	// cliente loga: aparelho inicia a conexao
	cliente := pilotoLogin(t, ts.URL, "unidade1", "unidade123")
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
	server.exams["exame1"] = &pilotoExam{ID: "exame1", ClientUser: "unidade1",
		Status: pilotoStatusRec, CreatedAt: time.Now().Format(time.RFC3339)}
	server.mu.Unlock()
	_, _ = pilotoDo(t, anon, "POST", ts.URL+"/api/piloto-fechou", map[string]any{})
	select {
	case <-closed:
		t.Fatal("encerrou no meio da gravacao")
	case <-time.After(900 * time.Millisecond):
	}
	_, pres := pilotoDo(t, anon, "POST", ts.URL+"/api/piloto-presenca", map[string]any{})
	if warn, _ := pres["close_warning"].(string); !strings.Contains(warn, "registrando") {
		t.Errorf("aviso ao reabrir sem mencionar registro: %v", pres)
	}
	// gravacao terminou e pagina fechou: volta a aguardar em
	// segundo plano, sem encerrar (sempre ligado)
	server.mu.Lock()
	server.exams["exame1"].Status = pilotoStatusQueue
	server.mu.Unlock()
	_, _ = pilotoDo(t, cliente, "POST", ts.URL+"/api/piloto-fechou", map[string]any{})
	select {
	case <-voltou:
	case <-closed:
		t.Fatal("fechar o navegador encerrou o programa em segundo plano")
	case <-time.After(3 * time.Second):
		t.Fatal("fechar o navegador nao voltou a aguardar")
	}
	select {
	case <-closed:
		t.Fatal("programa encerrou sozinho em segundo plano")
	case <-time.After(600 * time.Millisecond):
	}
}

// um exe so: sobe servidor+agente (simulador so pela flag de
// desenvolvimento, no teste), segunda abertura
// reaproveita a instancia sem mostrar nada; fechar o navegador
// volta a aguardar e so o encerramento interno para o processo
func TestPilotoUnificadoSobeSozinhoEFecha(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	oldCfg := cfg
	defer func() { cfg = oldCfg }()
	oldSet := pilotoAutostartSetFunc
	pilotoAutostartSetFunc = func(bool) error { return nil }
	defer func() { pilotoAutostartSetFunc = oldSet }()
	var serverRef *pilotoServer
	done := make(chan error, 1)
	go func() {
		done <- runPilotoUnified(pilotoUnifiedOptions{
			ForceSimulated: true, NoBrowser: true,
			Port: port, DataDir: t.TempDir(),
			presenceGrace: 300 * time.Millisecond,
			onStarted:     func(srv *pilotoServer) { serverRef = srv },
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
	cliente := pilotoLogin(t, base, "unidade1", "unidade123")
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

	// reiniciar conexao pelo site: so a conexao/agente, sem
	// desligar o sistema
	if code, out := pilotoDo(t, cliente, "POST", base+"/api/suporte/reiniciar-conexao",
		map[string]any{}); code != 200 || out["ok"] != true {
		t.Fatalf("reiniciar conexao: %d %v", code, out)
	}
	// fechar o navegador: volta a aguardar, nao encerra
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
		t.Fatalf("fechar o navegador encerrou o segundo plano: %v", err)
	case <-time.After(1200 * time.Millisecond):
	}
	if !pilotoInstanceRunning(port) {
		t.Fatal("instancia parou de responder em segundo plano")
	}
	// encerramento interno (teste): processo para de verdade
	if serverRef == nil || serverRef.onShutdown == nil {
		t.Fatal("servidor do teste nao foi capturado")
	}
	serverRef.onShutdown()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("piloto unificado encerrou com erro: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("programa nao encerrou no encerramento interno")
	}
	if pilotoInstanceRunning(port) {
		t.Error("instancia continuou respondendo depois de encerrar")
	}
}
