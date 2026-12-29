package main

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

const rev2FakePath = `\\?\usb#vid_14e6&pid_0006#TESTE#{3c5e1462-5695-4e18-876b-f3f3d08aaf18}`

func rev2FrameBytes(status uint16, raw [8]int16) []byte {
	b := make([]byte, rev2FrameSize)
	b[0], b[1] = 0x55, 0xAA
	binary.LittleEndian.PutUint16(b[2:4], status)
	for ch := 0; ch < 8; ch++ {
		binary.LittleEndian.PutUint16(b[4+2*ch:6+2*ch], uint16(raw[ch]))
	}
	return b
}

func rev2CalFromReal(t *testing.T) rev2Calibration {
	t.Helper()
	cal, err := rev2ParseCalibration(readReal(t, "captura-aparelho-v11-20261228-134458-cal.bin"))
	if err != nil {
		t.Fatalf("calibracao real do Rev 2 recusada: %v", err)
	}
	return cal
}

func TestWinCardioRev2CalibracaoECapturaReais(t *testing.T) {
	cal := rev2CalFromReal(t)
	for i := 0; i < 8; i++ {
		if cal.deltas[i] < 325 || cal.deltas[i] > 328 {
			t.Errorf("canal %d delta %d fora de 325-328", i, cal.deltas[i])
		}
	}
	data := readReal(t, "captura-aparelho-v11-20261228-134458.bin")
	p := &rev2Parser{cal: cal}
	parsed := p.feed(data, true)
	if len(parsed) != 8997 {
		t.Fatalf("quadros %d, esperado 8997 (600 Hz x 15 s)", len(parsed))
	}
	// o .bin comeca no meio de um quadro (4 bytes de rabo); depois
	// disso o fluxo e limpo, sem ressincronizar no meio
	if p.frames.discarded > 4 || p.frames.resyncs > 1 {
		t.Errorf("descartados %d ressincronizacoes %d na captura limpa", p.frames.discarded, p.frames.resyncs)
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
		if len(pk.raw) != rev2FrameSize {
			t.Fatalf("bruto com %d bytes, esperado 22", len(pk.raw))
		}
	}
	if saturated != 0 {
		t.Errorf("amostras com eletrodo solto/saturacao %d, esperado 0", saturated)
	}
	sorted := append([]int(nil), dii...)
	sort.Ints(sorted)
	median := sorted[len(sorted)/2]
	if median < -20 || median > 0 {
		t.Errorf("mediana DII %d, esperado ~-12", median)
	}
	hr := estimateHeartRateRate(samples, rev2SampleRateHz)
	if math.Abs(hr-59.8) > 2 {
		t.Errorf("FC %.1f, esperado ~59,8", hr)
	}
	// QRS de DII acima da base: 268-271 contagens = 0,70-0,71 mV a 384/mV
	qrs := sorted[len(sorted)-1] - median
	if qrs < 260 || qrs > 280 {
		t.Errorf("QRS DII %d contagens acima da base, esperado 268-271", qrs)
	}
	t.Logf("rev2 real: %d quadros, FC %.1f, mediana DII %d, QRS %d contagens (%.2f mV)",
		len(parsed), hr, median, qrs, float64(qrs)/rev2CountsPerMV)
}

