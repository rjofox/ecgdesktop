package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// v0.10.2: versao web igual ao executavel e Opcoes avancadas +
// Diagnostico dentro de Configuracao, fora da tela principal
// (executavel e web).
func TestPilotoWebIgualExecutavel102(t *testing.T) {
	if appVersion != "0.16.1" {
		t.Errorf("appVersion = %q, quer 0.16.1", appVersion)
	}
	data, err := os.ReadFile("piloto.html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	for _, want := range []string{
		"--bg:#0d5aa6", // fundo geral azul
		"Exame Eletrocardiograma — <span id=\"examState\">Parado</span>",
		"\"Em Execução\"", "\"Parado\"",
		"onclick=\"novoExame()\">Novo Exame</button>",
		"liveState!==\"rodando\"&&liveState!==\"conectando\"", // Novo Exame inicia se parado
		`id="filter_60hz" checked onchange="salvarFiltros()">Filtro 60Hz`,
		`id="filter_muscular" checked onchange="salvarFiltros()">Filtro Muscular`,
		"/api/cliente/filtros",
		"25 mm/s", "10 mm/mV", "grade 1/5 mm",
		"LIVE_ORDER", "traceLead", "i/LIVE_RATE*P.speed*pxPerMm", // rolando preenchendo
		`ctx.fillStyle="#073763"`, `ctx.strokeStyle="#fff"`, // fundo azul, tracado branco
		`ctx.fillStyle=saturated?"#aa0000":"#073763"`, // rotulo na grade / solto vermelho
		"ctx.globalAlpha=saturated?0.65:1",
		"openLeadZoom", "drawLeadZoom", "leadZoomCanvas", // derivacao ampliada com leitura
		"dynamisLooseRecovery", // cabo solto sem aviso grande
		"aviso so no rodape, ao lado da FC",
		"Tentando recuperar sem fechar a porta",
		"heartRateBox", "live-footer",
		// Configuracao com Opcoes avancadas e Diagnostico dentro
		`onclick="openConfig()">Configuração</button>`,
		`id="configOverlay"`, "Opções avançadas", "Diagnóstico",
		`onclick="showConfigTab('aparelho')">Aparelho</button>`,
		`onclick="showConfigTab('api')">API do site</button>`,
		`onclick="showConfigTab('avancadas')">Opções avançadas</button>`,
		`onclick="showConfigTab('diagnostico')">`,
		`id="pane-aparelho"`, `id="pane-api"`, `id="pane-avancadas"`,
		`id="pane-diagnostico"`, "envio_configurado",
		`onclick="salvarConfiguracoes()">Salvar configurações</button>`,
		`id="cfg_filter_60hz"`, `id="cfg_filter_muscular"`,
		"ecg-config-aba", `id="configSaveStatus"`,
		"Iniciar captura de diagnóstico",
		"Finalizar gravação e gerar relatório",
		"/api/cliente/diagnostico/iniciar",
		"/api/cliente/diagnostico/finalizar",
		"/api/cliente/diagnostico/ultimo.txt",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("piloto.html sem %q", want)
		}
	}
	// Opcoes avancadas/Diagnostico nao sao botoes da tela principal:
	// aparecem so depois da abertura do painel de Configuracao
	cfg := strings.Index(html, `id="configOverlay"`)
	if cfg < 0 || strings.Index(html, "Opções avançadas") < cfg ||
		strings.Index(html, "Iniciar captura de diagnóstico") < cfg {
		t.Errorf("Opcoes avancadas/Diagnostico fora do painel de Configuracao na web")
	}

	// executavel: botoes fora da barra principal, dentro da Configuracao
	ui, err := os.ReadFile("ui.html")
	if err != nil {
		t.Fatal(err)
	}
	uiHTML := string(ui)
	livebar := uiHTML[strings.Index(uiHTML, `<div class="livebar">`):]
	livebar = livebar[:strings.Index(livebar, "</div>")]
	if strings.Contains(livebar, "Opções avançadas") || strings.Contains(livebar, "Diagnóstico") {
		t.Errorf("tela principal do executavel ainda tem Opcoes avancadas/Diagnostico")
	}
	config := uiHTML[strings.Index(uiHTML, `id="configOverlay"`):]
	for _, want := range []string{`onclick="showConfigTab('aparelho')">Aparelho</button>`,
		`onclick="showConfigTab('api')">API do site</button>`,
		`onclick="showConfigTab('avancadas')">Opções avançadas</button>`,
		`onclick="showConfigTab('diagnostico')">`,
		`onclick="showConfigTab('pastas')">Pastas e modo assistido</button>`,
		`id="pane-aparelho"`, `id="pane-api"`, `id="pane-avancadas"`,
		`id="pane-diagnostico"`, `id="pane-pastas"`, `id="diagOpen"`,
		`onclick="saveConfig(true)">Salvar configurações</button>`,
		`id="configSaveStatus"`, "body.live_gain"} {
		if !strings.Contains(config, want) {
			t.Errorf("Configuracao do executavel sem %q", want)
		}
	}
}

// filtros ligaveis pela web chegam ao agente como comando e
// diagnostico da web exige cliente logado
func TestPilotoFiltrosEDiagnosticoWeb102(t *testing.T) {
	server, err := newPilotoServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(server.handler())
	defer ts.Close()
	cliente := pilotoLogin(t, ts.URL, "unidade1", "unidade123")
	agent := &pilotoAgent{ID: "ag1", Name: "agente teste",
		LastSeen: time.Now(), Live: map[string][]int{}}
	server.mu.Lock()
	server.agents[agent.ID] = agent
	server.mu.Unlock()

	oldCfg, oldPath := cfg, configPath
	defer func() { cfg, configPath = oldCfg, oldPath }()
	configPath = ""
	code, out := pilotoDo(t, cliente, "POST", ts.URL+"/api/cliente/filtros",
		map[string]any{"filter_60hz": false, "filter_muscular": true})
	if code != 200 || out["filter_60hz"] != false || out["filter_muscular"] != true {
		t.Fatalf("filtros: %d %v", code, out)
	}
	if cfg.Filter60Hz == nil || *cfg.Filter60Hz {
		t.Errorf("cfg.Filter60Hz nao desligou")
	}
	server.mu.Lock()
	cmds := append([]pilotoCommand{}, agent.Commands...)
	server.mu.Unlock()
	if len(cmds) != 1 || cmds[0].Type != "filtros" ||
		cmds[0].Filter60Hz == nil || *cmds[0].Filter60Hz {
		t.Errorf("comando de filtros ao agente: %+v", cmds)
	}

	anon := &http.Client{}
	if code, _ := pilotoDo(t, anon, "GET",
		ts.URL+"/api/cliente/diagnostico/status", nil); code == 200 {
		t.Errorf("diagnostico sem login liberou")
	}
	if code, out := pilotoDo(t, cliente, "GET",
		ts.URL+"/api/cliente/diagnostico/status", nil); code != 200 {
		t.Errorf("status diagnostico logado: %d %v", code, out)
	}
}
