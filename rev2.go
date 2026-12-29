package main

// Captura direta do Micromed USB ECG Rev 2 (PID_0006, o "aparelho
// versao 11"; validada no aparelho real com simulador em 28/12/2026;
// ver analise-wincardio-v11/conclusoes.md).
//
// Mesmo transporte WinUSB/USBXpress do Rev 1 (v6), mas dialeto
// proprio: 460800 baud, handshake 'I' respondido com 'i' minusculo
// (mais de 10 seguidos), 'V' le a versao, 'l', calibracao 'T' com
// resposta de 36 bytes (offsets nao usados + deltas; ganho do
// original 0x1480000/delta), 'S', flush, 'O', assentamento de 35 s.
// Quadro de 22 bytes: sincronismo 55 AA + 2 bytes de status + 9
// amostras int16 com sinal (DI, DII, V1-V6 e a 9a sempre 0), a
// 600 Hz. Saida corrigida em 384 contagens/mV (decidido na captura
// real: QRS de DII 268-271 contagens = 0,70-0,71 mV, igual ao
// v5/v6). Bits de status marcam eletrodo solto e saturacao; a
// recuperacao 'J'/'K' segue o polling de ~2 s do original. Parar
// manda 'P'. Sem reconexao automatica por derivacao solta.

import (
	"encoding/binary"
	"fmt"
	"strings"
	"time"
)

const (
	deviceWinCardioRev2 = "wincardio-rev2"

	rev2FrameSize    = 22
	rev2SampleRateHz = 600
	rev2Baud         = 460800
	rev2CountsPerMV  = 384
)

// indices internos da calibracao (9 valores por passada)
var rev2CalIndices = [9]int{0, 1, 6, 7, 8, 9, 10, 11, 12}

var rev2ChannelNames = [8]string{"DI", "DII", "V1", "V2", "V3", "V4", "V5", "V6"}

// injetaveis para teste com aparelho falso. A enumeracao USBXpress e
// a mesma do v6 (o filtro por PID separa Rev 1 de Rev 2).
var (
	listRev2PathsFunc = func() ([]string, error) { return listV6PathsFunc() }
	openRev2Func      = openRev2Device
)

func isMicromedRev2(path string) bool {
	vid, pid, ok := v6ParseVIDPID(path)
	return ok && vid == "14e6" && pid == "0006"
}

// caminhos dos Rev 2 presentes (so VID_14E6/PID_0006)
func rev2PresentPaths() []string {
	paths, err := listRev2PathsFunc()
	if err != nil {
		diagEvent("rev2: nao consegui enumerar USB: %v", err)
		return nil
	}
	var out []string
	for _, p := range paths {
		if isMicromedRev2(p) {
			out = append(out, p)
		}
	}
	return out
}

// ---------- quadro de 22 bytes ----------

// bits de status16 (bit=1 e problema; UI do original)
const (
	rev2StatusBD  = 1 << 2
	rev2StatusBE  = 1 << 4
	rev2StatusPE  = 1 << 5
	rev2StatusSat = 0x7000 // bits 12-14: saturacao
)

type rev2Frame struct {
	status uint16
	raw    [8]int16 // DI, DII, V1-V6
	ninth  int16    // indice 12, sempre 0 na captura real
}

func (f rev2Frame) saturated() bool { return f.status&rev2StatusSat != 0 }

func rev2ParseFrame(b []byte) (rev2Frame, bool) {
	var f rev2Frame
	if len(b) < rev2FrameSize || b[0] != 0x55 || b[1] != 0xAA {
		return f, false
	}
	f.status = binary.LittleEndian.Uint16(b[2:4])
	for ch := 0; ch < 8; ch++ {
		f.raw[ch] = int16(binary.LittleEndian.Uint16(b[4+2*ch : 6+2*ch]))
	}
	f.ninth = int16(binary.LittleEndian.Uint16(b[20:22]))
	return f, true
}

type rev2RawFrame struct {
	frame rev2Frame
	raw   []byte // os 22 bytes, como vieram
}

// extrator de quadros com ressincronizacao no 55 AA (sem nibble de
// canal para validar, o sincronismo e o alinhamento)
type rev2FrameParser struct {
	buf       []byte
	frames    int64
	discarded int64
	resyncs   int64
}

