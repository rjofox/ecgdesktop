package main

import "testing"

func makeFrame(raw [9]int) []byte {
	b := []byte{0x55, 0xAA}
	for ch := 0; ch < 9; ch++ {
		b = append(b, byte(raw[ch]&0xFF), byte(ch<<4|raw[ch]>>8))
	}
	return b
}

func TestParseFrame(t *testing.T) {
	raw := [9]int{2048, 2200, 2048, 1900, 4095, 0, 1234, 2047, 3000}
	f, ok := parseFrame(makeFrame(raw))
	if !ok {
		t.Fatal("quadro valido recusado")
	}
	if f.raw != raw {
		t.Errorf("decodificacao errada: %+v", f)
	}
	if f.centered(1) != 152 || f.centered(5) != -2048 {
		t.Errorf("centrado errado: %d %d", f.centered(1), f.centered(5))
	}
	bad := makeFrame(raw)
	bad[3] = 0x18 // indice do canal 0 trocado
	if _, ok := parseFrame(bad); ok {
		t.Error("quadro com indice errado aceito")
	}
	bad2 := makeFrame(raw)
	bad2[1] = 0xAB
	if _, ok := parseFrame(bad2); ok {
		t.Error("quadro sem sincronismo aceito")
	}
}

func TestParserResync(t *testing.T) {
	raw := [9]int{2048, 2048, 2048, 2048, 2048, 2048, 2048, 2048, 2048}
	good := makeFrame(raw)
	// lixo antes, sincronismo falso no meio, quadro partido em dois feeds
	p := &frameParser{}
	stream := append([]byte{0x00, 0x55, 0x11, 0x49}, good...)
	stream = append(stream, 0x55, 0xAA, 0x01, 0x02, 0x03) // falso, curto
	stream = append(stream, good...)
	out := p.feed(stream[:30])
	out = append(out, p.feed(stream[30:])...)
	if len(out) != 2 || p.frames != 2 {
		t.Fatalf("esperado 2 quadros, veio %d (frames=%d discarded=%d resyncs=%d)",
			len(out), p.frames, p.discarded, p.resyncs)
	}
	if p.resyncs < 1 {
		t.Error("ressincronizacao nao contada")
	}
	// fluxo limpo continuo: nenhum descarte
	p2 := &frameParser{}
	var many []byte
	for i := 0; i < 600; i++ {
		many = append(many, makeFrame(raw)...)
	}
	out = p2.feed(many)
	if len(out) != 600 || p2.discarded != 0 || p2.resyncs != 0 {
		t.Errorf("fluxo limpo: %d quadros, discarded=%d resyncs=%d", len(out), p2.discarded, p2.resyncs)
	}
}

func calFrames(centered int) []frame {
	frames := make([]frame, 512)
	for i := range frames {
		for ch := 0; ch < 9; ch++ {
			frames[i].raw[ch] = 2048 + centered
		}
	}
	return frames
}

func TestCalibrationOK(t *testing.T) {
	// fase1 offset +10; fase2 media -10 (centrado 0); fase3 media -190
	// delta = -(-190 + -10) = 200
	r, err := computeCalibration(calFrames(10), calFrames(0), calFrames(-180))
	if err != nil {
		t.Fatal(err)
	}
	if !r.OK {
		t.Fatalf("calibracao valida reprovada: %v", r.Reasons)
	}
	for _, ch := range usedChannels {
		if r.Offsets[ch] != 10 || r.Deltas[ch] != 200 {
			t.Errorf("canal %d: offset %d delta %d", ch, r.Offsets[ch], r.Deltas[ch])
		}
	}
	if got := r.corrected(0, 210); got != 200 {
		t.Errorf("corrigido: %v, esperado 200 (1 mV)", got)
	}
}

func TestCalibrationReprova(t *testing.T) {
	// delta pequeno demais
	r, _ := computeCalibration(calFrames(0), calFrames(0), calFrames(-50))
	if r.OK {
		t.Error("delta 50 deveria reprovar")
	}
	// offset acima de 200
	r, _ = computeCalibration(calFrames(300), calFrames(300), calFrames(100))
	if r.OK {
		t.Error("offset 300 deveria reprovar")
	}
	// soma da fase 2 acima de 51200 (media > 100)
	r, _ = computeCalibration(calFrames(0), calFrames(150), calFrames(-350))
	if r.OK {
		t.Error("soma fase2 alta deveria reprovar")
	}
	// coleta incompleta
	if _, err := computeCalibration(calFrames(0)[:100], calFrames(0), calFrames(0)); err == nil {
		t.Error("coleta incompleta deveria dar erro")
	}
}

