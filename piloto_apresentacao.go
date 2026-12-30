package main

// Preparacao para demonstracao com aparelho real + simulador de
// paciente SKX-2000C: roteiro curto (APRESENTACAO.txt, dentro do
// pacote e baixavel pelo Suporte) e conferencia pre-demonstracao
// na area de Suporte, sem precisar logar.
//
// A conferencia so enumera o que esta conectado (portas FTDI e
// USB Micromed) e le o estado do agente, se ele ja comecou: nao
// abre o aparelho nem envia comando nenhum, para nao perturbar a
// captura nem a descarga do Dynamis. Cada caso diz o que fazer:
// aparelho pronto/detectado, nenhum aparelho (exame travado, sem
// tracado sintetico: demonstracao real), aparelho presente mas
// sem responder (programa do fabricante segurando) e falta de
// permissao no Linux. Simulador interno so com a flag explicita
// de desenvolvimento --simulador, nunca automatico.

import (
	_ "embed"
	"net/http"
	"runtime"
	"strconv"
	"strings"
)

//go:embed APRESENTACAO.txt
var pilotoApresentacaoTxt []byte

type pilotoConferenciaItem struct {
	ID      string `json:"id"`
	Titulo  string `json:"titulo"`
	Estado  string `json:"estado"` // ok, aguardando, aviso, erro
	Detalhe string `json:"detalhe"`
	Acao    string `json:"acao,omitempty"`
}

// o que a enumeracao ve neste computador, sem abrir aparelho
type pilotoPresenca struct {
	PortasFTDI    []string // COMx ou /dev/ttyUSBx (Dynamis/v5)
	WinCardioV6   bool
	WinCardioRev2 bool
	SemPermissao  bool // sondagem anterior barrou na permissao
	SistemaOperac string
}

func (p pilotoPresenca) algumAparelho() bool {
	return len(p.PortasFTDI) > 0 || p.WinCardioV6 || p.WinCardioRev2
}

func (p pilotoPresenca) descricao() string {
	partes := []string{}
	if len(p.PortasFTDI) > 0 {
		partes = append(partes, "porta do Dynamis/WinCardio v5 ("+
			strings.Join(p.PortasFTDI, ", ")+")")
	}
	if p.WinCardioV6 {
		partes = append(partes, "WinCardio v6 no USB")
	}
	if p.WinCardioRev2 {
		partes = append(partes, "WinCardio Rev 2 no USB")
	}
	return strings.Join(partes, " e ")
}

func pilotoEnumerarPresenca() pilotoPresenca {
	p := pilotoPresenca{SistemaOperac: runtime.GOOS,
		SemPermissao: probePermissionDenied.Load()}
	if cands, err := listFTDIPortsFunc(); err == nil {
		for _, c := range cands {
			p.PortasFTDI = append(p.PortasFTDI, c.Port)
		}
	}
	p.WinCardioV6 = len(v6PresentPaths()) > 0
	p.WinCardioRev2 = len(rev2PresentPaths()) > 0
	return p
}

