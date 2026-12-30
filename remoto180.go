package main

// v0.18.0: acesso remoto integrado na Gestao (para ver como fica)
// e relatorios da Administracao.
//
// A conversa/projeto do motor de acesso remoto continua separada.
// Aqui fica a integracao na tela da Gestao:
//   - Suporte ve as unidades cadastradas para acesso remoto, com
//     endereco de acesso e modo de entrada de cada uma:
//       * aprovacao: a unidade aprova na tela dela antes de abrir;
//       * nao_supervisionado: entra com a senha nao supervisionada
//         da unidade (guardada so com hash, nunca mostrada).
//   - Toda tentativa vira registro (quem do suporte, unidade,
//     modo, motivo, hora, resultado) — sem dado de paciente e sem
//     senha no registro/log.
//   - Administracao ve Relatorios: exames por unidade/dia/mes,
//     situacao, envio e o registro de acessos remotos, com
//     exportacao CSV. Medico nao ve acesso remoto nem relatorios.
//
// Limite honesto desta integracao: autorizar aqui registra e
// libera a sessao; a tela da unidade em si e aberta pelo motor
// de acesso remoto do projeto separado, que ainda nao esta
// ligado neste programa. Nenhuma sessao e marcada como "tela
// aberta" sem esse motor.

import (
	"crypto/subtle"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	remotoModoAprovacao         = "aprovacao"
	remotoModoNaoSupervisionado = "nao_supervisionado"

	remotoStatusAguardando = "aguardando_aprovacao"
	remotoStatusAutorizada = "autorizada"
	remotoStatusRecusada   = "recusada"
	remotoStatusEncerrada  = "encerrada"
	remotoStatusExpirada   = "expirada"

	// pedido de aprovacao vale por 5 minutos; sessao autorizada,
	// por 2 horas, se o suporte nao encerrar antes.
	remotoAprovacaoTTL = 5 * time.Minute
	remotoSessaoTTL    = 2 * time.Hour
)

// unidade cadastrada para acesso remoto. A senha nao
// supervisionada fica so com hash salgado.
type remotoUnidade struct {
	Unidade  string `json:"unidade"`
	Endereco string `json:"endereco"`            // endereco de acesso da unidade
	IDRemoto string `json:"id_remoto,omitempty"` // ID RustDesk (area de trabalho inteira)
	Modo     string `json:"modo"`                // aprovacao | nao_supervisionado
	Ativo    bool   `json:"ativo"`
	Salt     string `json:"salt,omitempty"`
	Hash     string `json:"hash,omitempty"`
}

// registro de uma tentativa/sessao de acesso remoto (auditoria).
type remotoSessao struct {
	ID         string `json:"id"`
	Unidade    string `json:"unidade"`
	Endereco   string `json:"endereco"`
	Suporte    string `json:"suporte"`
	Modo       string `json:"modo"`
	Motivo     string `json:"motivo,omitempty"`
	Status     string `json:"status"`
	Solicitada string `json:"solicitada_em"`
	Decidida   string `json:"decidida_em,omitempty"`
	Encerrada  string `json:"encerrada_em,omitempty"`
	Detalhe    string `json:"detalhe,omitempty"`
}

type remotoStore struct {
	mu       sync.Mutex
	dir      string
	Unidades map[string]*remotoUnidade `json:"unidades"`
	Sessoes  []*remotoSessao           `json:"sessoes"`
}

var remotoStores sync.Map // *pilotoServer -> *remotoStore

func (s *pilotoServer) remoto() *remotoStore {
	if v, ok := remotoStores.Load(s); ok {
		return v.(*remotoStore)
	}
	st := &remotoStore{dir: s.dir, Unidades: map[string]*remotoUnidade{}}
	if data, err := os.ReadFile(filepath.Join(s.dir, "acesso-remoto.json")); err == nil {
		_ = json.Unmarshal(data, st)
		if st.Unidades == nil {
			st.Unidades = map[string]*remotoUnidade{}
		}
	}
	if len(st.Unidades) == 0 {
		// demonstracao: unidade1 aprova na tela; unidade2 entra
		// com senha nao supervisionada de demonstracao (trocar em
		// producao, ver LEIAME-PILOTO). So o hash fica guardado.
		salt := pilotoRandomHex(16)
		st.Unidades["unidade1"] = &remotoUnidade{
			Unidade: "unidade1", Endereco: "unidade1.ecg.local",
			Modo: remotoModoAprovacao, Ativo: true}
		st.Unidades["unidade2"] = &remotoUnidade{
			Unidade: "unidade2", Endereco: "unidade2.ecg.local",
			Modo: remotoModoNaoSupervisionado, Ativo: true,
			Salt: salt, Hash: pilotoHashPassword(salt, "remoto123")}
		st.saveLocked()
	}
	actual, _ := remotoStores.LoadOrStore(s, st)
	return actual.(*remotoStore)
}

