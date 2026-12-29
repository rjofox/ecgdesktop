package main

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func fakeInstance(t *testing.T, build string, replaceCode int) (int, *bool) {
	t.Helper()
	replaced := false
	mux := http.NewServeMux()
	mux.HandleFunc("/api/piloto-ping", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"app":"ecg-piloto","build":%q,"unified":true}`, build)
	})
	mux.HandleFunc("/api/piloto-substituir", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-ECG-Atualizar") == "" {
			w.WriteHeader(404)
			return
		}
		replaced = replaceCode == 200
		w.WriteHeader(replaceCode)
	})
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return ln.Addr().(*net.TCPAddr).Port, &replaced
}

func TestAtualizacaoSubstituiAntigo(t *testing.T) {
	port, replaced := fakeInstance(t, "2026-12-28.1", 200)
	if pilotoReplaceOlderInstances([]int{port}) {
		t.Fatal("versao antiga nao pode contar como mesma versao")
	}
	if !*replaced {
		t.Fatal("nao pediu substituicao do servico antigo")
	}
}

func TestAtualizacaoMesmaVersaoNaoDuplica(t *testing.T) {
	port, replaced := fakeInstance(t, pilotoBuild, 200)
	if !pilotoReplaceOlderInstances([]int{port}) {
		t.Fatal("mesma versao devia ser detectada")
	}
	if *replaced {
		t.Fatal("mesma versao nao pode ser substituida")
	}
}

func TestAtualizacaoGravandoRecusa(t *testing.T) {
	port, replaced := fakeInstance(t, "2026-12-28.1", 409)
	pilotoReplaceOlderInstances([]int{port})
	if *replaced {
		t.Fatal("gravando nao pode encerrar")
	}
	// endpoint real: sem cabecalho 404, com cabecalho e gravando 409
	s := &pilotoServer{unified: true, exams: map[string]*pilotoExam{
		"e1": {ID: "e1", Status: pilotoStatusRec}}}
	req := httptest.NewRequest("POST", "/api/piloto-substituir", nil)
	rec := httptest.NewRecorder()
	s.handlePilotoSubstituir(rec, req)
	if rec.Code != 404 {
		t.Fatalf("sem cabecalho: %d", rec.Code)
	}
	req.Header.Set("X-ECG-Atualizar", pilotoBuild)
	rec = httptest.NewRecorder()
	s.handlePilotoSubstituir(rec, req)
	if rec.Code != 409 {
		t.Fatalf("gravando: %d", rec.Code)
	}
}

func TestAtualizadoresNosPacotes(t *testing.T) {
	win := suportePacoteCompletoWindowsComExe([]byte("exe"))
	lin := suportePacoteCompletoLinuxComExe([]byte("exe"))
	tem := func(list []suporteArquivo, nome string) bool {
		for _, a := range list {
			if strings.HasSuffix(a.nome, nome) && len(a.conteudo) > 0 {
				return true
			}
		}
		return false
	}
	if !tem(win, "Atualizar-Servico-ECG.bat") ||
		!strings.Contains(string(suporteAtualizadorWindows), "taskkill /IM ECGPiloto.exe") {
		t.Fatal("atualizador Windows fora do pacote ou sem encerrar so o nosso servico")
	}
	if !tem(lin, "atualizar-servico-ecg.sh") ||
		!strings.Contains(string(suporteAtualizadorLinux), "pgrep -x ECGPiloto") {
		t.Fatal("atualizador Linux fora do pacote ou sem encerrar so o nosso servico")
	}
	if strings.Contains(string(suporteAtualizadorWindows), "taskkill /IM *") {
		t.Fatal("atualizador nao pode encerrar processo generico")
	}
}
