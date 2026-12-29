package main

// Salvar o exame em .WXML no padrao exportado pelo WinCardio
// (v0.10.4): escolha em Configuracao -> Formato do exame
// (.ecgpack padrao, .WXML ou os dois), persistida com o botao
// Salvar configuracoes, no executavel e na web/piloto.
//
// Estrutura conferida contra WXML real exportado (versao 1.4):
// WinCardio Tipo="exame", Clinica, Paciente, Exame Tipo="600Hz",
// Registros TaxaAmostragem="600 amostras por segundo"
// Sensibilidade="200/1mV" AmostrasPorBloco, Registro com
// Velocidade 25, FrequenciaCardiaca, CanalRitmo 1 e 12 Canal
// (DI, DII, DIII, aVR, aVL, aVF, V1-V6) com Ganho 10 e Amostras
// separadas por ";" com ";" final.
//
// Conversao: o registro capturado e reamostrado para 600 Hz
// (interpolacao linear, mesma duracao, sem truncar os 10 s) e a
// amplitude e convertida para 200 contagens/mV (5 uV por
// contagem): v5/v6 ja sao 200, Rev 2 e 384. O Dynamis ainda nao
// tem escala em mV calibrada: os valores vao como contagens do
// aparelho e isso fica avisado em Observacoes do arquivo e na
// tela de Configuracao -- a amplitude no WinCardio nao e
// confiavel para o Dynamis ate a calibracao.
//
// Correcao v0.10.4 (erro "Could not convert variant of type
// (Null) into type (String)" ao abrir no WinCardio original):
// comparando o WXML gerado com um real exportado 1.4, faltava o
// elemento NroDeSerieEcg do Registro (no real vem depois de
// FrequenciaCardiaca), as Amostras do real vem em CDATA e o ID
// da Clinica e um hexadecimal de 32 caracteres. Os tres foram
// completados (serie vazia, sem inventar numero de serie; ID da
// clinica zerado no mesmo formato). Depois disso, a unica
// diferenca estrutural restante para o arquivo real e o atributo
// Security.
//
// Conclusao v0.10.5 (confirmado em teste): o .WXML corrigido
// foi aberto no WinCardio original e deu o mesmo erro Null/
// String. Comparacao estrutural com WXML real 1.4 (200/1mV):
// mesmos elementos; unica diferenca e o atributo Security
// ausente. Um original Rev 2 (384/1mV) tem ainda um elemento
// extra vazio <RR Formato="csv"/> dentro de Exame, ausente no
// original 200/1mV: ele entra no gerado como
// <RR Formato="csv"></RR> por completude estrutural, sem
// prometer que resolve -- o bloqueio continua sendo o
// Security ausente.
// Nos 4 WXML reais disponiveis, Security tem sempre 139
// caracteres (alfabeto base64 + '-', sem padding), valor
// diferente por arquivo; sem evidencia do algoritmo/chave.
// Limite honesto: o Security NAO e gerado, nao inventamos
// assinatura nem copiamos de arquivo real. O .WXML gerado aqui
// abre so no nosso leitor/programa; o WinCardio original
// recusa por falta da assinatura. Recomendado: .ecgpack
// (padrao). Aviso na tela (executavel e web, Configuracao ->
// Formato do exame), README, LEIAME e docs/04.

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	examFormatEcgpack = "ecgpack"
	examFormatWXML    = "wxml"
	examFormatBoth    = "ambos"
	examFormatFWC     = "fwc"
	examFormatBothFWC = "ambos_fwc"

	wxmlRateHz      = 600
	wxmlCountsPerMV = 200
	wxmlLeadGain    = 10
	wxmlSpeedMMs    = 25
)

// normalizeExamFormat: vazio/desconhecido volta ao padrao .ecgpack.
func normalizeExamFormat(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case examFormatWXML:
		return examFormatWXML
	case examFormatBoth:
		return examFormatBoth
	case examFormatFWC:
		return examFormatFWC
	case examFormatBothFWC:
		return examFormatBothFWC
	default:
		return examFormatEcgpack
	}
}

func examFormatIncludesEcgpack(format string) bool {
	f := normalizeExamFormat(format)
	return f == examFormatEcgpack || f == examFormatBoth || f == examFormatBothFWC
}

