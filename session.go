package main

// Sessoes de captura dos dois aparelhos e troca de aparelho.
//
// Dynamis e WinCardio v5 sao ambos FTDI VID_0403&PID_6001 e a COM muda
// conforme a porta USB: nenhum dos dois presume a porta. O programa
// lista as FTDI presentes e tenta o handshake do aparelho selecionado
// nas candidatas (porta salva primeiro); so segue com a que responder
// corretamente. No v5, a calibracao so roda depois do handshake I
// confirmado, para nunca calibrar o aparelho errado.

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// injetaveis para teste com serial falsa
var (
	openSerialFunc    = openSerialOpts
	listFTDIPortsFunc = listFTDIPorts
)

// candidatas FTDI presentes ordenadas; sem deteccao (fora do Windows
// ou registro ilegivel), cai para a porta preferida/salva
func deviceCandidates(preferred string) []ftdiPort {
	cands, err := listFTDIPortsFunc()
	if err != nil || len(cands) == 0 {
		if preferred != "" {
			return []ftdiPort{{Port: preferred, LatencyMS: -1}}
		}
		return nil
	}
	return orderCandidates(cands, preferred)
}

func (c *dynCapture) aborted(gen int64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.gen != gen
}

func (c *dynCapture) setPhase(gen int64, phase, message string) {
	c.mu.Lock()
	if c.gen == gen {
		c.phase = phase
		if message != "" {
			c.message = message
		}
	}
	c.mu.Unlock()
}

// prepara o buffer para a sessao: trocou de aparelho, limpa (taxas
// diferentes nao se misturam); mesmo aparelho, preserva (v0.3.9)
func (c *dynCapture) prepareBufferLocked(device string) {
	if c.bufferDevice != "" && c.bufferDevice != device {
		c.clearBufferLocked()
	} else {
		c.resetLocked()
	}
	c.bufferDevice = device
	c.calibration = nil
	c.readyTotal = c.total
}

// ---------- sessao WinCardio v5 ----------

func wcStartSession(gen int64, preferred string) {
	dynCap.stopPrevious()
	dynCap.mu.Lock()
	dynCap.prepareBufferLocked(deviceWinCardio)
	dynCap.mu.Unlock()
	if preferred == "" {
		preferred = wcSavedPort()
	}
	cands := deviceCandidates(preferred)
	names := []string{}
	for _, c := range cands {
		names = append(names, c.Port)
	}
	dynCap.mu.Lock()
	dynCap.candidates = names
	dynCap.mu.Unlock()
	if len(cands) == 0 {
		dynCap.fail(gen, "nenhuma porta COM do WinCardio v5 encontrada. Confira: aparelho conectado no USB e programa WinCardio fechado.")
		return
	}
	var sp serialPort
	var chosen ftdiPort
	for _, cand := range cands {
		if dynCap.aborted(gen) {
			return
		}
		dynCap.setPhase(gen, "procurando", "Procurando o WinCardio v5 na "+cand.Port+"…")
		p, err := openSerialFunc(cand.Port, wcBaud, true)
		if err != nil {
			diagEvent("v5: nao abriu %s: %v", cand.Port, err)
			continue
		}
		if wcHandshake(p, func() bool { return dynCap.aborted(gen) }) {
			sp, chosen = p, cand
			break
		}
		_ = wcWriteByte(p, 'P')
		_ = p.Close()
		diagEvent("v5: %s nao respondeu ao handshake I (pode ser o Dynamis)", cand.Port)
	}
	if sp == nil {
		if dynCap.aborted(gen) {
			return
		}
		dynCap.fail(gen, "o WinCardio v5 nao respondeu em nenhuma porta ("+strings.Join(names, ", ")+"). Confira: aparelho ligado e conectado, programa WinCardio fechado.")
		return
	}
	port := chosen.Port
	diagEvent("v5: handshake confirmado na %s, latencia %d ms (alvo %d ms)", port, chosen.LatencyMS, wcLatencyMS)
	dynCap.mu.Lock()
	dynCap.port = port
	dynCap.latencyMS = chosen.LatencyMS
	dynCap.latencyInstance = chosen.InstancePath
	dynCap.mu.Unlock()

	cal, err := wcCalibrate(sp, func() bool { return dynCap.aborted(gen) },
		func(phase, message string) { dynCap.setPhase(gen, phase, message) })
	if err != nil {
		_ = wcWriteByte(sp, 'P')
		_ = sp.Close()
		if dynCap.aborted(gen) {
			return
		}
		dynCap.fail(gen, "calibracao do WinCardio v5 falhou na "+port+": "+err.Error()+" Confira os cabos/eletrodos e tente de novo.")
		return
	}
	if err := wcWriteByte(sp, 'O'); err != nil {
		_ = sp.Close()
		dynCap.fail(gen, "erro ao iniciar o tracado do WinCardio v5: "+err.Error())
		return
	}
	settle := wcSettle()
	stopCh := make(chan struct{})
	doneCh := make(chan struct{})
	dynCap.mu.Lock()
	if dynCap.gen != gen {
		dynCap.mu.Unlock()
		_ = wcWriteByte(sp, 'P')
		_ = sp.Close()
		return
	}
	dynCap.state = dynStateRunning
	dynCap.noteSessionStartedLocked()
	dynCap.calibration = &cal
	dynCap.readyAt = time.Now().Add(settle)
	dynCap.readyTotal = 0 // atualizado quando o assentamento termina
	dynCap.phase = "assentando"
	dynCap.message = fmt.Sprintf("Preparando o WinCardio v5… o tracado enquadra em %d s.", int(settle/time.Second))
	dynCap.startedAt = time.Now()
	dynCap.serial = sp
	dynCap.stopCh, dynCap.doneCh = stopCh, doneCh
	dynCap.mu.Unlock()

	cfg.WinCardioPort = port
	noteWorkedDevice(deviceWinCardio)
	go deviceReadLoop(gen, sp, stopCh, doneCh, &wcParser{cal: cal})
	go settleWatcher(gen, "WinCardio v5", port, 200)
}

