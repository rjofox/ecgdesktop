package main

// v0.16.0: layout exatamente como a imagem de referencia
// (menu, botoes grandes, barra do paciente/exame, grade 4x3 + D2
// ritmo, painel lateral e rodape de medidas/filtros), no desktop
// e na web. Este arquivo guarda a normalizacao dos parametros de
// exibicao/filtros e o espaco livre real do disco (painel
// Dispositivo). Medidas (PR/QRS/QT/QTc/eixos) sao calculadas na
// tela a partir do sinal ao vivo; sem sinal valido ficam "--",
// nunca numero inventado. Bateria do aparelho: os aparelhos
// atuais nao informam, entao a tela mostra "indisponivel".

import (
	_ "embed"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// displayParams normaliza os parametros da imagem para valores da
// lista; fora da lista volta ao padrao da imagem (25 mm/s,
// 10 mm/mV, 3x4 + D2 Ritmo, rede 60 Hz no Brasil, muscular 35 Hz,
// baseline 0,05 Hz, notch ligado, filtro automatico ligado,
// grade ligada, zoom 100%).
func normalizeDisplayConfig(c *Config) {
	if c.ThemeMode != "claro" {
		c.ThemeMode = "escuro" // azul atual e o padrao
	}
	if c.DisplaySpeedMMs != 12.5 && c.DisplaySpeedMMs != 25 && c.DisplaySpeedMMs != 50 {
		c.DisplaySpeedMMs = 25
	}
	if c.DisplayGainMMmV != 5 && c.DisplayGainMMmV != 10 && c.DisplayGainMMmV != 20 {
		c.DisplayGainMMmV = 10
	}
	switch c.DisplayFormat {
	case "3x4-d2", "6x2-d2", "12x1":
	default:
		c.DisplayFormat = "3x4-d2"
	}
	// filtro de rede: 0 desligado, 50 ou 60 Hz; padrao 60 (Brasil)
	// quando nunca configurado. O booleano antigo filter_60hz
	// continua valendo: desligado nele = rede desligada.
	if c.FilterRedeHz == nil {
		v := 60
		if c.Filter60Hz != nil && !*c.Filter60Hz {
			v = 0
		}
		c.FilterRedeHz = &v
	} else if *c.FilterRedeHz != 0 && *c.FilterRedeHz != 50 && *c.FilterRedeHz != 60 {
		v := 60
		c.FilterRedeHz = &v
	}
	if c.FilterMuscularHz == nil {
		v := 35
		if c.FilterMuscular != nil && !*c.FilterMuscular {
			v = 0
		}
		c.FilterMuscularHz = &v
	} else if *c.FilterMuscularHz != 0 && *c.FilterMuscularHz != 35 && *c.FilterMuscularHz != 150 {
		v := 35
		c.FilterMuscularHz = &v
	}
	if c.BaselineHz != 0 && math.Abs(c.BaselineHz-0.05) > 0.001 &&
		math.Abs(c.BaselineHz-0.5) > 0.001 {
		c.BaselineHz = 0.05
	}
	if c.BaselineHz == 0 {
		c.BaselineHz = 0.05
	}
	if c.ZoomPct != 50 && c.ZoomPct != 75 && c.ZoomPct != 100 &&
		c.ZoomPct != 125 && c.ZoomPct != 150 && c.ZoomPct != 200 {
		c.ZoomPct = 100
	}
	c.DoctorName = cleanPatientField(c.DoctorName, 120)
	c.DoctorCRM = cleanPatientField(c.DoctorCRM, 40)
	// sincroniza booleanos antigos usados pelo filtro da tela
	rede := c.FilterRedeHz != nil && *c.FilterRedeHz != 0
	if c.NotchEnabled != nil && !*c.NotchEnabled {
		rede = false
	}
	c.Filter60Hz = &rede
	musc := c.FilterMuscularHz != nil && *c.FilterMuscularHz != 0
	c.FilterMuscular = &musc
}

func boolOr(p *bool, def bool) bool {
	if p == nil {
		return def
	}
	return *p
}

// espaco livre real (bytes) da pasta de exames; -1 se nao der
// para medir (a tela mostra indisponivel, sem inventar).
func diskFreeBytes() int64 {
	folder := cfg.OutputFolder
	if strings.TrimSpace(folder) == "" {
		folder = defaultOutput()
	}
	// sobe ate uma pasta existente
	for {
		if _, err := os.Stat(folder); err == nil {
			break
		}
		parent := filepath.Dir(folder)
		if parent == folder {
			return -1
		}
		folder = parent
	}
	return diskFreeBytesAt(folder)
}

// applyDisplayParams grava parametros/filtros vindos da tela web
// (ou do comando ao agente) sem tocar no resto da configuracao.
func applyDisplayParams(d *Config) {
	if d == nil {
		return
	}
	cfg.DisplaySpeedMMs = d.DisplaySpeedMMs
	cfg.DisplayGainMMmV = d.DisplayGainMMmV
	cfg.DisplayFormat = d.DisplayFormat
	if d.FilterRedeHz != nil {
		cfg.FilterRedeHz = d.FilterRedeHz
	}
	if d.FilterMuscularHz != nil {
		cfg.FilterMuscularHz = d.FilterMuscularHz
	}
	cfg.BaselineHz = d.BaselineHz
	cfg.NotchEnabled = d.NotchEnabled
	cfg.AutoFilter = d.AutoFilter
	cfg.GridEnabled = d.GridEnabled
	cfg.ZoomPct = d.ZoomPct
	if d.SignalQualityEnabled != nil {
		cfg.SignalQualityEnabled = d.SignalQualityEnabled
	}
	if d.BasicModeEnabled != nil {
		cfg.BasicModeEnabled = d.BasicModeEnabled
	}
	if d.CableTestEnabled != nil {
		cfg.CableTestEnabled = d.CableTestEnabled
	}
	if d.ThemeMode != "" {
		cfg.ThemeMode = d.ThemeMode
	}
	if strings.TrimSpace(d.DoctorName) != "" {
		cfg.DoctorName = d.DoctorName
	}
	if strings.TrimSpace(d.DoctorCRM) != "" {
		cfg.DoctorCRM = d.DoctorCRM
	}
	normalizeDisplayConfig(&cfg)
	if configPath != "" {
		_ = saveConfig()
	}
}

//go:embed layout_exato.js
var layoutExatoJS []byte

func handleLayoutExatoJS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(layoutExatoJS)
}

func intOr(p *int, def int) int {
	if p == nil {
		return def
	}
	return *p
}
