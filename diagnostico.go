package main

// Botao Diagnostico (v0.9.9): captura delimitada pelo usuario para
// investigar falha no aparelho real (ex.: recuperacao curta do
// Dynamis). Dentro do painel: "Iniciar captura de diagnostico" e
// "Finalizar gravacao e gerar relatorio". Enquanto captura, entram
// no relatorio a linha de estado de 1 em 1 s (aparelho, porta,
// flags, saturadas, trava, plausibilidade, etapa da recuperacao,
// tempos, pacotes/perdidos) e todos os eventos do log de
// diagnostico (etapa 1/2 reset curto, etapa 2/2 fechar/reabrir,
// deteccao, erros). Ao finalizar, gera um .txt em Downloads para
// baixar/enviar.
//
// Privacidade: o relatorio NUNCA leva dado de paciente, CPF, nota,
// senha, chave/token da API nem serial do aparelho. Alem de so
// coletar estado do aparelho/tela, toda linha passa por
// sanitizarDiagnostico antes de entrar no arquivo.

import (
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// teto de linhas da captura (1/s + eventos): ~8 h; acima disso as
// mais antigas saem e o relatorio avisa quantas foram descartadas
const diagCaptureMaxLines = 30000

// ---------- sanitizacao ----------

var (
	diagReCPF       = regexp.MustCompile(`\d{3}\.\d{3}\.\d{3}-\d{2}`)
	diagReEmail     = regexp.MustCompile(`[\w.+-]+@[\w-]+\.[\w.-]+`)
	diagReBearer    = regexp.MustCompile(`(?i)\b(bearer)\s+\S+`)
	diagReSegredo   = regexp.MustCompile(`(?i)\b(api[_-]?key|token|senha|password|chave|authorization)\b(\s*[:=]\s*|\s+)\S+`)
	diagRePaciente  = regexp.MustCompile(`(?i)\b(paciente|nome|cpf|nota|nascimento)\b(\s*[:=]\s*|\s+)\S+(?:\s+\S+){0,3}`)
	diagReSerial    = regexp.MustCompile(`(?i)\b(serial|serie|série|numero de serie|número de série)\b(\s*[:=]\s*|\s+)\S+`)
	diagReWinUser   = regexp.MustCompile(`(?i)([a-z]:\\users\\)[^\\\s"']+`)
	diagReHome      = regexp.MustCompile(`(/home/|/users/)[^/\s"']+`)
	diagReUSBSerial = regexp.MustCompile(`(?i)(usb#vid_[^&\s#]+&pid_[^&\s#]+#)[^#\s"']+`)
	diagReURL       = regexp.MustCompile(`(?i)https?://[^\s"']+`)
	diagReDigitos   = regexp.MustCompile(`\b\d{11,}\b`)
	diagReHexLongo  = regexp.MustCompile(`\b[0-9a-fA-F]{24,}\b`)
)

// sanitizarDiagnostico remove qualquer resto sensivel de uma linha
// antes de ela entrar no relatorio enviavel.
func sanitizarDiagnostico(linha string) string {
	s := linha
	s = diagReCPF.ReplaceAllString(s, "[removido]")
	s = diagReEmail.ReplaceAllString(s, "[removido]")
	s = diagReBearer.ReplaceAllString(s, "$1 [removido]")
	s = diagReSegredo.ReplaceAllString(s, "$1 [removido]")
	s = diagRePaciente.ReplaceAllString(s, "$1 [removido]")
	s = diagReSerial.ReplaceAllString(s, "$1 [removido]")
	s = diagReWinUser.ReplaceAllString(s, "${1}[removido]")
	s = diagReHome.ReplaceAllString(s, "${1}[removido]")
	s = diagReUSBSerial.ReplaceAllString(s, "${1}[removido]")
	s = diagReURL.ReplaceAllString(s, "[url removida]")
	s = diagReDigitos.ReplaceAllString(s, "[removido]")
	s = diagReHexLongo.ReplaceAllString(s, "[removido]")
	return s
}

// ---------- snapshot de estado ----------

// estatisticas por derivacao nas ultimas amostras da sessao atual
// (ate 3 s): pico a pico, desvio, diff medio, media, % saturada e
// plausibilidade (criterio calibrado no Dynamis; nos outros
// aparelhos a plausibilidade sai como n/a, as estatisticas valem).
// Chamar com c.mu segurado.
func (c *dynCapture) diagLeadStatsLocked() string {
	rate := c.sampleRateLocked()
	if rate <= 0 {
		rate = dynSampleRateHz
	}
	samples, _ := c.lastSessionLocked(3 * rate)
	n := len(samples)
	if n == 0 {
		return "  (sem amostras na sessao atual)"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "  janela: ultimas %d amostras da sessao (%.1f s a %d Hz)\r\n", n, float64(n)/float64(rate), rate)
	for i, name := range dynLeadNames {
		min, max := math.Inf(1), math.Inf(-1)
		sum, diffSum := 0.0, 0.0
		prev := 0.0
		sat := 0
		for j, sm := range samples {
			v := float64(sm.leads[i])
			if v < min {
				min = v
			}
			if v > max {
				max = v
			}
			sum += v
			if j > 0 {
				diffSum += math.Abs(v - prev)
			}
			prev = v
			if sm.sat&(1<<uint(i)) != 0 {
				sat++
			}
		}
		mean := sum / float64(n)
		varSum := 0.0
		for _, sm := range samples {
			d := float64(sm.leads[i]) - mean
			varSum += d * d
		}
		std := math.Sqrt(varSum / float64(n))
		diff := 0.0
		if n > 1 {
			diff = diffSum / float64(n-1)
		}
		plausivel := "n/a"
		if c.deviceLocked() == deviceDynamis {
			plausivel = fmt.Sprintf("%v", c.leadPlausibleLocked(i))
		}
		fmt.Fprintf(&b, "  %-4s pico_a_pico=%.0f desvio=%.0f diff_medio=%.1f media=%.0f saturacao=%.0f%% plausivel=%s\r\n",
			name, max-min, std, diff, mean, 100*float64(sat)/float64(n), plausivel)
	}
	return strings.TrimRight(b.String(), "\r\n")
}

// foto completa do estado num instante (inicio e fim da captura).
func (c *dynCapture) diagSnapshot(now time.Time) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	device := c.deviceLocked()
	selection := c.selectionLocked()
	evalLeft := -1
	if c.recoveryStage == 1 && !c.shortResetEvalUntil.IsZero() {
		evalLeft = int(time.Until(c.shortResetEvalUntil).Seconds())
		if evalLeft < 0 {
			evalLeft = 0
		}
	}
	sessaoHa := -1
	if !c.startedAt.IsZero() && c.state == dynStateRunning {
		sessaoHa = int(now.Sub(c.startedAt).Seconds())
	}
	ultimaAmostraHa := -1
	if !c.lastSampleAt.IsZero() {
		ultimaAmostraHa = int(now.Sub(c.lastSampleAt).Seconds())
	}
	estavelHa := -1
	if !c.cleanSince.IsZero() {
		estavelHa = int(now.Sub(c.cleanSince).Seconds())
	}
	var b strings.Builder
	fmt.Fprintf(&b, "aparelho=%s (%s) selecao=%s (%s) fase=%s estado=%s porta=%s replay=%v\r\n",
		device, deviceDisplayName(device), selection, deviceDisplayName(selection), c.phase, c.state, c.port, c.replay)
	fmt.Fprintf(&b, "flags=0x%02X flags_anormais=%v saturadas=%v trava_solto=%v derivacoes_travadas=%v esperando_reconexao=%v solto_confirmado=%v sinal_plausivel=%v\r\n",
		c.lastFlags, c.flagsAbnormalLocked(), c.saturatedLeadsLocked(), c.looseLatched, c.looseLeadNames,
		c.looseNeedsReconnect, c.looseConfirmed, c.state == dynStateRunning && c.looseSignalPlausibleLocked())
	fmt.Fprintf(&b, "recuperacao: etapa=%d reset_curto_em_andamento=%v avaliando_reset_curto_restam=%ds tentativa_auto=%d auto_em=%ds pausa_descarga_usada=%ds proxima_pausa=%ds reconexao_automatica=%v\r\n",
		c.recoveryStage, c.shortResetting, evalLeft, c.auto.attempt, c.auto.secondsLeft(now),
		int(c.dwellUsed/time.Second), int(c.nextDwellLocked()/time.Second), dynAutoReconnectEnabled())
	fmt.Fprintf(&b, "tempos: sessao_rodando_ha=%ds ultima_amostra_ha=%ds plausivel_estavel_ha=%ds (limpa a trava com %s) amostras_sessao=%d buffer=%d taxa=%dHz contagens_por_mv=%d\r\n",
		sessaoHa, ultimaAmostraHa, estavelHa, dynLooseRecoveredStableFor, c.sessionSamples, c.count, c.sampleRateLocked(), deviceCountsPerMV(device))
	fmt.Fprintf(&b, "pacotes=%d perdidos=%d ressincronizacoes=%d descartados=%d total_amostras=%d gravando_registro=%v registros_pendentes=%d\r\n",
		c.packets, c.lost, c.resyncs, c.discarded, c.total, c.recording > 0, pendingCount())
	fmt.Fprintf(&b, "filtros_tela: 60hz=%v muscular=%v\r\n",
		cfg.Filter60Hz == nil || *cfg.Filter60Hz, cfg.FilterMuscular == nil || *cfg.FilterMuscular)
	fmt.Fprintf(&b, "ultimo_erro=%q\r\n", c.lastErr)
	fmt.Fprintf(&b, "mensagem_tela=%q\r\n", c.message)
	b.WriteString("derivacoes:\r\n")
	b.WriteString(c.diagLeadStatsLocked())
	return sanitizarDiagnostico(b.String())
}