func (st *remotoStore) saveLocked() {
	data, _ := json.MarshalIndent(st, "", "  ")
	tmp := filepath.Join(st.dir, "acesso-remoto.json.tmp")
	if os.WriteFile(tmp, data, 0600) == nil {
		_ = os.Rename(tmp, filepath.Join(st.dir, "acesso-remoto.json"))
	}
}

// expira pedidos/sessoes velhos antes de mostrar ou decidir.
func (st *remotoStore) expirarLocked(now time.Time) {
	mudou := false
	for _, sess := range st.Sessoes {
		switch sess.Status {
		case remotoStatusAguardando:
			if t, err := time.Parse(time.RFC3339, sess.Solicitada); err == nil &&
				now.Sub(t) > remotoAprovacaoTTL {
				sess.Status = remotoStatusExpirada
				sess.Detalhe = "a unidade nao aprovou em 5 minutos"
				mudou = true
			}
		case remotoStatusAutorizada:
			base := sess.Decidida
			if base == "" {
				base = sess.Solicitada
			}
			if t, err := time.Parse(time.RFC3339, base); err == nil &&
				now.Sub(t) > remotoSessaoTTL {
				sess.Status = remotoStatusEncerrada
				sess.Encerrada = now.Format(time.RFC3339)
				sess.Detalhe = "encerrada automaticamente apos 2 horas"
				mudou = true
			}
		}
	}
	if mudou {
		st.saveLocked()
	}
}

func remotoUnidadePublica(u *remotoUnidade) map[string]any {
	return map[string]any{
		"unidade": u.Unidade, "endereco": u.Endereco, "modo": u.Modo,
		"ativo": u.Ativo, "senha_definida": u.Hash != "",
		"id_remoto": u.IDRemoto,
	}
}

func (st *remotoStore) listaUnidades() []map[string]any {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := []map[string]any{}
	for _, u := range st.Unidades {
		out = append(out, remotoUnidadePublica(u))
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i]["unidade"].(string) < out[j]["unidade"].(string)
	})
	return out
}

func (st *remotoStore) listaSessoes(limite int) []remotoSessao {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.expirarLocked(time.Now())
	out := []remotoSessao{}
	for i := len(st.Sessoes) - 1; i >= 0 && len(out) < limite; i-- {
		out = append(out, *st.Sessoes[i])
	}
	return out
}

// GET /api/gestao/remoto (Suporte): unidades + registro recente.
func (s *pilotoServer) handleGestaoRemoto(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
	st := s.remoto()
	unidades := st.listaUnidades()
	// v0.19.0: online/offline pelo servico em segundo plano
	presencas := s.presencasPorUnidade(time.Now())
	for _, u := range unidades {
		nome, _ := u["unidade"].(string)
		p, ok := presencas[nome]
		u["online"] = ok && p.Online
		u["servico_segundo_plano"] = ok && p.ServicoSegundoPlano
		u["iniciar_com_windows"] = ok && p.IniciarComSistema
		u["iniciar_conhecido"] = ok && p.IniciarConhecido
		u["tela_remota_disponivel"] = ok && p.TelaRemotaDisponivel
		u["aparelho_pronto"] = ok && p.AparelhoPronto
		u["simulado"] = ok && p.Simulado
		if ok {
			u["ultimo_sinal"] = p.UltimoSinal.Format(time.RFC3339)
			u["segundos_sem_sinal"] = p.SegundosSemSinal
			u["agente"] = p.Agente
		}
	}
	writeJSON(w, 200, map[string]any{
		"unidades": unidades,
		"sessoes":  st.listaSessoes(50),
		"nota":     remotoNota190,
	})
}

