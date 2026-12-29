package main

import "fmt"

// Quadro do v6: 20 bytes = sincronismo 55 AA + 9 amostras de 2 bytes
// (confirmado no bruto real de 2026-12-28: 1709 quadros, sincronismo a
// cada 20 bytes; nao ha byte descartado). Em cada amostra,
// byte baixo + byte alto cujo nibble alto e o indice do canal (0-8) e
// o nibble baixo sao os 4 bits altos do valor sem sinal de 12 bits.
// Canais: 0=DI, 1=DII, 2=descartado (referencia), 3..8=V1..V6.
// Valor centrado = bruto - 2048 (o original soma 0xF800 em 16 bits).
const frameSize = 20

var channelNames = [9]string{"DI", "DII", "(ref)", "V1", "V2", "V3", "V4", "V5", "V6"}

// canais usados na calibracao/exame (todos menos o 2, descartado)
var usedChannels = []int{0, 1, 3, 4, 5, 6, 7, 8}

type frame struct {
	raw [9]int // 0..4095
}

func (f frame) centered(ch int) int { return f.raw[ch] - 2048 }

// parseFrame valida um quadro alinhado de 20 bytes: sincronismo e
// indices de canal 0..8 em ordem.
func parseFrame(b []byte) (frame, bool) {
	var f frame
	if len(b) < frameSize || b[0] != 0x55 || b[1] != 0xAA {
		return f, false
	}
	for ch := 0; ch < 9; ch++ {
		lo := b[2+2*ch]
		hi := b[3+2*ch]
		if int(hi>>4) != ch {
			return f, false
		}
		f.raw[ch] = int(hi&0x0F)<<8 | int(lo)
	}
	return f, true
}

// frameParser extrai quadros de um fluxo de bytes com ressincronizacao:
// procura 55 AA, valida os indices; se invalido, descarta 1 byte e
// procura de novo.
type frameParser struct {
	buf       []byte
	frames    int64
	discarded int64 // bytes fora de quadro
	resyncs   int64 // sincronismos falsos/invalidos
	badIndex  int64 // quadros com 55 AA mas indice de canal errado
}

func (p *frameParser) feed(data []byte) []frame {
	p.buf = append(p.buf, data...)
	var out []frame
	for {
		// procura o sincronismo
		i := 0
		for i+1 < len(p.buf) && !(p.buf[i] == 0x55 && p.buf[i+1] == 0xAA) {
			i++
		}
		if i > 0 {
			// mantem um possivel 0x55 final sem par ainda
			keep := 0
			if i == len(p.buf)-1 && p.buf[i] == 0x55 {
				keep = 1
			}
			p.discarded += int64(i - keep)
			p.buf = append(p.buf[:0], p.buf[i-keep:]...)
		}
		if len(p.buf) < frameSize {
			break
		}
		if f, ok := parseFrame(p.buf[:frameSize]); ok {
			out = append(out, f)
			p.frames++
			p.buf = append(p.buf[:0], p.buf[frameSize:]...)
		} else {
			p.badIndex++
			p.resyncs++
			p.discarded++
			p.buf = append(p.buf[:0], p.buf[1:]...)
		}
	}
	return out
}

// --- recuperacao de saturacao J/K (igual ao original) ---
//
// Nao ha flag de eletrodo no quadro. O parser original trata
// saturacao: se algum valor bruto for 0 ou 0xFFF e o contador global
// estiver zerado, arma o contador com 5400 e envia 'J'; a cada quadro
// o contador decrementa e, ao zerar, envia 'K'. A 600 Hz, 5400
// quadros ~= 9 s. Inferencia: 'J'/'K' ligam/desligam alguma
// recuperacao de linha de base do front-end. Enquanto o ciclo nao
// fecha, nao repete o 'J'.
const recoveryFrames = 5400

type saturationRecovery struct {
	countdown int // quadros restantes ate o 'K'; 0 = ciclo fechado
}

func frameSaturated(f frame) bool {
	for _, v := range f.raw {
		if v == 0 || v == 4095 {
			return true
		}
	}
	return false
}

