package main

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

var errSemV6 = errors.New("sem v6 no teste")

const v6FakePath = `\\?\usb#vid_14e6&pid_0004#TESTE#{3c5e1462-5695-4e18-876b-f3f3d08aaf18}`

func v6FrameBytes(raw [9]int) []byte {
	b := make([]byte, v6FrameSize)
	b[0], b[1] = 0x55, 0xAA
	for ch := 0; ch < 9; ch++ {
		b[2+2*ch] = byte(raw[ch])
		b[3+2*ch] = byte(ch<<4 | (raw[ch] >> 8 & 0x0F))
	}
	return b
}

func v6CalFromReal(t *testing.T, prefix string) wcCalibration {
	t.Helper()
	var cols [3][]v6Frame
	for i, suffix := range []string{"-cal1.bin", "-cal2.bin", "-cal3.bin"} {
		p := &v6FrameParser{}
		frames := p.feed(readReal(t, prefix+suffix))
		if len(frames) < 512 {
			t.Fatalf("%s: %d quadros, esperado >=512", suffix, len(frames))
		}
		for _, rf := range frames[:512] {
			cols[i] = append(cols[i], rf.frame)
		}
	}
	cal, err := v6ComputeCalibration(cols[0], cols[1], cols[2])
	if err != nil {
		t.Fatalf("calibracao real do v6 recusada: %v", err)
	}
	return cal
}

func TestWinCardioV6CalibracaoECapturaReais(t *testing.T) {
	cal := v6CalFromReal(t, "captura-wincardio-v6-20261228-130213")
	for i, d := range cal.Deltas {
		if d < 195 || d > 200 {
			t.Errorf("canal %d delta %d fora de 196-198", i, d)
		}
		if cal.Offsets[i] < -22 || cal.Offsets[i] > -19 {
			t.Errorf("canal %d offset %d fora de -20/-21", i, cal.Offsets[i])
		}
	}
	data := readReal(t, "captura-wincardio-v6-20261228-130213.bin")
	p := &v6Parser{cal: cal}
	parsed := p.feed(data, true)
	if len(parsed) < 8900 || len(parsed) > 9100 {
		t.Fatalf("quadros %d, esperado ~9003 (600 Hz x 15 s)", len(parsed))
	}
	if p.frames.discarded > 20 {
		t.Errorf("descartados %d bytes na captura limpa", p.frames.discarded)
	}
	samples := make([]dynSample, len(parsed))
	dii := make([]int, len(parsed))
	saturated := 0
	for i, pk := range parsed {
		samples[i] = pk.sample
		dii[i] = int(pk.sample.leads[1])
		if pk.sample.sat != 0 {
			saturated++
		}
		if len(pk.raw) != v6FrameSize {
			t.Fatalf("bruto com %d bytes, esperado 20", len(pk.raw))
		}
	}
	if saturated != 0 {
		t.Errorf("amostras saturadas %d, esperado 0 na rodada limpa", saturated)
	}
	sorted := append([]int(nil), dii...)
	sort.Ints(sorted)
	if median := sorted[len(sorted)/2]; median < -5 || median > 5 {
		t.Errorf("mediana DII %d, esperado ~-1", median)
	}
	hr := estimateHeartRateRate(samples, v6SampleRateHz)
	if math.Abs(hr-59.8) > 2 {
		t.Errorf("FC %.1f, esperado ~59,8", hr)
	}
	// QRS de DII: pico maximo na faixa do v5 assentado (0,69-0,73 mV)
	maxDII := sorted[len(sorted)-1]
	if maxDII < 120 || maxDII > 170 {
		t.Errorf("pico DII %d contagens, esperado ~140", maxDII)
	}
	t.Logf("v6 real: %d quadros, FC %.1f, pico DII %d, descartados %d",
		len(parsed), hr, maxDII, p.frames.discarded)
}

