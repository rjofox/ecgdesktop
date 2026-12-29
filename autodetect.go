package main

// Deteccao automatica do aparelho (v0.5.2), a criterio do usuario:
// opcao "Automatico" no seletor da Configuracao. A escolha salva
// continua valendo; automatico so quando ele selecionar.
//
// Dynamis e WinCardio v5 sao ambos FTDI VID_0403&PID_6001, entao o
// nome no Windows nao separa. O WinCardio v6 e USB nativo
// (VID_14E6/PID_0004, sem COM). A identificacao e pela assinatura
// exata da resposta de cada um:
//   - WinCardio v5: mais de 19 bytes 'I' seguidos a 57600 (handshake P/I)
//   - Dynamis: resposta completa de 23 bytes ao quadro combinado a
//     460800, com a estrutura conhecida dos dois quadros
//   - WinCardio v6: presenca USB VID/PID + mais de 19 bytes 'I'
//     seguidos no handshake (configuracao AN571, sem calibrar)
//   - WinCardio Rev 2: presenca USB PID_0006 + mais de 10 bytes 'i'
//     minusculos seguidos (sem calibrar; 'V'/'T' so na sessao)
// Resposta parcial ou lixo nao identifica nada. A sondagem e so de
// identidade: nunca calibra v5/v6 nem inicia o stream do Dynamis
// antes de confirmar a assinatura (isso so acontece na sessao do
// aparelho ja identificado, que repete o proprio handshake). A
// chamada de um aparelho na porta do outro e inofensiva por
// construcao: o quadro do Dynamis nao contem comandos ASCII do
// v5/v6 (P/I/S/Z/B/C/U/O) e 'P'/'I' soltos nao formam quadro valido
// do Dynamis. A porta e fechada entre tentativas. Se mais de um
// aparelho estiver conectado, usa o ultimo que funcionou e avisa.

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"sync/atomic"
	"time"
)

const deviceAuto = "auto"

// escolha do seletor: "auto", deviceDynamis ou deviceWinCardio.
// Chamar com mutex segurado.
func (c *dynCapture) selectionLocked() string {
	if c.selection == deviceAuto || c.selection == deviceWinCardio || c.selection == deviceWinCardioV6 || c.selection == deviceWinCardioRev2 || c.selection == deviceDynamis {
		return c.selection
	}
	return c.deviceLocked()
}

// ultimo aparelho que funcionou (para desempatar quando os dois estao
// conectados no modo automatico); padrao Dynamis
func lastWorkedDevice() string {
	if cfg.LastDevice == deviceWinCardio || cfg.LastDevice == deviceWinCardioV6 || cfg.LastDevice == deviceWinCardioRev2 {
		return cfg.LastDevice
	}
	return deviceDynamis
}

// registra o aparelho que entrou em leitura: vira o ultimo que
// funcionou e, fora do automatico, a escolha salva. No automatico a
// escolha salva continua "auto".
func noteWorkedDevice(device string) {
	cfg.LastDevice = device
	if cfg.Device != deviceAuto {
		cfg.Device = device
	}
	_ = saveConfig()
}

// assinatura exata da resposta do Dynamis ao quadro combinado:
// 06 00 01 12 00 52 F1 | 0F 20 <versao 3B> 21 <data 4B> 22 <serie 4B> CRC
// Versao/data/serie podem variar por aparelho; a estrutura nao.
func dynSignatureValid(resp []byte) bool {
	return len(resp) >= 23 &&
		resp[0] == 0x06 && resp[1] == 0x00 && resp[2] == 0x01 && resp[3] == 0x12 &&
		resp[7] == 0x0F && resp[8] == 0x20 && resp[12] == 0x21 && resp[17] == 0x22
}

// aparelho presente mas sem permissao de acesso (Linux sem a regra
// udev instalada): nao e "nenhum aparelho" e nao pode cair no
// simulador de apresentacao; a pagina mostra a instrucao
var probePermissionDenied atomic.Bool

