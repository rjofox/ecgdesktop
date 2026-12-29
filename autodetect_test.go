package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// serial falsa do Dynamis: responde a assinatura exata ao quadro
// combinado; registra se o stream foi iniciado (na sondagem nao pode)
type fakeDyn struct {
	mu      sync.Mutex
	inbox   []byte
	writes  [][]byte
	started int
	mode    string // "ok", "parcial" ou "lixo"
}

var dynSignatureResp = []byte{
	0x06, 0x00, 0x01, 0x12, 0x00, 0x52, 0xF1,
	0x0F, 0x20, 0x00, 0x01, 0x33,
	0x21, 0xFF, 0xFF, 0xFF, 0xFF,
	0x22, 0xFF, 0xFF, 0xFF, 0xFF, 0xF4,
}

func (f *fakeDyn) Write(data []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.writes = append(f.writes, append([]byte{}, data...))
	switch {
	case bytes.Equal(data, dynCmdCombined):
		switch f.mode {
		case "parcial":
			f.inbox = append(f.inbox, dynSignatureResp[:10]...)
		case "lixo":
			f.inbox = append(f.inbox, []byte("resposta qualquer sem assinatura!!")...)
		default:
			f.inbox = append(f.inbox, dynSignatureResp...)
		}
	case bytes.Equal(data, dynCmdStart):
		f.started++
	}
	return len(data), nil
}

func (f *fakeDyn) Read(data []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.inbox) == 0 {
		return 0, nil
	}
	n := copy(data, f.inbox)
	f.inbox = f.inbox[n:]
	return n, nil
}

func (f *fakeDyn) Close() error        { return nil }
func (f *fakeDyn) Cancel()             {}
func (f *fakeDyn) DropControlLines()   {}
func (f *fakeDyn) Purge()              { f.mu.Lock(); f.inbox = nil; f.mu.Unlock() }
func (f *fakeDyn) startCount() int     { f.mu.Lock(); defer f.mu.Unlock(); return f.started }
func (f *fakeDyn) sawStartOrCal() bool { return f.startCount() > 0 }

// v5 que responde so 10 letras I: assinatura incompleta, nao identifica
type fakeWCParcial struct {
	fakeWC
	responded bool
}

func (f *fakeWCParcial) Write(data []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range data {
		f.writes = append(f.writes, c)
		if c == 'I' && !f.responded {
			f.responded = true
			for i := 0; i < 10; i++ {
				f.inbox = append(f.inbox, 'I')
			}
		}
	}
	return len(data), nil
}

func (f *fakeWCParcial) calibrationBytes() []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []byte
	for _, c := range f.writes {
		if c == 'S' || c == 'Z' || c == 'B' || c == 'C' || c == 'U' || c == 'O' {
			out = append(out, c)
		}
	}
	return out
}