// assentamento apos calibrar (v5, v6 e Rev 2): libera assim que o
// tracado estabiliza (v0.19.5, minimo + estabilidade, sem esperar
// os 35 s fixos); sem estabilizar, o teto continua sendo o tempo
// de assentamento configurado. Aviso so no rodape quando e
// recalibracao entre pacientes/troca de cabo.
func settleWatcher(gen int64, deviceName, port string, countsPerMV int) {
	ticker := time.NewTicker(settleWatcherPeriod)
	defer ticker.Stop()
	for {
		now := time.Now()
		dynCap.mu.Lock()
		if dynCap.gen != gen || dynCap.state != dynStateRunning {
			dynCap.mu.Unlock()
			return
		}
		left := time.Until(dynCap.readyAt)
		early := false
		if left > 0 && !dynCap.startedAt.IsZero() &&
			now.Sub(dynCap.startedAt) >= settleFastMin {
			if dynCap.settleStableLocked() {
				if dynCap.settleStableSince.IsZero() {
					dynCap.settleStableSince = now
				}
				early = now.Sub(dynCap.settleStableSince) >= settleStableFor
			} else {
				dynCap.settleStableSince = time.Time{}
			}
		}
		if left <= 0 || early {
			dynCap.phase = "pronto"
			dynCap.readyAt = now
			dynCap.settleReleasedEarly = early
			if early {
				// a janela estavel ja conta como tracado assentado
				rate := int64(dynCap.sampleRateLocked())
				dynCap.readyTotal = dynCap.total - int64(settleStableWindow.Seconds())*rate
				if dynCap.readyTotal < dynCap.gapAtTotal {
					dynCap.readyTotal = dynCap.gapAtTotal
				}
			} else {
				dynCap.readyTotal = dynCap.total
			}
			wasRecal := dynCap.recalibrating
			dynCap.recalibrating = false
			if wasRecal {
				dynCap.message = fmt.Sprintf("%s recalibrado e pronto na %s (%d contagens/mV).", deviceName, port, countsPerMV)
			} else {
				dynCap.message = fmt.Sprintf("%s pronto na %s (calibrado, %d contagens/mV).", deviceName, port, countsPerMV)
			}
			dynCap.mu.Unlock()
			if early {
				diagEvent("%s: tracado estavel, liberado sem esperar o assentamento completo na %s", deviceName, port)
			} else {
				diagEvent("%s: assentamento terminado na %s, pronto para registrar", deviceName, port)
			}
			return
		}
		// contagem exibida = espera real (v0.19.12): estavel
		// contando, libera em X s; sem estabilizar, no maximo em
		// X s (teto do assentamento), sem travar em 0
		leftSec := dynCap.settleSecondsLeftLocked(now)
		stable := !dynCap.settleStableSince.IsZero()
		if dynCap.recalibrating {
			if stable {
				dynCap.message = fmt.Sprintf("Recalibrando o %s para o próximo paciente… traçado estável, libera em %d s.", deviceName, leftSec)
			} else {
				dynCap.message = fmt.Sprintf("Recalibrando o %s para o próximo paciente… aguardando o traçado estabilizar; libera no máximo em %d s.", deviceName, leftSec)
			}
		} else {
			if stable {
				dynCap.message = fmt.Sprintf("Preparando o %s… traçado estável, libera em %d s.", deviceName, leftSec)
			} else {
				dynCap.message = fmt.Sprintf("Preparando o %s… aguardando o traçado estabilizar; libera no máximo em %d s.", deviceName, leftSec)
			}
		}
		dynCap.mu.Unlock()
		<-ticker.C
	}
}

// ---------- troca de aparelho e latencia ----------

