package main

// Recalibracao curta entre pacientes (v0.19.5) e botao Troca de
// cabo no Teste de cabo.
//
// Problema relatado em teste real: cabo com defeito trocado por
// outro bom, mas o defeito parecia passar para o cabo novo; no
// programa do fabricante funcionava e, fechando e reabrindo o
// nosso, a leitura voltava normal. Ou seja: estado preso da sessao
// (calibracao/front-end assentado com o cabo ruim, trava de solto e
// buffer com amostras do cabo ruim). Fechar/reabrir resolvia porque
// refazia handshake + calibracao completa + assentamento.
//
// Agora Novo Exame (entre um paciente e outro) e o botao Troca de
// cabo disparam a mesma coisa sem fechar o programa: para a sessao,
// limpa trava/buffer, refaz handshake e calibracao completa do
// aparelho (Dynamis: reinicia a sessao/stream) e libera assim que o
// tracado estabiliza, sem esperar os 35 s fixos de assentamento:
// minimo de 5 s de leitura apos calibrar + 2 s estavel (sem
// saturacao, linha de base sem deriva e ruido baixo nas 12
// derivacoes). Se nao estabilizar, o teto continua 35 s e o aviso
// de qualidade/cabo continua valendo. O aviso fica so no rodape
// (status.recalibrating), sem cartao grande no centro.

import (
	"encoding/json"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"
)

// tempos da liberacao por estabilidade; variaveis para teste
var (
	settleFastMin       = 5 * time.Second
	settleStableFor     = 2 * time.Second
	settleStableWindow  = 2 * time.Second
	settleWatcherPeriod = 250 * time.Millisecond
)

// recalibrateBetweenPatients reinicia a sessao do aparelho atual
// com calibracao completa, limpando o estado que prendia o defeito
// do cabo anterior. Nao fecha o programa. Se ja estiver conectando/
// calibrando, so marca recalibracao (aviso no rodape) sem reiniciar
// de novo. Gravando registro, recusa.
func recalibrateBetweenPatients() (bool, string) {
	dynCap.mu.Lock()
	if dynCap.recording > 0 {
		dynCap.mu.Unlock()
		return false, "ha um registro em andamento. Aguarde terminar antes de recalibrar."
	}
	if dynCap.replay {
		dynCap.mu.Unlock()
		return false, "reproducao de arquivo nao recalibra aparelho."
	}
	if dynCap.state == dynStateConnecting {
		dynCap.recalibrating = true
		msg := dynCap.message
		dynCap.mu.Unlock()
		if msg == "" {
			msg = "Recalibrando o aparelho…"
		}
		return true, msg
	}
	if dynCap.state == dynStateStopping {
		dynCap.mu.Unlock()
		return false, "o aparelho esta parando. Aguarde e clique de novo."
	}
	selection := dynCap.selectionLocked()
	device := dynCap.deviceLocked()
	port := dynCap.port
	// limpa o estado preso do cabo/paciente anterior
	dynCap.looseLatched = false
	dynCap.looseLeadNames = nil
	dynCap.looseNeedsReconnect = false
	dynCap.looseConfirmed = false
	dynCap.cleanSince = time.Time{}
	dynCap.looseCleanSince = time.Time{}
	dynCap.recoveryStage = 0
	dynCap.shortResetting = false
	dynCap.shortResetEvalUntil = time.Time{}
	dynCap.dwellStep = 0
	dynCap.auto.reset()
	dynCap.clearBufferLocked()
	dynCap.calibration = nil
	dynCap.readyAt = time.Time{}
	dynCap.readyTotal = 0
	dynCap.settleStableSince = time.Time{}
	dynCap.settleReleasedEarly = false
	dynCap.recalibrating = true
	dynCap.wantRunning = true
	dynCap.retryAttempt = 0
	dynCap.retryAt = time.Time{}
	dynCap.mu.Unlock()

	if selection == deviceAuto || isUSBDevice(device) {
		port = ""
	} else if device == deviceDynamis && !strings.HasPrefix(port, "COM") {
		port = dynSavedPort()
	} else if device == deviceWinCardio && port == "" {
		port = wcSavedPort()
	}
	// mantem a escolha (auto continua auto; aparelho fixo, o mesmo)
	target := selection
	if target == "" {
		target = device
	}
	gen := dynCap.beginTransitionDevice(port, false, target)
	if gen == 0 {
		dynCap.mu.Lock()
		dynCap.recalibrating = true // ja ha transicao: aviso no rodape
		dynCap.mu.Unlock()
		return true, "Recalibrando o aparelho…"
	}
	dynCap.mu.Lock()
	dynCap.message = "Recalibrando para o próximo paciente…"
	dynCap.mu.Unlock()
	diagEvent("recalibracao entre pacientes/troca de cabo: sessao reiniciada com calibracao completa, sem fechar o programa")
	go startSessionForDevice(gen, port)
	return true, "Recalibrando para o próximo paciente… o aviso fica no rodapé e libera assim que o traçado estabilizar."
}

