package main

// Captura direta do Micromed/WinCardio v6 (validada no aparelho real
// com simulador em 28/12/2026; ver analise-wincardio/conclusoes.md
// secao 7 e analise-wincardio-v11/conclusoes.md).
//
// Por dentro o v6 e um UART serial atras de um CP210x: USB nativo
// (VID_14E6/PID_0004, driver WinUSB/USBXpress, sem porta COM), falado
// direto por WinUSB sem a DLL do fabricante (v6_windows.go). A
// abertura configura o CP210x igual ao programa original (AN571:
// IFC_ENABLE, pulso de DTR, baud 230400, linha 8N1, purge) e o
// handshake e o mesmo do v5: 'P', depois 'I' a cada 50 ms esperando
// mais de 19 bytes 'I' seguidos. Calibracao completa a cada abertura
// (S,Z,B / A,C / U, coletas de 512 quadros, S,B,A e F/G no fim),
// flush antes do 'O', assentamento de 35 s lendo e so entao gravar
// liberado, igual ao v5. Quadro de 20 bytes: sincronismo 55 AA + 9
// amostras de 12 bits sem sinal com o indice do canal no nibble alto
// (0=DI, 1=DII, 2=referencia descartada, 3..8=V1..V6), a 600 Hz.
// DIII/aVR/aVL/aVF calculadas no PC. Saida corrigida em
// 200 contagens/mV = 5 uV/contagem, como o v5. Sem flag de eletrodo
// solto: saturacao (0/4095) avisa na tela e dispara a recuperacao
// 'J'/'K' do original durante a aquisicao; sem reconexao automatica
// por derivacao solta (recalibrar+assentar leva ~45 s), so manual.

import (
	"encoding/binary"
	"fmt"
	"regexp"
	"strings"
	"time"
)

const (
	deviceWinCardioV6 = "wincardio-v6"

	v6FrameSize    = 20
	v6SampleRateHz = 600
	v6Baud         = 230400
)

// canais brutos usados (todos menos o 2, referencia) na ordem dos 8
// canais da calibracao: DI, DII, V1..V6
var v6UsedChannels = [8]int{0, 1, 3, 4, 5, 6, 7, 8}

var v6ChannelNames = [9]string{"DI", "DII", "(ref)", "V1", "V2", "V3", "V4", "V5", "V6"}

// injetaveis para teste com aparelho falso: enumerar os caminhos
// USBXpress presentes e abrir/configurar um deles como serialPort
var (
	listV6PathsFunc = listV6Paths
	openV6Func      = openV6Device
)

// ---------- pedidos de controle do CP210x (AN571) ----------

type v6ControlRequest struct {
	RequestType byte
	Request     byte
	Value       uint16
	Index       uint16
	Data        []byte
	Desc        string
}

const v6ReqTypeVendorOut = 0x41 // host->device, vendor, interface

func v6ReqIfcEnable(enable bool) v6ControlRequest {
	v := uint16(0)
	if enable {
		v = 1
	}
	return v6ControlRequest{v6ReqTypeVendorOut, 0x00, v, 0, nil, "IFC_ENABLE (ligar UART)"}
}

func v6ReqSetBaudRate(baud uint32) v6ControlRequest {
	d := make([]byte, 4)
	binary.LittleEndian.PutUint32(d, baud)
	return v6ControlRequest{v6ReqTypeVendorOut, 0x1E, 0, 0, d, "SET_BAUDRATE"}
}

// 8N1: byte alto = 8 bits de dados, paridade 0, stop 0 => 0x0800
func v6ReqSetLineCtl8N1() v6ControlRequest {
	return v6ControlRequest{v6ReqTypeVendorOut, 0x03, 0x0800, 0, nil, "SET_LINE_CTL 8N1"}
}

// SET_MHS: bit0 DTR, bit1 RTS; byte alto = mascara do que alterar
func v6ReqSetMHS(dtr, rts bool) v6ControlRequest {
	v := uint16(0x0300)
	if dtr {
		v |= 0x0001
	}
	if rts {
		v |= 0x0002
	}
	return v6ControlRequest{v6ReqTypeVendorOut, 0x07, v, 0, nil, "SET_MHS (DTR/RTS)"}
}