func (p *rev2FrameParser) feed(data []byte) []rev2RawFrame {
	p.buf = append(p.buf, data...)
	var out []rev2RawFrame
	for {
		i := 0
		for i+1 < len(p.buf) && !(p.buf[i] == 0x55 && p.buf[i+1] == 0xAA) {
			i++
		}
		if i > 0 {
			keep := 0
			if i == len(p.buf)-1 && p.buf[i] == 0x55 {
				keep = 1 // possivel 0x55 final ainda sem par
			}
			p.discarded += int64(i - keep)
			if i-keep > 0 {
				p.resyncs++
			}
			p.buf = append(p.buf[:0], p.buf[i-keep:]...)
		}
		if len(p.buf) < rev2FrameSize {
			break
		}
		f, _ := rev2ParseFrame(p.buf[:rev2FrameSize])
		raw := append([]byte{}, p.buf[:rev2FrameSize]...)
		out = append(out, rev2RawFrame{frame: f, raw: raw})
		p.frames++
		p.buf = append(p.buf[:0], p.buf[rev2FrameSize:]...)
	}
	return out
}

// ---------- calibracao 'T' ----------

type rev2Calibration struct {
	offsets [9]uint16 // na ordem de rev2CalIndices; nao usados
	deltas  [9]uint16
	gains   [9]int32 // 0x1480000 / delta
	version string
}

// resposta de 36 bytes: 18 uint16 LE, offsets depois deltas. So
// reprova delta zero (criterio do original).
func rev2ParseCalibration(b []byte) (rev2Calibration, error) {
	var c rev2Calibration
	if len(b) < 36 {
		return c, fmt.Errorf("resposta da calibracao incompleta: %d de 36 bytes", len(b))
	}
	for i := 0; i < 9; i++ {
		c.offsets[i] = binary.LittleEndian.Uint16(b[2*i : 2*i+2])
		c.deltas[i] = binary.LittleEndian.Uint16(b[18+2*i : 20+2*i])
		if c.deltas[i] == 0 {
			return c, fmt.Errorf("delta zero no canal de indice %d (criterio de reprovacao do original)", rev2CalIndices[i])
		}
		c.gains[i] = int32(0x1480000 / int32(c.deltas[i]))
	}
	return c, nil
}

// corrigido como o parser do original: int16(bruto * ganho >> 16),
// arredondando para cima nos negativos. Sem subtrair offset.
func (c rev2Calibration) corrected(ch int, raw int16) int32 {
	v := int64(raw) * int64(c.gains[ch])
	if v < 0 {
		v += 0xffff
	}
	return int32(int16(v >> 16))
}

// forma guardada no manifest/status (8 canais DI,DII,V1-V6)
func (c rev2Calibration) wc() wcCalibration {
	out := wcCalibration{CountsPerMV: rev2CountsPerMV, DeviceVersion: c.version}
	for i := 0; i < 8; i++ {
		out.Offsets[i] = int(int16(c.offsets[i]))
		out.Deltas[i] = int(c.deltas[i])
		out.Gains[i] = float64(c.gains[i]) / 65536
	}
	return out
}

func rev2IdentityCalibration() rev2Calibration {
	c := rev2Calibration{}
	for i := range c.gains {
		c.gains[i] = 65536 // ganho 1: reproducao sem calibracao
		c.deltas[i] = 328
	}
	return c
}

