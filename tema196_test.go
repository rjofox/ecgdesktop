package main

import (
	"os"
	"strings"
	"testing"
)

// v0.19.7: modo claro/escuro; claro em todas as janelas/submenus
// (Configuracao, Novo Exame, Salvar, confirmacao, ampliada), aba
// ativa clara e rotulos DI/DII/V1 fundo branco com nome preto.
func TestTema196(t *testing.T) {
	if appVersion != "0.19.11" {
		t.Fatalf("appVersion=%s", appVersion)
	}
	c := Config{}
	normalizeDisplayConfig(&c)
	if c.ThemeMode != "escuro" {
		t.Fatalf("padrao=%q", c.ThemeMode)
	}
	c.ThemeMode = "claro"
	normalizeDisplayConfig(&c)
	if c.ThemeMode != "claro" {
		t.Fatalf("claro nao mantido")
	}
	js := string(layoutExatoJS)
	for _, want := range []string{"theme:'escuro'", `html[data-theme="claro"]`,
		"applyTheme", "theme_mode:ECG_PARAMS.theme", "cfg_theme_mode"} {
		if !strings.Contains(js, want) {
			t.Errorf("layout sem %q", want)
		}
	}

	for _, want := range []string{
		`html[data-theme="claro"] #configPanel`,
		`html[data-theme="claro"] #patientPanel`,
		`html[data-theme="claro"] #savePanel`,
		`html[data-theme="claro"] #confirmPanel`,
		`html[data-theme="claro"] #leadZoomPanel`,
		`.config-tab.active{background:#ffffff`,
	} {
		if !strings.Contains(js, want) {
			t.Errorf("layout claro sem %q", want)
		}
	}
	if strings.Contains(js, `.config-tab.active{background:#0b5fae`) {
		t.Errorf("aba ativa ainda azul no modo claro")
	}
	ui, _ := os.ReadFile("ui.html")
	for _, want := range []string{`id="theme_mode"`, "Modo escuro (azul, padrão)",
		"Modo claro", "body.theme_mode",
		"ecgThemeLight())?'#ffffff':'#073763'",
		"ecgThemeLight())?'#000':'#fff'",
		`$('configPanel').scrollTop=0`} {
		if !strings.Contains(string(ui), want) {
			t.Errorf("ui sem %q", want)
		}
	}
	web, _ := os.ReadFile("piloto.html")
	for _, want := range []string{`id="cfg_theme_mode"`, "theme_mode:P.theme",
		`ecgThemeLight())?"#ffffff":"#073763"`, `ctx.fillStyle="#000"`,
		`getElementById("configPanel").scrollTop=0`} {
		if !strings.Contains(string(web), want) {
			t.Errorf("web sem %q", want)
		}
	}
}