// PURGE: bit0 TX, bit1 RX
func v6ReqPurge() v6ControlRequest {
	return v6ControlRequest{v6ReqTypeVendorOut, 0x12, 0x0003, 0, nil, "PURGE RX+TX"}
}

// packSetupPacket monta os 8 bytes do WINUSB_SETUP_PACKET num uint64.
//
// CRITICO: WinUsb_ControlTransfer recebe o WINUSB_SETUP_PACKET POR
// VALOR (struct de 8 bytes, num registrador no x64), nao por
// ponteiro. Passar o endereco faz o aparelho receber lixo e recusar
// com erro 31 (foi a falha da rodada de 2026-12-28 12:47).
func v6PackSetupPacket(req v6ControlRequest) uint64 {
	return uint64(req.RequestType) |
		uint64(req.Request)<<8 |
		uint64(req.Value)<<16 |
		uint64(req.Index)<<32 |
		uint64(uint16(len(req.Data)))<<48
}

// cbSize de SP_DEVICE_INTERFACE_DETAIL_DATA: 8 no 64 bits, 6 no 32.
// Errar isso faz o Windows recusar o buffer (bug da primeira rodada).
func v6DetailCbSize(ptrSize uintptr) uint32 {
	if ptrSize >= 8 {
		return 8
	}
	return 6
}

var v6VIDPIDRe = regexp.MustCompile(`(?i)vid_([0-9a-f]{4})&pid_([0-9a-f]{4})`)

func v6ParseVIDPID(path string) (vid, pid string, ok bool) {
	m := v6VIDPIDRe.FindStringSubmatch(path)
	if m == nil {
		return "", "", false
	}
	return strings.ToLower(m[1]), strings.ToLower(m[2]), true
}

func isMicromedV6(path string) bool {
	vid, pid, ok := v6ParseVIDPID(path)
	return ok && vid == "14e6" && pid == "0004"
}

// esconde o numero de serie no caminho do dispositivo (log)
func v6MaskPath(p string) string {
	parts := strings.Split(p, "#")
	for i, s := range parts {
		if i >= 2 && len(s) > 0 && s[0] != '{' {
			parts[i] = "*"
		}
	}
	return strings.Join(parts, "#")
}

// caminhos dos v6 presentes (so VID_14E6/PID_0004)
func v6PresentPaths() []string {
	paths, err := listV6PathsFunc()
	if err != nil {
		diagEvent("v6: nao consegui enumerar USB: %v", err)
		return nil
	}
	var out []string
	for _, p := range paths {
		if isMicromedV6(p) {
			out = append(out, p)
		}
	}
	return out
}

// ---------- quadro de 20 bytes ----------

type v6Frame struct {
	raw [9]int // 0..4095
}

func (f v6Frame) centered(ch int) int { return f.raw[ch] - 2048 }

// valida um quadro alinhado: sincronismo 55 AA e indices 0..8 em ordem
func v6ParseFrame(b []byte) (v6Frame, bool) {
	var f v6Frame
	if len(b) < v6FrameSize || b[0] != 0x55 || b[1] != 0xAA {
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

type v6RawFrame struct {
	frame v6Frame
	raw   []byte // os 20 bytes, como vieram
}

// extrator de quadros com ressincronizacao: procura 55 AA, valida os
// indices; se invalido, descarta 1 byte e procura de novo
type v6FrameParser struct {
	buf       []byte
	frames    int64
	discarded int64
	resyncs   int64
	badIndex  int64
}

func (p *v6FrameParser) feed(data []byte) []v6RawFrame {
	p.buf = append(p.buf, data...)
	var out []v6RawFrame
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
			p.buf = append(p.buf[:0], p.buf[i-keep:]...)
		}
		if len(p.buf) < v6FrameSize {
			break
		}
		if f, ok := v6ParseFrame(p.buf[:v6FrameSize]); ok {
			raw := append([]byte{}, p.buf[:v6FrameSize]...)
			out = append(out, v6RawFrame{frame: f, raw: raw})
			p.frames++
			p.buf = append(p.buf[:0], p.buf[v6FrameSize:]...)
		} else {
			p.badIndex++
			p.resyncs++
			p.discarded++
			p.buf = append(p.buf[:0], p.buf[1:]...)
		}
	}
	return out
}