func noteProbeError(err error) {
	if err != nil && (errors.Is(err, fs.ErrPermission) ||
		strings.Contains(err.Error(), "sem permissao")) {
		probePermissionDenied.Store(true)
	}
}

// sonda uma porta como Dynamis: so identidade, sem iniciar stream.
// Fecha a porta ao terminar, responda ou nao.
func probeDynamis(cand ftdiPort, gen int64) bool {
	p, err := openSerialFunc(cand.Port, 460800, false)
	if err != nil {
		noteProbeError(err)
		diagEvent("deteccao: nao abriu %s para sondar Dynamis: %v", cand.Port, err)
		return false
	}
	defer p.Close()
	_, _ = p.Write(dynCmdStop)
	time.Sleep(150 * time.Millisecond)
	p.Purge()
	for round := 0; round < 3; round++ {
		if dynCap.aborted(gen) {
			return false
		}
		if _, err := p.Write(dynCmdCombined); err != nil {
			break
		}
		resp := readSerialFor(p, 23, 400*time.Millisecond)
		if dynSignatureValid(resp) {
			diagEvent("deteccao: %s = Dynamis (assinatura OK, %d bytes)", cand.Port, len(resp))
			return true
		}
		if len(resp) > 0 {
			diagEvent("deteccao: %s respondeu %d bytes sem assinatura do Dynamis (ignorado)", cand.Port, len(resp))
		}
	}
	diagEvent("deteccao: %s nao e Dynamis (sem assinatura)", cand.Port)
	return false
}

// sonda uma porta como WinCardio v5: so o handshake I, sem calibrar.
// Fecha a porta ao terminar, responda ou nao.
func probeWinCardio(cand ftdiPort, gen int64) bool {
	p, err := openSerialFunc(cand.Port, wcBaud, true)
	if err != nil {
		noteProbeError(err)
		diagEvent("deteccao: nao abriu %s para sondar WinCardio v5: %v", cand.Port, err)
		return false
	}
	defer p.Close()
	ok := wcHandshake(p, func() bool { return dynCap.aborted(gen) })
	_ = wcWriteByte(p, 'P')
	if ok {
		diagEvent("deteccao: %s = WinCardio v5 (assinatura OK, >19 bytes I)", cand.Port)
	} else {
		diagEvent("deteccao: %s nao e WinCardio v5 (sem assinatura I)", cand.Port)
	}
	return ok
}

type detectedDevice struct {
	device string
	cand   ftdiPort // Dynamis/v5 (COM)
	v6Path string   // v6/Rev 2 (caminho USB, sem serial no log)
}

// sonda o v6 presente no USB: abre/configura e faz so o handshake de
// identificacao, sem calibrar. Fecha ao terminar, responda ou nao.
func probeWinCardioV6(path string, gen int64) bool {
	p, err := openV6Func(path)
	if err != nil {
		noteProbeError(err)
		diagEvent("deteccao: nao abriu o WinCardio v6 no USB: %v", err)
		return false
	}
	defer p.Close()
	ok, st := v6HandshakeDiag(p, func() bool { return dynCap.aborted(gen) })
	_ = wcWriteByte(p, 'P')
	if ok {
		diagEvent("deteccao: USB = WinCardio v6 (assinatura OK, >19 bytes I; %s)", st.detail())
	} else {
		diagEvent("deteccao: USB nao e WinCardio v6 (sem assinatura I; %s)", st.detail())
	}
	return ok
}

// sonda o Rev 2 presente no USB: abre/configura e faz so o
// handshake de identificacao ('i'), sem ler versao nem calibrar.
func probeWinCardioRev2(path string, gen int64) bool {
	p, err := openRev2Func(path)
	if err != nil {
		noteProbeError(err)
		diagEvent("deteccao: nao abriu o WinCardio Rev 2 no USB: %v", err)
		return false
	}
	defer p.Close()
	ok, st := rev2HandshakeDiag(p, func() bool { return dynCap.aborted(gen) })
	_ = wcWriteByte(p, 'P')
	if ok {
		diagEvent("deteccao: USB = WinCardio Rev 2 (assinatura OK, >10 bytes i; %s)", st.detail())
	} else {
		diagEvent("deteccao: USB nao e WinCardio Rev 2 (sem assinatura i; %s)", st.detail())
	}
	return ok
}