// prepara o modo automatico com portas falsas; devices: porta ->
// objeto serial (o mesmo a cada abertura, como o aparelho real)
func setupAuto(t *testing.T, last string, devices map[string]serialPort, latencies map[string]int) {
	t.Helper()
	oldOpen, oldList := openSerialFunc, listFTDIPortsFunc
	oldListV6, oldOpenV6 := listV6PathsFunc, openV6Func
	oldListRev2, oldOpenRev2 := listRev2PathsFunc, openRev2Func
	listV6PathsFunc = func() ([]string, error) { return nil, nil }
	openV6Func = func(path string) (serialPort, error) { return nil, errSemV6 }
	listRev2PathsFunc = func() ([]string, error) { return nil, nil }
	openRev2Func = func(path string) (serialPort, error) { return nil, errSemV6 }
	oldCfg, oldPath := cfg, configPath
	t.Cleanup(func() {
		dynCap.stopPrevious()
		openSerialFunc, listFTDIPortsFunc = oldOpen, oldList
		listV6PathsFunc, openV6Func = oldListV6, oldOpenV6
		listRev2PathsFunc, openRev2Func = oldListRev2, oldOpenRev2
		cfg, configPath = oldCfg, oldPath
		dynCap.mu.Lock()
		dynCap.state = dynStateStopped
		dynCap.selection = ""
		dynCap.detectedAuto, dynCap.bothDetected, dynCap.detectNote = false, false, ""
		dynCap.wantRunning = false
		dynCap.mu.Unlock()
	})
	t.Setenv("ECG_DESKTOP_WC_SETTLE_SECONDS", "1")
	configPath = filepath.Join(t.TempDir(), "cfg.json")
	cfg = Config{Device: deviceAuto, LastDevice: last, OutputFolder: t.TempDir()}
	listFTDIPortsFunc = func() ([]ftdiPort, error) {
		var out []ftdiPort
		for _, port := range []string{"COM9", "COM2", "COM5"} {
			if _, ok := devices[port]; ok {
				lat := -1
				if v, ok := latencies[port]; ok {
					lat = v
				}
				out = append(out, ftdiPort{Port: port, LatencyMS: lat,
					InstancePath: `SYSTEM\CurrentControlSet\Enum\FTDIBUS\VID_0403+PID_6001+` + port + `\0000`})
			}
		}
		return out, nil
	}
	openSerialFunc = func(port string, baud int, dtrRts bool) (serialPort, error) {
		dev, ok := devices[port]
		if !ok {
			return &silentSerial{}, nil
		}
		return dev, nil
	}
	dynCap.mu.Lock()
	dynCap.state = dynStateStopped
	dynCap.device = deviceDynamis
	dynCap.selection = ""
	dynCap.portClosedAt = time.Time{}
	dynCap.looseLatched = false
	dynCap.wantRunning = true
	dynCap.retryAttempt = 0
	dynCap.retryAt = time.Time{}
	dynCap.mu.Unlock()
}