// amostra corrigida nas 12 derivacoes (ordem dynLeadNames), em
// contagens de 384/mV. Eletrodo solto pelos bits de status marca as
// derivacoes afetadas em vermelho, sem congelar as outras.
func rev2DecodeFrame(f rev2Frame, cal rev2Calibration) dynSample {
	var corr [8]float64
	var s dynSample
	leadOfRaw := [8]int{0, 1, 6, 7, 8, 9, 10, 11}
	for i := 0; i < 8; i++ {
		corr[i] = float64(cal.corrected(i, f.raw[i]))
		if f.raw[i] >= 32760 || f.raw[i] <= -32760 {
			s.sat |= 1 << uint(leadOfRaw[i])
		}
	}
	// V1-V6 soltos: bits 6-11
	for i := 0; i < 6; i++ {
		if f.status&(1<<uint(6+i)) != 0 {
			s.sat |= 1 << uint(6+i)
		}
	}
	// eletrodos dos membros: BD (braco direito), BE (esquerdo),
	// PE (perna esquerda) afetam as derivacoes dos membros
	if f.status&rev2StatusBD != 0 {
		s.sat |= 1<<0 | 1<<1 | 1<<3 // DI, DII, aVR
	}
	if f.status&rev2StatusBE != 0 {
		s.sat |= 1<<0 | 1<<2 | 1<<4 // DI, DIII, aVL
	}
	if f.status&rev2StatusPE != 0 {
		s.sat |= 1<<1 | 1<<2 | 1<<5 // DII, DIII, aVF
	}
	di, dii := corr[0], corr[1]
	s.leads[0] = dynClamp(di)
	s.leads[1] = dynClamp(dii)
	s.leads[2] = dynClamp(dii - di)
	s.leads[3] = dynClamp(-(di / 2) - (dii / 2))
	s.leads[4] = dynClamp(di - dii/2)
	s.leads[5] = dynClamp(dii - di/2)
	for i := 0; i < 6; i++ {
		s.leads[6+i] = dynClamp(corr[2+i])
	}
	return s
}

// ---------- recuperacao de saturacao J/K (polling ~2 s) ----------
//
// Igual a UI do original: a cada ~2 s, se algum bit de saturacao
// apareceu desde o polling anterior e o 'J' nao esta ativo, envia
// 'J'; quando um polling passa sem saturacao nova, envia 'K'.
type rev2SaturationRecovery struct {
	now      func() time.Time
	lastPoll time.Time
	satSeen  bool
	jActive  bool
}

func (r *rev2SaturationRecovery) observe(f rev2Frame) (byte, bool) {
	if f.saturated() {
		r.satSeen = true
	}
	now := time.Now()
	if r.now != nil {
		now = r.now()
	}
	if r.lastPoll.IsZero() {
		r.lastPoll = now
		return 0, false
	}
	if now.Sub(r.lastPoll) < 2*time.Second {
		return 0, false
	}
	r.lastPoll = now
	defer func() { r.satSeen = false }()
	switch {
	case r.satSeen && !r.jActive:
		r.jActive = true
		return 'J', true
	case !r.satSeen && r.jActive:
		r.jActive = false
		return 'K', true
	}
	return 0, false
}

// parser da aquisicao: quadros -> amostras + J/K. onRecovery nil na
// reproducao de .bin (sem aparelho para mandar o comando).
type rev2Parser struct {
	frames     rev2FrameParser
	cal        rev2Calibration
	recovery   rev2SaturationRecovery
	onRecovery func(cmd byte)
}

func (p *rev2Parser) feed(data []byte, flush bool) []dynParsed {
	rawFrames := p.frames.feed(data)
	out := make([]dynParsed, 0, len(rawFrames))
	for _, rf := range rawFrames {
		if p.onRecovery != nil {
			if cmd, ok := p.recovery.observe(rf.frame); ok {
				p.onRecovery(cmd)
			}
		}
		out = append(out, dynParsed{sample: rev2DecodeFrame(rf.frame, p.cal), raw: rf.raw})
	}
	return out
}

func (p *rev2Parser) stats() (int64, int64, int64, int64) {
	return p.frames.frames, 0, p.frames.resyncs, p.frames.discarded
}

// ---------- conversa com o aparelho ----------

// handshake de identificacao: mesmo leitor assincrono + ticker de
// 50 ms do v6 (licao da v0.7.1), esperando mais de 10 'i' seguidos.
func rev2HandshakeDiag(sp serialPort, aborted func() bool) (bool, v6HandshakeStats) {
	return usbHandshakeDiag(sp, aborted, 'i', 10)
}

