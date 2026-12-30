package main

// v0.19.0: suporte integrado na Gestao.
//
// - Unidade online/offline pelo servico em segundo plano: o
//   agente da unidade (o mesmo que liga o site ao aparelho e
//   inicia junto com o Windows/Linux, sem abrir navegador) manda
//   sinal de vida continuo; a Gestao mostra online/offline,
//   ultimo sinal, se inicia com o sistema e se a tela remota
//   esta disponivel na unidade.
// - Conectar vendo a area de trabalho inteira: com a sessao
//   autorizada (aprovacao na tela da unidade ou senha nao
//   supervisionada) e a unidade online, o botao Conectar abre o
//   RustDesk instalado no computador do suporte ja no ID remoto
//   cadastrado da unidade. Na unidade, o servico mantem o
//   RustDesk ativo em segundo plano (se instalado), para o
//   tecnico ver e controlar a area de trabalho inteira.
// - A senha nunca vai na URL nem no registro: se o RustDesk
//   pedir, o tecnico digita a senha da unidade ou a unidade
//   aprova na tela dela, conforme o modo.
// - Toda conexao de tela fica registrada (quem, unidade, hora).

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

// caminhoRustDesk localiza o RustDesk instalado neste computador
// (tela remota: area de trabalho inteira). Vazio = nao instalado.
func caminhoRustDesk() string {
	candidatos := []string{"rustdesk"}
	if runtime.GOOS == "windows" {
		candidatos = append(candidatos,
			`C:\Program Files\RustDesk\rustdesk.exe`,
			`C:\Program Files (x86)\RustDesk\rustdesk.exe`)
	}
	for _, cand := range candidatos {
		if p, err := exec.LookPath(cand); err == nil {
			return p
		}
		if _, err := os.Stat(cand); err == nil {
			return cand
		}
	}
	return ""
}

var manterTelaRemotaOnce sync.Once

// manterTelaRemotaAtiva: na unidade, se o RustDesk estiver
// instalado, mantem o servico dele ativo em segundo plano para
// o suporte conectar e ver a area de trabalho inteira sempre
// que a unidade estiver online. Instancia unica: abrir de novo
// nao duplica. Sem RustDesk, nao faz nada.
func manterTelaRemotaAtiva() {
	manterTelaRemotaOnce.Do(func() {
		go func() {
			for {
				if caminho := caminhoRustDesk(); caminho != "" {
					_ = exec.Command(caminho, "--service").Start()
				}
				time.Sleep(5 * time.Minute)
			}
		}()
	})
}

// presenca da unidade pelo servico em segundo plano (agente).
type presencaUnidade struct {
	Online               bool
	UltimoSinal          time.Time
	SegundosSemSinal     int64
	Agente               string
	ServicoSegundoPlano  bool
	IniciarComSistema    bool
	IniciarConhecido     bool
	TelaRemotaDisponivel bool
	AparelhoPronto       bool
	Simulado             bool
}

// presencasPorUnidade casa cada agente pareado com a unidade
// cadastrada (nome da unidade informado pelo agente ou no
// status). Online = sinal de vida dentro da janela do agente.
func (s *pilotoServer) presencasPorUnidade(now time.Time) map[string]presencaUnidade {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]presencaUnidade{}
	for _, a := range s.agents {
		unidade := strings.ToLower(strings.TrimSpace(a.Unidade))
		if unidade == "" && a.Status != nil {
			if v, ok := a.Status["unit_name"].(string); ok {
				unidade = strings.ToLower(strings.TrimSpace(v))
			}
		}
		if unidade == "" || unidade == "unidade nao informada" {
			continue
		}
		p := presencaUnidade{
			Online:           now.Sub(a.LastSeen) <= pilotoAgentOnline,
			UltimoSinal:      a.LastSeen,
			SegundosSemSinal: int64(now.Sub(a.LastSeen).Seconds()),
			Agente:           a.Name,
			Simulado:         a.Simulated,
		}
		if p.SegundosSemSinal < 0 {
			p.SegundosSemSinal = 0
		}
		if a.Status != nil {
			p.ServicoSegundoPlano, _ = a.Status["servico_segundo_plano"].(bool)
			if v, ok := a.Status["iniciar_com_windows"].(bool); ok {
				p.IniciarComSistema = v
				p.IniciarConhecido = true
			}
			p.TelaRemotaDisponivel, _ = a.Status["tela_remota_disponivel"].(bool)
			p.AparelhoPronto, _ = a.Status["ready"].(bool)
		}
		if atual, ok := out[unidade]; !ok || p.UltimoSinal.After(atual.UltimoSinal) {
			out[unidade] = p
		}
	}
	return out
}

const remotoNota190 = "Unidade online/offline pelo servico em segundo plano (inicia junto com o Windows, sem abrir navegador). Conectar abre a area de trabalho inteira da unidade no RustDesk, depois da aprovacao na tela dela ou da senha nao supervisionada. Toda tentativa e conexao ficam registradas, sem dado de paciente."

// POST /api/gestao/remoto/conectar (Suporte): com sessao
// autorizada e unidade online, devolve o endereco para abrir a
// area de trabalho inteira no RustDesk do computador do suporte.
func (s *pilotoServer) handleGestaoRemotoConectar(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	var req struct {
		SessaoID string `json:"sessao_id"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req)
	st := s.remoto()
	st.mu.Lock()
	st.expirarLocked(time.Now())
	var registro *remotoSessao
	for _, x := range st.Sessoes {
		if x.ID == req.SessaoID {
			registro = x
		}
	}
	if registro == nil {
		st.mu.Unlock()
		writeJSON(w, 404, map[string]string{"error": "sessao nao encontrada."})
		return
	}
	if registro.Status != remotoStatusAutorizada {
		st.mu.Unlock()
		writeJSON(w, 409, map[string]string{"error": "sessao ainda nao autorizada: a unidade precisa aprovar na tela dela ou entrar com a senha nao supervisionada."})
		return
	}
	unidade := st.Unidades[registro.Unidade]
	idRemoto := ""
	if unidade != nil {
		idRemoto = strings.TrimSpace(unidade.IDRemoto)
	}
	if idRemoto == "" {
		st.mu.Unlock()
		writeJSON(w, 400, map[string]string{"error": "unidade sem ID remoto (RustDesk) cadastrado. Cadastre o ID da unidade para conectar na area de trabalho inteira."})
		return
	}
	presenca := s.presencasPorUnidade(time.Now())[registro.Unidade]
	if !presenca.Online {
		st.mu.Unlock()
		writeJSON(w, 409, map[string]string{"error": "unidade offline agora: o servico em segundo plano nao esta respondendo. Confira se o computador da unidade esta ligado e com internet/rede."})
		return
	}
	registro.Detalhe = "tela solicitada pelo suporte " + sess.Username +
		" (area de trabalho inteira via RustDesk)"
	st.saveLocked()
	unidadeNome := registro.Unidade
	st.mu.Unlock()
	pilotoLog("acesso remoto tela: suporte %s conectando na unidade %s (area de trabalho inteira)", sess.Username, unidadeNome)
	writeJSON(w, 200, map[string]any{
		"ok":        true,
		"unidade":   unidadeNome,
		"id_remoto": idRemoto,
		"url":       "rustdesk://connection/new/" + idRemoto,
		"nota":      "Abrindo a area de trabalho inteira da unidade no RustDesk. Se nao abrir, confira se o RustDesk esta instalado neste computador e digite o ID " + idRemoto + " nele.",
	})
}
