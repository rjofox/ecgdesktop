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
	if len(vals) == 0 || rate <= 0 {
		return append([]float64{}, vals...)
	}
	// 60 Hz: media movel de exatamente um periodo anula a rede.
	out := append([]float64{}, vals...)
	if notch60 {
		notchWin := int(math.Round(float64(rate) / 60))
		out = movingAverageCentered(out, notchWin)
	}
	if muscular {
		lpWin := int(math.Round(float64(rate) / 35))
		out = movingAverageCentered(out, lpWin)
		out = movingAverageCentered(out, lpWin)
	}
	// Linha de base: remove deriva lenta (media de ~0,8 s).
	baseWin := int(math.Round(float64(rate) * 0.8))
	base := movingAverageCentered(out, baseWin)
	for i := range out {
		out[i] -= base[i]
	}
	return out
}