// 'V': flush, envia e consome a primeira leitura com bytes em
// 1500 ms (sem resposta o original aborta a abertura)
func rev2ReadVersion(sp serialPort, aborted func() bool) (string, error) {
	sp.Purge()
	wcDiscardFor(sp, 100*time.Millisecond)
	if err := wcWriteByte(sp, 'V'); err != nil {
		return "", err
	}
	deadline := time.Now().Add(1500 * time.Millisecond)
	buf := make([]byte, 256)
	for time.Now().Before(deadline) {
		if aborted != nil && aborted() {
			return "", fmt.Errorf("leitura da versao interrompida")
		}
		n, err := sp.Read(buf)
		if err != nil {
			return "", err
		}
		if n > 0 {
			var sb strings.Builder
			for _, c := range buf[:n] {
				if c == 0 {
					break
				}
				if c >= 32 && c < 127 {
					sb.WriteByte(c)
				} else {
					sb.WriteByte('.')
				}
			}
			return sb.String(), nil
		}
		time.Sleep(2 * time.Millisecond)
	}
	return "", fmt.Errorf("sem resposta ao comando de versao em 1500 ms")
}

// 'l' (10 ms) + 'T' acumulando os 36 bytes exatos (timeout 20 s)
func rev2Calibrate(sp serialPort, aborted func() bool, progress wcProgress) (rev2Calibration, error) {
	if progress != nil {
		progress("calibrando", "Calibrando o WinCardio Rev 2…")
	}
	if err := wcWriteByte(sp, 'l'); err != nil {
		return rev2Calibration{}, err
	}
	time.Sleep(10 * time.Millisecond)
	if err := wcWriteByte(sp, 'T'); err != nil {
		return rev2Calibration{}, err
	}
	var resp []byte
	deadline := time.Now().Add(20 * time.Second)
	buf := make([]byte, 256)
	for len(resp) < 36 && time.Now().Before(deadline) {
		if aborted != nil && aborted() {
			return rev2Calibration{}, fmt.Errorf("calibracao interrompida")
		}
		n, err := sp.Read(buf)
		if err != nil {
			return rev2Calibration{}, err
		}
		if n == 0 {
			time.Sleep(2 * time.Millisecond)
			continue
		}
		resp = append(resp, buf[:n]...)
	}
	if len(resp) < 36 {
		return rev2Calibration{}, fmt.Errorf("calibracao incompleta: %d de 36 bytes em 20 s", len(resp))
	}
	if len(resp) > 36 {
		wcDiscardFor(sp, 100*time.Millisecond)
	}
	return rev2ParseCalibration(resp[:36])
}

// ---------- sessao WinCardio Rev 2 ----------

