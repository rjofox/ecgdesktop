package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// roteiro da demonstracao dentro do pacote e baixavel pelo
// Suporte sem logar, com a ordem exata e o ajuste do SKX-2000C
func TestPilotoApresentacaoRoteiro(t *testing.T) {
	server, err := newPilotoServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(server.handler())
	defer ts.Close()

	code, header, data := suporteBaixar(t, ts.URL+"/suporte/apresentacao.txt")
	if code != 200 {
		t.Fatalf("roteiro sem login: %d", code)
	}
	if !strings.Contains(header.Get("Content-Disposition"), "APRESENTACAO.txt") {
		t.Errorf("cabecalho do roteiro: %v", header)
	}
	original, err := os.ReadFile("APRESENTACAO.txt")
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != string(original) {
		t.Error("roteiro servido difere do APRESENTACAO.txt do pacote")
	}
	roteiro := string(data)
	for _, trecho := range []string{
		"Feche o programa do fabricante",
		"1 060", "60 bpm",
		"2 075", "amplitude 100 (1 mV)",
		"SEM mexer no simulador",
		"unidade unidade1", "senha unidade123",
		"Aparelho pronto para o exame",
		"paciente de teste",
		"aguardando laudo na",
		"Exames enviados",
		"COMO ABRIR O SITE",
		"icone perto do relogio",
		"Abrir site ECG",
		"Reiniciar conexao",
		"sempre",
		"sem opcao de desligar/sair",
		"feche o navegador",
		"exame\n  fica travado, sem tracado sintetico",
	} {
		if !strings.Contains(roteiro, trecho) {
			t.Errorf("roteiro sem %q", trecho)
		}
	}
	// ordem exata: fechar fabricante -> conectar -> abrir -> logar
	// cliente -> esperar calibracao -> cadastrar -> gravar e enviar
	// -> conferir em Exames enviados
	ordem := []string{
		"Feche o programa do fabricante",
		"Conecte o aparelho no USB",
		"Abra o site voce mesmo",
		"Entre como unidade",
		"Espere o aviso destacado",
		"Cadastre um paciente de teste",
		"Registrar tracado (10 s) e enviar",
		"Exames enviados",
	}
	ultimo := -1
	for _, trecho := range ordem {
		i := strings.Index(roteiro, trecho)
		if i < 0 {
			t.Fatalf("roteiro sem passo %q", trecho)
		}
		if i < ultimo {
			t.Errorf("passo %q fora de ordem no roteiro", trecho)
		}
		ultimo = i
	}

	// tela de Suporte com a conferencia e o roteiro, sem poluir o login
	code, _, pagina := suporteBaixar(t, ts.URL+"/")
	if code != 200 {
		t.Fatalf("pagina inicial: %d", code)
	}
	html := string(pagina)
	for _, trecho := range []string{
		"Demonstração com aparelho e simulador",
		"Conferir aparelho agora",
		`href="/suporte/apresentacao.txt"`,
		"1 060",
		"/api/conferencia",
	} {
		if !strings.Contains(html, trecho) {
			t.Errorf("suporte sem %q", trecho)
		}
	}
}

