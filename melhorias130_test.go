package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMelhorias130VersaoEPerfis(t *testing.T) {
	if appVersion != "0.19.14" {
		t.Errorf("appVersion = %q, quer 0.19.14", appVersion)
	}
	if !perfilFazExame(pilotoRoleEnfermeiro) || perfilFazExame(pilotoRoleMedico) {
		t.Error("perfil enfermeiro deve fazer exame; medico nao")
	}
	roles := map[string]bool{}
	for _, s := range pilotoSeedUsers {
		roles[s.role] = true
	}
	for _, r := range []string{pilotoRoleEnfermeiro, pilotoRoleMedico, pilotoRoleSuporte, pilotoRoleDiretoria} {
		if !roles[r] {
			t.Errorf("perfil %s sem usuario de demonstracao", r)
		}
	}
}

func TestMelhorias130PainelSemPaciente(t *testing.T) {
	s := &pilotoServer{exams: map[string]*pilotoExam{
		"1": {ID: "1", Status: pilotoStatusQueue, CreatedAt: "2026-12-29T10:00:00Z", Unidade: "Centro", Patient: Patient{Name: "Nome Secreto"}},
		"2": {ID: "2", Status: pilotoStatusQueue, CreatedAt: "2026-12-29T11:00:00Z", Unidade: "Centro"},
		"3": {ID: "3", Status: pilotoStatusDraft, CreatedAt: "2026-12-29T11:00:00Z", Unidade: "Centro"},
	}}
	resumo := s.painelResumo()
	if resumo["total"] != 2 {
		t.Fatalf("total = %v", resumo["total"])
	}
	if strings.Contains(strings.TrimSpace(strings.Repeat("", 0))+resumo["nota"].(string), "Secreto") {
		t.Fatal("painel vazou paciente")
	}
}

func TestMelhorias130OfflineEAssinatura(t *testing.T) {
	s := &pilotoServer{agents: map[string]*pilotoAgent{
		"a": {ID: "a", Name: "aparelho-1", LastSeen: time.Now().Add(-time.Hour)},
		"b": {ID: "b", Name: "aparelho-2", LastSeen: time.Now()},
	}}
	if got := s.alertasOffline(time.Now()); len(got) != 1 {
		t.Fatalf("alertas = %d", len(got))
	}
	st := pdfSignatureStatus([]byte("%PDF teste"))
	if st["assinado"] != false || st["sha256"] == "" {
		t.Fatalf("assinatura inventada ou sem hash: %v", st)
	}
	os.Unsetenv("ECG_ATUALIZACAO_VERSAO")
	if atualizacaoMassaManifesto()["preparada"] != false {
		t.Fatal("atualizacao em massa sem manifesto nao pode estar preparada")
	}
}

func TestMelhorias130QuiosquePIN(t *testing.T) {
	old := cfg
	defer func() { cfg = old }()
	cfg.KioskPINHash = kioskPINHash("1234")
	req := httptest.NewRequest("POST", "/api/quiosque/sair", strings.NewReader(`{"pin":"0000"}`))
	rec := httptest.NewRecorder()
	handleKioskExit(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("PIN errado aceito: %d", rec.Code)
	}
	req = httptest.NewRequest("POST", "/api/quiosque/sair", strings.NewReader(`{"pin":"1234"}`))
	rec = httptest.NewRecorder()
	handleKioskExit(rec, req)
	if rec.Code != 200 {
		t.Fatalf("PIN certo recusado: %d", rec.Code)
	}
}
