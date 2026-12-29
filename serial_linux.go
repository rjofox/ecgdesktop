//go:build linux

package main

// Porta serial no Linux via termios (ioctl), sem dependencias.
// Dynamis e WinCardio v5 sao FTDI: o driver ftdi_sio ja vem no
// kernel e o aparelho aparece como /dev/ttyUSB*. Nada para instalar;
// so a permissao de acesso (regra udev do LEIAME-LINUX, uma vez).

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

type serialPort interface {
	Read(buf []byte) (int, error)
	Write(buf []byte) (int, error)
	Close() error
	Purge()
	Cancel()
	DropControlLines()
}

const (
	linuxTCGETS   = 0x5401
	linuxTCSETS   = 0x5402
	linuxTCFLSH   = 0x540B
	linuxTIOCEXCL = 0x540C
	linuxTIOCMGET = 0x5415
	linuxTIOCMSET = 0x5416

	linuxTIOCM_DTR = 0x002
	linuxTIOCM_RTS = 0x004

	linuxCBAUD  = 0x100f
	linuxCSIZE  = 0x30
	linuxCS8    = 0x30
	linuxCREAD  = 0x80
	linuxCLOCAL = 0x800
	linuxHUPCL  = 0x400
	linuxPARENB = 0x100
	linuxCSTOPB = 0x40
	// CRTSCTS (fluxo por hardware) fica desligado: sem fluxo, 8N1
	linuxCRTSCTS = 0x80000000

	linuxTCIOFLUSH = 2
)

// velocidades usadas pelos aparelhos (asm-generic/termbits.h)
var linuxBaudConst = map[int]uint32{
	9600: 0x0d, 19200: 0x0e, 38400: 0x0f,
	57600: 0x1001, 115200: 0x1002, 230400: 0x1003, 460800: 0x1004,
	921600: 0x1007,
}

type linuxTermios struct {
	Iflag, Oflag, Cflag, Lflag uint32
	Line                       byte
	Cc                         [32]byte
	Ispeed, Ospeed             uint32
}

func linuxIoctl(fd uintptr, req uintptr, arg unsafe.Pointer) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(arg))
	if errno != 0 {
		return errno
	}
	return nil
}

type linuxSerial struct {
	f      *os.File
	closed atomic.Bool
	cancel atomic.Bool
}

func openSerial(port string, baud int) (serialPort, error) {
	return openSerialOpts(port, baud, false)
}

// dtrRts: Dynamis usa DTR/RTS desligados; WinCardio v5 exige ligados
func openSerialOpts(port string, baud int, dtrRts bool) (serialPort, error) {
	baudConst, ok := linuxBaudConst[baud]
	if !ok {
		return nil, fmt.Errorf("velocidade serial nao suportada: %d", baud)
	}
	path := port
	if !strings.HasPrefix(path, "/") {
		path = "/dev/" + path
	}
	f, err := os.OpenFile(path, os.O_RDWR|syscall.O_NOCTTY|syscall.O_NONBLOCK, 0)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return nil, fmt.Errorf("sem permissao para acessar o aparelho em %s: instale a regra de permissao uma vez (arquivo 99-ecg-piloto.rules, passo no LEIAME-LINUX) e reconecte o aparelho: %w", path, err)
		}
		return nil, fmt.Errorf("abrir %s: %w", path, err)
	}
	s := &linuxSerial{f: f}
	fd := f.Fd()
	// uso exclusivo: um programa por vez na porta, como no Windows
	_ = linuxIoctl(fd, linuxTIOCEXCL, nil)

	var t linuxTermios
	if err := linuxIoctl(fd, linuxTCGETS, unsafe.Pointer(&t)); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("ler configuracao de %s: %w", path, err)
	}
	// cru, 8N1, sem fluxo, sem eco/canonico/sinais
	t.Iflag = 0
	t.Oflag = 0
	t.Lflag = 0
	t.Cflag &^= linuxCBAUD | linuxCSIZE | linuxPARENB | linuxCSTOPB | linuxCRTSCTS
	t.Cflag |= baudConst | linuxCS8 | linuxCREAD | linuxCLOCAL | linuxHUPCL
	for i := range t.Cc {
		t.Cc[i] = 0
	}
	t.Cc[6] = 0 // VMIN: Read nao espera encher bloco
	t.Cc[5] = 1 // VTIME: 100 ms
	t.Ispeed = uint32(baud)
	t.Ospeed = uint32(baud)
	if err := linuxIoctl(fd, linuxTCSETS, unsafe.Pointer(&t)); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("configurar %s a %d baud: %w", path, baud, err)
	}
	s.setControlLines(dtrRts, dtrRts)
	s.Purge()
	return s, nil
}

func (s *linuxSerial) setControlLines(dtr, rts bool) {
	var bits int32
	if err := linuxIoctl(s.f.Fd(), linuxTIOCMGET, unsafe.Pointer(&bits)); err != nil {
		return
	}
	bits &^= linuxTIOCM_DTR | linuxTIOCM_RTS
	if dtr {
		bits |= linuxTIOCM_DTR
	}
	if rts {
		bits |= linuxTIOCM_RTS
	}
	_ = linuxIoctl(s.f.Fd(), linuxTIOCMSET, unsafe.Pointer(&bits))
}

// Read com prazo curto: sem dado em ~100 ms retorna 0, nil (como o
// timeout de pipe do Windows), para o Parar nao travar e o handshake
// assincrono manter o ritmo.
func (s *linuxSerial) Read(buf []byte) (int, error) {
	deadline := time.Now().Add(100 * time.Millisecond)
	for {
		if s.closed.Load() || s.cancel.Load() {
			return 0, nil
		}
		n, err := syscall.Read(int(s.f.Fd()), buf) // direto no fd: sem o poller do Go, que esperaria dado
		if n > 0 {
			return n, nil
		}
		if err != nil && !errors.Is(err, syscall.EAGAIN) {
			if s.closed.Load() {
				return 0, nil
			}
			return 0, fmt.Errorf("leitura serial: %w", err)
		}
		if time.Now().After(deadline) {
			return 0, nil
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func (s *linuxSerial) Write(buf []byte) (int, error) {
	deadline := time.Now().Add(2 * time.Second)
	written := 0
	for written < len(buf) {
		n, err := syscall.Write(int(s.f.Fd()), buf[written:])
		written += n
		if err == nil {
			continue
		}
		if errors.Is(err, syscall.EAGAIN) && time.Now().Before(deadline) && !s.closed.Load() {
			time.Sleep(2 * time.Millisecond)
			continue
		}
		return written, fmt.Errorf("envio serial: %w", err)
	}
	return written, nil
}

func (s *linuxSerial) Purge() {
	arg := uintptr(linuxTCIOFLUSH)
	_, _, _ = syscall.Syscall(syscall.SYS_IOCTL, s.f.Fd(), linuxTCFLSH, arg)
}

func (s *linuxSerial) Cancel() { s.cancel.Store(true) }

// Derruba DTR e RTS explicitamente (descarga do front-end do
// Dynamis, igual ao Windows).
func (s *linuxSerial) DropControlLines() { s.setControlLines(false, false) }

func (s *linuxSerial) Close() error {
	if !s.closed.CompareAndSwap(false, true) {
		return nil
	}
	s.cancel.Store(true)
	return s.f.Close()
}
