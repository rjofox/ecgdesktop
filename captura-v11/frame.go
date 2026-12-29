package main

import (
	"encoding/binary"
	"fmt"
	"strings"
)

// Quadro do Micromed USB ECG Rev 2 (PID_0006), parser do WinCardio 11
// em 0x59f408: sincronismo 55 AA, 2 bytes de status (little-endian)
// e 9 amostras int16 little-endian com sinal, indices internos
// 0,1,6,7,8,9,10,11,12 = DI, DII, V1-V6 e o indice 12 (sempre 0
// na captura real de 2026-12-28). Total 22 bytes, sem checksum; a
// analise inicial leu 20, o bruto real corrigiu para 22.
const frameSize = 22

var channelNames = [8]string{"DI", "DII", "V1", "V2", "V3", "V4", "V5", "V6"}

// indices internos da calibracao (9 valores por passada): os 8 canais
// do quadro mais o indice 12, que nao tem amostra correspondente.
var calIndices = [9]int{0, 1, 6, 7, 8, 9, 10, 11, 12}

type frame struct {
	status uint16
	raw    [8]int16
}

// Bits de status16 (bit=1 e problema; UI do original em 0x58faa8).
const (
	statusBD  = 1 << 2
	statusBE  = 1 << 4
	statusPE  = 1 << 5
	statusV1  = 1 << 6
	statusV2  = 1 << 7
	statusV3  = 1 << 8
	statusV4  = 1 << 9
	statusV5  = 1 << 10
	statusV6  = 1 << 11
	statusSat = 0x7000 // bits 12-14: saturacao
)

var statusBits = []struct {
	bit  uint16
	name string
}{
	{statusBD, "BD"}, {statusBE, "BE"}, {statusPE, "PE"},
	{statusV1, "V1"}, {statusV2, "V2"}, {statusV3, "V3"},
	{statusV4, "V4"}, {statusV5, "V5"}, {statusV6, "V6"},
}

func (f frame) saturated() bool { return f.status&statusSat != 0 }

// frameParser acumula bytes e entrega quadros completos, com
// ressincronizacao no 55 AA.
type frameParser struct {
	buf       []byte
	discarded int64
	resyncs   int64
}

func (p *frameParser) feed(b []byte) []frame {
	p.buf = append(p.buf, b...)
	var out []frame
	for {
		// Procura o sincronismo.
		i := -1
		for j := 0; j+1 < len(p.buf); j++ {
			if p.buf[j] == 0x55 && p.buf[j+1] == 0xAA {
				i = j
				break
			}
		}
		if i < 0 {
			// Guarda o ultimo byte: pode ser o 55 de um quadro
			// partido entre duas leituras.
			if len(p.buf) > 1 {
				p.discarded += int64(len(p.buf) - 1)
				p.buf = append(p.buf[:0], p.buf[len(p.buf)-1])
			}
			return out
		}
		if i > 0 {
			p.discarded += int64(i)
			p.resyncs++
			p.buf = p.buf[i:]
		}
		if len(p.buf) < frameSize {
			return out
		}
		var f frame
		f.status = binary.LittleEndian.Uint16(p.buf[2:4])
		for ch := 0; ch < 8; ch++ {
			f.raw[ch] = int16(binary.LittleEndian.Uint16(p.buf[4+2*ch : 6+2*ch]))
		}
		out = append(out, f)
		p.buf = p.buf[frameSize:]
	}
}

// Calibracao 'T' do Rev 2 (0x59f10c): resposta de 36 bytes =
// 18 uint16 little-endian sem sinal, duas passadas de 9 valores
// (indices 0,1,6-12). Primeira passada: offsets (gravados pelo
// original, nunca usados). Segunda: deltas; ganho = 0x1480000/delta.
// So reprova delta == 0.
type calibration struct {
	Offsets [9]uint16 // na ordem de calIndices
	Deltas  [9]uint16
	Gains   [9]int32 // 0x1480000 / delta
}

func parseCalibration(b []byte) (calibration, error) {
	var c calibration
	if len(b) < 36 {
		return c, fmt.Errorf("resposta da calibracao incompleta: %d de 36 bytes", len(b))
	}
	for i := 0; i < 9; i++ {
		c.Offsets[i] = binary.LittleEndian.Uint16(b[2*i : 2*i+2])
		c.Deltas[i] = binary.LittleEndian.Uint16(b[18+2*i : 20+2*i])
		if c.Deltas[i] == 0 {
			return c, fmt.Errorf("delta zero no indice %d (criterio de reprovacao do original)", calIndices[i])
		}
		c.Gains[i] = int32(0x1480000 / int32(c.Deltas[i]))
	}
	return c, nil
}

// corrected aplica o ganho como o parser do original (0x59f6a3):
// int16(bruto * ganho >> 16), com arredondamento para cima nos
// negativos. Equivale a bruto * 328 / delta. Sem subtrair offset.
// ch e o canal do quadro (0=DI, 1=DII, 2-7=V1-V6), que corresponde
// as 8 primeiras posicoes da calibracao.
func (c calibration) corrected(ch int, raw int16) int32 {
	v := int64(raw) * int64(c.Gains[ch])
	if v < 0 {
		v += 0xffff
	}
	return int32(int16(v >> 16))
}

// parseVersion extrai a versao da resposta do 'V': bytes ate o
// primeiro NUL ou fim do bloco (o original nao valida nada).
func parseVersion(b []byte) string {
	var sb strings.Builder
	for _, c := range b {
		if c == 0 {
			break
		}
		if c >= 32 && c < 127 {
			sb.WriteByte(c)
		} else {
			sb.WriteByte('.')
		}
	}
	return sb.String()
}
