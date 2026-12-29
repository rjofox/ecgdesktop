//go:build linux

package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// autostart XDG: liga grava o .desktop com --segundo-plano na pasta
// do usuario (sem root), estado le de volta, desliga remove
func TestLinuxAutostartXDG(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfg)
	if enabled, supported := pilotoAutostartState(); enabled || !supported {
		t.Fatalf("estado inicial: enabled=%v supported=%v", enabled, supported)
	}
	if err := pilotoSetAutostart(true); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(cfg, "autostart", "ecg-piloto.desktop")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"[Desktop Entry]", "piloto --segundo-plano", "Terminal=false"} {
		if !strings.Contains(string(data), want) {
			t.Errorf(".desktop sem %q:\n%s", want, data)
		}
	}
	if enabled, _ := pilotoAutostartState(); !enabled {
		t.Error("autostart ligado nao foi reconhecido")
	}
	if err := pilotoSetAutostart(false); err != nil {
		t.Fatal(err)
	}
	if enabled, _ := pilotoAutostartState(); enabled {
		t.Error("autostart desligado continuou ligado")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("arquivo de autostart nao foi removido")
	}
}

// descritor USB: endpoints bulk detectados (Rev 1: 0x81/0x01;
// Rev 2: 0x82/0x02), interface 0
func TestLinuxParseBulkEndpoints(t *testing.T) {
	mk := func(in, out byte) []byte {
		return []byte{
			18, 1, 0x10, 0x01, 0, 0, 0, 64, 0xe6, 0x14, 0x04, 0x00, 0, 1, 1, 2, 0, 1,
			9, 2, 32, 0, 1, 1, 0, 0x80, 50,
			9, 4, 0, 0, 2, 0xff, 0, 0, 0,
			7, 5, out, 2, 64, 0, 0,
			7, 5, in, 2, 64, 0, 0,
		}
	}
	in, out, iface, ok := linuxParseBulkEndpoints(mk(0x81, 0x01))
	if !ok || in != 0x81 || out != 0x01 || iface != 0 {
		t.Errorf("Rev1: in=%#x out=%#x iface=%d ok=%v", in, out, iface, ok)
	}
	in, out, _, ok = linuxParseBulkEndpoints(mk(0x82, 0x02))
	if !ok || in != 0x82 || out != 0x02 {
		t.Errorf("Rev2: in=%#x out=%#x ok=%v", in, out, ok)
	}
	if _, _, _, ok := linuxParseBulkEndpoints([]byte{18, 1, 0, 0}); ok {
		t.Error("descritor sem endpoints nao pode passar")
	}
}