func TestWinCardioRev2ParserRessincroniza(t *testing.T) {
	cal := rev2CalFromReal(t)
	data := readReal(t, "captura-aparelho-v11-20261228-134458.bin")
	joined := append(append([]byte{0x01, 0x55, 0x00}, data[7:]...), 0x55, 0xAA, 0xFF)
	joined = append(joined, data...)
	p := &rev2Parser{cal: cal}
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

func TestWinCardioRev2CalibracaoReprovaDeltaZero(t *testing.T) {
	b := make([]byte, 36)
	for i := 0; i < 9; i++ {
		binary.LittleEndian.PutUint16(b[18+2*i:20+2*i], 328)
	}
	if _, err := rev2ParseCalibration(b); err != nil {
		t.Fatalf("calibracao valida recusada: %v", err)
	}
	binary.LittleEndian.PutUint16(b[18:20], 0)
	if _, err := rev2ParseCalibration(b); err == nil {
		t.Error("delta zero aceito")
	}
	if _, err := rev2ParseCalibration(b[:20]); err == nil {
		t.Error("resposta curta aceita")
	}
}

func TestWinCardioRev2EletrodoSoltoPorBits(t *testing.T) {
	cal := rev2IdentityCalibration()
	// V3 solto (bit 8) + BD solto (bit 2)
	f, ok := rev2ParseFrame(rev2FrameBytes(1<<8|rev2StatusBD, [8]int16{}))
	if !ok {
		t.Fatal("quadro nao parseou")
	}
	s := rev2DecodeFrame(f, cal)
	for _, lead := range []int{0, 1, 3, 8} { // DI, DII, aVR, V3
		if s.sat&(1<<uint(lead)) == 0 {
			t.Errorf("derivacao %d nao marcada solta (sat=%04x)", lead, s.sat)
		}
	}
	for _, lead := range []int{2, 4, 5, 6, 7, 9, 10, 11} {
		if s.sat&(1<<uint(lead)) != 0 {
			t.Errorf("derivacao %d marcada sem motivo (sat=%04x)", lead, s.sat)
		}
	}
	// status normal da captura real (0x0002): nada solto
	f2, _ := rev2ParseFrame(rev2FrameBytes(0x0002, [8]int16{}))
	if s2 := rev2DecodeFrame(f2, cal); s2.sat != 0 {
		t.Errorf("status normal marcou solto: %04x", s2.sat)
	}
}

func TestWinCardioRev2RecuperacaoJKPolling(t *testing.T) {
	now := time.Now()
	r := rev2SaturationRecovery{now: func() time.Time { return now }}
	sat := rev2Frame{status: rev2StatusSat}
	clean := rev2Frame{status: 0x0002}
	if cmd, ok := r.observe(sat); ok {
		t.Fatalf("J/K antes do primeiro polling: %q", cmd)
	}
	now = now.Add(1 * time.Second)
	if cmd, ok := r.observe(sat); ok {
		t.Fatalf("J/K antes de 2 s: %q", cmd)
	}
	now = now.Add(1 * time.Second)
	if cmd, ok := r.observe(clean); !ok || cmd != 'J' {
		t.Fatalf("polling com saturacao vista: cmd=%q ok=%v, esperado J", cmd, ok)
	}
	now = now.Add(2 * time.Second)
	if cmd, ok := r.observe(sat); ok {
		t.Fatalf("J repetido com saturacao continua: %q", cmd)
	}
	now = now.Add(2 * time.Second)
	if cmd, ok := r.observe(clean); !ok || cmd != 'K' {
		t.Fatalf("polling limpo apos J: cmd=%q ok=%v, esperado K", cmd, ok)
	}
}

func TestWinCardioRev2Proto(t *testing.T) {
	if !isMicromedRev2(rev2FakePath) {
		t.Error("caminho do Rev 2 nao reconhecido")
	}
	if isMicromedRev2(v6FakePath) {
		t.Error("PID_0004 (Rev 1) nao e o Rev 2")
	}
	if isMicromedV6(rev2FakePath) {
		t.Error("PID_0006 nao e o v6")
	}
	if deviceCountsPerMV(deviceWinCardioRev2) != 384 || deviceSampleRate(deviceWinCardioRev2) != 600 {
		t.Error("escala/taxa do Rev 2 erradas")
	}
	if !deviceCalibrated(deviceWinCardioRev2) || !isUSBDevice(deviceWinCardioRev2) {
		t.Error("Rev 2 deveria ser calibrado e USB")
	}
}

// ---------- aparelho Rev 2 falso ----------

type fakeRev2 struct {
	mu         sync.Mutex
	inbox      []byte
	writes     []byte
	calibrated bool
	acquiring  bool
	sampleIdx  int
	closed     bool
	iBudget    int
	iLimited   bool
}

func (f *fakeRev2) genAcqFrame() []byte {
	phase := f.sampleIdx % 600
	f.sampleIdx++
	dii := 0
	if phase >= 100 && phase < 112 {
		dii = (phase - 100) * 12
	} else if phase >= 112 && phase < 124 {
		dii = 270 - (phase-112)*12
		if dii < 0 {
			dii = 0
		}
	}
	raw := [8]int16{int16(dii / 2), int16(dii), int16(-dii / 3), int16(dii / 2),
		int16(dii * 2 / 3), int16(dii), int16(dii), int16(dii)}
	return rev2FrameBytes(0x0002, raw)
}

func (f *fakeRev2) Write(data []byte) (int, error) {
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
				f.inbox = append(f.inbox, 'i')
			}
		case 'V':
			f.inbox = append(f.inbox, []byte("1.0.1\x00")...)
		case 'T':
			resp := make([]byte, 36)
			for i := 0; i < 9; i++ {
				binary.LittleEndian.PutUint16(resp[2*i:2*i+2], uint16(0xFFEC))
				binary.LittleEndian.PutUint16(resp[18+2*i:20+2*i], 328)
			}
			f.inbox = append(f.inbox, resp...)
			f.calibrated = true
		case 'P':
			f.acquiring = false
		case 'O':
			if f.calibrated {
				f.acquiring = true
			}
		}
	}
	return len(data), nil
}