func TestWinCardioV6ParserRessincroniza(t *testing.T) {
	cal := v6CalFromReal(t, "captura-wincardio-v6-20261228-130213")
	data := readReal(t, "captura-wincardio-v6-20261228-130213.bin")
	joined := append(append([]byte{0x01, 0x55, 0x00}, data[7:]...), 0x55, 0xAA, 0xFF)
	joined = append(joined, data...)
	p := &v6Parser{cal: cal}
	total := 0
	for off := 0; off < len(joined); off += 997 { // pedacos nao alinhados
		end := off + 997
		if end > len(joined) {
			end = len(joined)
		}
		total += len(p.feed(joined[off:end], end == len(joined)))
	}
	if total < 17000 {
		t.Fatalf("quadros apos ressincronizar: %d", total)
	}
}

func TestWinCardioV6RecuperacaoJK(t *testing.T) {
	var cmds []byte
	p := &v6Parser{cal: wcIdentityCalibration(), onRecovery: func(cmd byte) {
		cmds = append(cmds, cmd)
	}}
	normal := v6FrameBytes([9]int{2048, 2048, 2048, 2048, 2048, 2048, 2048, 2048, 2048})
	sat := v6FrameBytes([9]int{2048, 4095, 2048, 2048, 2048, 2048, 2048, 2048, 2048})
	p.feed(normal, false)
	if len(cmds) != 0 {
		t.Fatalf("sem saturacao enviou %q", cmds)
	}
	p.feed(sat, false)
	if string(cmds) != "J" {
		t.Fatalf("saturacao deveria enviar J, enviou %q", cmds)
	}
	// saturacao continua nao repete o J; K sai 5400 quadros depois
	for i := 0; i < v6RecoveryFrames-1; i++ {
		p.feed(sat, false)
	}
	if string(cmds) != "J" {
		t.Fatalf("antes de 5400 quadros: %q", cmds)
	}
	p.feed(normal, false)
	if string(cmds) != "JK" {
		t.Fatalf("K deveria sair 5400 quadros depois do J: %q", cmds)
	}
	// ciclo fechado: saturar de novo dispara outro J
	p.feed(sat, false)
	if string(cmds) != "JKJ" {
		t.Fatalf("novo ciclo deveria enviar J de novo: %q", cmds)
	}
}

func TestWinCardioV6CalibracaoSinteticaEReprovacao(t *testing.T) {
	mk := func(raw int) []v6Frame {
		frames := make([]v6Frame, 512)
		for i := range frames {
			for ch := range frames[i].raw {
				frames[i].raw[ch] = raw
			}
		}
		return frames
	}
	cal, err := v6ComputeCalibration(mk(2027), mk(2027), mk(1830))
	if err != nil {
		t.Fatalf("calibracao sintetica recusada: %v", err)
	}
	if cal.Deltas[1] != 197 || cal.Offsets[1] != -21 {
		t.Errorf("delta/offset DII = %d/%d, esperado 197/-21", cal.Deltas[1], cal.Offsets[1])
	}
	if _, err := v6ComputeCalibration(mk(2027), mk(2027), mk(2027)); err == nil {
		t.Error("delta 0 deveria reprovar")
	}
	if _, err := v6ComputeCalibration(mk(2027)[:100], mk(2027), mk(1830)); err == nil {
		t.Error("coleta incompleta deveria reprovar")
	}
}