func examFormatIncludesWXML(format string) bool {
	f := normalizeExamFormat(format)
	return f == examFormatWXML || f == examFormatBoth
}

// rotulo curto para tela/mensagens
func examFormatIncludesFWC(format string) bool {
	f := normalizeExamFormat(format)
	return f == examFormatFWC || f == examFormatBothFWC
}

func examFormatLabel(format string) string {
	switch normalizeExamFormat(format) {
	case examFormatWXML:
		return ".WXML (WinCardio)"
	case examFormatBoth:
		return ".ecgpack + .WXML"
	case examFormatFWC:
		return ".FWC (WinCardio antigo)"
	case examFormatBothFWC:
		return ".ecgpack + .FWC"
	default:
		return ".ecgpack"
	}
}

func xmlEscape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// sexo no padrao do WXML: "F" ou "M". Nao informado vai "F"
// (campo vazio vira Null no WinCardio e ele recusa o arquivo,
// mesmo cuidado do conversor FWC -> WXML do visualizador).
func wxmlSex(sex string) string {
	s := strings.ToLower(strings.TrimSpace(sex))
	if strings.HasPrefix(s, "m") {
		return "M"
	}
	return "F"
}

// reamostra uma derivacao para 600 Hz e 200 contagens/mV.
// countsPerMV 0 = sem calibracao (Dynamis): mantem as contagens.
func wxmlLeadValues(vals []float64, rate, countsPerMV int) []int {
	if len(vals) == 0 || rate <= 0 {
		return nil
	}
	outN := int(math.Round(float64(len(vals)) * float64(wxmlRateHz) / float64(rate)))
	if outN < 1 {
		outN = 1
	}
	factor := 1.0
	if countsPerMV > 0 {
		factor = float64(wxmlCountsPerMV) / float64(countsPerMV)
	}
	out := make([]int, outN)
	for i := 0; i < outN; i++ {
		pos := float64(i) * float64(rate) / float64(wxmlRateHz)
		j := int(math.Floor(pos))
		if j >= len(vals)-1 {
			out[i] = int(math.Round(vals[len(vals)-1] * factor))
			continue
		}
		frac := pos - float64(j)
		v := vals[j]*(1-frac) + vals[j+1]*frac
		out[i] = int(math.Round(v * factor))
	}
	return out
}

