package main

import (
	"math"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"testing"
	"time"
)

func readReal(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "user", "files", name))
	if err != nil {
		t.Skipf("captura real ausente: %v", err)
	}
	return data
}

func wcCalFromReal(t *testing.T, prefix string) wcCalibration {
	t.Helper()
	var cols [3][][8]int
	for i, suffix := range []string{"-cal1.bin", "-cal2.bin", "-cal3.bin"} {
		p := &wcParser{cal: wcIdentityCalibration()}
		parsed := p.feed(readReal(t, prefix+suffix), true)
		if len(parsed) < 256 {
			t.Fatalf("%s: %d pacotes, esperado >=256", suffix, len(parsed))
		}
		for _, pk := range parsed[:256] {
			cols[i] = append(cols[i], wcDecodeRaw(pk.raw))
		}
	}
	cal, err := wcComputeCalibration(cols[0], cols[1], cols[2])
	if err != nil {
		t.Fatalf("calibracao real recusada: %v", err)
	}
	return cal
}

func TestWinCardioCalibracaoReal(t *testing.T) {
	cal := wcCalFromReal(t, "captura-wincardio-v5-calibracao-20261228-110214")
	for i, d := range cal.Deltas {
		if d < 195 || d > 201 {
			t.Errorf("canal %d delta %d fora de 196-199", i, d)
		}
		if cal.Gains[i] < 0.99 || cal.Gains[i] > 1.03 {
			t.Errorf("canal %d fator %.4f inesperado", i, cal.Gains[i])
		}
	}
}

func TestWinCardioAssentadaReal(t *testing.T) {
	cal := wcCalFromReal(t, "captura-wincardio-v5-calibracao-20261228-110214")
	data := readReal(t, "captura-wincardio-v5-calibracao-20261228-110214.bin")
	p := &wcParser{cal: cal}
	parsed := p.feed(data, true)
	if len(parsed) < 4400 || len(parsed) > 4600 {
		t.Fatalf("pacotes %d, esperado ~4500", len(parsed))
	}
	samples := make([]dynSample, len(parsed))
	saturated := 0
	dii := make([]int, len(parsed))
	for i, pk := range parsed {
		samples[i] = pk.sample
		dii[i] = int(pk.sample.leads[1])
		for _, v := range wcDecodeRaw(pk.raw) {
			if v >= 2047 || v <= -2048 {
				saturated++
			}
		}
	}
	if saturated != 0 {
		t.Errorf("amostras saturadas %d, esperado 0", saturated)
	}
	sorted := append([]int(nil), dii...)
	sort.Ints(sorted)
	median := sorted[len(sorted)/2]
	if median < -5 || median > 5 {
		t.Errorf("mediana DII %d, esperado ~1", median)
	}
	hr := estimateHeartRateRate(samples, wcSampleRateHz)
	if math.Abs(hr-59.8) > 2 {
		t.Errorf("FC %.1f, esperado ~59,8", hr)
	}
	t.Logf("assentada: %d pacotes, mediana DII %d, FC %.1f, resyncs %d, descartados %d",
		len(parsed), median, hr, p.resyncs, p.discarded)
}

func TestWinCardioSemAssentamentoReal(t *testing.T) {
	cal := wcCalFromReal(t, "captura-wincardio-v5-calibracao-20261228-105710")
	data := readReal(t, "captura-wincardio-v5-calibracao-20261228-105710.bin")
	p := &wcParser{cal: cal}
	parsed := p.feed(data, true)
	if len(parsed) < 4400 {
		t.Fatalf("pacotes %d", len(parsed))
	}
	sat := 0
	for _, pk := range parsed[:600] {
		if wcDecodeRaw(pk.raw)[1] >= 2047 {
			sat++
		}
	}
	if sat == 0 {
		t.Error("sem assentamento DII deveria nascer saturada")
	}
	t.Logf("sem assentamento: %d pacotes, DII saturada em %d das 600 primeiras", len(parsed), sat)
}

func TestWinCardioSemCalibracaoReal(t *testing.T) {
	data := readReal(t, "captura-wincardio-v5-20261228-105022.bin")
	p := &wcParser{cal: wcIdentityCalibration()}
	parsed := p.feed(data, true)
	if len(parsed) < 4400 || len(parsed) > 4600 {
		t.Fatalf("pacotes %d, esperado ~4501", len(parsed))
	}
}

func TestWinCardioParserRessincroniza(t *testing.T) {
	cal := wcCalFromReal(t, "captura-wincardio-v5-calibracao-20261228-110214")
	data := readReal(t, "captura-wincardio-v5-calibracao-20261228-110214.bin")
	// comeca no meio do stream + lixo no meio
	joined := append(append([]byte{}, data[5:]...), 0xAA, 0xBB, 0xCC)
	joined = append(joined, data...)
	p := &wcParser{cal: cal}
	parsed := p.feed(joined, true)
	if len(parsed) < 8500 {
		t.Fatalf("pacotes %d apos ressincronizar", len(parsed))
	}
}

func TestOrderCandidates(t *testing.T) {
	cands := []ftdiPort{{Port: "COM10"}, {Port: "COM2"}, {Port: "COM9"}}
	got := orderCandidates(cands, "COM9")
	if got[0].Port != "COM9" || got[1].Port != "COM2" || got[2].Port != "COM10" {
		t.Errorf("ordem %v", got)
	}
}

