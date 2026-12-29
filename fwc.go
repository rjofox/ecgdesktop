package main

// Formato antigo .FWC do WinCardio v5 (v0.10.6, corrigido na
// v0.10.7, corrigido de novo na v0.10.8).
//
// Analise de arquivo .FWC original: binario, sem texto
// "Security" e sem campo de assinatura aparente. Estrutura
// repetida em 3 arquivos reais: cabecalho com strings com
// comprimento (incluindo o zero final), registros de
// 12 derivacoes x 2200 amostras int16 a 300 Hz (7,33 s),
// nota apos cada registro e metadados no fim. As diferencas
// entre arquivos reais ficaram em identificadores, datas,
// horarios, FC, numero de registros e nota -- nenhum bloco
// aleatorio/de assinatura. Por isso o formato antigo pode ser
// replicado sem inventar nem copiar assinatura.
//
// Limites: o .FWC guarda 2200 amostras/derivacao a 300 Hz,
// como o original; o registro de 10 s e reamostrado e cortado
// em 7,33 s neste formato. O .ecgpack continua o padrao e
// guarda o registro inteiro. Abertura no WinCardio original
// precisa ser confirmada em teste com o arquivo gerado.
// Identificadores de clinica/exame vao neutros (zeros/1), sem
// copiar dado de arquivo real. Dynamis sem calibracao em mV:
// valores em contagens, avisado na nota do arquivo.
//
// Correcao da v0.10.7: comparando byte a byte o arquivo de
// teste da v0.10.6 (1 registro) com 3 .FWC reais (3 registros
// cada), a unica diferenca estrutural era o numero de
// registros: ele fica no int32 em post+78 (post = bloco de
// 394 bytes apos o nome; samplecount-316), com o byte
// post+77 zerado, como nos reais. A v0.10.6 escrevia em
// post+77, o que zerava o int32 em post+78 e fazia o
// WinCardio 6.0.1.1 responder "Stream read error". A FC do
// primeiro registro fica em post+223, como nos reais. A nota
// apos cada registro vai em RTF simples, no mesmo invólucro
// length-prefixed (comprimento + texto + zero final) dos
// arquivos reais, sem copiar texto de arquivo real.
//
// Correcao da v0.10.8: o arquivo corrigido da v0.10.7 (1
// registro) ainda deu "Stream read error". Comparando a
// estrutura completa com os 3 .FWC reais (3 registros cada),
// o bloco final de metadados tambem e dimensionado pelo
// numero de registros: nos reais sao 149 bytes com o contador
// 3 em tres campos e 3 entradas de horario (uma por registro,
// segundos crescentes) apos o marcador "DH". A v0.10.7
// gravava esse bloco fixo de 3 registros mesmo com 1 registro
// no cabecalho, entao o WinCardio, lendo 1 entrada, caia no
// meio das entradas seguintes e estourava a leitura. Agora o
// bloco final e montado com len(recs) entradas e contadores
// iguais a len(recs) (com 3 registros ele fica identico ao
// template real de 149 bytes). Tambem: a data do exame vai no
// int32 em post+39 (dias desde 30/12/1899, como nos reais;
// antes ia 1) e a nota RTF usa o mesmo envelope generico dos
// arquivos reais (deflang1046/colortbl/viewkind4), sem copiar
// texto de nota real.

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	fwcRateHz      = 300
	fwcSamples     = 2200
	fwcCountsPerMV = 200
)