// POST /api/dynamis/recalibrar (executavel)
func handleDynamisRecalibrar(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	// corpo opcional {"motivo":"novo-exame"|"troca-de-cabo"}: so log
	var req struct {
		Motivo string `json:"motivo"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	ok, msg := recalibrateBetweenPatients()
	if !ok {
		writeJSON(w, 409, map[string]any{"error": msg, "status": dynCap.status()})
		return
	}
	if req.Motivo == "troca-de-cabo" {
		diagEvent("recalibracao pedida pelo botao Troca de cabo")
	}
	writeJSON(w, 200, map[string]any{"ok": msg, "status": dynCap.status()})
}

// POST /api/cliente/recalibrar e /api/ponte/recalibrar (web da
// Unidade): manda o comando ao agente local; sem agente, inicia o
// agente (calibracao completa na abertura da sessao).
func (s *pilotoServer) handleClientRecalibrar(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	if s.recordingExam() {
		writeJSON(w, 409, map[string]string{"error": "ha um exame registrando. Aguarde terminar antes de recalibrar."})
		return
	}
	s.mu.Lock()
	agent := s.agentOnlineLocked()
	if agent != nil {
		agent.Commands = append(agent.Commands, pilotoCommand{Type: "recalibrar"})
	}
	s.mu.Unlock()
	if agent == nil {
		if s.onClientLogin != nil {
			dynCap.mu.Lock()
			dynCap.recalibrating = true
			dynCap.mu.Unlock()
			go s.onClientLogin()
			writeJSON(w, 200, map[string]any{"ok": true,
				"mensagem": "Recalibrando para o próximo paciente… o aviso fica no rodapé."})
			return
		}
		writeJSON(w, 409, map[string]string{"error": "nenhum agente local conectado para recalibrar o aparelho."})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true,
		"mensagem": "Recalibrando para o próximo paciente… o aviso fica no rodapé e libera assim que o traçado estabilizar."})
}

func (s *pilotoServer) recordingExam() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.recordingExamLocked()
}

// tracado estavel para liberar antes dos 35 s? Janela de 2 s da
// sessao atual: nenhuma derivacao saturada de forma relevante,
// linha de base sem deriva entre as metades, ruido baixo e nivel
// dentro da faixa. Chamar com o mutex segurado.
func (c *dynCapture) settleStableLocked() bool {
	rate := c.sampleRateLocked()
	win := int(settleStableWindow.Seconds() * float64(rate))
	if win < rate || c.sessionSamples < int64(win) {
		return false
	}
	samples, _ := c.lastSessionLocked(win)
	if len(samples) < win {
		return false
	}
	counts := float64(deviceCountsPerMV(c.deviceLocked()))
	if counts <= 0 {
		counts = 200
	}
	driftMax := 0.3 * counts   // 0,3 mV de deriva da linha de base
	levelMax := 5 * counts     // mediana fora de +-5 mV = fora da faixa
	noiseMax := 25 * (counts / 200) * (300 / float64(rate))
	half := len(samples) / 2
	for lead := 0; lead < 12; lead++ {
		sat := 0
		vals := make([]float64, len(samples))
		diffSum := 0.0
		for i, sm := range samples {
			if sm.sat&(1<<uint(lead)) != 0 {
				sat++
			}
			vals[i] = float64(sm.leads[lead])
			if i > 0 {
				diffSum += math.Abs(vals[i] - vals[i-1])
			}
		}
		if float64(sat) > 0.02*float64(len(samples)) {
			return false
		}
		if diffSum/float64(len(samples)-1) > noiseMax {
			return false
		}
		med1 := medianFloat(vals[:half])
		med2 := medianFloat(vals[half:])
		if math.Abs(med2-med1) > driftMax {
			return false
		}
		if math.Abs(med2) > levelMax {
			return false
		}
	}
	return true
}

func medianFloat(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	sorted := append([]float64{}, vals...)
	sort.Float64s(sorted)
	return sorted[len(sorted)/2]
}

// segundos reais ate liberar (v0.19.12): a contagem exibida tem
// de bater com a espera real. Sem tracado estavel, conta ate o
// teto do assentamento (readyAt, 35 s): nao trava em 0 esperando
// o teto. Com o tracado estavel contando, conta ate a liberacao
// antecipada (estavel pelo tempo exigido, respeitado o minimo).
// Se desestabilizar, volta a contar ate o teto. -1 fora do
// assentamento.
func (c *dynCapture) settleSecondsLeftLocked(now time.Time) int {
	if c.phase != "assentando" || c.readyAt.IsZero() {
		return -1
	}
	deadline := c.readyAt
	if !c.settleStableSince.IsZero() {
		early := c.settleStableSince.Add(settleStableFor)
		if !c.startedAt.IsZero() {
			if min := c.startedAt.Add(settleFastMin); early.Before(min) {
				early = min
			}
		}
		if early.Before(deadline) {
			deadline = early
		}
	}
	left := deadline.Sub(now)
	if left <= 0 {
		return 0
	}
	return int(math.Ceil(left.Seconds()))
}