// monta o .WXML dos registros dados (normalmente 1, o escolhido).
func buildWXMLExam(patient Patient, recs []*pendingRecord, now time.Time) ([]byte, error) {
	if len(recs) == 0 {
		return nil, fmt.Errorf("nenhum registro para salvar em .WXML")
	}
	// converte antes para saber o bloco (todas as derivacoes e
	// registros com o mesmo numero de amostras, como no original)
	converted := make([][][]int, len(recs))
	block := 0
	for i, p := range recs {
		if len(p.values) != 12 {
			return nil, fmt.Errorf("registro sem as 12 derivacoes para salvar em .WXML")
		}
		counts := deviceCountsPerMV(p.device)
		converted[i] = make([][]int, 12)
		for j := range p.values {
			converted[i][j] = wxmlLeadValues(p.values[j], p.rate, counts)
			if len(converted[i][j]) > block {
				block = len(converted[i][j])
			}
		}
	}
	if block == 0 {
		return nil, fmt.Errorf("registro sem amostras para salvar em .WXML")
	}
	for i := range converted {
		for j := range converted[i] {
			for len(converted[i][j]) < block {
				last := 0
				if n := len(converted[i][j]); n > 0 {
					last = converted[i][j][n-1]
				}
				converted[i][j] = append(converted[i][j], last)
			}
		}
	}

	notes := []string{}
	if strings.TrimSpace(patient.Note) != "" {
		notes = append(notes, patient.Note)
	}
	for _, p := range recs {
		if !deviceCalibrated(p.device) {
			notes = append(notes, "Gerado pelo ECG Desktop v"+appVersion+
				" a partir do Dynamis: escala em mV ainda nao calibrada, valores em contagens do aparelho.")
			break
		}
	}
	for _, p := range recs {
		notes = append(notes, p.warnings...)
	}

	birth := strings.TrimSpace(patient.BirthDate)
	if birth == "" {
		birth = "01/01/1900" // vazio vira Null e o WinCardio recusa
	}
	first := recs[0].capturedAt
	if first.IsZero() {
		first = now
	}

	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\r\n")
	b.WriteString("<WinCardio Tipo=\"exame\"><Versao>1.4</Versao><Data>19/07/2010</Data>")
	b.WriteString("<Clinica><ID>00000000000000000000000000000000</ID><Nome></Nome><Endereco></Endereco><Telefone></Telefone><Apelido></Apelido><Email></Email></Clinica>")
	fmt.Fprintf(&b, "<Paciente><ID>1</ID><Nome>%s</Nome><DataNascimento>%s</DataNascimento><Sexo>%s</Sexo>"+
		"<RegistroClinico></RegistroClinico><OS></OS><TipoSanguineo></TipoSanguineo>"+
		"<Endereco></Endereco><Municipio></Municipio><Cep></Cep><Pais></Pais><RG></RG><CPF>%s</CPF></Paciente>",
		xmlEscape(patient.Name), xmlEscape(birth), wxmlSex(patient.Sex), xmlEscape(patient.CPF))
	fmt.Fprintf(&b, "<Exame Tipo=\"600Hz\"><ID>1</ID><NroExame>1</NroExame><Data>%s</Data><Hora>%s</Hora>",
		first.Format("02/01/2006"), first.Format("15:04"))
	b.WriteString("<PressaoArterial></PressaoArterial><Altura>0</Altura><Peso>0</Peso><IMC>0,0</IMC>")
	fmt.Fprintf(&b, "<Observacoes>%s</Observacoes>", xmlEscape(strings.Join(notes, " ")))
	b.WriteString("<EstadoCivil>-1</EstadoCivil><Escolaridade>-1</Escolaridade><Renda>-1</Renda>" +
		"<Convenio></Convenio><Bairro></Bairro><Municipio></Municipio><Estado></Estado>" +
		"<NroRegistroDoLaudo>1</NroRegistroDoLaudo><Medicamentos/><Comorbidades_FatoresRisco/>" +
		"<HipoteseDiagnostica><DorCardiacaIsquemica/><DorCardiacaNaoIsquemica/><DorNaoCardiaca/>" +
		"<MotivosExameSemDor/><Observacoes></Observacoes></HipoteseDiagnostica>" +
		"<EncaminharPacienteParaInvestigacaoEmOutroServico/>" +
		"<Medicos><Responsavel><Nome></Nome><CRM></CRM></Responsavel>" +
		"<Solicitante><Nome></Nome><CRM></CRM><Funcao></Funcao></Solicitante></Medicos>" +
		// v0.10.5: elemento vazio presente num WXML original
		// Rev 2 (Sensibilidade 384/1mV), ausente no original
		// 200/1mV; entra por completude estrutural, sem prometer
		// que resolve -- o bloqueio continua sendo o Security
		// ausente (erro Null/String no WinCardio original)
		`<RR Formato="csv"></RR>`)
	fmt.Fprintf(&b, "<Registros Quantidade=\"%d\" TaxaAmostragem=\"600 amostras por segundo\" "+
		"Sensibilidade=\"200/1mV\" AmostrasPorBloco=\"%d\">", len(recs), block)
	for i, p := range recs {
		at := p.capturedAt
		if at.IsZero() {
			at = now
		}
		hr := int(math.Round(recordHeartRateBPM(p)))
		fmt.Fprintf(&b, "<Registro Numero=\"%d\"><Data>%s</Data><Hora>%s</Hora>"+
			"<Velocidade>%d</Velocidade><FrequenciaCardiaca>%d</FrequenciaCardiaca>"+
			// presente como no exportado real; vazio porque nao
			// inventamos numero de serie (ausente vira Null e o
			// WinCardio recusa com erro Null/String)
			"<NroDeSerieEcg></NroDeSerieEcg>",
			i+1, at.Format("02/01/2006"), at.Format("15:04:05"), wxmlSpeedMMs, hr)
		// filtros da tela ligados vao marcados, como no exportado;
		// a gravacao continua com o sinal bruto
		if cfg.Filter60Hz == nil || *cfg.Filter60Hz {
			b.WriteString("<Filtro60Hz/>")
		}
		if cfg.FilterMuscular == nil || *cfg.FilterMuscular {
			b.WriteString("<FiltroMuscular/>")
		}
		b.WriteString("<CanalRitmo>1</CanalRitmo><Canais>")
		for j, lead := range leadOrder {
			fmt.Fprintf(&b, "<Canal Nome=\"%s\"><Ganho>%d</Ganho><Amostras><![CDATA[", lead, wxmlLeadGain)
			for _, v := range converted[i][j] {
				b.WriteString(strconv.Itoa(v))
				b.WriteByte(';')
			}
			b.WriteString("]]></Amostras></Canal>")
		}
		b.WriteString("</Canais></Registro>")
	}
	b.WriteString("</Registros></Exame></WinCardio>\r\n")
	return []byte(b.String()), nil
}

