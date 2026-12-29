//go:build demo

package main

// Prazo do demo com relogio falso e registros em memoria.

import (
	"strings"
	"testing"
	"time"
)

type demoMemStore struct {
	value   string
	present bool
}

func (s *demoMemStore) load() (string, bool, error) { return s.value, s.present, nil }
func (s *demoMemStore) save(v string) error {
	s.value, s.present = v, true
	return nil
}

func TestDemoVence20Jan2027(t *testing.T) {
	day0 := time.Date(2026, 12, 28, 10, 0, 0, 0, time.Local)
	a, b := &demoMemStore{}, &demoMemStore{}
	stores := []demoStore{a, b}

	// primeira abertura em 28/12/2026: restam 24 dias ate 20/01/2027
	days, state := demoEvaluate(stores, day0)
	if state != demoOK || days != 24 {
		t.Fatalf("28/12: days=%d state=%v, quer 24", days, state)
	}
	if !a.present || !b.present || a.value == "" {
		t.Fatal("registro nao gravado nas copias")
	}
	if strings.Contains(a.value, "2026") {
		t.Fatal("registro em texto claro")
	}
	// reabertura no mesmo dia mantem a contagem
	days, state = demoEvaluate(stores, day0.Add(3*time.Hour))
	if state != demoOK || days != 24 {
		t.Fatalf("reabertura 28/12: days=%d state=%v", days, state)
	}
	// 19/01/2027: restam 2 dias; 20/01: ultimo dia, resta 1
	days, state = demoEvaluate(stores, time.Date(2027, 1, 19, 10, 0, 0, 0, time.Local))
	if state != demoOK || days != 2 {
		t.Fatalf("19/01: days=%d state=%v, quer 2", days, state)
	}
	days, state = demoEvaluate(stores, time.Date(2027, 1, 20, 23, 59, 0, 0, time.Local))
	if state != demoOK || days != 1 {
		t.Fatalf("20/01 23:59: days=%d state=%v, quer 1", days, state)
	}
	// 21/01/2027: vencido
	if _, state = demoEvaluate(stores, time.Date(2027, 1, 21, 0, 0, 0, 0, time.Local)); state != demoExpired {
		t.Fatalf("21/01: state=%v, quer vencido", state)
	}
	// primeira abertura ja depois do vencimento: vencido
	c, d := &demoMemStore{}, &demoMemStore{}
	if _, state = demoEvaluate([]demoStore{c, d}, time.Date(2027, 2, 1, 10, 0, 0, 0, time.Local)); state != demoExpired {
		t.Fatalf("primeira abertura em fevereiro: state=%v, quer vencido", state)
	}
}

func TestDemoRelogioRegredidoEAdulterado(t *testing.T) {
	day0 := time.Date(2026, 12, 28, 10, 0, 0, 0, time.Local)
	a, b := &demoMemStore{}, &demoMemStore{}
	stores := []demoStore{a, b}
	if _, state := demoEvaluate(stores, day0); state != demoOK {
		t.Fatal("primeira abertura devia abrir")
	}
	if _, state := demoEvaluate(stores, day0.Add(5*24*time.Hour)); state != demoOK {
		t.Fatal("dia 5 devia abrir")
	}
	// relogio voltado 4 dias (alem da tolerancia): bloqueia
	if _, state := demoEvaluate(stores, day0.Add(24*time.Hour)); state != demoBlocked {
		t.Fatalf("relogio regredido: state=%v, quer bloqueado", state)
	}
	// pequena correcao de relogio (1 h) nao bloqueia
	if _, state := demoEvaluate(stores, day0.Add(5*24*time.Hour-time.Hour)); state != demoOK {
		t.Fatalf("correcao pequena: state=%v, quer ok", state)
	}
	// registro adulterado numa copia: bloqueia
	b.value = b.value[:len(b.value)-2] + "AA"
	if _, state := demoEvaluate(stores, day0.Add(6*24*time.Hour)); state != demoBlocked {
		t.Fatalf("adulterado: state=%v, quer bloqueado", state)
	}
}

func TestDemoApagarUmaCopiaNaoZera(t *testing.T) {
	day0 := time.Date(2026, 12, 28, 10, 0, 0, 0, time.Local)
	a, b := &demoMemStore{}, &demoMemStore{}
	stores := []demoStore{a, b}
	demoEvaluate(stores, day0)
	// apaga uma copia 10 dias depois: contagem continua e copia volta
	a.present, a.value = false, ""
	days, state := demoEvaluate(stores, day0.Add(10*24*time.Hour))
	if state != demoOK || days != 14 {
		t.Fatalf("10 dias depois sem uma copia: days=%d state=%v, quer 14", days, state)
	}
	if !a.present {
		t.Fatal("copia apagada nao foi reescrita")
	}
}

func TestDemoBannerDiasRestantes(t *testing.T) {
	demoDaysLeft = 7
	out := string(serveUIHTML([]byte("<header>x</header>")))
	if !strings.Contains(out, "Versão de demonstração — restam 7 dias") {
		t.Fatalf("sem banner: %s", out)
	}
	demoDaysLeft = 1
	out = string(serveUIHTML([]byte("<header>x</header>")))
	if !strings.Contains(out, "restam 1 dia<") {
		t.Fatalf("banner singular errado: %s", out)
	}
	demoDaysLeft = -1
}