func (f *fakeRev2) Read(data []byte) (int, error) {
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

func (f *fakeRev2) Close() error      { f.mu.Lock(); f.closed = true; f.mu.Unlock(); return nil }
func (f *fakeRev2) Cancel()           {}
func (f *fakeRev2) DropControlLines() {}
func (f *fakeRev2) Purge()            { f.mu.Lock(); f.inbox = nil; f.mu.Unlock() }
func (f *fakeRev2) writesSnapshot() []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]byte{}, f.writes...)
}

func setupFakeRev2(t *testing.T, fake *fakeRev2, paths []string) {
	t.Helper()
	oldList, oldOpen := listRev2PathsFunc, openRev2Func
	listRev2PathsFunc = func() ([]string, error) { return paths, nil }
	openRev2Func = func(path string) (serialPort, error) {
		if path != rev2FakePath {
			return nil, errSemV6
		}
		return fake, nil
	}
	t.Cleanup(func() { listRev2PathsFunc, openRev2Func = oldList, oldOpen })
}

func TestWinCardioRev2SessaoRegistroEPacote(t *testing.T) {
	fake := &fakeRev2{}
	setupFakeRev2(t, fake, []string{rev2FakePath})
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
	cfg = Config{Device: deviceWinCardioRev2, OutputFolder: t.TempDir()}
	dynCap.mu.Lock()
	dynCap.state = dynStateStopped
	dynCap.wantRunning = true
	dynCap.mu.Unlock()

	gen := dynCap.beginTransitionDevice("", false, deviceWinCardioRev2)
	if gen == 0 {
		t.Fatal("beginTransition recusou")
	}
	go rev2StartSession(gen, "")
	st := waitReady(t, 25*time.Second)
	if st["device"] != deviceWinCardioRev2 || st["port"] != "USB" || st["sample_rate_hz"] != 600 {
		t.Fatalf("status device=%v port=%v rate=%v", st["device"], st["port"], st["sample_rate_hz"])
	}
	if st["counts_per_mv"] != 384 {
		t.Errorf("counts_per_mv=%v, esperado 384", st["counts_per_mv"])
	}
	if cfg.LastDevice != deviceWinCardioRev2 {
		t.Errorf("ultimo que funcionou = %v", cfg.LastDevice)
	}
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
		t.Fatal("nao juntou 10 s de tracado assentado do Rev 2")
	}
	if snap.device != deviceWinCardioRev2 || snap.rate != 600 || snap.samples != 6000 {
		t.Fatalf("registro device=%v rate=%v amostras=%d", snap.device, snap.rate, snap.samples)
	}
	if len(snap.raw) != 6000*rev2FrameSize {
		t.Fatalf("bruto com %d bytes, esperado %d (quadros de 22)", len(snap.raw), 6000*rev2FrameSize)
	}
	if snap.calibration == nil || snap.calibration.Deltas[1] != 328 ||
		snap.calibration.CountsPerMV != 384 || snap.calibration.DeviceVersion != "1.0.1" {
		t.Fatalf("calibracao do registro: %+v", snap.calibration)
	}
	snap.number = 1
	resp, err := saveExamPackage(Patient{Name: "Teste Simulador", CPF: "529.982.247-25"}, []*pendingRecord{snap})
	if err != nil {
		t.Fatalf("salvar pacote Rev 2: %v", err)
	}
	manifest := resp["manifest"].(Manifest)
	if manifest.SourceSystem != "wincardio-rev2" || manifest.Calibration == nil ||
		manifest.Calibration.CountsPerMV != 384 || manifest.Calibration.DeviceVersion != "1.0.1" {
		t.Fatalf("manifest origem=%v calibracao=%+v", manifest.SourceSystem, manifest.Calibration)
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
		t.Fatalf("abrir pacote Rev 2: %v", err)
	}
	rec := view.Records[0]
	if rec.Device != "wincardio-rev2" || !rec.Calibrated || rec.CountsPerMV != 384 || rec.SamplingRateHz != 600 {
		t.Errorf("registro aberto device=%v calibrado=%v counts=%d taxa=%d",
			rec.Device, rec.Calibrated, rec.CountsPerMV, rec.SamplingRateHz)
	}
	writes := string(fake.writesSnapshot())
	for _, cmd := range []string{"V", "l", "T", "S", "O"} {
		if !strings.Contains(writes, cmd) {
			t.Errorf("comando %s nao enviado na sessao: %q", cmd, writes)
		}
	}
}