func runAuto(t *testing.T) map[string]any {
	t.Helper()
	gen := dynCap.beginTransitionDevice("", false, deviceAuto)
	if gen == 0 {
		t.Fatal("beginTransition recusou")
	}
	go startSessionForDevice(gen, "")
	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		st := dynCap.status()
		if st["state"] == dynStateError {
			return st
		}
		if st["state"] == dynStateRunning && st["ready"] == true {
			return st
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("deteccao nao terminou")
	return nil
}

func TestAutoSoWinCardio(t *testing.T) {
	wc := &fakeWC{}
	setupAuto(t, deviceDynamis, map[string]serialPort{
		"COM9": &silentSerial{},
		"COM2": wc,
	}, map[string]int{"COM2": 16})
	st := runAuto(t)
	if st["device"] != deviceWinCardio || st["port"] != "COM2" {
		t.Fatalf("detectou %v na %v, esperado WinCardio v5 na COM2", st["device"], st["port"])
	}
	if st["detected_auto"] != true || st["both_detected"] != false {
		t.Errorf("detected_auto=%v both=%v", st["detected_auto"], st["both_detected"])
	}
	if st["device_selection"] != deviceAuto || cfg.Device != deviceAuto {
		t.Errorf("escolha automatica nao preservada: status=%v cfg=%v", st["device_selection"], cfg.Device)
	}
	if cfg.LastDevice != deviceWinCardio {
		t.Errorf("ultimo que funcionou = %v", cfg.LastDevice)
	}
	if st["latency_needs_apply"] != true {
		t.Errorf("latencia 16 do v5 detectado deveria pedir aplicar 8: %v", st["latency_ms"])
	}
}

func TestAutoSoDynamis(t *testing.T) {
	dyn := &fakeDyn{mode: "ok"}
	// ultimo = v5 forca sondar o v5 primeiro na porta do Dynamis
	setupAuto(t, deviceWinCardio, map[string]serialPort{
		"COM9": dyn,
		"COM2": &silentSerial{},
	}, nil)
	st := runAuto(t)
	if st["device"] != deviceDynamis || st["port"] != "COM9" {
		t.Fatalf("detectou %v na %v, esperado Dynamis na COM9", st["device"], st["port"])
	}
	if st["detected_auto"] != true || st["both_detected"] != false {
		t.Errorf("detected_auto=%v both=%v", st["detected_auto"], st["both_detected"])
	}
	// stream iniciado uma unica vez, ja na sessao (nunca na sondagem)
	if dyn.startCount() != 1 {
		t.Errorf("start enviado %d vezes, esperado 1", dyn.startCount())
	}
	if cfg.Device != deviceAuto || cfg.LastDevice != deviceDynamis {
		t.Errorf("cfg device=%v last=%v", cfg.Device, cfg.LastDevice)
	}
}

func TestAutoOsDoisUsaUltimo(t *testing.T) {
	dyn := &fakeDyn{mode: "ok"}
	wc := &fakeWC{}
	setupAuto(t, deviceWinCardio, map[string]serialPort{
		"COM9": dyn,
		"COM2": wc,
	}, map[string]int{"COM2": 8})
	st := runAuto(t)
	if st["device"] != deviceWinCardio {
		t.Fatalf("com os dois e ultimo=v5, escolheu %v", st["device"])
	}
	if st["both_detected"] != true {
		t.Error("both_detected deveria ser true")
	}
	note, _ := st["detect_note"].(string)
	if !strings.Contains(note, "Os dois aparelhos foram detectados") {
		t.Errorf("aviso dos dois ausente: %q", note)
	}
	if dyn.sawStartOrCal() {
		t.Error("stream do Dynamis iniciado mesmo sem ser o escolhido")
	}
	// desempate inverso na funcao de escolha
	found := []detectedDevice{
		{device: deviceDynamis, cand: ftdiPort{Port: "COM9"}},
		{device: deviceWinCardio, cand: ftdiPort{Port: "COM2"}},
	}
	chosen, both := chooseDetected(found, deviceDynamis)
	if !both || chosen.device != deviceDynamis {
		t.Errorf("chooseDetected ultimo=dynamis: %v both=%v", chosen.device, both)
	}
}

func TestAutoNenhumResponde(t *testing.T) {
	setupAuto(t, deviceDynamis, map[string]serialPort{
		"COM9": &silentSerial{},
		"COM2": &silentSerial{},
	}, nil)
	st := runAuto(t)
	if st["state"] != dynStateError {
		t.Fatalf("estado %v, esperado erro sem chutar aparelho", st["state"])
	}
	msg, _ := st["message"].(string)
	if !strings.Contains(msg, "nenhum aparelho identificado") {
		t.Errorf("mensagem de erro inesperada: %q", msg)
	}
	if st["detected_auto"] != false {
		t.Error("detected_auto true sem aparelho")
	}
}

func TestAutoRespostaParcialNaoIdentifica(t *testing.T) {
	dyn := &fakeDyn{mode: "parcial"}
	wc := &fakeWCParcial{}
	setupAuto(t, deviceDynamis, map[string]serialPort{
		"COM9": dyn,
		"COM2": wc,
	}, nil)
	st := runAuto(t)
	if st["state"] != dynStateError {
		t.Fatalf("resposta parcial identificou algo: estado=%v device=%v", st["state"], st["device"])
	}
	if dyn.startCount() != 0 {
		t.Error("stream iniciado sem assinatura completa")
	}
	if cal := wc.calibrationBytes(); len(cal) != 0 {
		t.Errorf("calibracao enviada sem assinatura completa: %q", cal)
	}

	dynLixo := &fakeDyn{mode: "lixo"}
	setupAuto(t, deviceWinCardio, map[string]serialPort{"COM9": dynLixo}, nil)
	st = runAuto(t)
	if st["state"] != dynStateError || dynLixo.startCount() != 0 {
		t.Errorf("lixo identificou/iniciou: estado=%v starts=%d", st["state"], dynLixo.startCount())
	}
}

func TestAssinaturaDynamis(t *testing.T) {
	if !dynSignatureValid(dynSignatureResp) {
		t.Error("assinatura real recusada")
	}
	for _, bad := range [][]byte{
		nil,
		dynSignatureResp[:22],
		[]byte("IIIIIIIIIIIIIIIIIIIIIIII"),
	} {
		if dynSignatureValid(bad) {
			t.Errorf("assinatura invalida aceita: %q", bad)
		}
	}
}
