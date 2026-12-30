package main

// v0.17.0: dois programas separados.
//
//   Programa da Unidade  (/ e /unidade, piloto.html)
//     Quem faz o exame: o enfermeiro na unidade. Login com nome
//     da unidade e senha da unidade, nunca por funcionario do
//     cliente. Trava sem aparelho, registrar 10 s, enviar.
//
//   Programa de Gestao   (/gestao, gestao.html)
//     Suporte, Medico e Administracao/diretoria: painel (exames
//     por unidade/dia, sem dado de paciente), alertas de aparelho
//     offline, historico de exames por unidade (sem nome/CPF) e
//     perfis. O medico pode ver o tracado de um exame do
//     historico; este programa nao interpreta ECG nem assina
//     laudo (a fila/laudo continuam na plataforma da empresa).
//
// O login separa os programas: conta de unidade nao entra na
// Gestao e conta interna (suporte/medico/diretoria) nao entra no
// programa da Unidade. Sem o campo "programa" no pedido, vale o
// comportamento antigo (compatibilidade).

import (
	_ "embed"
	"net/http"
	"sort"
	"strings"
)

//go:embed gestao.html
var gestaoHTML []byte

const (
	programaUnidade = "unidade"
	programaGestao  = "gestao"
)

// perfilInterno: quem usa o programa de Gestao.
func perfilInterno(role string) bool {
	return role == pilotoRoleSuporte || role == pilotoRoleMedico ||
		role == pilotoRoleDiretoria
}

// loginPermitidoNoPrograma separa os dois programas no login.
// programa vazio = pedido antigo, sem separacao (compatibilidade).
func loginPermitidoNoPrograma(programa, role string) (bool, string) {
	switch strings.ToLower(strings.TrimSpace(programa)) {
	case "":
		return true, ""
	case programaUnidade:
		if perfilFazExame(role) {
			return true, ""
		}
		return false, "esta conta e do programa de Gestao (Suporte, Medico e Administracao). Aqui e o programa da Unidade: entre com nome da unidade e senha da unidade."
	case programaGestao:
		if perfilInterno(role) {
			return true, ""
		}
		return false, "esta conta e da unidade e entra no programa da Unidade, onde o exame e feito. Aqui e o programa de Gestao, do Suporte, do Medico e da Administracao."
	default:
		return false, "programa desconhecido."
	}
}

func serveProgramaHTML(html []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(html)
	}
}

// historico da Gestao: exames registrados por unidade, sem nome
// nem CPF de paciente. Rascunho (ainda sem registrar) nao entra.
func (s *pilotoServer) gestaoHistorico() []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []map[string]any{}
	for _, e := range s.exams {
		if e.Status == pilotoStatusDraft {
			continue
		}
		unidade := e.Unidade
		if unidade == "" {
			unidade = e.ClientUser
		}
		if unidade == "" {
			unidade = "unidade nao informada"
		}
		out = append(out, map[string]any{
			"id": e.ID, "unidade": unidade, "status": e.Status,
			"created_at": e.CreatedAt, "recorded_at": e.RecordedAt,
			"agent_name": e.AgentName, "simulated": e.Simulated,
			"envio_status": e.EnvioStatus, "enviado_at": e.EnviadoAt,
			"has_ecgpack": e.Ecgpack != "",
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i]["created_at"].(string) > out[j]["created_at"].(string)
	})
	return out
}

func (s *pilotoServer) handleGestaoHistorico(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
	writeJSON(w, 200, map[string]any{
		"exames": s.gestaoHistorico(),
		"nota":   "Historico por unidade, sem nome nem CPF de paciente.",
	})
}

// ver o tracado de um exame do historico: so o medico, e so o
// tracado registrado (sem interpretar nem assinar laudo).
func (s *pilotoServer) handleGestaoExameVer(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/gestao/exames/"), "/"), "/")
	if len(parts) != 2 || parts[1] != "ver" {
		writeJSON(w, 404, map[string]string{"error": "endereco nao encontrado"})
		return
	}
	s.mu.Lock()
	exam := s.exams[parts[0]]
	s.mu.Unlock()
	if exam == nil || exam.Status == pilotoStatusDraft {
		writeJSON(w, 404, map[string]string{"error": "exame nao encontrado."})
		return
	}
	s.writeExamView(w, exam)
}

// perfis: o que cada um faz e em qual programa entra. A lista de
// contas (sem senha/hash) so para Suporte e Administracao.
func (s *pilotoServer) handleGestaoPerfis(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
	perfis := []map[string]any{
		{"perfil": pilotoRoleClient, "nome": "Unidade (enfermeiro)",
			"programa": "Programa da Unidade",
			"faz":      "Entra com nome da unidade e senha da unidade, cadastra o paciente, registra o tracado de 10 s no aparelho e envia o exame."},
		{"perfil": pilotoRoleSuporte, "nome": "Suporte",
			"programa": "Programa de Gestao",
			"faz":      "Painel, alertas, historico por unidade, contas/perfis, atualizacao em massa preparada, acesso remoto as unidades (senha nao supervisionada ou aprovacao, tudo registrado) e relatorios."},
		{"perfil": pilotoRoleMedico, "nome": "Medico",
			"programa": "Programa de Gestao",
			"faz":      "Painel e historico por unidade, com o tracado do exame para ver. Laudo continua na plataforma da empresa."},
		{"perfil": pilotoRoleDiretoria, "nome": "Administracao",
			"programa": "Programa de Gestao",
			"faz":      "Painel, alertas, historico por unidade, contas/perfis e relatorios (exames e acessos remotos, com CSV), sem dado de paciente."},
	}
	contas := []map[string]any{}
	if sess.Role == pilotoRoleSuporte || sess.Role == pilotoRoleDiretoria {
		s.mu.Lock()
		for _, u := range s.users {
			contas = append(contas, map[string]any{
				"username": u.Username, "role": u.Role, "unidade": u.Unidade,
			})
		}
		s.mu.Unlock()
		sort.Slice(contas, func(i, j int) bool {
			return contas[i]["username"].(string) < contas[j]["username"].(string)
		})
	}
	writeJSON(w, 200, map[string]any{"perfis": perfis, "contas": contas})
}
