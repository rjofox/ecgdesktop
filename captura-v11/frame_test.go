package main

import (
	"encoding/binary"
	"testing"
)

func mkFrame(status uint16, vals [8]int16) []byte {
	b := make([]byte, frameSize)
	b[0], b[1] = 0x55, 0xAA
	binary.LittleEndian.PutUint16(b[2:4], status)
	for i, v := range vals {
		binary.LittleEndian.PutUint16(b[4+2*i:6+2*i], uint16(v))
	}
	return b
}

func TestParserQuadros(t *testing.T) {
	var p frameParser
	vals := [8]int16{100, -200, 300, -400, 500, -600, 700, -800}
	data := append(mkFrame(0x0040, vals), mkFrame(0x1000, vals)...)
	frames := p.feed(data)
	if len(frames) != 2 {
		t.Fatalf("quadros = %d, esperado 2", len(frames))
	}
	if frames[0].status != 0x0040 || frames[0].raw != vals {
		t.Errorf("quadro 0 = %+v", frames[0])
	}
	if !frames[1].saturated() {
		t.Errorf("bit de saturacao nao detectado: status %04x", frames[1].status)
	}
	if p.discarded != 0 || p.resyncs != 0 {
		t.Errorf("descartados %d ressinc %d", p.discarded, p.resyncs)
	}
}

func TestParserPartidoELixo(t *testing.T) {
	var p frameParser
	vals := [8]int16{1, 2, 3, 4, 5, 6, 7, 8}
	f := mkFrame(0, vals)
	// Lixo antes + quadro partido em duas entregas (55 no fim da 1a).
	if got := p.feed(append([]byte{0x01, 0x02, 0x55}, f[:1]...)); len(got) != 0 {
		t.Fatalf("quadros prematuros: %d", len(got))
	}
	frames := p.feed(f[1:])
	if len(frames) != 1 || frames[0].raw != vals {
		t.Fatalf("frames = %+v", frames)
	}
	if p.discarded != 3 {
		t.Errorf("descartados = %d, esperado 3", p.discarded)
	}
	// Sincronismo falso dentro dos dados nao pode quebrar o proximo.
	vals2 := [8]int16{int16(-21931), 0, 0, 0, 0, 0, 0, 0} // 0xAA55 no 1o canal
	frames = p.feed(append(mkFrame(0, vals2), mkFrame(0, vals)...))
	if len(frames) != 2 || frames[1].raw != vals {
		t.Fatalf("frames apos falso sync = %+v", frames)
	}
}

func TestCalibracao(t *testing.T) {
	b := make([]byte, 36)
	for i := 0; i < 9; i++ {
		binary.LittleEndian.PutUint16(b[2*i:2*i+2], uint16(1000+i)) // offsets
		binary.LittleEndian.PutUint16(b[18+2*i:20+2*i], 328)        // deltas
	}
	c, err := parseCalibration(b)
	if err != nil {
		t.Fatal(err)
	}
	if c.Offsets[0] != 1000 || c.Deltas[8] != 328 {
		t.Errorf("offsets/deltas = %v %v", c.Offsets, c.Deltas)
	}
	// delta 328 -> ganho 0x1480000/328 = 65536 -> saida = bruto.
	if c.Gains[1] != 65536 {
		t.Errorf("ganho = %d, esperado 65536", c.Gains[1])
	}
	if got := c.corrected(1, 500); got != 500 {
		t.Errorf("corrigido = %d, esperado 500", got)
	}
	if got := c.corrected(1, -500); got != -500 {
		t.Errorf("corrigido negativo = %d, esperado -500", got)
	}
	// delta 164 -> saida = bruto*2.
	binary.LittleEndian.PutUint16(b[20:22], 164)
	c, err = parseCalibration(b)
	if err != nil {
		t.Fatal(err)
	}
	if got := c.corrected(1, 100); got != 200 {
		t.Errorf("corrigido delta164 = %d, esperado 200", got)
	}
}

func TestCalibracaoReprova(t *testing.T) {
	if _, err := parseCalibration(make([]byte, 35)); err == nil {
		t.Error("35 bytes deveria reprovar")
	}
	b := make([]byte, 36)
	for i := 0; i < 9; i++ {
		binary.LittleEndian.PutUint16(b[18+2*i:20+2*i], 300)
	}
	binary.LittleEndian.PutUint16(b[18:20], 0) // delta zero
	if _, err := parseCalibration(b); err == nil {
		t.Error("delta zero deveria reprovar")
	}
}

func TestVersao(t *testing.T) {
	if got := parseVersion([]byte("Rev2 1.0\x00lixo")); got != "Rev2 1.0" {
		t.Errorf("versao = %q", got)
	}
	if got := parseVersion([]byte("sem-nul")); got != "sem-nul" {
		t.Errorf("versao = %q", got)
	}
}