// classifica a conferencia a partir do agente (se ja comecou) e da
// presenca enumerada. Funcao pura para teste: sem aparelho, sem
// rede, sem dado de paciente.
func pilotoConferencia(agent *pilotoAgent, presenca pilotoPresenca) []pilotoConferenciaItem {
	itens := []pilotoConferenciaItem{}

	// 1) aparelho detectado ou nao
	if agent != nil && !agent.Simulated {
		st := agent.Status
		state, _ := st["state"].(string)
		name, _ := st["device_name"].(string)
		if name == "" {
			name = "Aparelho"
		}
		msg, _ := st["message"].(string)
		ready, _ := pilotoAgentReady(agent)
		switch {
		case ready:
			itens = append(itens, pilotoConferenciaItem{
				ID: "aparelho", Titulo: "Aparelho detectado e pronto", Estado: "ok",
				Detalhe: name + " conectado, calibracao e preparacao terminadas. Pode cadastrar o paciente de teste e registrar."})
		case state == dynStateRunning || state == dynStateConnecting:
			itens = append(itens, pilotoConferenciaItem{
				ID: "aparelho", Titulo: "Aparelho detectado, preparando", Estado: "aguardando",
				Detalhe: name + " conectado. Espere o aviso de calibracao/preparacao terminar: o exame so libera em \"Aparelho pronto para o exame\"."})
		case strings.Contains(msg, "sem permissao"):
			itens = append(itens, pilotoConferenciaItem{
				ID: "aparelho", Titulo: "Aparelho conectado, sem permissao", Estado: "erro",
				Detalhe: "O aparelho esta neste computador, mas o sistema nao deixa o programa acessar ele.",
				Acao:    "No Linux, baixe \"Drivers para Linux\" aqui no Suporte, instale a regra de permissao uma vez, desconecte e conecte o aparelho de novo."})
		case state == dynStateError && strings.HasPrefix(msg, "nenhum aparelho encontrado"):
			itens = append(itens, pilotoConferenciaItem{
				ID: "aparelho", Titulo: "Nenhum aparelho encontrado: exame travado", Estado: "erro",
				Detalhe: "Nenhum aparelho foi conectado/identificado neste computador. Cadastro e registro ficam travados, sem tracado sintetico, e o sistema faz nova tentativa automatica.",
				Acao:    "Confira: aparelho conectado no USB e ligado, cabos no simulador de paciente, programa do fabricante fechado e drivers instalados (botao Suporte)."})
		case state == dynStateError:
			onde := presenca.descricao()
			if onde == "" {
				onde = "porta/USB do aparelho"
			}
			itens = append(itens, pilotoConferenciaItem{
				ID: "aparelho", Titulo: "Aparelho presente, mas nao responde", Estado: "erro",
				Detalhe: "Algo esta conectado (" + onde + "), mas nao respondeu a identificacao. Quase sempre e o programa do fabricante aberto segurando o aparelho. O exame fica travado e o sistema continua tentando, sem tracado sintetico.",
				Acao:    "Feche o programa do fabricante (WinCardio ou Dynamis), confira o cabo USB e aguarde a nova tentativa automatica."})
		default:
			itens = append(itens, pilotoConferenciaItem{
				ID: "aparelho", Titulo: "Detectando aparelho", Estado: "aguardando",
				Detalhe: "Procurando o Dynamis, o WinCardio v5, o WinCardio v6 ou o WinCardio Rev 2 neste computador."})
		}
		return append(itens, pilotoConferenciaSimuladorItem())
	}

	if agent != nil && agent.Simulated {
		itens = append(itens, pilotoConferenciaItem{
			ID: "aparelho", Titulo: "Simulador interno de desenvolvimento ligado", Estado: "aviso",
			Detalhe: "Este modo so existe com a flag explicita --simulador, para desenvolvimento/teste. Na demonstracao real ele nao entra sozinho: sem aparelho, o exame fica travado.",
			Acao:    "Para demonstrar com aparelho de verdade: feche o programa, conecte o aparelho no USB, feche o programa do fabricante e abra o programa sem a flag --simulador."})
		return append(itens, pilotoConferenciaSimuladorItem())
	}

	// agente ainda nao comecou (antes do login do cliente): vale a
	// enumeracao, sem abrir o aparelho
	switch {
	case presenca.SemPermissao && presenca.algumAparelho():
		itens = append(itens, pilotoConferenciaItem{
			ID: "aparelho", Titulo: "Aparelho conectado, sem permissao", Estado: "erro",
			Detalhe: "Foi visto " + presenca.descricao() + ", mas o acesso foi barrado por permissao.",
			Acao:    "No Linux, baixe \"Drivers para Linux\" aqui no Suporte, instale a regra de permissao uma vez, desconecte e conecte o aparelho de novo."})
	case presenca.algumAparelho():
		itens = append(itens, pilotoConferenciaItem{
			ID: "aparelho", Titulo: "Aparelho visto neste computador", Estado: "ok",
			Detalhe: "Foi visto " + presenca.descricao() + ". A identificacao, a calibracao e a preparacao comecam assim que o cliente logar; o exame so libera em \"Aparelho pronto para o exame\".",
			Acao:    "Antes de logar, feche o programa do fabricante (WinCardio ou Dynamis): com ele aberto, ele segura o aparelho e a conexao nao estabelece."})
	default:
		itens = append(itens, pilotoConferenciaItem{
			ID: "aparelho", Titulo: "Nenhum aparelho visto: exame travado", Estado: "erro",
			Detalhe: "Nao foi visto Dynamis, WinCardio v5, WinCardio v6 nem WinCardio Rev 2 neste computador. Sem aparelho, cadastro e registro ficam travados, sem tracado sintetico: a demonstracao e com aparelho real.",
			Acao:    "Conecte o aparelho no USB, feche o programa do fabricante (WinCardio ou Dynamis), confira os drivers no Suporte e aperte \"Conferir aparelho agora\" de novo. Ao logar, o sistema tenta detectar de novo automaticamente."})
	}
	return append(itens, pilotoConferenciaSimuladorItem())
}

func pilotoConferenciaSimuladorItem() pilotoConferenciaItem {
	return pilotoConferenciaItem{
		ID: "simulador", Titulo: "Simulador de paciente SKX-2000C", Estado: "aguardando",
		Detalhe: "Para a demonstracao: forma de onda 1, visor \"1 060\" (ECG normal, 60 bpm), cabos do aparelho ligados no simulador, incluindo o eletrodo de referencia/perna direita bem encaixado.",
		Acao:    "A forma 2, visor \"2 075\" com amplitude 100 (1 mV), e so para a conferencia de calibracao do Dynamis, sem mexer no simulador entre o nosso programa e o do fabricante."}
}

func (s *pilotoServer) handleConferencia(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	s.mu.Lock()
	agent := s.agentOnlineLocked()
	s.mu.Unlock()
	itens := pilotoConferencia(agent, pilotoEnumerarPresenca())
	writeJSON(w, 200, map[string]any{"itens": itens})
}

func (s *pilotoServer) handleApresentacao(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "metodo nao permitido", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename=\"APRESENTACAO.txt\"")
	w.Header().Set("Content-Length", strconv.Itoa(len(pilotoApresentacaoTxt)))
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodGet {
		_, _ = w.Write(pilotoApresentacaoTxt)
	}
}