// POST /api/gestao/remoto/unidades (Suporte): cadastra/edita a
// unidade de acesso remoto. Senha vazia mantem a atual.
func (s *pilotoServer) handleGestaoRemotoUnidade(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	var req struct {
		Unidade  string `json:"unidade"`
		Endereco string `json:"endereco"`
		IDRemoto string `json:"id_remoto"`
		Modo     string `json:"modo"`
		Senha    string `json:"senha"`
		Ativo    *bool  `json:"ativo"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req)
	unidade := strings.ToLower(strings.TrimSpace(req.Unidade))
	if unidade == "" || strings.TrimSpace(req.Endereco) == "" {
		writeJSON(w, 400, map[string]string{"error": "informe a unidade e o endereco de acesso."})
		return
	}
	if req.Modo != remotoModoAprovacao && req.Modo != remotoModoNaoSupervisionado {
		writeJSON(w, 400, map[string]string{"error": "modo invalido: aprovacao ou nao_supervisionado."})
		return
	}
	st := s.remoto()
	st.mu.Lock()
	defer st.mu.Unlock()
	u := st.Unidades[unidade]
	if u == nil {
		u = &remotoUnidade{Unidade: unidade, Ativo: true}
		st.Unidades[unidade] = u
	}
	if req.Modo == remotoModoNaoSupervisionado && u.Hash == "" &&
		strings.TrimSpace(req.Senha) == "" {
		writeJSON(w, 400, map[string]string{"error": "defina a senha nao supervisionada desta unidade."})
		return
	}
	u.Endereco = strings.TrimSpace(req.Endereco)
	u.IDRemoto = strings.TrimSpace(req.IDRemoto)
	u.Modo = req.Modo
	if req.Ativo != nil {
		u.Ativo = *req.Ativo
	}
	if strings.TrimSpace(req.Senha) != "" {
		u.Salt = pilotoRandomHex(16)
		u.Hash = pilotoHashPassword(u.Salt, req.Senha)
	}
	st.saveLocked()
	pilotoLog("acesso remoto: unidade %s cadastrada pelo suporte %s (modo %s)", unidade, sess.Username, u.Modo)
	writeJSON(w, 200, map[string]any{"ok": true, "unidade": remotoUnidadePublica(u)})
}

// POST /api/gestao/remoto/solicitar (Suporte): pede o acesso.
// Modo aprovacao -> aguardando a unidade aprovar.
// Nao supervisionado -> confere a senha da unidade na hora.
func (s *pilotoServer) handleGestaoRemotoSolicitar(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	var req struct {
		Unidade string `json:"unidade"`
		Senha   string `json:"senha"`
		Motivo  string `json:"motivo"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req)
	unidade := strings.ToLower(strings.TrimSpace(req.Unidade))
	st := s.remoto()
	st.mu.Lock()
	defer st.mu.Unlock()
	st.expirarLocked(time.Now())
	u := st.Unidades[unidade]
	if u == nil || !u.Ativo {
		writeJSON(w, 404, map[string]string{"error": "unidade nao cadastrada ou desativada para acesso remoto."})
		return
	}
	now := time.Now().Format(time.RFC3339)
	registro := &remotoSessao{
		ID: pilotoRandomHex(8), Unidade: u.Unidade, Endereco: u.Endereco,
		Suporte: sess.Username, Modo: u.Modo,
		Motivo: strings.TrimSpace(req.Motivo), Solicitada: now,
	}
	if u.Modo == remotoModoNaoSupervisionado {
		ok := u.Hash != "" && subtle.ConstantTimeCompare(
			[]byte(pilotoHashPassword(u.Salt, req.Senha)), []byte(u.Hash)) == 1
		registro.Decidida = now
		if !ok {
			registro.Status = remotoStatusRecusada
			registro.Detalhe = "senha nao supervisionada incorreta"
			st.Sessoes = append(st.Sessoes, registro)
			st.saveLocked()
			pilotoLog("acesso remoto recusado: suporte %s, unidade %s (senha incorreta)", sess.Username, unidade)
			writeJSON(w, 403, map[string]any{
				"error":  "senha nao supervisionada incorreta. A tentativa ficou registrada.",
				"sessao": registro})
			return
		}
		registro.Status = remotoStatusAutorizada
		registro.Detalhe = "autorizada pela senha nao supervisionada da unidade"
	} else {
		registro.Status = remotoStatusAguardando
		registro.Detalhe = "aguardando aprovacao na tela da unidade (5 minutos)"
	}
	st.Sessoes = append(st.Sessoes, registro)
	st.saveLocked()
	pilotoLog("acesso remoto %s: suporte %s, unidade %s, modo %s", registro.Status, sess.Username, unidade, u.Modo)
	writeJSON(w, 200, map[string]any{"ok": true, "sessao": registro, "nota": remotoNota190})
}