// sonda as portas FTDI e o USB do v6 e retorna o que foi
// identificado (no maximo um de cada aparelho). Nas portas FTDI
// tenta primeiro o ultimo aparelho FTDI que funcionou.
func detectDevices(gen int64, cands []ftdiPort) []detectedDevice {
	probePermissionDenied.Store(false)
	last := lastWorkedDevice()
	order := []string{deviceDynamis, deviceWinCardio}
	if last == deviceWinCardio {
		order = []string{deviceWinCardio, deviceDynamis}
	}
	seen := map[string]bool{}
	var found []detectedDevice
	for _, cand := range cands {
		if dynCap.aborted(gen) {
			return found
		}
		dynCap.setPhase(gen, "detectando", "Detectando o aparelho conectado na "+cand.Port+"…")
		for _, device := range order {
			if seen[device] {
				continue
			}
			ok := false
			if device == deviceWinCardio {
				ok = probeWinCardio(cand, gen)
			} else {
				ok = probeDynamis(cand, gen)
			}
			if ok {
				seen[device] = true
				found = append(found, detectedDevice{device: device, cand: cand})
				break // esta porta ja foi identificada
			}
			if dynCap.aborted(gen) {
				return found
			}
		}
	}
	// v6 e Rev 2: presenca USB VID/PID + handshake exato de cada um
	for _, path := range v6PresentPaths() {
		if dynCap.aborted(gen) {
			return found
		}
		dynCap.setPhase(gen, "detectando", "Detectando o aparelho conectado no USB…")
		if probeWinCardioV6(path, gen) {
			found = append(found, detectedDevice{device: deviceWinCardioV6, v6Path: path})
			break
		}
	}
	for _, path := range rev2PresentPaths() {
		if dynCap.aborted(gen) {
			return found
		}
		dynCap.setPhase(gen, "detectando", "Detectando o aparelho conectado no USB…")
		if probeWinCardioRev2(path, gen) {
			found = append(found, detectedDevice{device: deviceWinCardioRev2, v6Path: path})
			break
		}
	}
	return found
}

// escolhe entre os detectados: um so, ele; os dois, o ultimo que
// funcionou. Retorna tambem se os dois estavam conectados.
func chooseDetected(found []detectedDevice, last string) (detectedDevice, bool) {
	if len(found) == 1 {
		return found[0], false
	}
	for _, f := range found {
		if f.device == last {
			return f, true
		}
	}
	return found[0], len(found) > 1
}

