package main

// Ponte site publico <-> servico local.
//
// O cliente abre o navegador, loga no site (demonstracao ou website
// da empresa) e a pagina desse site conversa direto com este
// servico, que roda sempre ligado em segundo plano no computador
// do aparelho, em 127.0.0.1. E o servico quem detecta, calibra e
// captura do aparelho; a pagina so mostra e comanda.
//
// Seguranca: CORS restrito a origens permitidas (demonstracao e
// origens configuradas em ECG_PILOTO_ORIGENS), Private Network
// Access no preflight, token de sessao da ponte emitido so para
// origem permitida (ou token fixo ECG_PILOTO_PONTE_TOKEN, se
// configurado na instalacao). Sem aparelho: travado, sem tracado
// sintetico. Logs sem dado de paciente/CPF/senha/token.

import (
	"crypto/subtle"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const pilotoPonteSessionTTL = 30 * time.Minute

// origens padrao: site de demonstracao e o proprio servico local.
// O website da empresa entra por ECG_PILOTO_ORIGENS (separadas por
// virgula), ex.: ECG_PILOTO_ORIGENS=https://exames.empresa.com.br
func pilotoPonteOrigens() []string {
	out := []string{"https://muse.ai"}
	for _, o := range strings.Split(os.Getenv("ECG_PILOTO_ORIGENS"), ",") {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); o != "" {
			out = append(out, o)
		}
	}
	return out
}

func pilotoPonteOrigemPermitida(origin string) bool {
	if origin == "" {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return false
	}
	// o proprio servico local (site aberto pelo icone/atalho)
	if u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" {
		return true
	}
	for _, o := range pilotoPonteOrigens() {
		if strings.EqualFold(origin, o) {
			return true
		}
	}
	return false
}

// cabecalhos CORS + Private Network Access; devolve false se a
// origem nao for permitida (resposta 403 ja escrita).
func pilotoPonteCORS(w http.ResponseWriter, r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true // chamada local sem navegador (teste/suporte)
	}
	if !pilotoPonteOrigemPermitida(origin) {
		writeJSON(w, 403, map[string]string{"error": "origem nao permitida para falar com o servico local."})
		return false
	}
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", origin)
	h.Set("Vary", "Origin, Access-Control-Request-Private-Network")
	h.Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	h.Set("Access-Control-Allow-Headers", "Content-Type, X-Ponte-Token, X-Piloto")
	h.Set("Access-Control-Max-Age", "600")
	// site publico (https) chamando 127.0.0.1: o navegador pede
	// permissao de rede local e exige este cabecalho no preflight
	if strings.EqualFold(r.Header.Get("Access-Control-Request-Private-Network"), "true") {
		h.Set("Access-Control-Allow-Private-Network", "true")
	}
	return true
}

func (s *pilotoServer) ponteTokenValido(r *http.Request) bool {
	got := r.Header.Get("X-Ponte-Token")
	if got == "" {
		return false
	}
	if fixo := strings.TrimSpace(os.Getenv("ECG_PILOTO_PONTE_TOKEN")); fixo != "" {
		return subtle.ConstantTimeCompare([]byte(got), []byte(fixo)) == 1
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	exp, ok := s.ponteSessions[pilotoHashToken(got)]
	return ok && time.Now().Before(exp)
}

// middleware da ponte: CORS/PNA + token (exceto emitir sessao e
// status de deteccao, que nao expoe dado de paciente).
func (s *pilotoServer) ponte(next http.HandlerFunc, exigeToken bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !pilotoPonteCORS(w, r) {
			return
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if exigeToken && r.Header.Get("Origin") != "" && !s.ponteTokenValido(r) {
			writeJSON(w, 401, map[string]string{"error": "sessao da ponte expirada ou ausente. Recarregue a pagina do site."})
			return
		}
		next(w, r)
	}
}

// POST /api/ponte/sessao -> token curto para a pagina do site
// (so origem permitida; com token fixo configurado, devolve
// instrucao de usar o token da instalacao, sem revelar valor).
func (s *pilotoServer) handlePonteSessao(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	if strings.TrimSpace(os.Getenv("ECG_PILOTO_PONTE_TOKEN")) != "" {
		writeJSON(w, 200, map[string]any{"ok": true, "token_fixo": true})
		return
	}
	token := pilotoRandomHex(24)
	s.mu.Lock()
	if s.ponteSessions == nil {
		s.ponteSessions = map[string]time.Time{}
	}
	now := time.Now()
	for k, exp := range s.ponteSessions {
		if now.After(exp) {
			delete(s.ponteSessions, k)
		}
	}
	s.ponteSessions[pilotoHashToken(token)] = now.Add(pilotoPonteSessionTTL)
	s.mu.Unlock()
	writeJSON(w, 200, map[string]any{"ok": true, "token": token,
		"expira_em_segundos": int(pilotoPonteSessionTTL.Seconds())})
}

// GET /api/ponte/status -> servico presente + estado do aparelho
func (s *pilotoServer) handlePonteStatus(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	agent := s.agentOnlineLocked()
	ready, lockReason := pilotoAgentReady(agent)
	out := map[string]any{"ok": true, "servico": "ecg-piloto", "ponte": 1,
		"aparelho_online": agent != nil, "pronto": ready, "motivo_trava": lockReason}
	if agent != nil {
		out["aparelho"] = agent.Name
		out["simulado"] = agent.Simulated
		out["status"] = agent.Status
	}
	s.mu.Unlock()
	writeJSON(w, 200, out)
}

// POST /api/ponte/conectar -> site logou: comeca a detectar/calibrar
func (s *pilotoServer) handlePonteConectar(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	if s.onClientLogin != nil {
		go s.onClientLogin()
	}
	s.handlePonteStatus(w, r)
}

func (s *pilotoServer) ponteSessaoCliente() *pilotoSession {
	return &pilotoSession{Username: "unidade1", Role: pilotoRoleClient,
		Expires: time.Now().Add(pilotoPonteSessionTTL)}
}
