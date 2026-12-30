package main

import (
	"math"
	"os"
	"strings"
	"testing"
)

func rms(vals []float64) float64 {
	var s float64
	for _, v := range vals {
		s += v * v
	}
	return math.Sqrt(s / float64(len(vals)))
}

// Sem cabo: ruido de rede de 60 Hz enorme vira linha baixa com os
// filtros ligados; desligando o 60 Hz, o ruido volta (sinal sem filtro).
func TestFiltro60HzLinhaBaixaSemCabo(t *testing.T) {
	rate := 600
	vals := make([]float64, 10*rate)
	for i := range vals {
		vals[i] = 800 * math.Sin(2*math.Pi*60*float64(i)/float64(rate))
	}
	on := filterLeadDisplay(vals, rate, true, true)
	if r := rms(on[rate : 9*rate]); r > 40 {
		t.Errorf("com filtros: RMS %.1f, quer linha baixa (<40)", r)
	}
	off := filterLeadDisplay(vals, rate, false, false)
	if r := rms(off[rate : 9*rate]); r < 300 {
		t.Errorf("sem filtros: RMS %.1f, quer ruido visivel (>300)", r)
	}
}

// ECG de 60 bpm + rede: QRS continua e FC estima ~60; so rede: FC 0.
func TestFCComRuidoDeRede(t *testing.T) {
	rate := 600
	mk := func(ecg bool) []dynSample {
		samples := make([]dynSample, 10*rate)
		for i := range samples {
			v := 800 * math.Sin(2*math.Pi*60*float64(i)/float64(rate))
			if ecg {
				phase := float64(i%rate) / float64(rate)
				if phase < 0.02 {
					v += 140
				}
			}
			samples[i].leads[1] = int16(v)
		}
		return samples
	}
	if hr := estimateHeartRateRate(mk(false), rate); hr != 0 {
		t.Errorf("so rede: FC %.1f, quer 0 (mostrar --)", hr)
	}
	if hr := estimateHeartRateRate(mk(true), rate); hr < 50 || hr > 70 {
		t.Errorf("ECG+rede: FC %.1f, quer ~60", hr)
	}
}

// Tracado ao vivo branco sobre preto + chaves de filtro na tela.
func TestLiveBrancoEFiltrosNaTela(t *testing.T) {
	data, err := os.ReadFile("ui.html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	for _, want := range []string{"Filtro 60Hz", "Filtro Muscular",
		`id="filter_60hz" checked`, `id="filter_muscular" checked`,
		"ctx.strokeStyle=(window.ecgThemeLight&&ecgThemeLight())?'#111':'#fff';ctx.lineWidth=1.4",
		"ctx.strokeStyle=(window.ecgThemeLight&&ecgThemeLight())?'#111':'#fff';ctx.lineWidth=2", "ctx.clip()",
		"livePxPerMm=Math.min(96/25.4*dpr,ch/30)", "25 mm/s", "10 mm/mV"} {
		if !strings.Contains(html, want) {
			t.Errorf("tela ao vivo sem %q", want)
		}
	}
}