// POST /api/device {"device":"dynamis"|"wincardio-v5"|"wincardio-v6"|"wincardio-rev2"|"auto"}: persiste a
// escolha; se estava lendo (ou tentando), para o anterior com
// seguranca e inicia o novo. Parado, so troca a escolha.
func handleDeviceSwitch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	var req struct {
		Device string `json:"device"`
		Port   string `json:"port"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	device := req.Device
	if device != deviceWinCardio && device != deviceWinCardioV6 && device != deviceWinCardioRev2 && device != deviceDynamis && device != deviceAuto {
		writeJSON(w, 400, map[string]string{"error": "aparelho desconhecido"})
		return
	}
	cfg.Device = device
	_ = saveConfig()
	dynCap.mu.Lock()
	wasActive := dynCap.wantRunning || dynCap.state == dynStateRunning ||
		dynCap.state == dynStateConnecting || dynCap.state == dynStateError
	sameDevice := dynCap.selectionLocked() == device && dynCap.state == dynStateRunning
	dynCap.mu.Unlock()
	if sameDevice {
		writeJSON(w, 200, map[string]any{"ok": "O " + deviceDisplayName(device) + " ja esta lendo.", "status": dynCap.status()})
		return
	}
	if !wasActive {
		dynCap.mu.Lock()
		dynCap.selection = device
		if device != deviceAuto {
			dynCap.device = device
		}
		dynCap.detectedAuto = false
		dynCap.bothDetected = false
		dynCap.detectNote = ""
		dynCap.phase = ""
		dynCap.message = "Aparelho escolhido: " + deviceDisplayName(device) + ". Clique em Conectar e iniciar."
		dynCap.mu.Unlock()
		writeJSON(w, 200, map[string]any{"ok": "Aparelho escolhido: " + deviceDisplayName(device) + ".", "status": dynCap.status()})
		return
	}
	port := strings.ToUpper(strings.TrimSpace(req.Port))
	if device == deviceAuto || isUSBDevice(device) {
		port = "" // automatico sonda; USB sem porta COM
	}
	if device == deviceDynamis && !strings.HasPrefix(port, "COM") {
		port = dynSavedPort()
	}
	if device == deviceWinCardio && port == "" {
		port = wcSavedPort()
	}
	dynCap.mu.Lock()
	dynCap.auto.reset()
	dynCap.wantRunning = true
	dynCap.retryAttempt = 0
	dynCap.retryAt = time.Time{}
	// invalida a sessao anterior para a troca ser imediata mesmo se
	// ela estiver conectando/calibrando
	dynCap.gen++
	dynCap.state = dynStateStopped
	dynCap.mu.Unlock()
	gen := dynCap.beginTransitionDevice(port, false, device)
	if gen == 0 {
		writeJSON(w, 200, map[string]any{"ok": "Ja ha uma operacao em andamento…", "status": dynCap.status()})
		return
	}
	diagEvent("troca de aparelho para %s", deviceDisplayName(device))
	go startSessionForDevice(gen, port)
	writeJSON(w, 200, map[string]any{
		"ok":     "Trocando para o " + deviceDisplayName(device) + "…",
		"status": dynCap.status(),
	})
}

// POST /api/device/latency: pede a confirmacao de administrador do
// Windows para registrar a latencia de 8 ms na porta atual do v5. So
// roda com clique do usuario; nada e gravado sem a confirmacao.
func handleApplyLatency(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	dynCap.mu.Lock()
	device := dynCap.deviceLocked()
	port := dynCap.port
	instance := dynCap.latencyInstance
	current := dynCap.latencyMS
	dynCap.mu.Unlock()
	if device != deviceWinCardio || instance == "" || port == "" {
		writeJSON(w, 400, map[string]string{"error": "conecte o WinCardio v5 primeiro para saber qual porta ajustar"})
		return
	}
	if current == wcLatencyMS {
		writeJSON(w, 200, map[string]any{"ok": fmt.Sprintf("A latencia da %s ja esta em %d ms.", port, wcLatencyMS), "status": dynCap.status()})
		return
	}
	if err := relaunchElevatedForLatency(ftdiPort{Port: port, InstancePath: instance, LatencyMS: current}, wcLatencyMS); err != nil {
		writeJSON(w, 500, map[string]string{"error": err.Error()})
		return
	}
	diagEvent("v5: pedida confirmacao de administrador para latencia %d ms na %s (atual %d ms)", wcLatencyMS, port, current)
	writeJSON(w, 200, map[string]any{
		"ok":     fmt.Sprintf("Confirme na janela do Windows para aplicar a latencia de %d ms na %s. Depois clique em Reconectar aparelho; se continuar diferente, tire e recoloque o cabo USB (a porta pode mudar e o programa acha sozinho).", wcLatencyMS, port),
		"status": dynCap.status(),
	})
}

var _ = hex.EncodeToString
