package main

import (
	"bytes"
	"testing"
)

func TestPedidosAN571(t *testing.T) {
	if r := reqIfcEnable(true); r.RequestType != 0x41 || r.Request != 0x00 || r.Value != 1 {
		t.Fatalf("IFC_ENABLE errado: %+v", r)
	}
	r := reqSetBaudRate(230400)
	if r.Request != 0x1E || !bytes.Equal(r.Data, []byte{0x00, 0x84, 0x03, 0x00}) {
		t.Fatalf("SET_BAUDRATE errado: %+v data=% x", r, r.Data)
	}
	if r := reqSetLineCtl8N1(); r.Request != 0x03 || r.Value != 0x0800 {
		t.Fatalf("SET_LINE_CTL errado: %+v", r)
	}
	if r := reqSetMHS(true, false); r.Request != 0x07 || r.Value != 0x0301 {
		t.Fatalf("SET_MHS DTR errado: %+v", r)
	}
	if r := reqSetMHS(false, false); r.Value != 0x0300 {
		t.Fatalf("SET_MHS desligado errado: %+v", r)
	}
	if r := reqPurge(); r.Request != 0x12 || r.Value != 0x0003 {
		t.Fatalf("PURGE errado: %+v", r)
	}
}

// O WINUSB_SETUP_PACKET vai por valor: 8 bytes little-endian
// bmRequestType, bRequest, wValue, wIndex, wLength.
func TestPackSetupPacket(t *testing.T) {
	// IFC_ENABLE: 41 00 01 00 00 00 00 00
	if got := packSetupPacket(reqIfcEnable(true)); got != 0x0000000000010041 {
		t.Fatalf("IFC_ENABLE empacotado = %016x", got)
	}
	// SET_BAUDRATE: 41 1e 00 00 00 00 04 00
	if got := packSetupPacket(reqSetBaudRate(230400)); got != 0x0004000000001e41 {
		t.Fatalf("SET_BAUDRATE empacotado = %016x", got)
	}
	// SET_LINE_CTL 8N1: 41 03 00 08 00 00 00 00
	if got := packSetupPacket(reqSetLineCtl8N1()); got != 0x0000000008000341 {
		t.Fatalf("SET_LINE_CTL empacotado = %016x", got)
	}
	// SET_MHS DTR: 41 07 01 03 00 00 00 00
	if got := packSetupPacket(reqSetMHS(true, false)); got != 0x0000000003010741 {
		t.Fatalf("SET_MHS empacotado = %016x", got)
	}
	// PURGE: 41 12 03 00 00 00 00 00
	if got := packSetupPacket(reqPurge()); got != 0x0000000000031241 {
		t.Fatalf("PURGE empacotado = %016x", got)
	}
}

func TestHandshake(t *testing.T) {
	var h handshakeCounter
	for i := 0; i < 19; i++ {
		if h.feed('I') {
			t.Fatalf("sucesso cedo demais em %d", i+1)
		}
	}
	if !h.feed('I') {
		t.Fatal("20o I seguido deveria dar sucesso")
	}
	var h2 handshakeCounter
	for i := 0; i < 15; i++ {
		h2.feed('I')
	}
	h2.feed(0x55)
	for i := 0; i < 19; i++ {
		if h2.feed('I') {
			t.Fatal("sequencia quebrada nao deveria somar")
		}
	}
	if h2.max != 19 || h2.total != 35 {
		t.Fatalf("max=%d total=%d", h2.max, h2.total)
	}
}

func TestDetailCbSize(t *testing.T) {
	if got := detailCbSize(8); got != 8 {
		t.Fatalf("amd64: cbSize=%d, esperado 8", got)
	}
	if got := detailCbSize(4); got != 6 {
		t.Fatalf("386: cbSize=%d, esperado 6", got)
	}
}

func TestParseVIDPID(t *testing.T) {
	p := `\\?\usb#vid_14e6&pid_0004#0000000000#{3c5e1462-5695-4e18-876b-f3f3d08aaf18}`
	vid, pid, ok := parseVIDPID(p)
	if !ok || vid != "14e6" || pid != "0004" {
		t.Fatalf("parse=%s/%s ok=%v", vid, pid, ok)
	}
	if !isMicromedV6(p) {
		t.Fatal("deveria reconhecer o v6")
	}
	// Outro aparelho USBXpress (ex.: Rev 2, PID_0006) nao e o v6.
	p2 := `\\?\usb#vid_14e6&pid_0006#0000000000#{3c5e1462-5695-4e18-876b-f3f3d08aaf18}`
	if isMicromedV6(p2) {
		t.Fatal("PID_0006 nao e o v6")
	}
	if _, _, ok := parseVIDPID(`\\?\usb#sem-vid-pid`); ok {
		t.Fatal("caminho sem VID/PID deveria falhar")
	}
	// Maiusculas tambem valem.
	if !isMicromedV6(`\\?\USB#VID_14E6&PID_0004#x#{guid}`) {
		t.Fatal("maiusculas deveriam reconhecer")
	}
}

func TestMaskPath(t *testing.T) {
	p := `\\?\usb#vid_14e6&pid_0004#1234567890#{3c5e1462-5695-4e18-876b-f3f3d08aaf18}`
	got := maskPath(p)
	want := `\\?\usb#vid_14e6&pid_0004#*#{3c5e1462-5695-4e18-876b-f3f3d08aaf18}`
	if got != want {
		t.Fatalf("mask=%q esperado %q", got, want)
	}
}