func TestTruncDiv512(t *testing.T) {
	cases := map[int]int{512: 1, 511: 0, -512: -1, -511: 0, -102400: -200, 102400: 200}
	for in, want := range cases {
		if got := truncDiv512(in); got != want {
			t.Errorf("truncDiv512(%d)=%d, esperado %d", in, got, want)
		}
	}
}

// Fixture real (simulador, fase 1 da calibracao de 2026-12-28): os 3
// primeiros quadros do bruto prova que o quadro tem 20 bytes, sem byte
// descartado entre o sincronismo e a amostra do canal 0.
func TestParserQuadroReal20Bytes(t *testing.T) {
	real := []byte{
		0x55, 0xAA, 0xEA, 0x07, 0xEB, 0x17, 0xEB, 0x27, 0xEB, 0x37,
		0xEB, 0x47, 0xEB, 0x57, 0xEB, 0x67, 0xEB, 0x77, 0xEA, 0x87,
		0x55, 0xAA, 0xEB, 0x07, 0xEB, 0x17, 0xEC, 0x27, 0xEA, 0x37,
		0xEB, 0x47, 0xEB, 0x57, 0xEB, 0x67, 0xEB, 0x77, 0xEA, 0x87,
		0x55, 0xAA, 0xEB, 0x07, 0xEB, 0x17, 0xEB, 0x27, 0xEB, 0x37,
		0xEB, 0x47, 0xEB, 0x57, 0xEB, 0x67, 0xEB, 0x77, 0xEA, 0x87,
	}
	p := &frameParser{}
	out := p.feed(real)
	if len(out) != 3 || p.discarded != 0 || p.resyncs != 0 {
		t.Fatalf("quadro real: %d quadros, discarded=%d resyncs=%d", len(out), p.discarded, p.resyncs)
	}
	want := [9]int{2026, 2027, 2027, 2027, 2027, 2027, 2027, 2027, 2026}
	if out[0].raw != want {
		t.Errorf("primeiro quadro real decodificado errado: %v, esperado %v", out[0].raw, want)
	}
}

// --- recuperacao J/K com quadros sinteticos ---

func frameOK() frame {
	var f frame
	for i := range f.raw {
		f.raw[i] = 2048
	}
	return f
}

func TestRecoverySemSaturacaoNaoEnvia(t *testing.T) {
	var r saturationRecovery
	for i := 0; i < 10000; i++ {
		if cmd, ok := r.observe(frameOK()); ok {
			t.Fatalf("quadro %d sem saturacao enviou %q", i, cmd)
		}
	}
}

func TestRecoverySaturacaoEnviaJUmaVezEK5400Depois(t *testing.T) {
	var r saturationRecovery
	sat := frameOK()
	sat.raw[2] = 4095 // referencia saturada tambem dispara, como no original
	if cmd, ok := r.observe(sat); !ok || cmd != 'J' {
		t.Fatalf("saturacao deveria enviar 'J', veio %q %v", cmd, ok)
	}
	// saturacao continua: nao repete o 'J' enquanto o ciclo nao fecha
	sat.raw[0] = 0
	for i := 1; i < recoveryFrames; i++ {
		if cmd, ok := r.observe(sat); ok {
			t.Fatalf("quadro %d apos o 'J' enviou %q antes da hora", i, cmd)
		}
	}
	if cmd, ok := r.observe(frameOK()); !ok || cmd != 'K' {
		t.Fatalf("5400 quadros apos o 'J' deveria enviar 'K', veio %q %v", cmd, ok)
	}
	// ciclo fechado e sem saturacao: nada
	if cmd, ok := r.observe(frameOK()); ok {
		t.Fatalf("apos o 'K' sem saturacao enviou %q", cmd)
	}
	// saturando de novo, o ciclo rearma
	if cmd, ok := r.observe(sat); !ok || cmd != 'J' {
		t.Fatalf("nova saturacao deveria rearmar com 'J', veio %q %v", cmd, ok)
	}
}