// POST /api/gestao/remoto/sessoes/{id}/encerrar (Suporte)
func (s *pilotoServer) handleGestaoRemotoEncerrar(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/gestao/remoto/sessoes/"), "/"), "/")
	if len(parts) != 2 || parts[1] != "encerrar" {
		writeJSON(w, 404, map[string]string{"error": "endereco nao encontrado"})
		return
	}
	st := s.remoto()
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, registro := range st.Sessoes {
		if registro.ID != parts[0] {
			continue
		}
		if registro.Status == remotoStatusAutorizada ||
			registro.Status == remotoStatusAguardando {
			registro.Status = remotoStatusEncerrada
			registro.Encerrada = time.Now().Format(time.RFC3339)
			registro.Detalhe = "encerrada pelo suporte " + sess.Username
			st.saveLocked()
		}
		writeJSON(w, 200, map[string]any{"ok": true, "sessao": registro})
		return
	}
	writeJSON(w, 404, map[string]string{"error": "sessao nao encontrada."})
}

// Lado da unidade: ver pedidos pendentes e aprovar/recusar.
// GET  /api/cliente/remoto            (unidade logada)
// POST /api/cliente/remoto/decidir    {id, aprovar}
func (s *pilotoServer) handleClienteRemoto(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
	st := s.remoto()
	st.mu.Lock()
	defer st.mu.Unlock()
	st.expirarLocked(time.Now())
	pendentes := []remotoSessao{}
	for _, registro := range st.Sessoes {
		if registro.Unidade == sess.Username &&
			registro.Status == remotoStatusAguardando {
			pendentes = append(pendentes, *registro)
		}
	}
	writeJSON(w, 200, map[string]any{"pendentes": pendentes})
}

