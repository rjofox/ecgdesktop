package main

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPilotoAutostartComandoSegundoPlano(t *testing.T) {
	cmd := pilotoAutostartCommand(`C:\ECG Piloto\ECGPiloto.exe`)
	if cmd != `"C:\ECG Piloto\ECGPiloto.exe" piloto --segundo-plano` {
		t.Errorf("comando de iniciar automatico: %s", cmd)
	}
	if !pilotoUnifiedRequested([]string{"piloto", "--segundo-plano"}, "ECGPiloto.exe") {
		t.Error("--segundo-plano devia entrar no modo unificado aguardando")
	}
	if opts := pilotoUnifiedOptionsFromArgs([]string{"piloto", "--segundo-plano"}); !opts.Background {
		t.Error("--segundo-plano nao ligou Background (abriria navegador sozinho)")
	}
}

// Suporte so mostra o estado: sempre ligado, sem opcao de
// desativar na interface (POST nao muda nada)
func TestPilotoAutostartEndpointSuporte(t *testing.T) {
	ligado := false
	oldStatus, oldSet := pilotoAutostartStatusFunc, pilotoAutostartSetFunc
	pilotoAutostartStatusFunc = func() (bool, error) { return ligado, nil }
	pilotoAutostartSetFunc = func(enabled bool) error { ligado = enabled; return nil }
	defer func() { pilotoAutostartStatusFunc, pilotoAutostartSetFunc = oldStatus, oldSet }()

	server, err := newPilotoServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(server.handler())
	anon := pilotoTestClient(t)
	if code, _ := pilotoDo(t, anon, "GET", ts.URL+"/api/suporte/autostart", nil); code != 404 {
		t.Errorf("autostart fora do unificado: %d, quer 404", code)
	}
	ts.Close()

	server.unified = true
	ts = httptest.NewServer(server.handler())
	defer ts.Close()
	if code, out := pilotoDo(t, anon, "GET", ts.URL+"/api/suporte/autostart", nil); code != 200 || out["enabled"] != false {
		t.Fatalf("estado inicial do autostart: %d %v", code, out)
	}
	if code, _ := pilotoDo(t, anon, "POST", ts.URL+"/api/suporte/autostart",
		map[string]any{"enabled": false}); code != 405 || ligado {
		t.Fatalf("desativar pela interface devia ser recusado: %d ligado=%v", code, ligado)
	}
}

// modo segundo plano: fechar o navegador volta a aguardar (para o
// agente, nao encerra), e o proximo login conecta de novo
func TestPilotoSegundoPlanoVoltaAguardar(t *testing.T) {
	server, err := newPilotoServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	server.unified = true
	server.keepAlive.Store(true)
	server.presence = newPilotoPresence(false, 200*time.Millisecond, 2*time.Second)
	parou := make(chan struct{}, 4)
	encerrou := make(chan struct{}, 1)
	server.onBrowserClosed = func() { parou <- struct{}{} }
	server.onShutdown = func() { encerrou <- struct{}{} }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go server.watchPilotoPresence(ctx)
	ts := httptest.NewServer(server.handler())
	defer ts.Close()
	anon := pilotoTestClient(t)

	for ciclo := 0; ciclo < 2; ciclo++ {
		_, _ = pilotoDo(t, anon, "POST", ts.URL+"/api/piloto-presenca", map[string]any{})
		_, _ = pilotoDo(t, anon, "POST", ts.URL+"/api/piloto-fechou", map[string]any{})
		select {
		case <-parou:
		case <-encerrou:
			t.Fatal("fechar o navegador encerrou o modo segundo plano")
		case <-time.After(3 * time.Second):
			t.Fatal("fechar o navegador nao voltou a aguardar")
		}
	}
	select {
	case <-encerrou:
		t.Fatal("modo segundo plano encerrou sozinho")
	case <-time.After(600 * time.Millisecond):
	}
	if !strings.Contains(string(pilotoHTML), "volta a aguardar") {
		t.Error("Suporte nao explica que fechar o navegador volta a aguardar")
	}
}