// observe processa um quadro e devolve o comando a enviar ('J' ou
// 'K'), se houver. O quadro que dispara o 'J' arma o contador; o 'K'
// sai 5400 quadros depois dele.
func (r *saturationRecovery) observe(f frame) (byte, bool) {
	if r.countdown == 0 {
		if frameSaturated(f) {
			r.countdown = recoveryFrames
			return 'J', true
		}
		return 0, false
	}
	r.countdown--
	if r.countdown == 0 {
		return 'K', true
	}
	return 0, false
}

// --- calibracao (formula do original, WinCardio 6.0.1.1) ---
//
// Coletas de 512 quadros: fase1 (S,Z,B), fase2 (A,C), fase3 (U).
// O parser original acumula, por derivacao, soma de
// (bruto - 2048 - offset), com offset zerado na fase 1.
//   offset = soma1 >> 9 (media truncada)
//   delta  = -(soma3 + soma2) / 512 (truncado em direcao a zero)
//   ganho  = 0xC800000 / delta (saida = valor * ganho >> 20,
//            ou seja, 200 contagens/mV quando delta = 200)
// Criterios do original: 100 <= delta <= 400, offset <= 200 e
// soma2 <= 51200 (comparacoes so do lado positivo, como no codigo).

type calResult struct {
	Offsets [9]int
	Deltas  [9]int
	Mean1   [9]float64
	Mean2   [9]float64 // media de (centrado - offset) na fase 2
	Mean3   [9]float64 // idem fase 3
	Sum2    [9]int
	OK      bool
	Reasons []string
}

func truncDiv512(sum int) int {
	// igual ao original: se negativo soma 0x1FF antes do sar 9,
	// o que equivale a truncar em direcao a zero
	return sum / 512
}

func computeCalibration(cal1, cal2, cal3 []frame) (calResult, error) {
	var r calResult
	if len(cal1) < 512 || len(cal2) < 512 || len(cal3) < 512 {
		return r, fmt.Errorf("coleta de calibracao incompleta (%d/%d/%d quadros, esperado 512 de cada)",
			len(cal1), len(cal2), len(cal3))
	}
	r.OK = true
	for _, ch := range usedChannels {
		sum1 := 0
		for i := 0; i < 512; i++ {
			sum1 += cal1[i].centered(ch)
		}
		offset := truncDiv512(sum1)
		sum2, sum3 := 0, 0
		for i := 0; i < 512; i++ {
			sum2 += cal2[i].centered(ch) - offset
			sum3 += cal3[i].centered(ch) - offset
		}
		delta := truncDiv512(-(sum3 + sum2))
		r.Offsets[ch] = offset
		r.Deltas[ch] = delta
		r.Sum2[ch] = sum2
		r.Mean1[ch] = float64(sum1) / 512
		r.Mean2[ch] = float64(sum2) / 512
		r.Mean3[ch] = float64(sum3) / 512
		if delta < 100 || delta > 400 {
			r.OK = false
			r.Reasons = append(r.Reasons, fmt.Sprintf(
				"canal %s: delta %d contagens/mV fora da faixa 100-400", channelNames[ch], delta))
		}
		if offset > 200 {
			r.OK = false
			r.Reasons = append(r.Reasons, fmt.Sprintf(
				"canal %s: offset %d acima do limite 200", channelNames[ch], offset))
		}
		if sum2 > 51200 {
			r.OK = false
			r.Reasons = append(r.Reasons, fmt.Sprintf(
				"canal %s: soma da fase 2 %d acima do limite 51200", channelNames[ch], sum2))
		}
	}
	return r, nil
}

// corrected aplica offset e ganho (200/delta) a um valor centrado,
// devolvendo contagens de 5 uV (200 contagens/mV).
func (r calResult) corrected(ch, centered int) float64 {
	if r.Deltas[ch] == 0 {
		return float64(centered - r.Offsets[ch])
	}
	return float64(centered-r.Offsets[ch]) * 200 / float64(r.Deltas[ch])
}