// trechos estruturais constantes do cabecalho/registro/fim,
// com campos variaveis zerados e preenchidos na montagem.
const (
	fwcPreNameHex    = "0100000000010000000001000000000100000000010000000100000001000000"
	fwcPostNameHex   = "000000000100000000020000004600010000000001000000000100000000010000000001000000010000000600000030303a3030000100000000010000000001000000000100000000010000000003000000ffffffffffffffff010000000000000000000000000000000000000000ffffffffffffffffffffffffffffffff00000000000001000000000000000000000000000000000000ffffffff000000000100000000010000000001000000000000000000000000000000000001ffffffff00000001ffffffff0100000000ffffffffffffffff000300000001000000560000000100000019000000310000004449202044494920444949496156522061564c20615646205631202056322020563320205634202056352020563620200001010a0000000a0000000a0000000a0000000a0000000a0000000a0000000a0000000a0000000a0000000a0000000a00000000000000ffffff00ffffff00ffffff0000ff000000ff000000ff0000ff800000ff800000ff800000ffff0000ffff0000ffff000000000000"
	fwcRecordTailHex = "02000000560000000100000019000000310000004449202044494920444949496156522061564c20615646205631202056322020563320205634202056352020563620200001010a0000000a0000000a0000000a0000000a0000000a0000000a0000000a0000000a0000000a0000000a0000000a00000001001800ffffff00ffffff00ffffff0000ff000000ff000000ff0000ff800000ff800000ff800000ffff0000ffff0000ffff000000000000"
	fwcExamTailHex   = "000000000000000000030000004448000000000000a6e6400900000030303a30303a3030000000000000a6e6400900000030303a30303a3030000000000000a6e6400900000030303a30303a30300003000000544d00090000002020202020202020000100000000010000000001000000000000000000000000010000000001000000000100000000030000004241000100000000"
)

func fwcTemplate(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return append([]byte{}, b...)
}

func fwcPut32(b []byte, off int, v int32) {
	binary.LittleEndian.PutUint32(b[off:], uint32(v))
}

func fwcLatin1(s string) []byte {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		if r < 256 {
			out = append(out, byte(r))
		} else {
			out = append(out, '?')
		}
	}
	return out
}

func fwcWriteString(buf *bytes.Buffer, s string) {
	raw := fwcLatin1(s)
	_ = binary.Write(buf, binary.LittleEndian, int32(len(raw)+1))
	buf.Write(raw)
	buf.WriteByte(0)
}

// nota do registro em RTF simples, como nos .FWC reais (o
// invólucro continua sendo a string length-prefixed acima).
// Texto gerado aqui, sem copiar nota de arquivo real.
func fwcNoteRTF(note string) string {
	var b strings.Builder
	b.WriteString(`{\rtf1\ansi\ansicpg1252\deff0\deflang1046{\fonttbl{\f0\fnil\fcharset0 Arial;}}` + "\r\n" + `{\colortbl ;\red0\green0\blue0;}` + "\r\n" + `\viewkind4\uc1\pard\cf1\fs18 `)
	for _, r := range note {
		switch {
		case r == '\r':
			// quebra vem do \n seguinte
		case r == '\n':
			b.WriteString(`\par `)
		case r == '\\' || r == '{' || r == '}':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r >= 32 && r < 127:
			b.WriteRune(r)
		case r < 256:
			fmt.Fprintf(&b, `\'%02x`, r)
		default:
			fmt.Fprintf(&b, `\u%d?`, r)
		}
	}
	b.WriteString(`\par }` + "\r\n")
	return b.String()
}

