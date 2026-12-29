package main

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestProducaoSemLoginNaoInventaCredencial(t *testing.T) {
	t.Setenv("ECG_PILOTO_PRODUCAO", "1")
	t.Setenv("ECG_PILOTO_USUARIO", "")
	t.Setenv("ECG_PILOTO_SENHA", "")
	s := &pilotoServer{users: map[string]*pilotoUser{}}
	if err := s.applyRealUser(); err == nil {
		t.Error("producao sem login deveria recusar")
	}
	t.Setenv("ECG_PILOTO_USUARIO", "operador")
	t.Setenv("ECG_PILOTO_SENHA", "segredo-do-operador")
	s.users["unidade1"] = &pilotoUser{Username: "unidade1"}
	if err := s.applyRealUser(); err != nil {
		t.Fatal(err)
	}
	if s.users["unidade1"] != nil {
		t.Error("demo deveria sair em producao")
	}
	if strings.Contains(s.users["operador"].Hash, "segredo") {
		t.Error("senha em claro")
	}
}

func TestFilaEnvioOfflineBackoff(t *testing.T) {
	if envioBackoff(1) != time.Minute || envioBackoff(99) != 30*time.Minute {
		t.Error("backoff errado")
	}
	s := &pilotoServer{envioURL: "http://127.0.0.1:1/x",
		exams: map[string]*pilotoExam{
			"a": {ID: "a", EnvioStatus: pilotoEnvioFalha,
				ProximaTentativaEnvio: time.Now().Add(time.Hour).Format(time.RFC3339)},
		}}
	if n := s.processarFilaEnvio(time.Now()); n != 0 {
		t.Errorf("reenvio antes da hora: %d", n)
	}
}

func TestWeb110TelaEAuditoria(t *testing.T) {
	b, _ := os.ReadFile("piloto.html")
	for _, want := range []string{"unidade ", "Conferir atualização do serviço",
		"max-width:760px", "weakPC", "Instalar-ECG-Desktop.bat"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("piloto.html sem %q", want)
		}
	}
}