func (s *pilotoServer) handleClienteRemotoDecidir(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	var req struct {
		ID      string `json:"id"`
		Aprovar bool   `json:"aprovar"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req)
	st := s.remoto()
	st.mu.Lock()
	defer st.mu.Unlock()
	st.expirarLocked(time.Now())
	for _, registro := range st.Sessoes {
		if registro.ID != req.ID || registro.Unidade != sess.Username {
			continue
		}
		if registro.Status != remotoStatusAguardando {
			writeJSON(w, 409, map[string]string{"error": "este pedido ja foi decidido ou expirou."})
			return
		}
		registro.Decidida = time.Now().Format(time.RFC3339)
		if req.Aprovar {
			registro.Status = remotoStatusAutorizada
			registro.Detalhe = "aprovada na tela da unidade"
		} else {
			registro.Status = remotoStatusRecusada
			registro.Detalhe = "recusada na tela da unidade"
		}
		st.saveLocked()
		pilotoLog("acesso remoto %s pela unidade %s (suporte %s)", registro.Status, sess.Username, registro.Suporte)
		writeJSON(w, 200, map[string]any{"ok": true, "sessao": registro})
		return
	}
	writeJSON(w, 404, map[string]string{"error": "pedido nao encontrado para esta unidade."})
}

// ---------- relatorios da Administracao ----------

// relatorio completo, sem dado de paciente: exames por
// unidade/dia/mes, situacao, envio, alertas e acessos remotos.
func (s *pilotoServer) relatorioGestao() map[string]any {
	s.mu.Lock()
	porUnidade := map[string]int{}
	porDia := map[string]int{}
	porMes := map[string]int{}
	porStatus := map[string]int{}
	porEnvio := map[string]int{}
	total := 0
	for _, e := range s.exams {
		if e.Status == pilotoStatusDraft {
			continue
		}
		total++
		unidade := e.Unidade
		if unidade == "" {
			unidade = e.ClientUser
		}
		if unidade == "" {
			unidade = "unidade nao informada"
		}
		porUnidade[unidade]++
		dia := e.CreatedAt
		if len(dia) > 10 {
			dia = dia[:10]
		}
		porDia[dia]++
		mes := dia
		if len(mes) > 7 {
			mes = mes[:7]
		}
		porMes[mes]++
		porStatus[e.Status]++
		envio := e.EnvioStatus
		if envio == "" {
			envio = "sem envio"
		}
		porEnvio[envio]++
	}
	s.mu.Unlock()

	st := s.remoto()
	st.mu.Lock()
	st.expirarLocked(time.Now())
	remotoPorUnidade := map[string]int{}
	remotoPorSuporte := map[string]int{}
	remotoPorStatus := map[string]int{}
	remotoPorModo := map[string]int{}
	for _, registro := range st.Sessoes {
		remotoPorUnidade[registro.Unidade]++
		remotoPorSuporte[registro.Suporte]++
		remotoPorStatus[registro.Status]++
		remotoPorModo[registro.Modo]++
	}
	totalRemoto := len(st.Sessoes)
	st.mu.Unlock()

	linhas := func(m map[string]int) []map[string]any {
		out := []map[string]any{}
		for k, n := range m {
			out = append(out, map[string]any{"chave": k, "total": n})
		}
		sort.Slice(out, func(i, j int) bool {
			if out[i]["total"].(int) != out[j]["total"].(int) {
				return out[i]["total"].(int) > out[j]["total"].(int)
			}
			return out[i]["chave"].(string) < out[j]["chave"].(string)
		})
		return out
	}
	return map[string]any{
		"gerado_em":          time.Now().Format(time.RFC3339),
		"exames_total":       total,
		"exames_por_unidade": linhas(porUnidade),
		"exames_por_dia":     linhas(porDia),
		"exames_por_mes":     linhas(porMes),
		"exames_por_status":  linhas(porStatus),
		"exames_por_envio":   linhas(porEnvio),
		"remoto_total":       totalRemoto,
		"remoto_por_unidade": linhas(remotoPorUnidade),
		"remoto_por_suporte": linhas(remotoPorSuporte),
		"remoto_por_status":  linhas(remotoPorStatus),
		"remoto_por_modo":    linhas(remotoPorModo),
		"alertas_offline":    len(s.alertasOffline(time.Now())),
		"nota":               "Relatorio da Administracao sem nome nem CPF de paciente. Acesso remoto: registro de quem acessou, unidade, modo e resultado.",
	}
}

// GET /api/gestao/relatorios           (Administracao e Suporte)
// GET /api/gestao/relatorios?formato=csv
func (s *pilotoServer) handleGestaoRelatorios(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
	rel := s.relatorioGestao()
	if r.URL.Query().Get("formato") != "csv" {
		writeJSON(w, 200, rel)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=relatorio-ecg-gestao.csv")
	_, _ = w.Write([]byte("\xef\xbb\xbf")) // BOM p/ Excel abrir com acento
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	_ = cw.Write([]string{"relatorio", "chave", "total"})
	for _, secao := range []string{
		"exames_por_unidade", "exames_por_dia", "exames_por_mes",
		"exames_por_status", "exames_por_envio",
		"remoto_por_unidade", "remoto_por_suporte",
		"remoto_por_status", "remoto_por_modo",
	} {
		for _, linha := range rel[secao].([]map[string]any) {
			_ = cw.Write([]string{secao, fmt.Sprint(linha["chave"]),
				fmt.Sprint(linha["total"])})
		}
	}
	_ = cw.Write([]string{"resumo", "exames_total", fmt.Sprint(rel["exames_total"])})
	_ = cw.Write([]string{"resumo", "acessos_remotos_total", fmt.Sprint(rel["remoto_total"])})
	_ = cw.Write([]string{"resumo", "alertas_offline", fmt.Sprint(rel["alertas_offline"])})
	cw.Flush()
}