// nome do arquivo com extensao dada, mesmo padrao do .ecgpack:
// NomeDoPaciente_N_AAAA-MM-DD.ext
func examFileName(patientName string, now time.Time, n int, ext string) string {
	part := sanitizeFileNamePart(patientName)
	if part == "" {
		part = "Paciente"
	}
	return fmt.Sprintf("%s_%d_%s%s", part, n, now.Format("2006-01-02"), ext)
}

type examFileToWrite struct {
	Format string // ecgpack ou wxml
	Ext    string // .ecgpack ou .WXML
	Data   []byte
}

// grava 1 ou 2 arquivos do mesmo exame com o mesmo numeral,
// nunca sobrescrevendo. Se o segundo falhar, apaga o primeiro
// para nao deixar exame pela metade.
func writeExamFiles(folder, patientName string, now time.Time, files []examFileToWrite) ([]map[string]any, error) {
	if err := os.MkdirAll(folder, 0755); err != nil {
		return nil, err
	}
	for n := 1; ; n++ {
		names := make([]string, len(files))
		taken := false
		for i, f := range files {
			names[i] = examFileName(patientName, now, n, f.Ext)
			if _, err := os.Stat(filepath.Join(folder, names[i])); err == nil {
				taken = true
			}
		}
		if taken {
			continue
		}
		written := []map[string]any{}
		var writeErr error
		for i, f := range files {
			path := filepath.Join(folder, names[i])
			fh, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
			if err == nil {
				_, err = fh.Write(f.Data)
				if cerr := fh.Close(); err == nil {
					err = cerr
				}
			}
			if err != nil {
				writeErr = err
				break
			}
			written = append(written, map[string]any{
				"format": f.Format, "name": names[i], "path": path,
				"bytes": len(f.Data),
			})
		}
		if writeErr != nil {
			for _, w := range written {
				_ = os.Remove(w["path"].(string))
			}
			if os.IsExist(writeErr) {
				continue
			}
			return nil, writeErr
		}
		return written, nil
	}
}

// visualizacao da folha a partir do .WXML gravado (web, quando o
// formato escolhido foi so .WXML e nao ha .ecgpack)
func viewFromWXML(data []byte, patient Patient) (*ecgpackView, error) {
	parsedPatient, records, _ := parseWXML(data)
	if len(records) == 0 {
		return nil, fmt.Errorf("WXML sem registros")
	}
	if patient.Name == "" {
		patient = parsedPatient
	}
	view := &ecgpackView{Patient: patient, SourceSystem: "wxml"}
	for _, rec := range records {
		leads := map[string][]float64{}
		for i, name := range rec.Leads {
			if i < len(rec.Values) {
				leads[canonicalLeadName(name)] = rec.Values[i]
			}
		}
		hr, _ := strconv.ParseFloat(rec.HeartRate, 64)
		view.Records = append(view.Records, ecgpackViewRecord{
			Index: rec.Index, SamplingRateHz: rec.SamplingRateHz,
			SamplesPerLead: rec.SamplesPerLead,
			DurationSecs:   float64(rec.SamplesPerLead) / float64(rec.SamplingRateHz),
			SignalStatus:   "decodificado", Leads: leads,
			LeadOrder:  append([]string{}, liveViewOrder...),
			ViewRateHz: float64(rec.SamplingRateHz),
			Calibrated: true, CountsPerMV: wxmlCountsPerMV,
			HeartRateBPM: hr,
		})
	}
	return view, nil
}