func TestAutoSoWinCardioRev2(t *testing.T) {
	fake := &fakeRev2{}
	setupAuto(t, deviceDynamis, map[string]serialPort{}, nil)
	setupFakeRev2(t, fake, []string{rev2FakePath})
	st := runAuto(t)
	if st["device"] != deviceWinCardioRev2 || st["port"] != "USB" {
		t.Fatalf("detectou %v na %v, esperado WinCardio Rev 2 no USB", st["device"], st["port"])
	}
	if st["detected_auto"] != true || st["both_detected"] != false {
		t.Errorf("detected_auto=%v both=%v", st["detected_auto"], st["both_detected"])
	}
	if cfg.Device != deviceAuto || cfg.LastDevice != deviceWinCardioRev2 {
		t.Errorf("cfg device=%v last=%v", cfg.Device, cfg.LastDevice)
	}
}

func TestAutoRev2ERev1UsaUltimo(t *testing.T) {
	// ultimo = Rev 2: escolhe o Rev 2, Rev 1 so sondado (sem calibrar)
	fake6 := &fakeV6{}
	fake2 := &fakeRev2{}
	setupAuto(t, deviceWinCardioRev2, map[string]serialPort{}, nil)
	setupFakeV6(t, fake6)
	setupFakeRev2(t, fake2, []string{rev2FakePath})
	st := runAuto(t)
	if st["device"] != deviceWinCardioRev2 || st["both_detected"] != true {
		t.Fatalf("device=%v both=%v, esperado Rev 2 com aviso", st["device"], st["both_detected"])
	}
	for _, c := range fake6.writesSnapshot() {
		if c == 'S' || c == 'Z' || c == 'B' || c == 'C' || c == 'U' || c == 'O' || c == 'G' {
			t.Errorf("Rev 1 nao escolhido recebeu comando de calibracao/aquisicao %q", c)
		}
	}

	// ultimo = Rev 1: escolhe o Rev 1, Rev 2 so sondado (sem V/T/O)
	fake6b := &fakeV6{}
	fake2b := &fakeRev2{}
	setupAuto(t, deviceWinCardioV6, map[string]serialPort{}, nil)
	setupFakeV6(t, fake6b)
	setupFakeRev2(t, fake2b, []string{rev2FakePath})
	st = runAuto(t)
	if st["device"] != deviceWinCardioV6 || st["both_detected"] != true {
		t.Fatalf("device=%v both=%v, esperado Rev 1 com aviso", st["device"], st["both_detected"])
	}
	for _, c := range fake2b.writesSnapshot() {
		if c == 'V' || c == 'l' || c == 'T' || c == 'S' || c == 'O' {
			t.Errorf("Rev 2 nao escolhido recebeu comando de versao/calibracao/aquisicao %q", c)
		}
	}
}

func TestAutoRev2RespostaParcialNaoIdentifica(t *testing.T) {
	fake := &fakeRev2{iBudget: 5, iLimited: true} // so 5 letras i: assinatura incompleta
	setupAuto(t, deviceDynamis, map[string]serialPort{}, nil)
	setupFakeRev2(t, fake, []string{rev2FakePath})
	st := runAuto(t)
	if st["state"] != dynStateError {
		t.Fatalf("resposta parcial do Rev 2 identificou algo: estado=%v device=%v", st["state"], st["device"])
	}
	for _, c := range fake.writesSnapshot() {
		if c == 'V' || c == 'T' || c == 'O' {
			t.Errorf("versao/calibracao/aquisicao sem assinatura completa: %q", c)
		}
	}
}

func TestChooseDetectedQuatroAparelhos(t *testing.T) {
	found := []detectedDevice{
		{device: deviceDynamis, cand: ftdiPort{Port: "COM9"}},
		{device: deviceWinCardio, cand: ftdiPort{Port: "COM2"}},
		{device: deviceWinCardioV6, v6Path: v6FakePath},
		{device: deviceWinCardioRev2, v6Path: rev2FakePath},
	}
	for _, last := range []string{deviceDynamis, deviceWinCardio, deviceWinCardioV6, deviceWinCardioRev2} {
		chosen, both := chooseDetected(found, last)
		if !both || chosen.device != last {
			t.Errorf("ultimo=%v escolheu %v both=%v", last, chosen.device, both)
		}
	}
}