// sessao do modo automatico: detecta e despacha para a sessao do
// aparelho identificado, na porta dele. Reconectar no automatico
// refaz a deteccao (esta funcao e o caminho de iniciar/reconectar/
// nova tentativa quando a escolha e "auto").
func autoStartSession(gen int64) {
	dynCap.mu.Lock()
	prevDevice := dynCap.deviceLocked()
	dynCap.mu.Unlock()
	dynCap.stopPrevious()

	// Se a sessao anterior era do Dynamis com derivacao solta, a pausa
	// de descarga com a porta fechada vem antes de sondar: abrir a
	// porta para sondar no meio da descarga desfaria a recuperacao.
	if prevDevice == deviceDynamis {
		dynCap.mu.Lock()
		closedAt := dynCap.portClosedAt
		dwell := dynCap.takeDwellLocked()
		dynCap.mu.Unlock()
		if !closedAt.IsZero() {
			for {
				remain := dwell - time.Since(closedAt)
				if remain <= 0 {
					break
				}
				dynCap.mu.Lock()
				aborted := dynCap.gen != gen
				if !aborted {
					dynCap.message = fmt.Sprintf("Porta fechada, aguardando o aparelho descarregar (%d s de %d s)…",
						int(remain.Seconds())+1, int(dwell/time.Second))
				}
				dynCap.mu.Unlock()
				if aborted {
					return
				}
				time.Sleep(200 * time.Millisecond)
			}
		}
	}

	cands, err := listFTDIPortsFunc()
	if err != nil {
		// enumeracao indisponivel (fora de Windows/Linux): sonda as
		// portas salvas dos aparelhos FTDI. Enumeracao funcionando
		// e vazia significa nenhum aparelho conectado de verdade:
		// porta salva antiga nao pode fingir aparelho presente
		// (senao o piloto nunca entra no simulador de apresentacao
		// nem diz "nenhum aparelho" na conferencia).
		cands = nil
		seenPort := map[string]bool{}
		for _, port := range []string{dynSavedPort(), wcSavedPort()} {
			if port != "" && !seenPort[port] {
				seenPort[port] = true
				cands = append(cands, ftdiPort{Port: port, LatencyMS: -1})
			}
		}
	}
	names := []string{}
	for _, c := range cands {
		names = append(names, c.Port)
	}
	if len(v6PresentPaths()) > 0 || len(rev2PresentPaths()) > 0 {
		names = append(names, "USB")
	}
	dynCap.mu.Lock()
	dynCap.candidates = names
	dynCap.detectedAuto = false
	dynCap.bothDetected = false
	dynCap.detectNote = ""
	dynCap.mu.Unlock()
	if len(names) == 0 {
		dynCap.fail(gen, "nenhum aparelho encontrado para detectar. Confira: aparelho conectado no USB e programa original fechado.")
		return
	}
	dynCap.setPhase(gen, "detectando", "Detectando o aparelho conectado…")
	found := detectDevices(gen, cands)
	if dynCap.aborted(gen) {
		return
	}
	if len(found) == 0 {
		if probePermissionDenied.Load() {
			dynCap.fail(gen, "aparelho conectado, mas sem permissao para acessar ele neste computador. No Linux, instale a regra de permissao uma vez (arquivo 99-ecg-piloto.rules, passo no LEIAME-LINUX), reconecte o aparelho e tente de novo.")
			return
		}
		dynCap.fail(gen, "nenhum aparelho identificado ("+strings.Join(names, ", ")+"). Confira: Dynamis, WinCardio v5, WinCardio v6 ou WinCardio Rev 2 ligado e conectado, programa original fechado. Nao vou chutar o aparelho.")
		return
	}
	chosen, both := chooseDetected(found, lastWorkedDevice())
	note := ""
	if both {
		others := []string{}
		for _, f := range found {
			if f.device != chosen.device {
				others = append(others, deviceDisplayName(f.device))
			}
		}
		note = fmt.Sprintf("Os dois aparelhos foram detectados; usando o %s (ultimo que funcionou). Para usar o %s, escolha ele na Configuracao.",
			deviceDisplayName(chosen.device), strings.Join(others, " ou o "))
		if len(found) > 2 {
			note = fmt.Sprintf("Mais de um aparelho foi detectado; usando o %s (ultimo que funcionou). Para usar outro, escolha ele na Configuracao.",
				deviceDisplayName(chosen.device))
		}
	}
	chosenWhere := chosen.cand.Port
	if isUSBDevice(chosen.device) {
		chosenWhere = "USB"
	}
	diagEvent("deteccao: escolhido %s na %s (detectados: %d)", deviceDisplayName(chosen.device), chosenWhere, len(found))
	dynCap.mu.Lock()
	dynCap.device = chosen.device
	dynCap.detectedAuto = true
	dynCap.bothDetected = both
	dynCap.detectNote = note
	dynCap.mu.Unlock()

	if chosen.device == deviceWinCardio {
		wcStartSession(gen, chosen.cand.Port)
		return
	}
	if chosen.device == deviceWinCardioV6 {
		wc6StartSession(gen, chosen.v6Path)
		return
	}
	if chosen.device == deviceWinCardioRev2 {
		rev2StartSession(gen, chosen.v6Path)
		return
	}
	dynStartSession(gen, chosen.cand.Port)
}