func TestWinCardioV6Proto(t *testing.T) {
	if !isMicromedV6(v6FakePath) {
		t.Error("caminho do v6 nao reconhecido")
	}
	if isMicromedV6(`\\?\usb#vid_14e6&pid_0006#X#{3c5e1462-5695-4e18-876b-f3f3d08aaf18}`) {
		t.Error("PID_0006 (Rev 2) nao e o v6 provado")
	}
	if got := v6MaskPath(v6FakePath); strings.Contains(got, "TESTE") {
		t.Errorf("mascara vazou o trecho do caminho: %s", got)
	}
	// setup packet AN571 por valor, layout little-endian
	packed := v6PackSetupPacket(v6ReqIfcEnable(true))
	if packed != 0x0000000000010041 {
		t.Errorf("IFC_ENABLE empacotado = %016x", packed)
	}
	baud := v6ReqSetBaudRate(230400)
	if len(baud.Data) != 4 || baud.Request != 0x1E {
		t.Errorf("SET_BAUDRATE errado: %+v", baud)
	}
	if v6DetailCbSize(8) != 8 || v6DetailCbSize(4) != 6 {
		t.Error("cbSize errado")
	}
}

// ---------- aparelho v6 falso ----------

type fakeV6 struct {
	mu         sync.Mutex
	inbox      []byte
	writes     []byte
	mode       byte // 'R' referencia, 'U' degrau
	calibrated bool
	acquiring  bool
	sampleIdx  int
	closed     bool
	iBudget    int // limite de 'I' respondidos se iLimited (assinatura parcial)
	iLimited   bool
}

func (f *fakeV6) queueCalFrames(raw int, n int) {
	fr := v6FrameBytes([9]int{raw, raw, raw, raw, raw, raw, raw, raw, raw})
	for i := 0; i < n; i++ {
		f.inbox = append(f.inbox, fr...)
	}
}

func (f *fakeV6) genAcqFrame() []byte {
	// ECG sintetico a 600 Hz: pulso de DII a cada 1 s
	phase := f.sampleIdx % 600
	f.sampleIdx++
	dii := 0
	if phase >= 100 && phase < 112 {
		dii = (phase - 100) * 12
	} else if phase >= 112 && phase < 124 {
		dii = 144 - (phase-112)*12
	}
	vals := [9]int{dii / 2, dii, 0, -dii / 3, dii / 2, dii * 2 / 3, dii, dii, dii}
	var raw [9]int
	for i, v := range vals {
		raw[i] = 2027 + v // offset -21, como o aparelho real
	}
	return v6FrameBytes(raw)
}

func (f *fakeV6) Write(data []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range data {
		f.writes = append(f.writes, c)
		switch c {
		case 'I':
			for i := 0; i < 5; i++ {
				if f.iLimited {
					if f.iBudget <= 0 {
						break
					}
					f.iBudget--
				}
				f.inbox = append(f.inbox, 'I')
			}
		case 'Z', 'C':
			f.mode = 'R'
		case 'U':
			f.mode = 'U'
		case 'G':
			f.calibrated = true
		case 'P':
			f.acquiring = false
		case 'O':
			if f.calibrated {
				f.acquiring = true
			} else if f.mode == 'U' {
				f.queueCalFrames(1830, 600)
			} else {
				f.queueCalFrames(2027, 600)
			}
		}
	}
	return len(data), nil
}

func (f *fakeV6) Read(data []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.inbox) == 0 && f.acquiring {
		for len(f.inbox) < len(data) {
			f.inbox = append(f.inbox, f.genAcqFrame()...)
		}
	}
	if len(f.inbox) == 0 {
		return 0, nil
	}
	n := copy(data, f.inbox)
	f.inbox = f.inbox[n:]
	return n, nil
}

func (f *fakeV6) Close() error      { f.mu.Lock(); f.closed = true; f.mu.Unlock(); return nil }
func (f *fakeV6) Cancel()           {}
func (f *fakeV6) DropControlLines() {}
func (f *fakeV6) Purge()            { f.mu.Lock(); f.inbox = nil; f.mu.Unlock() }
func (f *fakeV6) writesSnapshot() []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]byte{}, f.writes...)
}