// ---------- captura delimitada ----------

func (c *dynCapture) diagCaptureStatus() map[string]any {
	c.diagMu.Lock()
	defer c.diagMu.Unlock()
	st := map[string]any{
		"active":  c.diagCaptureOn.Load(),
		"lines":   len(c.diagCaptureLines),
		"dropped": c.diagCaptureDropped,
	}
	if !c.diagCaptureStartedAt.IsZero() {
		st["started_at"] = c.diagCaptureStartedAt.Format("2006-01-02 15:04:05")
		if c.diagCaptureOn.Load() {
			st["elapsed_seconds"] = int(time.Since(c.diagCaptureStartedAt).Seconds())
		}
	}
	if c.diagLastReportName != "" {
		st["last_report_name"] = c.diagLastReportName
	}
	return st
}

func handleDiagnosticoStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, dynCap.diagCaptureStatus())
}

func handleDiagnosticoIniciar(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "use POST"})
		return
	}
	now := time.Now()
	snapshot := dynCap.diagSnapshot(now)
	dynCap.diagMu.Lock()
	if dynCap.diagCaptureOn.Load() {
		dynCap.diagMu.Unlock()
		writeJSON(w, 409, map[string]string{"error": "a captura de diagnostico ja esta rodando; reproduza o problema e finalize para gerar o relatorio"})
		return
	}
	dynCap.diagCaptureStartedAt = now
	dynCap.diagCaptureLines = nil
	dynCap.diagCaptureDropped = 0
	dynCap.diagCaptureStartSnapshot = snapshot
	dynCap.diagCaptureOn.Store(true)
	dynCap.diagMu.Unlock()
	diagEvent("captura de diagnostico INICIADA pelo botao Diagnostico (reproduza o problema agora: soltar/reconectar a derivacao)")
	st := dynCap.diagCaptureStatus()
	st["ok"] = "Captura de diagnostico iniciada. Reproduza o problema (ex.: solte e reconecte a derivacao) e depois finalize para gerar o relatorio. Pode fechar este painel: a captura continua."
	writeJSON(w, 200, st)
}