// amostra corrigida nas 12 derivacoes (ordem dynLeadNames), em
// contagens de 5 uV. Canal saturado (0/4095) marca a derivacao.
func v6DecodeFrame(f v6Frame, cal wcCalibration) dynSample {
	var corr [8]float64
	var s dynSample
	leadOfRaw := [8]int{0, 1, 6, 7, 8, 9, 10, 11}
	for i, ch := range v6UsedChannels {
		corr[i] = float64(f.centered(ch)-cal.Offsets[i]) * cal.Gains[i]
		if f.raw[ch] == 0 || f.raw[ch] == 4095 {
			s.sat |= 1 << uint(leadOfRaw[i])
		}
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

// ---------- recuperacao de saturacao J/K (igual ao original) ----------
//
// Sem flag de eletrodo no quadro: se algum valor bruto for 0 ou
// 0xFFF e o contador estiver zerado, arma 5400 quadros (~9 s a
// 600 Hz) e envia 'J'; ao zerar, envia 'K'. Enquanto o ciclo nao
// fecha, nao repete o 'J'.
const v6RecoveryFrames = 5400

type v6SaturationRecovery struct {
	countdown int
}

func v6FrameSaturated(f v6Frame) bool {
	for _, v := range f.raw {
		if v == 0 || v == 4095 {
			return true
		}
	}
	return false
}

func (r *v6SaturationRecovery) observe(f v6Frame) (byte, bool) {
	if r.countdown == 0 {
		if v6FrameSaturated(f) {
			r.countdown = v6RecoveryFrames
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

// parser da aquisicao: quadros -> amostras + J/K. onRecovery nil na
// reproducao de .bin (sem aparelho para mandar o comando).
type v6Parser struct {
	frames     v6FrameParser
	cal        wcCalibration
	recovery   v6SaturationRecovery
	onRecovery func(cmd byte)
}

func (p *v6Parser) feed(data []byte, flush bool) []dynParsed {
	rawFrames := p.frames.feed(data)
	out := make([]dynParsed, 0, len(rawFrames))
	for _, rf := range rawFrames {
		if p.onRecovery != nil {
			if cmd, ok := p.recovery.observe(rf.frame); ok {
				p.onRecovery(cmd)
			}
		}
		out = append(out, dynParsed{sample: v6DecodeFrame(rf.frame, p.cal), raw: rf.raw})
	}
	return out
}

func (p *v6Parser) stats() (int64, int64, int64, int64) {
	return p.frames.frames, 0, p.frames.resyncs, p.frames.discarded
}

// ---------- calibracao (formula do original) ----------
//
// Coletas de 512 quadros: fase1 (S,Z,B), fase2 (A,C), fase3 (U).
//
//	offset = soma1/512 (truncado), com soma1 dos valores centrados
//	delta  = -(soma3+soma2)/512, somas de (centrado-offset)
//	ganho  = 200/delta (saida em 200 contagens/mV)
//
// Criterios do original: 100<=delta<=400, offset<=200, soma2<=51200.
func v6ComputeCalibration(cal1, cal2, cal3 []v6Frame) (wcCalibration, error) {
	if len(cal1) < 512 || len(cal2) < 512 || len(cal3) < 512 {
		return wcCalibration{}, fmt.Errorf("coleta de calibracao incompleta (%d/%d/%d quadros, esperado 512 de cada)",
			len(cal1), len(cal2), len(cal3))
	}
	out := wcCalibration{}
	for i, ch := range v6UsedChannels {
		sum1 := 0
		for j := 0; j < 512; j++ {
			sum1 += cal1[j].centered(ch)
		}
		offset := sum1 / 512
		sum2, sum3 := 0, 0
		for j := 0; j < 512; j++ {
			sum2 += cal2[j].centered(ch) - offset
			sum3 += cal3[j].centered(ch) - offset
		}
		delta := (-(sum3 + sum2)) / 512
		if delta < 100 || delta > 400 {
			return wcCalibration{}, fmt.Errorf("calibracao fora da faixa no canal %s: delta %d contagens/mV (valido 100-400)", v6ChannelNames[ch], delta)
		}
		if offset > 200 {
			return wcCalibration{}, fmt.Errorf("calibracao fora da faixa no canal %s: offset %d (limite 200)", v6ChannelNames[ch], offset)
		}
		if sum2 > 51200 {
			return wcCalibration{}, fmt.Errorf("calibracao fora da faixa no canal %s: soma da fase 2 %d (limite 51200)", v6ChannelNames[ch], sum2)
		}
		out.Offsets[i] = offset
		out.Deltas[i] = delta
		out.Gains[i] = 200 / float64(delta)
	}
	return out, nil
}

// ---------- conversa com o aparelho (testavel com falso) ----------

// estatisticas do handshake para o log de diagnostico e para a
// mensagem de erro ser conclusiva (sem serial, sem dado de paciente)
type v6HandshakeStats struct {
	sent     int
	received int
	drained  int
	maxSeq   int
	err      error
	resp     byte // byte de resposta esperado ('I' Rev 1, 'i' Rev 2)
	need     int  // sequencia precisa passar deste numero
}

func (s v6HandshakeStats) detail() string {
	resp, need := s.resp, s.need
	if resp == 0 {
		resp, need = 'I', 19
	}
	if s.err != nil {
		return fmt.Sprintf("enviados %d 'I', recebidos %d bytes, maior sequencia %d %q, erro: %v",
			s.sent, s.received, s.maxSeq, resp, s.err)
	}
	return fmt.Sprintf("enviados %d 'I', recebidos %d bytes, maior sequencia %d %q (precisa mais de %d)",
		s.sent, s.received, s.maxSeq, resp, need)
}

// handshake de identificacao igual ao teste provado (captura-v6):
// leitor assincrono dedicado + 'I' a cada 50 ms por ticker,
// esperando >19 'I' seguidos (timeout 1500 ms). So depois disso e
// seguro calibrar.
//
// O leitor assincrono e ESSENCIAL: a leitura WinUSB tem timeout de
// 100 ms e bloqueia a goroutine que chama. Num laco sincrono
// (escreve 'I', le, escreve 'I'...) cada volta leva ~100 ms, entao
// em 1500 ms saem so ~13 'I' e nunca chegam os >19 seguidos -- foi
// a falha da v0.7.0 no aparelho real. No captura-v6 provado, o
// leitor roda em goroutine propria e o ticker manda 'I' a cada
// 50 ms independente da leitura: 20 'I' em ~1 s.
func v6Handshake(sp serialPort, aborted func() bool) bool {
	ok, _ := v6HandshakeDiag(sp, aborted)
	return ok
}

func v6HandshakeDiag(sp serialPort, aborted func() bool) (bool, v6HandshakeStats) {
	return usbHandshakeDiag(sp, aborted, 'I', 19)
}

// usbHandshakeDiag e o handshake comum dos Micromed USB: 'P', dreno,
// 'I' a cada 50 ms por ticker com leitor assincrono, sucesso com
// mais de need bytes resp seguidos em 1500 ms.
func usbHandshakeDiag(sp serialPort, aborted func() bool, resp byte, need int) (bool, v6HandshakeStats) {
	st := v6HandshakeStats{resp: resp, need: need}
	ch := make(chan []byte, 64)
	errCh := make(chan error, 1)
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 65536)
		for {
			select {
			case <-stop:
				return
			default:
			}
			n, err := sp.Read(buf)
			if err != nil {
				select {
				case errCh <- err:
				default:
				}
				return
			}
			if n > 0 {
				cp := append([]byte{}, buf[:n]...)
				select {
				case ch <- cp:
				case <-stop:
					return
				}
			}
		}
	}()
	stopReader := func() {
		close(stop)
		select {
		case <-done:
		case <-time.After(1 * time.Second):
			sp.Cancel() // acorda leitura pendente se o timeout nao bastar
			<-done
		}
	}

	sp.Purge()
	if err := wcWriteByte(sp, 'P'); err != nil {
		st.err = err
		stopReader()
		return false, st
	}
	// igual ao captura-v6: espera 100 ms e drena por 200 ms
	time.Sleep(100 * time.Millisecond)
	drainUntil := time.Now().Add(200 * time.Millisecond)
	for time.Now().Before(drainUntil) {
		select {
		case b := <-ch:
			st.drained += len(b)
		case <-time.After(20 * time.Millisecond):
		}
	}

	seq := 0
	deadline := time.Now().Add(1500 * time.Millisecond)
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	if err := wcWriteByte(sp, 'I'); err != nil {
		st.err = err
		stopReader()
		return false, st
	}
	st.sent = 1
	for time.Now().Before(deadline) {
		if aborted != nil && aborted() {
			stopReader()
			return false, st
		}
		select {
		case b := <-ch:
			st.received += len(b)
			for _, c := range b {
				if c == resp {
					seq++
					if seq > st.maxSeq {
						st.maxSeq = seq
					}
					if seq > need {
						stopReader()
						return true, st
					}
				} else {
					seq = 0
				}
			}
		case <-ticker.C:
			if err := wcWriteByte(sp, 'I'); err != nil {
				st.err = err
				stopReader()
				return false, st
			}
			st.sent++
		case err := <-errCh:
			st.err = err
			stopReader()
			return false, st
		case <-time.After(10 * time.Millisecond):
		}
	}
	stopReader()
	return false, st
}

// sincronizacao dentro da calibracao: purge, drena, 'I' repetido ate
// receber um byte 'I' (timeout 1000 ms), como o original
func v6SyncCal(sp serialPort, aborted func() bool) bool {
	sp.Purge()
	wcDiscardFor(sp, 100*time.Millisecond)
	deadline := time.Now().Add(1000 * time.Millisecond)
	next := time.Now()
	buf := make([]byte, 256)
	for time.Now().Before(deadline) {
		if aborted != nil && aborted() {
			return false
		}
		if !time.Now().Before(next) {
			if err := wcWriteByte(sp, 'I'); err != nil {
				return false
			}
			next = time.Now().Add(50 * time.Millisecond)
		}
		n, err := sp.Read(buf)
		if err != nil {
			return false
		}
		for _, b := range buf[:n] {
			if b == 'I' {
				return true
			}
		}
		if n == 0 {
			time.Sleep(2 * time.Millisecond)
		}
	}
	return false
}

// envia comandos drenando o que chegar durante a espera de cada um
func v6Send(sp serialPort, cmds string, wait time.Duration) error {
	for _, c := range []byte(cmds) {
		if err := wcWriteByte(sp, c); err != nil {
			return err
		}
		if wait > 0 {
			wcDiscardFor(sp, wait)
		}
	}
	return nil
}

// coleta de calibracao: 'O' ate 512 quadros (3 s), para com 'P'
func v6Collect(sp serialPort, aborted func() bool) ([]v6Frame, error) {
	if err := wcWriteByte(sp, 'O'); err != nil {
		return nil, err
	}
	parser := &v6FrameParser{}
	frames := make([]v6Frame, 0, 512)
	deadline := time.Now().Add(3 * time.Second)
	buf := make([]byte, 16384)
	for len(frames) < 512 && time.Now().Before(deadline) {
		if aborted != nil && aborted() {
			_ = wcWriteByte(sp, 'P')
			return nil, fmt.Errorf("calibracao interrompida")
		}
		n, err := sp.Read(buf)
		if err != nil {
			_ = wcWriteByte(sp, 'P')
			return nil, err
		}
		if n == 0 {
			time.Sleep(2 * time.Millisecond)
			continue
		}
		for _, rf := range parser.feed(buf[:n]) {
			frames = append(frames, rf.frame)
			if len(frames) >= 512 {
				break
			}
		}
	}
	_ = wcWriteByte(sp, 'P')
	wcDiscardFor(sp, 150*time.Millisecond)
	if len(frames) < 512 {
		return nil, fmt.Errorf("coleta de calibracao incompleta: %d de 512 quadros", len(frames))
	}
	return frames[:512], nil
}

// calibracao completa, ate 3 tentativas, igual ao programa original
// (com F/G no fim de cada tentativa, como ele faz)
func v6Calibrate(sp serialPort, aborted func() bool, progress wcProgress) (wcCalibration, error) {
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		if progress != nil {
			progress("calibrando", fmt.Sprintf("Calibrando o WinCardio v6 (tentativa %d de 3)…", attempt))
		}
		cal, err := v6CalibrateOnce(sp, aborted, progress, attempt)
		if err == nil {
			return cal, nil
		}
		lastErr = err
		if aborted != nil && aborted() {
			break
		}
		_ = wcWriteByte(sp, 'P')
		time.Sleep(1 * time.Second)
	}
	return wcCalibration{}, lastErr
}

func v6CalibrateOnce(sp serialPort, aborted func() bool, progress wcProgress, attempt int) (wcCalibration, error) {
	phase := func(n int) {
		if progress != nil {
			progress("calibrando", fmt.Sprintf("Calibrando o WinCardio v6 (tentativa %d de 3, fase %d de 3)…", attempt, n))
		}
	}
	// fase 1: sincroniza, S, Z, B (esperas de 500 ms), coleta 512
	phase(1)
	if !v6SyncCal(sp, aborted) {
		return wcCalibration{}, fmt.Errorf("aparelho nao respondeu ao I na fase 1 da calibracao")
	}
	if err := v6Send(sp, "SZB", 500*time.Millisecond); err != nil {
		return wcCalibration{}, err
	}
	cal1, err := v6Collect(sp, aborted)
	if err != nil {
		return wcCalibration{}, err
	}
	// fase 2: sincroniza, A (500 ms), C (1000 ms), coleta 512
	phase(2)
	if !v6SyncCal(sp, aborted) {
		return wcCalibration{}, fmt.Errorf("aparelho nao respondeu ao I na fase 2 da calibracao")
	}
	if err := v6Send(sp, "A", 500*time.Millisecond); err != nil {
		return wcCalibration{}, err
	}
	if err := v6Send(sp, "C", 1000*time.Millisecond); err != nil {
		return wcCalibration{}, err
	}
	cal2, err := v6Collect(sp, aborted)
	if err != nil {
		return wcCalibration{}, err
	}
	// fase 3: sincroniza, U (1000 ms), coleta 512
	phase(3)
	if !v6SyncCal(sp, aborted) {
		return wcCalibration{}, fmt.Errorf("aparelho nao respondeu ao I na fase 3 da calibracao")
	}
	if err := v6Send(sp, "U", 1000*time.Millisecond); err != nil {
		return wcCalibration{}, err
	}
	cal3, err := v6Collect(sp, aborted)
	if err != nil {
		return wcCalibration{}, err
	}
	// fim: S, B (espera 500 ms), A; depois G se aprovou, F se reprovou
	if err := v6Send(sp, "SB", 500*time.Millisecond); err != nil {
		return wcCalibration{}, err
	}
	if err := v6Send(sp, "A", 0); err != nil {
		return wcCalibration{}, err
	}
	cal, err := v6ComputeCalibration(cal1, cal2, cal3)
	if err != nil {
		_ = wcWriteByte(sp, 'F')
		return wcCalibration{}, err
	}
	_ = wcWriteByte(sp, 'G')
	return cal, nil
}

// ---------- sessao WinCardio v6 ----------

func wc6StartSession(gen int64, preferredPath string) {
	dynCap.stopPrevious()
	dynCap.mu.Lock()
	dynCap.prepareBufferLocked(deviceWinCardioV6)
	dynCap.mu.Unlock()

	paths := []string{}
	if preferredPath != "" {
		paths = []string{preferredPath}
	} else {
		paths = v6PresentPaths()
	}
	dynCap.mu.Lock()
	if len(paths) > 0 {
		dynCap.candidates = []string{"USB"}
	} else {
		dynCap.candidates = []string{}
	}
	dynCap.mu.Unlock()
	if len(paths) == 0 {
		dynCap.fail(gen, "nenhum WinCardio v6 encontrado no USB. Confira: aparelho conectado no cabo USB e programa WinCardio fechado.")
		return
	}

	var sp serialPort
	lastDetail := ""
	diagEvent("v6: %d interface(s) USB do v6 enumerada(s)", len(paths))
	for _, path := range paths {
		if dynCap.aborted(gen) {
			return
		}
		dynCap.setPhase(gen, "procurando", "Procurando o WinCardio v6 no USB…")
		p, err := openV6Func(path)
		if err != nil {
			diagEvent("v6: nao abriu %s: %v", v6MaskPath(path), err)
			lastDetail = "erro ao abrir/configurar no USB: " + err.Error()
			continue
		}
		diagEvent("v6: aberto e configurado %s, handshake...", v6MaskPath(path))
		identified := false
		for attempt := 1; attempt <= 3 && !identified; attempt++ {
			var st v6HandshakeStats
			identified, st = v6HandshakeDiag(p, func() bool { return dynCap.aborted(gen) })
			diagEvent("v6: handshake tentativa %d de 3: identificado=%v, drenados %d bytes, %s",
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
		diagEvent("v6: %s nao respondeu ao handshake I (%s)", v6MaskPath(path), lastDetail)
	}
	if sp == nil {
		if dynCap.aborted(gen) {
			return
		}
		msg := "o WinCardio v6 nao respondeu no USB. Confira: aparelho ligado e conectado, programa WinCardio fechado."
		if lastDetail != "" {
			msg += " Detalhe: " + lastDetail + "."
		}
		dynCap.fail(gen, msg)
		return
	}
	diagEvent("v6: handshake confirmado no USB")
	dynCap.mu.Lock()
	dynCap.port = "USB"
	dynCap.latencyMS = -1
	dynCap.latencyInstance = ""
	dynCap.mu.Unlock()

	cal, err := v6Calibrate(sp, func() bool { return dynCap.aborted(gen) },
		func(phase, message string) { dynCap.setPhase(gen, phase, message) })
	if err != nil {
		_ = wcWriteByte(sp, 'P')
		_ = sp.Close()
		if dynCap.aborted(gen) {
			return
		}
		dynCap.fail(gen, "calibracao do WinCardio v6 falhou: "+err.Error()+" Confira os cabos/eletrodos e tente de novo.")
		return
	}
	// liberar como o original: S, flush, O (sem 'L', que so vai com
	// opcao ligada no original e nasce desligada)
	if err := v6Send(sp, "S", 200*time.Millisecond); err != nil {
		_ = sp.Close()
		dynCap.fail(gen, "erro ao liberar o WinCardio v6: "+err.Error())
		return
	}
	sp.Purge()
	wcDiscardFor(sp, 100*time.Millisecond)
	if err := wcWriteByte(sp, 'O'); err != nil {
		_ = sp.Close()
		dynCap.fail(gen, "erro ao iniciar o tracado do WinCardio v6: "+err.Error())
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
	dynCap.message = fmt.Sprintf("Preparando o WinCardio v6… o tracado enquadra em %d s.", int(settle/time.Second))
	dynCap.startedAt = time.Now()
	dynCap.serial = sp
	dynCap.stopCh, dynCap.doneCh = stopCh, doneCh
	dynCap.mu.Unlock()

	noteWorkedDevice(deviceWinCardioV6)
	parser := &v6Parser{cal: cal, onRecovery: func(cmd byte) {
		if err := wcWriteByte(sp, cmd); err != nil {
			diagEvent("v6: erro ao enviar recuperacao %q: %v", cmd, err)
			return
		}
		diagEvent("v6: recuperacao de saturacao enviada (%q)", cmd)
	}}
	go deviceReadLoop(gen, sp, stopCh, doneCh, parser)
	go settleWatcher(gen, "WinCardio v6", "USB", 200)
}
