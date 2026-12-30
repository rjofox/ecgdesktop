package main

import (
	"strings"
	"testing"
	"time"
)

// v0.19.0: unidade online/offline pelo servico em segundo plano,
// iniciar com o Windows e conectar vendo a area de trabalho
// inteira (RustDesk), tudo na pagina de suporte/Gestao.
func TestRemotoPresencaEConectar190(t *testing.T) {
	if appVersion != "0.19.11" {
		t.Errorf("appVersion = %q, quer 0.19.11", appVersion)
	}
	html := string(gestaoHTML)
	for _, trecho := range []string{
		"Conectar — área de trabalho inteira",
		"ID RustDesk da unidade",
		"online", "offline",
		"inicia com o Windows",
		"serviço em segundo plano",
	} {
		if !strings.Contains(html, trecho) {
			t.Errorf("gestao.html sem %q", trecho)
		}
	}
	s, err := newPilotoServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := s.handler()
	_, suporte := loginPrograma(t, h, "suporte", "suporte123", "gestao")

	// cadastra unidade2 com ID remoto (mantem modo/senha demo)
	if code, out := remotoDo(t, h, suporte, "POST", "/api/gestao/remoto/unidades",
		`{"unidade":"unidade2","endereco":"unidade2.ecg.local","id_remoto":"123456789","modo":"nao_supervisionado","ativo":true}`); code != 200 {
		t.Fatalf("cadastrar id remoto: %d %v", code, out)
	}
	// sem agente: offline
	code, out := remotoDo(t, h, suporte, "GET", "/api/gestao/remoto", "")
	if code != 200 {
		t.Fatalf("listar remoto: %d", code)
	}
	achar := func(out map[string]any, nome string) map[string]any {
		for _, u := range out["unidades"].([]any) {
			m := u.(map[string]any)
			if m["unidade"] == nome {
				return m
			}
		}
		return nil
	}
	if u := achar(out, "unidade2"); u == nil || u["online"] != false ||
		u["id_remoto"] != "123456789" {
		t.Errorf("unidade2 sem agente deveria estar offline com id: %v", u)
	}
	// agente da unidade2 em segundo plano, sinal de vida agora
	s.mu.Lock()
	s.agents["ag190"] = &pilotoAgent{
		ID: "ag190", Name: "servico unidade2", Unidade: "unidade2",
		LastSeen: time.Now(), Live: map[string][]int{},
		Status: map[string]any{
			"servico_segundo_plano":  true,
			"iniciar_com_windows":    true,
			"tela_remota_disponivel": true,
			"ready":                  true,
		},
	}
	s.mu.Unlock()
	_, out = remotoDo(t, h, suporte, "GET", "/api/gestao/remoto", "")
	u := achar(out, "unidade2")
	if u == nil || u["online"] != true || u["iniciar_com_windows"] != true ||
		u["tela_remota_disponivel"] != true || u["servico_segundo_plano"] != true {
		t.Errorf("unidade2 online pelo servico: %v", u)
	}
	if u1 := achar(out, "unidade1"); u1 == nil || u1["online"] != false {
		t.Errorf("unidade1 sem agente deveria estar offline: %v", u1)
	}
	// autoriza com a senha demo e conecta na area de trabalho inteira
	code, out = remotoDo(t, h, suporte, "POST", "/api/gestao/remoto/solicitar",
		`{"unidade":"unidade2","senha":"remoto123","motivo":"teste presenca"}`)
	if code != 200 {
		t.Fatalf("solicitar: %d %v", code, out)
	}
	sessaoID := out["sessao"].(map[string]any)["id"].(string)
	code, out = remotoDo(t, h, suporte, "POST", "/api/gestao/remoto/conectar",
		`{"sessao_id":"`+sessaoID+`"}`)
	if code != 200 || out["url"] != "rustdesk://connection/new/123456789" {
		t.Errorf("conectar area inteira: %d %v", code, out)
	}
	// unidade offline nao conecta a tela
	s.mu.Lock()
	s.agents["ag190"].LastSeen = time.Now().Add(-time.Hour)
	s.mu.Unlock()
	if code, _ := remotoDo(t, h, suporte, "POST", "/api/gestao/remoto/conectar",
		`{"sessao_id":"`+sessaoID+`"}`); code != 409 {
		t.Errorf("conectar offline: %d, quer 409", code)
	}
	// sessao nao autorizada nao conecta
	code, out = remotoDo(t, h, suporte, "POST", "/api/gestao/remoto/solicitar",
		`{"unidade":"unidade1","motivo":"aguardando"}`)
	if code != 200 {
		t.Fatalf("solicitar aprovacao: %d %v", code, out)
	}
	pendente := out["sessao"].(map[string]any)["id"].(string)
	if code, _ := remotoDo(t, h, suporte, "POST", "/api/gestao/remoto/conectar",
		`{"sessao_id":"`+pendente+`"}`); code != 409 {
		t.Errorf("conectar sem autorizacao: %d, quer 409", code)
	}
}
