package main

import "math"

// Filtro somente da leitura ao vivo (nao altera gravacao/.ecgpack):
// notch de 60 Hz (media de um periodo da rede), passa-baixa muscular
// (~35 Hz) e linha de base estavel (subtrai media lenta), como a tela
// do programa original. Sem cabo, o ruido de rede enorme vira linha
// baixa em vez de bloco cheio.
func movingAverageCentered(vals []float64, win int) []float64 {
	if win <= 1 || len(vals) == 0 {
		return append([]float64{}, vals...)
	}
	if win%2 == 0 {
		win++
	}
	half := win / 2
	prefix := make([]float64, len(vals)+1)
	for i, v := range vals {
		prefix[i+1] = prefix[i] + v
	}
	out := make([]float64, len(vals))
	for i := range vals {
		lo := i - half
		if lo < 0 {
			lo = 0
		}
		hi := i + half + 1
		if hi > len(vals) {
			hi = len(vals)
		}
		out[i] = (prefix[hi] - prefix[lo]) / float64(hi-lo)
	}
	return out
}

func filterLeadDisplay(vals []float64, rate int, notch60, muscular bool) []float64 {
	rede, musc := 0, 0
	if notch60 {
		rede = 60
	}
	if muscular {
		musc = 35
	}
	return filterLeadDisplayParams(vals, rate, rede, musc, 0.05, true)
}

// filterLeadDisplayParams: parametros do rodape da imagem
// (Filtro rede 50/60 Hz, Muscular 35/150 Hz, Baseline
// 0,05/0,5 Hz, Notch ativado/desativado). So tela; gravacao bruta.
func filterLeadDisplayParams(vals []float64, rate, redeHz, muscularHz int, baselineHz float64, notch bool) []float64 {
	if len(vals) == 0 || rate <= 0 {
		return append([]float64{}, vals...)
	}
	out := append([]float64{}, vals...)
	if notch && redeHz > 0 {
		// media movel de exatamente um periodo anula a rede
		notchWin := int(math.Round(float64(rate) / float64(redeHz)))
		out = movingAverageCentered(out, notchWin)
	}
	if muscularHz > 0 {
		lpWin := int(math.Round(float64(rate) / float64(muscularHz)))
		if lpWin < 3 {
			lpWin = 3
		}
		out = movingAverageCentered(out, lpWin)
		out = movingAverageCentered(out, lpWin)
	}
	// Linha de base: janela ~ 0,04/baseline segundos
	// (0,05 Hz -> 0,8 s, como antes; 0,5 Hz -> 0,08 s minimo 0,2 s)
	secs := 0.8
	if baselineHz > 0 {
		secs = 0.04 / baselineHz
		if secs < 0.2 {
			secs = 0.2
		}
		if secs > 2 {
			secs = 2
		}
	}
	baseWin := int(math.Round(float64(rate) * secs))
	base := movingAverageCentered(out, baseWin)
	for i := range out {
		out[i] -= base[i]
	}
	return out
}