func setupFakeV6(t *testing.T, fake *fakeV6) {
	t.Helper()
	oldList, oldOpen := listV6PathsFunc, openV6Func
	listV6PathsFunc = func() ([]string, error) { return []string{v6FakePath}, nil }
	openV6Func = func(path string) (serialPort, error) {
		if path != v6FakePath {
			return nil, errSemV6
		}
		return fake, nil
	}
	t.Cleanup(func() { listV6PathsFunc, openV6Func = oldList, oldOpen })
}

func waitReady(t *testing.T, timeout time.Duration) map[string]any {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		st := dynCap.status()
		if st["state"] == dynStateError {
			t.Fatalf("erro na sessao: %v", st["message"])
		}
		if st["state"] == dynStateRunning && st["ready"] == true {
			return st
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("sessao nao ficou pronta")
	return nil
}

func TestWinCardioV6SessaoRegistroEPacote(t *testing.T) {
	fake := &fakeV6{}
	setupFakeV6(t, fake)
	oldCfg, oldPath := cfg, configPath
	t.Cleanup(func() {
		dynCap.stopPrevious()
		cfg, configPath = oldCfg, oldPath
		dynCap.mu.Lock()
		dynCap.state = dynStateStopped
		dynCap.selection = ""
		dynCap.wantRunning = false
		dynCap.mu.Unlock()
	})
	t.Setenv("ECG_DESKTOP_WC_SETTLE_SECONDS", "1")
	configPath = filepath.Join(t.TempDir(), "cfg.json")
	cfg = Config{Device: deviceWinCardioV6, OutputFolder: t.TempDir()}
	dynCap.mu.Lock()
	dynCap.state = dynStateStopped
	dynCap.wantRunning = true
	dynCap.mu.Unlock()

	gen := dynCap.beginTransitionDevice("", false, deviceWinCardioV6)
	if gen == 0 {
		t.Fatal("beginTransition recusou")
	}
	go wc6StartSession(gen, "")
	st := waitReady(t, 25*time.Second)
	if st["device"] != deviceWinCardioV6 || st["port"] != "USB" || st["sample_rate_hz"] != 600 {
		t.Fatalf("status device=%v port=%v rate=%v", st["device"], st["port"], st["sample_rate_hz"])
	}
	if st["calibration"] == nil {
		t.Error("sem calibracao no status")
	}
	if cfg.LastDevice != deviceWinCardioV6 {
		t.Errorf("ultimo que funcionou = %v", cfg.LastDevice)
	}
	// espera juntar tracado assentado suficiente para o registro
	deadline := time.Now().Add(15 * time.Second)
	var snap *pendingRecord
	for time.Now().Before(deadline) {
		var err error
		snap, err = captureSnapshot(10)
		if err == nil && snap.samples >= 6000 {
			break
		}
		snap = nil
		time.Sleep(200 * time.Millisecond)
	}
	if snap == nil {
		t.Fatal("nao juntou 10 s de tracado assentado do v6")
	}
	if snap.device != deviceWinCardioV6 || snap.rate != 600 || snap.samples != 6000 {
		t.Fatalf("registro device=%v rate=%v amostras=%d", snap.device, snap.rate, snap.samples)
	}
	if len(snap.raw) != 6000*v6FrameSize {
		t.Fatalf("bruto com %d bytes, esperado %d (quadros de 20)", len(snap.raw), 6000*v6FrameSize)
	}
	if snap.calibration == nil || snap.calibration.Deltas[1] != 197 {
		t.Fatalf("calibracao do registro: %+v", snap.calibration)
	}
	snap.number = 1
	resp, err := saveExamPackage(Patient{Name: "Teste Simulador"}, []*pendingRecord{snap})
	if err != nil {
		t.Fatalf("salvar pacote v6: %v", err)
	}
	manifest := resp["manifest"].(Manifest)
	if manifest.SourceSystem != "wincardio-v6" || manifest.Calibration == nil {
		t.Fatalf("manifest origem=%v calibracao=%v", manifest.SourceSystem, manifest.Calibration)
	}
	if manifest.Records[0].SamplingRateHz != 600 {
		t.Errorf("taxa no manifest = %d", manifest.Records[0].SamplingRateHz)
	}
	data, err := os.ReadFile(resp["package_path"].(string))
	if err != nil {
		t.Fatal(err)
	}
	view, err := parseEcgpackForView(data)
	if err != nil {
		t.Fatalf("abrir pacote v6: %v", err)
	}
	rec := view.Records[0]
	if rec.Device != "wincardio-v6" || !rec.Calibrated || rec.SamplingRateHz != 600 {
		t.Errorf("registro aberto device=%v calibrado=%v taxa=%d", rec.Device, rec.Calibrated, rec.SamplingRateHz)
	}
	// comandos da sessao: calibrou (S/Z/B/A/C/U), aprovou (G) e adquiriu (O)
	writes := string(fake.writesSnapshot())
	for _, cmd := range []string{"S", "Z", "B", "A", "C", "U", "G", "O"} {
		if !strings.Contains(writes, cmd) {
			t.Errorf("comando %s nao enviado na sessao: %q", cmd, writes)
		}
	}
}

func TestAutoSoWinCardioV6(t *testing.T) {
	fake := &fakeV6{}
	setupAuto(t, deviceDynamis, map[string]serialPort{}, nil)
	setupFakeV6(t, fake)
	st := runAuto(t)
	if st["device"] != deviceWinCardioV6 || st["port"] != "USB" {
		t.Fatalf("detectou %v na %v, esperado WinCardio v6 no USB", st["device"], st["port"])
	}
	if st["detected_auto"] != true || st["both_detected"] != false {
		t.Errorf("detected_auto=%v both=%v", st["detected_auto"], st["both_detected"])
	}
	if cfg.Device != deviceAuto || cfg.LastDevice != deviceWinCardioV6 {
		t.Errorf("cfg device=%v last=%v", cfg.Device, cfg.LastDevice)
	}
}

func TestAutoV6EDynamisUsaUltimo(t *testing.T) {
	// ultimo = v6: escolhe o v6, Dynamis so sondado (sem stream)
	dyn := &fakeDyn{mode: "ok"}
	fake := &fakeV6{}
	setupAuto(t, deviceWinCardioV6, map[string]serialPort{"COM9": dyn}, nil)
	setupFakeV6(t, fake)
	st := runAuto(t)
	if st["device"] != deviceWinCardioV6 || st["both_detected"] != true {
		t.Fatalf("device=%v both=%v, esperado v6 com aviso", st["device"], st["both_detected"])
	}
	if dyn.startCount() != 0 {
		t.Error("stream do Dynamis iniciado sem ser o escolhido")
	}

	// ultimo = Dynamis: escolhe o Dynamis, v6 so sondado (sem calibrar)
	dyn2 := &fakeDyn{mode: "ok"}
	fake2 := &fakeV6{}
	setupAuto(t, deviceDynamis, map[string]serialPort{"COM9": dyn2}, nil)
	setupFakeV6(t, fake2)
	st = runAuto(t)
	if st["device"] != deviceDynamis || st["both_detected"] != true {
		t.Fatalf("device=%v both=%v, esperado Dynamis com aviso", st["device"], st["both_detected"])
	}
	for _, c := range fake2.writesSnapshot() {
		if c == 'S' || c == 'Z' || c == 'B' || c == 'C' || c == 'U' || c == 'O' || c == 'G' {
			t.Errorf("v6 nao escolhido recebeu comando de calibracao/aquisicao %q", c)
		}
	}
}

func TestAutoV6RespostaParcialNaoIdentifica(t *testing.T) {
	fake := &fakeV6{iBudget: 10, iLimited: true} // so 10 letras I: assinatura incompleta
	setupAuto(t, deviceDynamis, map[string]serialPort{}, nil)
	setupFakeV6(t, fake)
	st := runAuto(t)
	if st["state"] != dynStateError {
		t.Fatalf("resposta parcial do v6 identificou algo: estado=%v device=%v", st["state"], st["device"])
	}
	for _, c := range fake.writesSnapshot() {
		if c == 'O' || c == 'G' || c == 'S' {
			t.Errorf("calibracao/aquisicao sem assinatura completa: %q", c)
		}
	}
}

func TestChooseDetectedTresAparelhos(t *testing.T) {
	found := []detectedDevice{
		{device: deviceDynamis, cand: ftdiPort{Port: "COM9"}},
		{device: deviceWinCardio, cand: ftdiPort{Port: "COM2"}},
		{device: deviceWinCardioV6, v6Path: v6FakePath},
	}
	for _, last := range []string{deviceDynamis, deviceWinCardio, deviceWinCardioV6} {
		chosen, both := chooseDetected(found, last)
		if !both || chosen.device != last {
			t.Errorf("ultimo=%v escolheu %v both=%v", last, chosen.device, both)
		}
	}
}

// v6BlockingFake imita o aparelho real atras do WinUSB: responde
// exatamente 1 byte 'I' por 'I' recebido e a leitura BLOQUEIA
// 100 ms quando nao ha nada (timeout do pipe). No laco sincrono da
// v0.7.0 isso limitava o handshake a ~13 'I' em 1500 ms e nunca
// passava de 19 seguidos; com o leitor assincrono (igual ao
// captura-v6 provado) os 'I' saem a cada 50 ms e identifica.
type v6BlockingFake struct {
	mu    sync.Mutex
	inbox []byte
}

func (f *v6BlockingFake) Write(data []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range data {
		if c == 'I' {
			f.inbox = append(f.inbox, 'I')
		}
	}
	return len(data), nil
}

func (f *v6BlockingFake) Read(data []byte) (int, error) {
	f.mu.Lock()
	if len(f.inbox) == 0 {
		f.mu.Unlock()
		time.Sleep(100 * time.Millisecond) // timeout do pipe WinUSB
		return 0, nil
	}
	n := copy(data, f.inbox)
	f.inbox = f.inbox[n:]
	f.mu.Unlock()
	return n, nil
}

func (f *v6BlockingFake) Close() error      { return nil }
func (f *v6BlockingFake) Cancel()           {}
func (f *v6BlockingFake) DropControlLines() {}
func (f *v6BlockingFake) Purge()            { f.mu.Lock(); f.inbox = nil; f.mu.Unlock() }

func TestV6HandshakeLeituraBloqueante100ms(t *testing.T) {
	fake := &v6BlockingFake{}
	start := time.Now()
	ok, st := v6HandshakeDiag(fake, nil)
	if !ok {
		t.Fatalf("handshake nao identificou com leitura bloqueante de 100 ms: %s", st.detail())
	}
	if st.maxSeq <= 19 || st.sent < 20 {
		t.Errorf("stats inesperadas: %s", st.detail())
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("handshake demorou %v, esperado ~1,3 s", elapsed)
	}
}

func TestV6HandshakeSemRespostaDetalhe(t *testing.T) {
	mudo := &v6SilentFake{}
	ok, st := v6HandshakeDiag(mudo, nil)
	if ok {
		t.Fatal("identificou aparelho mudo")
	}
	if st.received != 0 || st.maxSeq != 0 || st.sent < 20 {
		t.Errorf("stats do mudo inesperadas: %s", st.detail())
	}
}

type v6SilentFake struct{}

func (f *v6SilentFake) Write(data []byte) (int, error) { return len(data), nil }
func (f *v6SilentFake) Read(data []byte) (int, error) {
	time.Sleep(100 * time.Millisecond)
	return 0, nil
}
func (f *v6SilentFake) Close() error      { return nil }
func (f *v6SilentFake) Cancel()           {}
func (f *v6SilentFake) DropControlLines() {}
func (f *v6SilentFake) Purge()            {}