// enumeracao pelo sysfs falso: FTDI 0403:6001 entra, outro nao;
// Micromed 14e6 entra com VID/PID no caminho, outro nao
func TestLinuxEnumeracaoSysfs(t *testing.T) {
	root := t.TempDir()

	ttyDir := filepath.Join(root, "tty")
	usbDev := filepath.Join(root, "devices", "usb1", "1-1", "1-1:1.0", "ttyUSB0")
	if err := os.MkdirAll(usbDev, 0755); err != nil {
		t.Fatal(err)
	}
	usbRoot := filepath.Join(root, "devices", "usb1", "1-1")
	_ = os.WriteFile(filepath.Join(usbRoot, "idVendor"), []byte("0403\n"), 0644)
	_ = os.WriteFile(filepath.Join(usbRoot, "idProduct"), []byte("6001\n"), 0644)
	if err := os.MkdirAll(filepath.Join(ttyDir, "ttyUSB0"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(usbDev, filepath.Join(ttyDir, "ttyUSB0", "device")); err != nil {
		t.Fatal(err)
	}
	// ttyUSB1 de outro fabricante: fora
	other := filepath.Join(root, "devices", "usb2", "2-1")
	if err := os.MkdirAll(filepath.Join(other, "ttyUSB1"), 0755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(other, "idVendor"), []byte("1234\n"), 0644)
	_ = os.WriteFile(filepath.Join(other, "idProduct"), []byte("5678\n"), 0644)
	if err := os.MkdirAll(filepath.Join(ttyDir, "ttyUSB1"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(other, "ttyUSB1"),
		filepath.Join(ttyDir, "ttyUSB1", "device")); err != nil {
		t.Fatal(err)
	}
	oldTTY := linuxSysTTYDir
	linuxSysTTYDir = ttyDir
	defer func() { linuxSysTTYDir = oldTTY }()
	ports, err := listFTDIPorts()
	if err != nil {
		t.Fatal(err)
	}
	if len(ports) != 1 || ports[0].Port != "/dev/ttyUSB0" {
		t.Errorf("portas FTDI: %+v", ports)
	}

	usbDir := filepath.Join(root, "bususb")
	for name, ids := range map[string][4]string{
		"1-2": {"14e6", "0004", "1", "5"},
		"1-3": {"14e6", "0006", "1", "6"},
		"1-4": {"0403", "6001", "1", "7"},
	} {
		dir := filepath.Join(usbDir, name)
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(dir, "idVendor"), []byte(ids[0]+"\n"), 0644)
		_ = os.WriteFile(filepath.Join(dir, "idProduct"), []byte(ids[1]+"\n"), 0644)
		_ = os.WriteFile(filepath.Join(dir, "busnum"), []byte(ids[2]+"\n"), 0644)
		_ = os.WriteFile(filepath.Join(dir, "devnum"), []byte(ids[3]+"\n"), 0644)
	}
	oldUSB := linuxSysUSBDir
	linuxSysUSBDir = usbDir
	defer func() { linuxSysUSBDir = oldUSB }()
	paths, err := listV6Paths()
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 2 {
		t.Fatalf("caminhos Micromed: %v", paths)
	}
	if got := v6PresentPaths(); len(got) != 1 || !strings.Contains(got[0], "/dev/bus/usb/001/005") {
		t.Errorf("v6 presente: %v", got)
	}
	if got := rev2PresentPaths(); len(got) != 1 || !strings.Contains(got[0], "/dev/bus/usb/001/006") {
		t.Errorf("Rev2 presente: %v", got)
	}
}

// serial de verdade num pseudoterminal: abre a 57600 com DTR/RTS,
// recebe e envia bytes crus, Read vazio volta com 0 sem travar
func TestLinuxSerialPTY(t *testing.T) {
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Skipf("sem /dev/ptmx: %v", err)
	}
	defer master.Close()
	var ptn uint
	if err := linuxIoctl(master.Fd(), 0x80045430, unsafe.Pointer(&ptn)); err != nil { // TIOCGPTN
		t.Skipf("TIOCGPTN: %v", err)
	}
	unlock := 0
	_ = linuxIoctl(master.Fd(), 0x40045431, unsafe.Pointer(&unlock)) // TIOCSPTLCK
	slave := fmt.Sprintf("/dev/pts/%d", ptn)

	p, err := openSerialOpts(slave, 57600, true)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()

	buf := make([]byte, 64)
	start := time.Now()
	n, err := p.Read(buf)
	if err != nil || n != 0 || time.Since(start) > time.Second {
		t.Errorf("Read vazio: n=%d err=%v em %v", n, err, time.Since(start))
	}
	if _, err := master.Write([]byte("IIII")); err != nil {
		t.Fatal(err)
	}
	got := []byte{}
	for len(got) < 4 {
		n, err := p.Read(buf)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, buf[:n]...)
	}
	if string(got) != "IIII" {
		t.Errorf("recebido %q", got)
	}
	if _, err := p.Write([]byte("P")); err != nil {
		t.Fatal(err)
	}
	one := make([]byte, 1)
	_ = master.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := master.Read(one); err != nil || one[0] != 'P' {
		t.Errorf("master leu %q err=%v", one, err)
	}
	p.Purge()
	p.DropControlLines()
	p.Cancel()
	if n, err := p.Read(buf); n != 0 || err != nil {
		t.Errorf("Read apos Cancel: n=%d err=%v", n, err)
	}
	// velocidade fora da tabela: erro claro
	if _, err := openSerialOpts(slave, 12345, false); err == nil {
		t.Error("baud invalido devia falhar")
	}
	// porta inexistente: erro claro, sem permissao mascarada
	if _, err := openSerialOpts("/dev/ttyUSB99", 460800, false); err == nil ||
		!strings.Contains(err.Error(), "ttyUSB99") {
		t.Errorf("porta inexistente: %v", err)
	}
	var _ = syscall.EAGAIN
}

// sem permissao nao vira simulador: aparelho presente continua real
func TestLinuxPermissaoNaoViraSimulador(t *testing.T) {
	st := map[string]any{"state": dynStateError,
		"message": "aparelho conectado, mas sem permissao para acessar ele neste computador."}
	if pilotoDecideSimulated(context.Background(), false,
		func() map[string]any { return st }, 200*time.Millisecond) {
		t.Error("erro de permissao nao pode ligar o simulador")
	}
	noteProbeError(fmt.Errorf("sem permissao para acessar: %w", os.ErrPermission))
	if !probePermissionDenied.Load() {
		t.Error("noteProbeError nao registrou a permissao")
	}
	probePermissionDenied.Store(false)
}