// monta o relatorio txt (sanitizado) da captura encerrada
func montarRelatorioDiagnostico(inicio, fim time.Time, snapshotInicial, snapshotFinal string, linhas []string, descartadas int) string {
	var b strings.Builder
	b.WriteString("Relatorio de diagnostico - ECG Desktop\r\n")
	b.WriteString("======================================\r\n")
	fmt.Fprintf(&b, "versao do programa: %s\r\n", appVersion)
	fmt.Fprintf(&b, "sistema: %s/%s\r\n", runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(&b, "captura iniciada em: %s\r\n", inicio.Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&b, "captura finalizada em: %s\r\n", fim.Format("2006-01-02 15:04:05"))
	fmt.Fprintf(&b, "duracao da captura: %s\r\n", fim.Sub(inicio).Round(time.Second))
	b.WriteString("privacidade: sem dado de paciente, CPF, nota, senha, chave/token ou serial do aparelho; so estado do aparelho e da tela.\r\n")
	b.WriteString("como ler: 1 linha de estado por segundo + linhas EVENTO (etapas da recuperacao, deteccao, erros).\r\n\r\n")

	// resumo rapido para achar a falha sem ler tudo
	conta := func(termos ...string) int {
		n := 0
		for _, l := range linhas {
			baixo := strings.ToLower(l)
			for _, t := range termos {
				if strings.Contains(baixo, t) {
					n++
					break
				}
			}
		}
		return n
	}
	b.WriteString("RESUMO\r\n------\r\n")
	fmt.Fprintf(&b, "linhas capturadas: %d (descartadas por teto: %d)\r\n", len(linhas), descartadas)
	fmt.Fprintf(&b, "eventos: %d\r\n", conta(" evento "))
	fmt.Fprintf(&b, "etapa 1/2 (reset curto sem fechar a porta): %d\r\n", conta("etapa 1/2"))
	fmt.Fprintf(&b, "etapa 2/2 / fechar e reabrir a porta (fallback): %d\r\n", conta("etapa 2/2", "fechar/reabrir", "fechando e reabrindo"))
	fmt.Fprintf(&b, "linhas com erro/falha: %d\r\n", conta("falhou", "falha", "erro"))
	fmt.Fprintf(&b, "linhas com derivacao solta confirmada: %d\r\n", conta("solto_confirmado=true"))
	fmt.Fprintf(&b, "linhas com sinal plausivel: %d\r\n\r\n", conta("sinal_plausivel=true"))

	b.WriteString("ESTADO NO INICIO DA CAPTURA\r\n---------------------------\r\n")
	b.WriteString(snapshotInicial + "\r\n\r\n")
	b.WriteString("LINHAS DA CAPTURA (1 por segundo + eventos)\r\n-------------------------------------------\r\n")
	if len(linhas) == 0 {
		b.WriteString("(nenhuma linha capturada)\r\n")
	}
	for _, l := range linhas {
		b.WriteString(sanitizarDiagnostico(l) + "\r\n")
	}
	b.WriteString("\r\nESTADO NO FIM DA CAPTURA\r\n------------------------\r\n")
	b.WriteString(snapshotFinal + "\r\n\r\n")
	b.WriteString("Fim do relatorio. Envie este arquivo txt para analise.\r\n")
	return b.String()
}

func handleDiagnosticoFinalizar(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "use POST"})
		return
	}
	if !dynCap.diagCaptureOn.Load() {
		writeJSON(w, 409, map[string]string{"error": "nenhuma captura de diagnostico rodando; clique em Iniciar captura de diagnostico primeiro"})
		return
	}
	diagEvent("captura de diagnostico FINALIZADA pelo botao Diagnostico; gerando relatorio")
	fim := time.Now()
	snapshotFinal := dynCap.diagSnapshot(fim)

	dynCap.diagMu.Lock()
	inicio := dynCap.diagCaptureStartedAt
	linhas := append([]string{}, dynCap.diagCaptureLines...)
	descartadas := dynCap.diagCaptureDropped
	snapshotInicial := dynCap.diagCaptureStartSnapshot
	dynCap.diagCaptureOn.Store(false)
	dynCap.diagCaptureLines = nil
	dynCap.diagCaptureDropped = 0
	dynCap.diagCaptureStartSnapshot = ""
	dynCap.diagMu.Unlock()

	relatorio := montarRelatorioDiagnostico(inicio, fim, snapshotInicial, snapshotFinal, linhas, descartadas)
	nome := "diagnostico-ecg-" + fim.Format("20060102-150405") + ".txt"

	// guarda a ultima copia para baixar de novo se salvar falhar
	dynCap.diagMu.Lock()
	dynCap.diagLastReport = relatorio
	dynCap.diagLastReportName = nome
	dynCap.diagMu.Unlock()

	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename="+nome)
		_, _ = w.Write([]byte(relatorio))
		return
	}
	dir := downloadsDir()
	if err := os.MkdirAll(dir, 0755); err != nil {
		writeJSON(w, 500, map[string]string{"error": "nao consegui acessar a pasta Downloads: " + sanitizarDiagnostico(err.Error()) + ". O relatorio ficou guardado: baixe em /api/diagnostico/ultimo.txt"})
		return
	}
	path := filepath.Join(dir, nome)
	if err := os.WriteFile(path, []byte(relatorio), 0644); err != nil {
		writeJSON(w, 500, map[string]string{"error": "nao consegui gravar o relatorio em Downloads: " + sanitizarDiagnostico(err.Error()) + ". O relatorio ficou guardado: baixe em /api/diagnostico/ultimo.txt"})
		return
	}
	writeJSON(w, 200, map[string]any{
		"ok":               "Relatorio de diagnostico gerado em Downloads. Envie este arquivo txt para analise.",
		"path":             path,
		"name":             nome,
		"lines":            len(linhas),
		"duration_seconds": int(fim.Sub(inicio).Seconds()),
	})
}

// ultimo relatorio gerado, para baixar de novo (navegador ou se
// salvar em Downloads falhou)
func handleDiagnosticoUltimo(w http.ResponseWriter, r *http.Request) {
	dynCap.diagMu.Lock()
	relatorio := dynCap.diagLastReport
	nome := dynCap.diagLastReportName
	dynCap.diagMu.Unlock()
	if relatorio == "" {
		writeJSON(w, 404, map[string]string{"error": "nenhum relatorio de diagnostico gerado ainda nesta sessao"})
		return
	}
	if nome == "" {
		nome = "diagnostico-ecg.txt"
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", "attachment; filename="+nome)
	_, _ = w.Write([]byte(relatorio))
}