func rev2StartSession(gen int64, preferredPath string) {
	dynCap.stopPrevious()
	dynCap.mu.Lock()
	dynCap.prepareBufferLocked(deviceWinCardioRev2)
	dynCap.mu.Unlock()

	paths := []string{}
	if preferredPath != "" {
		paths = []string{preferredPath}
	} else {
		paths = rev2PresentPaths()
	}
	dynCap.mu.Lock()
	if len(paths) > 0 {
		dynCap.candidates = []string{"USB"}
	} else {
		dynCap.candidates = []string{}
	}
	dynCap.mu.Unlock()
	if len(paths) == 0 {
		dynCap.fail(gen, "nenhum WinCardio Rev 2 encontrado no USB. Confira: aparelho conectado no cabo USB e programa WinCardio fechado.")
		return
	}

	var sp serialPort
	lastDetail := ""
	diagEvent("rev2: %d interface(s) USB do Rev 2 enumerada(s)", len(paths))
	for _, path := range paths {
		if dynCap.aborted(gen) {
			return
		}
		dynCap.setPhase(gen, "procurando", "Procurando o WinCardio Rev 2 no USB…")
		p, err := openRev2Func(path)
		if err != nil {
			diagEvent("rev2: nao abriu %s: %v", v6MaskPath(path), err)
			lastDetail = "erro ao abrir/configurar no USB: " + err.Error()
			continue
		}
		diagEvent("rev2: aberto e configurado %s, handshake...", v6MaskPath(path))
		identified := false
		for attempt := 1; attempt <= 3 && !identified; attempt++ {
			var st v6HandshakeStats
			identified, st = rev2HandshakeDiag(p, func() bool { return dynCap.aborted(gen) })
			diagEvent("rev2: handshake tentativa %d de 3: identificado=%v, drenados %d bytes, %s",
				attempt, identified, st.drained, st.detail())
			lastDetail = st.detail()
			if !identified && attempt < 3 && !dynCap.aborted(gen) {
				time.Sleep(200 * time.Millisecond)
			}
		}
		if identified {
			sp = p
			break
		}
		_ = wcWriteByte(p, 'P')
		_ = p.Close()
		diagEvent("rev2: %s nao respondeu ao handshake (%s)", v6MaskPath(path), lastDetail)
	}
	if sp == nil {
		if dynCap.aborted(gen) {
			return
		}
		msg := "o WinCardio Rev 2 nao respondeu no USB. Confira: aparelho ligado e conectado, programa WinCardio fechado."
		if lastDetail != "" {
			msg += " Detalhe: " + lastDetail + "."
		}
		dynCap.fail(gen, msg)
		return
	}
	diagEvent("rev2: handshake confirmado no USB")
	dynCap.mu.Lock()
	dynCap.port = "USB"
	dynCap.latencyMS = -1
	dynCap.latencyInstance = ""
	dynCap.mu.Unlock()

	aborted := func() bool { return dynCap.aborted(gen) }
	version, err := rev2ReadVersion(sp, aborted)
	if err != nil {
		_ = wcWriteByte(sp, 'P')
		_ = sp.Close()
		if dynCap.aborted(gen) {
			return
		}
		dynCap.fail(gen, "o WinCardio Rev 2 nao respondeu a versao: "+err.Error()+" Confira o cabo e tente de novo.")
		return
	}
	diagEvent("rev2: versao do aparelho %q", version)
	cal, err := rev2Calibrate(sp, aborted,
		func(phase, message string) { dynCap.setPhase(gen, phase, message) })
	if err != nil {
		_ = wcWriteByte(sp, 'P')
		_ = sp.Close()
		if dynCap.aborted(gen) {
			return
		}
		dynCap.fail(gen, "calibracao do WinCardio Rev 2 falhou: "+err.Error()+" Confira os cabos/eletrodos e tente de novo.")
		return
	}
	cal.version = version
	diagEvent("rev2: calibracao recebida, deltas %d-%d", cal.deltas[0], cal.deltas[7])
	// liberar como o original: 'S' (100 ms), flush, 'O' (sem B/L)
	if err := v6Send(sp, "S", 100*time.Millisecond); err != nil {
		_ = sp.Close()
		dynCap.fail(gen, "erro ao liberar o WinCardio Rev 2: "+err.Error())
		return
	}
	sp.Purge()
	wcDiscardFor(sp, 100*time.Millisecond)
	if err := wcWriteByte(sp, 'O'); err != nil {
		_ = sp.Close()
		dynCap.fail(gen, "erro ao iniciar o tracado do WinCardio Rev 2: "+err.Error())
		return
	}
	settle := wcSettle()
	stopCh := make(chan struct{})
	doneCh := make(chan struct{})
	wcCal := cal.wc()
	dynCap.mu.Lock()
	if dynCap.gen != gen {
		dynCap.mu.Unlock()
		_ = wcWriteByte(sp, 'P')
		_ = sp.Close()
		return
	}
	dynCap.state = dynStateRunning
	dynCap.noteSessionStartedLocked()
	dynCap.calibration = &wcCal
	dynCap.readyAt = time.Now().Add(settle)
	dynCap.readyTotal = 0 // atualizado quando o assentamento termina
	dynCap.phase = "assentando"
	dynCap.message = fmt.Sprintf("Preparando o WinCardio Rev 2… o tracado enquadra em %d s.", int(settle/time.Second))
	dynCap.startedAt = time.Now()
	dynCap.serial = sp
	dynCap.stopCh, dynCap.doneCh = stopCh, doneCh
	dynCap.mu.Unlock()

	noteWorkedDevice(deviceWinCardioRev2)
	parser := &rev2Parser{cal: cal, onRecovery: func(cmd byte) {
		if err := wcWriteByte(sp, cmd); err != nil {
			diagEvent("rev2: erro ao enviar recuperacao %q: %v", cmd, err)
			return
		}
		diagEvent("rev2: recuperacao de saturacao enviada (%q)", cmd)
	}}
	go deviceReadLoop(gen, sp, stopCh, doneCh, parser)
	go settleWatcher(gen, "WinCardio Rev 2", "USB", rev2CountsPerMV)
}