// conferencia pre-demonstracao: cada caso diz o que fazer, sem
// abrir o aparelho e sem dado de paciente
func TestPilotoConferenciaCasos(t *testing.T) {
	agente := func(simulated bool, status map[string]any) *pilotoAgent {
		return &pilotoAgent{Name: "aparelho deste computador",
			Simulated: simulated, Status: status, LastSeen: time.Now()}
	}
	casos := []struct {
		nome     string
		agent    *pilotoAgent
		presenca pilotoPresenca
		estado   string
		trechos  []string
	}{
		{"pronto", agente(false, map[string]any{
			"state": dynStateRunning, "ready": true,
			"device_name": "WinCardio v6"}),
			pilotoPresenca{WinCardioV6: true}, "ok",
			[]string{"pronto", "calibracao"}},
		{"calibrando", agente(false, map[string]any{
			"state": dynStateConnecting, "phase": "calibrando",
			"device_name": "WinCardio v6"}),
			pilotoPresenca{WinCardioV6: true}, "aguardando",
			[]string{"preparando", "Aparelho pronto"}},
		{"fabricante segurando", agente(false, map[string]any{
			"state":   dynStateError,
			"message": "nenhum aparelho identificado (COM9). Confira: programa original fechado."}),
			pilotoPresenca{PortasFTDI: []string{"COM9"}}, "erro",
			[]string{"nao responde", "programa do fabricante", "travado", "sem tracado sintetico"}},
		{"sem permissao agente", agente(false, map[string]any{
			"state":   dynStateError,
			"message": "aparelho conectado, mas sem permissao para acessar ele neste computador."}),
			pilotoPresenca{PortasFTDI: []string{"/dev/ttyUSB0"}}, "erro",
			[]string{"sem permissao", "Drivers para Linux", "regra de permissao"}},
		{"simulador so com flag de desenvolvimento", agente(true, map[string]any{}),
			pilotoPresenca{}, "aviso",
			[]string{"desenvolvimento", "--simulador", "nao entra sozinho", "exame fica travado"}},
		{"nenhum aparelho encontrado pelo agente", agente(false, map[string]any{
			"state":   dynStateError,
			"message": "nenhum aparelho encontrado para detectar. Confira: aparelho conectado no USB e programa original fechado."}),
			pilotoPresenca{}, "erro",
			[]string{"exame travado", "sem tracado sintetico", "nova tentativa automatica", "drivers"}},
		{"antes do login, aparelho visto", nil,
			pilotoPresenca{WinCardioRev2: true}, "ok",
			[]string{"visto", "Rev 2", "feche o programa do fabricante"}},
		{"antes do login, sem permissao", nil,
			pilotoPresenca{PortasFTDI: []string{"/dev/ttyUSB0"}, SemPermissao: true}, "erro",
			[]string{"sem permissao", "Drivers para Linux"}},
		{"antes do login, nenhum aparelho", nil,
			pilotoPresenca{}, "erro",
			[]string{"Nenhum aparelho visto", "exame travado", "sem tracado sintetico", "Conferir aparelho agora"}},
	}
	for _, tc := range casos {
		itens := pilotoConferencia(tc.agent, tc.presenca)
		if len(itens) != 2 {
			t.Fatalf("%s: %d itens, quer aparelho + simulador", tc.nome, len(itens))
		}
		primeiro := itens[0]
		if primeiro.Estado != tc.estado {
			t.Errorf("%s: estado %q, quer %q (%+v)", tc.nome, primeiro.Estado, tc.estado, primeiro)
		}
		texto := primeiro.Titulo + " " + primeiro.Detalhe + " " + primeiro.Acao
		for _, trecho := range tc.trechos {
			if !strings.Contains(texto, trecho) {
				t.Errorf("%s: conferencia sem %q em %q", tc.nome, trecho, texto)
			}
		}
		// item do simulador SKX-2000C sempre presente
		sim := itens[1]
		if sim.ID != "simulador" ||
			!strings.Contains(sim.Detalhe, "1 060") ||
			!strings.Contains(sim.Acao, "2 075") {
			t.Errorf("%s: item do simulador errado: %+v", tc.nome, sim)
		}
	}
}

// endpoint da conferencia sem login, so presenca/estado
func TestPilotoConferenciaEndpointSemLogin(t *testing.T) {
	server, err := newPilotoServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(server.handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/conferencia") // sem cookie
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		t.Fatalf("conferencia sem login: %d (%s)", resp.StatusCode, data)
	}
	for _, trecho := range []string{`"itens"`, `"simulador"`, "1 060"} {
		if !strings.Contains(string(data), trecho) {
			t.Errorf("resposta da conferencia sem %q: %s", trecho, data)
		}
	}
	resp2, err := http.Post(ts.URL+"/api/conferencia", "text/plain", nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp2.Body.Close()
	if resp2.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST na conferencia: %d, quer 405", resp2.StatusCode)
	}
}
