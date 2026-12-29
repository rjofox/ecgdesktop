package main

import (
	"math"
	"os"
	"strings"
	"testing"
)

// FC nao pode sair absurda com sinal saturado: DII no trilho ou
// marcada saturada nao estima; sinal limpo de 60 bpm estima ~60.
func TestHeartRateSaturadoNaoEstima(t *testing.T) {
	mk := func(sat bool, rail bool) []dynSample {
		samples := make([]dynSample, 6000) // 10 s a 600 Hz
		for i := range samples {
			phase := float64(i%600) / 600 // 1 batimento por segundo
			v := 10 * math.Sin(2*math.Pi*phase)
			if phase < 0.02 {
				v = 140 // QRS
			}
			if rail && i%3 == 0 {
				v = 2047
			}
			samples[i].leads[1] = int16(v)
			if sat && i%3 == 0 {
				samples[i].sat = 1 << 1
			}
		}
		return samples
	}
	if hr := estimateHeartRateRate(mk(false, false), 600); hr < 55 || hr > 65 {
		t.Errorf("sinal limpo: FC %.1f, quer ~60", hr)
	}
	if hr := estimateHeartRateRate(mk(true, false), 600); hr != 0 {
		t.Errorf("DII saturada: FC %.1f, quer 0 (nao mostrar)", hr)
	}
	if hr := estimateHeartRateRate(mk(false, true), 600); hr != 0 {
		t.Errorf("DII no trilho: FC %.1f, quer 0 (nao mostrar)", hr)
	}
}

// tela ao vivo do piloto: fundo preto, linha branca fina, recorte
// por derivacao e pontos limitados; folha rosa so no exame enviado
func TestPilotoLivePretoBrancoLeve(t *testing.T) {
	data, err := os.ReadFile("piloto.html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	live := html[strings.Index(html, "// tela ao vivo igual ao executavel"):strings.Index(html, "/* folha do exame enviado")]
	for _, want := range []string{`fillStyle="#073763"`, `strokeStyle="#fff"`,
		"ctx.clip()", "stride", "lineWidth=1.4"} {
		if !strings.Contains(live, want) {
			t.Errorf("tela ao vivo sem %q", want)
		}
	}
	for _, bad := range []string{"#f6c9d4", "#ee8fa8"} { // rosa so na folha; branco e tracado/rotulo
		if strings.Contains(live, bad) {
			t.Errorf("tela ao vivo ainda tem %q (folha rosa e so no exame)", bad)
		}
	}
}