// volta a nota RTF (nossa ou de arquivo real) para texto
// simples, para exibir na folha/visualizacao sem o RTF cru.
func fwcNotePlain(note string) string {
	if !strings.HasPrefix(note, `{\rtf`) {
		return note
	}
	var b strings.Builder
	for i := 0; i < len(note); {
		c := note[i]
		if c == '{' {
			skip := false
			for _, group := range []string{`{\fonttbl`, `{\colortbl`, `{\stylesheet`, `{\info`, `{\*\`} {
				if strings.HasPrefix(note[i:], group) {
					skip = true
					break
				}
			}
			if skip {
				depth := 0
				for i < len(note) {
					if note[i] == '{' {
						depth++
					} else if note[i] == '}' {
						depth--
						if depth == 0 {
							i++
							break
						}
					}
					i++
				}
				continue
			}
		}
		if c != '\\' {
			if c != '{' && c != '}' && c != '\r' && c != '\n' {
				b.WriteByte(c)
			}
			i++
			continue
		}
		i++
		if i >= len(note) {
			break
		}
		switch {
		case note[i] == '\'' && i+2 < len(note):
			var v int
			if _, err := fmt.Sscanf(note[i+1:i+3], "%02x", &v); err == nil {
				b.WriteByte(byte(v))
			}
			i += 3
		case note[i] == '\\' || note[i] == '{' || note[i] == '}':
			b.WriteByte(note[i])
			i++
		default:
			start := i
			for i < len(note) && ((note[i] >= 'a' && note[i] <= 'z') ||
				(note[i] >= 'A' && note[i] <= 'Z')) {
				i++
			}
			word := note[start:i]
			neg := false
			if i < len(note) && note[i] == '-' {
				neg = true
				i++
			}
			numStart := i
			for i < len(note) && note[i] >= '0' && note[i] <= '9' {
				i++
			}
			num := 0
			if numStart < i {
				fmt.Sscanf(note[numStart:i], "%d", &num)
				if neg {
					num = -num
				}
			}
			if i < len(note) && note[i] == ' ' {
				i++ // espaco delimitador do comando RTF
			}
			switch word {
			case "par", "line":
				b.WriteString("\n")
			case "tab":
				b.WriteString("\t")
			case "u":
				if num > 0 {
					b.WriteRune(rune(num))
				}
				if i < len(note) && note[i] == '?' {
					i++ // caractere substituto do \u
				}
			}
		}
	}
	return strings.TrimSpace(b.String())
}

func fwcLeadValues(vals []float64, rate, countsPerMV int) []int16 {
	out := make([]int16, fwcSamples)
	if len(vals) == 0 || rate <= 0 {
		return out
	}
	factor := 1.0
	if countsPerMV > 0 {
		factor = float64(fwcCountsPerMV) / float64(countsPerMV)
	}
	for i := 0; i < fwcSamples; i++ {
		pos := float64(i) * float64(rate) / float64(fwcRateHz)
		j := int(math.Floor(pos))
		var v float64
		if j >= len(vals)-1 {
			v = vals[len(vals)-1]
		} else {
			frac := pos - float64(j)
			v = vals[j]*(1-frac) + vals[j+1]*frac
		}
		n := int(math.Round(v * factor))
		if n > 32767 {
			n = 32767
		}
		if n < -32768 {
			n = -32768
		}
		out[i] = int16(n)
	}
	return out
}

func fwcBirthDays(s string) int32 {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"02/01/2006", "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
			return int32(t.Sub(base).Hours() / 24)
		}
	}
	return 0
}

// dias desde 30/12/1899 (base Delphi) da data do exame,
// gravado no int32 em post+39 como nos .FWC reais
func fwcDateDays(t time.Time) int32 {
	base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	y, m, d := t.Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	return int32(day.Sub(base).Hours() / 24)
}

// bloco final de metadados dimensionado pelo numero de
// registros: contador len(recs) nos tres campos e uma entrada
// de horario por registro apos o marcador "DH", como nos
// .FWC reais (3 registros = template de 149 bytes)
func fwcExamTail(recs []*pendingRecord, first time.Time) []byte {
	tmpl := fwcTemplate(fwcExamTailHex)
	var buf bytes.Buffer
	head := append([]byte{}, tmpl[:16]...)
	fwcPut32(head, 9, int32(len(recs)))
	buf.Write(head)
	for _, p := range recs {
		entry := append([]byte{}, tmpl[16:37]...)
		at := p.capturedAt
		if at.IsZero() {
			at = first
		}
		copy(entry[12:20], at.Format("15:04:05"))
		buf.Write(entry)
	}
	suffix := append([]byte{}, tmpl[79:]...)
	fwcPut32(suffix, 0, int32(len(recs)))
	fwcPut32(suffix, 58, int32(len(recs)))
	buf.Write(suffix)
	return buf.Bytes()
}

func buildFWCExam(patient Patient, recs []*pendingRecord, now time.Time) ([]byte, error) {
	if len(recs) == 0 {
		return nil, fmt.Errorf("nenhum registro para salvar em .FWC")
	}
	for _, p := range recs {
		if len(p.values) != 12 {
			return nil, fmt.Errorf("registro sem as 12 derivacoes para salvar em .FWC")
		}
	}
	first := recs[0].capturedAt
	if first.IsZero() {
		first = now
	}
	note := strings.TrimSpace(patient.Note)
	if note != "" {
		note += "\r\n"
	}
	note += "Gerado pelo ECG Desktop v" + appVersion + " no formato antigo .FWC (300 Hz, 2200 amostras por derivacao)."
	for _, p := range recs {
		if !deviceCalibrated(p.device) {
			note += " Dynamis: escala em mV ainda nao calibrada, valores em contagens do aparelho."
			break
		}
	}
	var buf bytes.Buffer
	// ID da clinica neutro, mesmo tamanho/formato do original
	fwcWriteString(&buf, strings.Repeat("0", 32))
	buf.Write(fwcTemplate(fwcPreNameHex))
	name := strings.TrimSpace(patient.Name)
	if name == "" {
		name = "Paciente"
	}
	fwcWriteString(&buf, name)
	post := fwcTemplate(fwcPostNameHex)
	fwcPut32(post, 0, fwcBirthDays(patient.BirthDate))
	post[13] = wxmlSex(patient.Sex)[0]
	fwcPut32(post, 39, fwcDateDays(first))
	copy(post[47:52], first.Format("15:04"))
	// numero de registros: int32 em post+78, byte post+77
	// zerado, como nos .FWC reais (ver comentario no topo)
	post[77] = 0
	fwcPut32(post, 78, int32(len(recs)))
	fwcPut32(post, 223, int32(math.Round(recordHeartRateBPM(recs[0]))))
	buf.Write(post)
	for i, p := range recs {
		if i > 0 {
			fwcWriteString(&buf, fwcNoteRTF(note))
			tail := fwcTemplate(fwcRecordTailHex)
			fwcPut32(tail, 0, int32(i+1))
			fwcPut32(tail, 4, int32(math.Round(recordHeartRateBPM(p))))
			buf.Write(tail)
		}
		_ = binary.Write(&buf, binary.LittleEndian, int32(12*fwcSamples))
		counts := deviceCountsPerMV(p.device)
		for j := range p.values {
			for _, v := range fwcLeadValues(p.values[j], p.rate, counts) {
				_ = binary.Write(&buf, binary.LittleEndian, v)
			}
		}
	}
	fwcWriteString(&buf, fwcNoteRTF(note))
	buf.Write(fwcExamTail(recs, first))
	return buf.Bytes(), nil
}

// visualizacao da folha a partir do .FWC gravado (web, quando o
// formato escolhido foi so .FWC e nao ha .ecgpack)
func viewFromFWC(data []byte, patient Patient) (*ecgpackView, error) {
	parsedPatient, records, _ := parseFWC(data)
	if len(records) == 0 {
		return nil, fmt.Errorf("FWC sem registros")
	}
	if patient.Name == "" {
		patient = parsedPatient
	}
	view := &ecgpackView{Patient: patient, SourceSystem: "fwc"}
	for _, rec := range records {
		leads := map[string][]float64{}
		for i, name := range rec.Leads {
			if i < len(rec.Values) {
				leads[canonicalLeadName(name)] = rec.Values[i]
			}
		}
		hr := 0.0
		fmt.Sscanf(rec.HeartRate, "%f", &hr)
		view.Records = append(view.Records, ecgpackViewRecord{
			Index: rec.Index, SamplingRateHz: rec.SamplingRateHz,
			SamplesPerLead: rec.SamplesPerLead,
			DurationSecs:   float64(rec.SamplesPerLead) / float64(rec.SamplingRateHz),
			SignalStatus:   rec.SignalStatus, Leads: leads,
			LeadOrder:  append([]string{}, liveViewOrder...),
			ViewRateHz: float64(rec.SamplingRateHz),
			Calibrated: true, CountsPerMV: fwcCountsPerMV,
			HeartRateBPM: hr,
		})
	}
	return view, nil
}