func TestLatencyArgsValidation(t *testing.T) {
	if err := writeLatencyTimer(`SYSTEM\CurrentControlSet\Enum\USB\VID_1234`, 8); err == nil {
		t.Error("instancia fora do FTDI deveria ser recusada")
	}
	if err := writeLatencyTimer(`SYSTEM\CurrentControlSet\Enum\FTDIBUS\VID_0403+PID_6001+X\0000`, 0); err == nil {
		t.Error("latencia 0 deveria ser recusada")
	}
	if err := writeLatencyTimer(`SYSTEM\CurrentControlSet\Enum\FTDIBUS\VID_0403+PID_6001+X\0000`, 300); err == nil {
		t.Error("latencia 300 deveria ser recusada")
	}
}

// ---------- serial falsa do v5 ----------

type fakeWC struct {
	mu     sync.Mutex
	inbox  []byte
	writes []byte
	mode   byte
	closed bool
}

func wcPacketBytes(raw [8]int) []byte {
	b := make([]byte, wcPacketSize)
	for g := 0; g < 4; g++ {
		even, odd := raw[2*g], raw[2*g+1]
		b[3*g] = byte(even >> 4)
		b[3*g+1] = byte((even&0xF)<<4 | (odd>>8)&0xF)
		b[3*g+2] = byte(odd)
	}
	b[12] = 0x80
	b[13] = 0x00
	return b
}

func (f *fakeWC) queuePackets(raw [8]int, n int) {
	pkt := wcPacketBytes(raw)
	for i := 0; i < n; i++ {
		f.inbox = append(f.inbox, pkt...)
	}
}

func (f *fakeWC) Write(data []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range data {
		f.writes = append(f.writes, c)
		switch c {
		case 'I':
			for i := 0; i < 30; i++ {
				f.inbox = append(f.inbox, 'I')
			}
		case 'Z', 'C':
			f.mode = 'Z'
		case 'U':
			f.mode = 'U'
		case 'O':
			raw := [8]int{0, 60, -40, 100, -10, -10, -40, -100}
			if f.mode == 'U' {
				for i := range raw {
					raw[i] += 198
				}
			}
			f.queuePackets(raw, 300)
		}
	}
	return len(data), nil
}

func (f *fakeWC) Read(data []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.inbox) == 0 {
		return 0, nil
	}
	n := copy(data, f.inbox)
	f.inbox = f.inbox[n:]
	return n, nil
}

func (f *fakeWC) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	return nil
}

func (f *fakeWC) Cancel()           {}
func (f *fakeWC) DropControlLines() {}
func (f *fakeWC) Purge() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inbox = nil
}

type silentSerial struct{ fakeWC }

func (s *silentSerial) Write(data []byte) (int, error) { return len(data), nil }
func (s *silentSerial) Read(data []byte) (int, error)  { return 0, nil }

func TestWinCardioSessaoComSerialFalsa(t *testing.T) {
	oldOpen, oldList := openSerialFunc, listFTDIPortsFunc
	defer func() { openSerialFunc, listFTDIPortsFunc = oldOpen, oldList }()
	t.Setenv("ECG_DESKTOP_WC_SETTLE_SECONDS", "1")
	listFTDIPortsFunc = func() ([]ftdiPort, error) {
		return []ftdiPort{
			{Port: "COM9", LatencyMS: 2, InstancePath: `SYSTEM\CurrentControlSet\Enum\FTDIBUS\VID_0403+PID_6001+A\0000`},
			{Port: "COM2", LatencyMS: 16, InstancePath: `SYSTEM\CurrentControlSet\Enum\FTDIBUS\VID_0403+PID_6001+B\0000`},
		}, nil
	}
	openSerialFunc = func(port string, baud int, dtrRts bool) (serialPort, error) {
		if baud != wcBaud || !dtrRts {
			t.Errorf("abertura v5 baud=%d dtrRts=%v", baud, dtrRts)
		}
		if port == "COM9" {
			return &silentSerial{}, nil // seria o Dynamis: nao responde I
		}
		return &fakeWC{}, nil
	}
	dynCap.mu.Lock()
	dynCap.state = dynStateStopped
	dynCap.wantRunning = true
	dynCap.mu.Unlock()
	gen := dynCap.beginTransitionDevice("", false, deviceWinCardio)
	if gen == 0 {
		t.Fatal("beginTransition recusou")
	}
	go wcStartSession(gen, "")
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		st := dynCap.status()
		if st["state"] == dynStateRunning && st["ready"] == true {
			if st["port"] != "COM2" {
				t.Fatalf("porta %v, esperado COM2", st["port"])
			}
			if st["latency_needs_apply"] != true {
				t.Errorf("latencia 16 deveria pedir aplicar 8: %v", st)
			}
			if st["calibration"] == nil {
				t.Error("sem calibracao no status")
			}
			dynCap.stopPrevious()
			return
		}
		if st["state"] == dynStateError {
			t.Fatalf("erro na sessao: %v", st["error"])
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("sessao v5 nao ficou pronta")
}

func TestWinCardioParserEmPedacos(t *testing.T) {
	cal := wcCalFromReal(t, "captura-wincardio-v5-calibracao-20261228-110214")
	data := readReal(t, "captura-wincardio-v5-calibracao-20261228-110214.bin")
	p := &wcParser{cal: cal}
	total := 0
	for off := 0; off < len(data); off += 105 { // fatias da reproducao
		end := off + 105
		if end > len(data) {
			end = len(data)
		}
		total += len(p.feed(data[off:end], end == len(data)))
	}
	if total < 4400 {
		t.Fatalf("pacotes em pedacos %d", total)
	}
}
