//go:build windows

package main

// Porta serial no Windows via syscall (kernel32), sem dependencias externas.

import (
	"fmt"
	"sync/atomic"
	"syscall"
	"unsafe"
)

type serialPort interface {
	Read(buf []byte) (int, error)
	Write(buf []byte) (int, error)
	Close() error
	Purge()
	Cancel()           // acorda um Read pendente (para o Parar nao travar)
	DropControlLines() // derruba DTR/RTS antes de fechar (como o fim do processo)
}

var (
	kernel32           = syscall.NewLazyDLL("kernel32.dll")
	procCreateFileW    = kernel32.NewProc("CreateFileW")
	procReadFile       = kernel32.NewProc("ReadFile")
	procWriteFile      = kernel32.NewProc("WriteFile")
	procCloseHandle    = kernel32.NewProc("CloseHandle")
	procGetCommState   = kernel32.NewProc("GetCommState")
	procSetCommState   = kernel32.NewProc("SetCommState")
	procSetCommTimeout = kernel32.NewProc("SetCommTimeouts")
	procPurgeComm      = kernel32.NewProc("PurgeComm")
	procSetupComm      = kernel32.NewProc("SetupComm")
	procCancelIoEx     = kernel32.NewProc("CancelIoEx")
	procEscapeCommFunc = kernel32.NewProc("EscapeCommFunction")
)

type winDCB struct {
	DCBlength uint32
	BaudRate  uint32
	Flags     uint32 // fBinary e demais bits
	Reserved  uint16
	XonLim    uint16
	XoffLim   uint16
	ByteSize  byte
	Parity    byte
	StopBits  byte
	XonChar   byte
	XoffChar  byte
	ErrorChar byte
	EofChar   byte
	EvtChar   byte
	Reserved1 uint16
}

type winCommTimeouts struct {
	ReadIntervalTimeout         uint32
	ReadTotalTimeoutMultiplier  uint32
	ReadTotalTimeoutConstant    uint32
	WriteTotalTimeoutMultiplier uint32
	WriteTotalTimeoutConstant   uint32
}

type winSerial struct {
	handle syscall.Handle
	closed atomic.Bool
}

func openSerial(port string, baud int) (serialPort, error) {
	return openSerialOpts(port, baud, false)
}

// dtrRts: Dynamis usa DTR/RTS desligados; WinCardio v5 exige ligados
func openSerialOpts(port string, baud int, dtrRts bool) (serialPort, error) {
	path, err := syscall.UTF16PtrFromString(`\\.\` + port)
	if err != nil {
		return nil, err
	}
	const (
		genericReadWrite = 0xC0000000
		openExisting     = 3
	)
	r, _, errno := procCreateFileW.Call(
		uintptr(unsafe.Pointer(path)),
		genericReadWrite,
		0, // sem compartilhamento: um programa por vez na porta
		0,
		openExisting,
		0,
		0,
	)
	if r == uintptr(^uintptr(0)) { // INVALID_HANDLE_VALUE
		return nil, fmt.Errorf("CreateFile %s: %w", port, errno)
	}
	s := &winSerial{handle: syscall.Handle(r)}

	// buffer de recepcao grande no driver, para nao perder pacotes a 1200/s
	procSetupComm.Call(r, 1<<20, 64*1024)

	var dcb winDCB
	dcb.DCBlength = uint32(unsafe.Sizeof(dcb))
	if ok, _, errno := procGetCommState.Call(r, uintptr(unsafe.Pointer(&dcb))); ok == 0 {
		_ = s.Close()
		return nil, fmt.Errorf("GetCommState: %w", errno)
	}
	dcb.BaudRate = uint32(baud)
	dcb.Flags = 1 // fBinary: 8N1, sem fluxo
	if dtrRts {
		dcb.Flags |= 0x10 | 0x1000 // fDtrControl=01, fRtsControl=01 (ligados)
	}
	dcb.ByteSize = 8
	dcb.Parity = 0   // sem paridade
	dcb.StopBits = 0 // 1 stop bit
	dcb.XonLim = 2048
	dcb.XoffLim = 512
	if ok, _, errno := procSetCommState.Call(r, uintptr(unsafe.Pointer(&dcb))); ok == 0 {
		_ = s.Close()
		return nil, fmt.Errorf("SetCommState (%d baud): %w", baud, errno)
	}

	// MAXDWORD/MAXDWORD/constante: o ReadFile retorna assim que houver
	// bytes disponiveis (sem esperar encher o bloco nem o intervalo entre
	// bytes) e espera no maximo a constante se nao houver nada. Com os
	// timeouts comuns (intervalo 10 ms + total 100 ms) e bloco de 64 KB,
	// o fluxo continuo a 25200 bytes/s so era entregue em lotes de 100 ms.
	const maxDWORD = 0xFFFFFFFF
	timeouts := winCommTimeouts{
		ReadIntervalTimeout:        maxDWORD,
		ReadTotalTimeoutMultiplier: maxDWORD,
		ReadTotalTimeoutConstant:   20,
		WriteTotalTimeoutConstant:  1000,
	}
	if ok, _, errno := procSetCommTimeout.Call(r, uintptr(unsafe.Pointer(&timeouts))); ok == 0 {
		_ = s.Close()
		return nil, fmt.Errorf("SetCommTimeouts: %w", errno)
	}
	s.Purge()
	return s, nil
}

func (s *winSerial) Read(buf []byte) (int, error) {
	var n uint32
	ok, _, errno := procReadFile.Call(
		uintptr(s.handle),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
		uintptr(unsafe.Pointer(&n)),
		0,
	)
	if ok == 0 {
		return int(n), fmt.Errorf("ReadFile: %w", errno)
	}
	return int(n), nil
}

func (s *winSerial) Write(buf []byte) (int, error) {
	var n uint32
	ok, _, errno := procWriteFile.Call(
		uintptr(s.handle),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
		uintptr(unsafe.Pointer(&n)),
		0,
	)
	if ok == 0 {
		return int(n), fmt.Errorf("WriteFile: %w", errno)
	}
	return int(n), nil
}

func (s *winSerial) Purge() {
	const purgeRxTx = 0x0008 | 0x0004 // PURGE_RXCLEAR | PURGE_TXCLEAR
	procPurgeComm.Call(uintptr(s.handle), purgeRxTx)
}

func (s *winSerial) Cancel() {
	procCancelIoEx.Call(uintptr(s.handle), 0)
}

// Derruba DTR e RTS explicitamente. O DCB ja usa DTR/RTS desligados, mas
// ao fechar o processo o driver tambem derruba as linhas; replicar isso no
// Parar deixa o ciclo Parar->Iniciar equivalente a fechar e reabrir o
// programa, inclusive para o front-end do aparelho descarregar/resetar.
func (s *winSerial) DropControlLines() {
	const (
		clrRTS = 4 // CLRRTS
		clrDTR = 6 // CLRDTR
	)
	procEscapeCommFunc.Call(uintptr(s.handle), clrDTR)
	procEscapeCommFunc.Call(uintptr(s.handle), clrRTS)
}

func (s *winSerial) Close() error {
	if !s.closed.CompareAndSwap(false, true) {
		return nil
	}
	ok, _, errno := procCloseHandle.Call(uintptr(s.handle))
	if ok == 0 {
		return errno
	}
	return nil
}
