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
	if !pilotoUnifiedRequested([]string{"piloto", "--segundo-plano"}, "ECGDesktop.exe") {
		t.Error("inicio com o Windows devia entrar no piloto unificado")
	}
	opts := pilotoUnifiedOptionsFromArgs([]string{"piloto", "--segundo-plano", "--simulador"})
	if !opts.Background || !opts.ForceSimulated {
		t.Errorf("opcoes do inicio automatico: %+v", opts)
	}
	cmd := pilotoAutostartCommand(`C:\ECG\ECGPiloto.exe`)
	if cmd != `"C:\ECG\ECGPiloto.exe" piloto --segundo-plano` {
		t.Errorf("comando de inicio automatico: %s", cmd)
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
		{"nenhum identificado", map[string]any{"state": dynStateError,
			"message": "nenhum aparelho identificado (COM9)."}, true},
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

// botoes da pagina: estado, fechar com confirmacao durante gravacao
func TestPilotoSistemaFecharEConfirmar(t *testing.T) {
	server, err := newPilotoServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// fora do modo unificado, os endpoints nao existem
	ts := httptest.NewServer(server.handler())
	cliente := pilotoLogin(t, ts.URL, "cliente", "cliente123")
	if code, _ := pilotoDo(t, cliente, "GET", ts.URL+"/api/sistema/estado", nil); code != 404 {
		t.Errorf("estado fora do unificado: %d, quer 404", code)
	}
	ts.Close()

	server.unified = true
	closed := make(chan struct{}, 1)
	server.onShutdown = func() { closed <- struct{}{} }
	ts = httptest.NewServer(server.handler())
	defer ts.Close()
	cliente = pilotoLogin(t, ts.URL, "cliente", "cliente123")

	code, estado := pilotoDo(t, cliente, "GET", ts.URL+"/api/sistema/estado", nil)
	if code != 200 || estado["unified"] != true {
		t.Fatalf("estado do sistema: %d %v", code, estado)
	}
	// ping identifica a instancia unificada (instancia unica)
	anon := pilotoTestClient(t)
	if code, ping := pilotoDo(t, anon, "GET", ts.URL+"/api/piloto-ping", nil); code != 200 ||
		ping["app"] != "ecg-piloto" || ping["unified"] != true {
		t.Errorf("ping do piloto: %d %v", code, ping)
	}

	// exame gravando: fechar sem confirmar e recusado
	server.mu.Lock()
	server.exams["exame1"] = &pilotoExam{ID: "exame1", ClientUser: "cliente",
		Status: pilotoStatusRec, CreatedAt: time.Now().Format(time.RFC3339)}
	server.mu.Unlock()
	if code, out := pilotoDo(t, cliente, "POST", ts.URL+"/api/sistema/fechar",
		map[string]any{}); code != 409 || out["recording"] != true {
		t.Errorf("fechar gravando sem confirmar: %d %v, quer 409", code, out)
	}
	select {
	case <-closed:
		t.Fatal("fechou sem confirmacao durante a gravacao")
	case <-time.After(500 * time.Millisecond):
	}
	// confirmado: fecha de verdade
	if code, _ := pilotoDo(t, cliente, "POST", ts.URL+"/api/sistema/fechar",
		map[string]any{"force": true}); code != 200 {
		t.Fatalf("fechar confirmado: %d", code)
	}
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("botao Fechar programa nao encerrou")
	}
}

// um exe so: sobe servidor+agente simulador, segunda abertura
// reaproveita a instancia, fechar pela pagina encerra o processo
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
	_, estado := pilotoDo(t, cliente, "GET", base+"/api/sistema/estado", nil)
	if estado["simulated"] != true || estado["agent_online"] != true {
		t.Errorf("estado devia mostrar simulador online: %v", estado)
	}

	// fechar pela pagina encerra o programa
	if code, _ := pilotoDo(t, cliente, "POST", base+"/api/sistema/fechar",
		map[string]any{}); code != 200 {
		t.Fatalf("fechar pela pagina: %d", code)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("piloto unificado encerrou com erro: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("programa nao encerrou pelo botao da pagina")
	}
	if pilotoInstanceRunning(port) {
		t.Error("instancia continuou respondendo depois de fechar")
	}
	if !strings.Contains(pilotoAutostartCommand("ECGPiloto.exe"), "--segundo-plano") {
		t.Error("inicio automatico tem que subir sem abrir navegador")
	}
}
