//go:build windows

package main

// Transporte WinUSB do Micromed v6 no Windows, sem DLL de terceiro:
// enumera pelo GUID de interface USBXpress, abre via winusb.dll,
// configura o CP210x por pedidos de controle AN571 e expoe o
// aparelho como serialPort (bulk IN 0x81 / OUT 0x01 provados no
// aparelho real em 28/12/2026). O numero de serie nunca e registrado.

import (
	"fmt"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

type v6GUID struct {
	Data1        uint32
	Data2, Data3 uint16
	Data4        [8]byte
}

// {3C5E1462-5695-4e18-876B-F3F3D08AAF18} GUID de interface USBXpress,
// confirmado no registro do computador do usuario
var v6GUIDUSBXpress = v6GUID{0x3C5E1462, 0x5695, 0x4e18, [8]byte{0x87, 0x6B, 0xF3, 0xF3, 0xD0, 0x8A, 0xAF, 0x18}}

var (
	v6Setupapi = syscall.NewLazyDLL("setupapi.dll")
	v6Winusb   = syscall.NewLazyDLL("winusb.dll")

	pV6SetupDiGetClassDevs             = v6Setupapi.NewProc("SetupDiGetClassDevsW")
	pV6SetupDiEnumDeviceInterfaces     = v6Setupapi.NewProc("SetupDiEnumDeviceInterfaces")
	pV6SetupDiGetDeviceInterfaceDetail = v6Setupapi.NewProc("SetupDiGetDeviceInterfaceDetailW")
	pV6SetupDiDestroyDeviceInfoList    = v6Setupapi.NewProc("SetupDiDestroyDeviceInfoList")

	pV6WinUsbInitialize      = v6Winusb.NewProc("WinUsb_Initialize")
	pV6WinUsbFree            = v6Winusb.NewProc("WinUsb_Free")
	pV6WinUsbQueryInterface  = v6Winusb.NewProc("WinUsb_QueryInterfaceSettings")
	pV6WinUsbQueryPipe       = v6Winusb.NewProc("WinUsb_QueryPipe")
	pV6WinUsbSetPipePolicy   = v6Winusb.NewProc("WinUsb_SetPipePolicy")
	pV6WinUsbControlTransfer = v6Winusb.NewProc("WinUsb_ControlTransfer")
	pV6WinUsbReadPipe        = v6Winusb.NewProc("WinUsb_ReadPipe")
	pV6WinUsbWritePipe       = v6Winusb.NewProc("WinUsb_WritePipe")
	pV6WinUsbAbortPipe       = v6Winusb.NewProc("WinUsb_AbortPipe")
)

type v6SPDeviceInterfaceData struct {
	cbSize             uint32
	interfaceClassGUID v6GUID
	flags              uint32
	reserved           uintptr
}

type v6USBInterfaceDescriptor struct {
	bLength, bDescriptorType, bInterfaceNumber, bAlternateSetting                      byte
	bNumEndpoints, bInterfaceClass, bInterfaceSubClass, bInterfaceProtocol, iInterface byte
}

type v6WinUSBPipeInfo struct {
	pipeType      uint32
	pipeId        byte
	maxPacketSize uint16
	interval      byte
}

func v6WinErr(op string, err error) error {
	if errno, ok := err.(syscall.Errno); ok {
		return fmt.Errorf("%s falhou: erro do Windows %d (%s)", op, int(errno), errno.Error())
	}
	return fmt.Errorf("%s falhou: %v", op, err)
}

// lista os caminhos das interfaces USBXpress presentes
func listV6Paths() ([]string, error) {
	const digcfPresent = 0x02
	const digcfDeviceInterface = 0x10
	h, _, errno := pV6SetupDiGetClassDevs.Call(
		uintptr(unsafe.Pointer(&v6GUIDUSBXpress)), 0, 0, digcfPresent|digcfDeviceInterface)
	if h == uintptr(^uintptr(0)) {
		return nil, v6WinErr("SetupDiGetClassDevs", errno)
	}
	defer pV6SetupDiDestroyDeviceInfoList.Call(h)

	var paths []string
	for idx := 0; ; idx++ {
		var data v6SPDeviceInterfaceData
		data.cbSize = uint32(unsafe.Sizeof(data))
		r, _, errno := pV6SetupDiEnumDeviceInterfaces.Call(h, 0,
			uintptr(unsafe.Pointer(&v6GUIDUSBXpress)), uintptr(idx),
			uintptr(unsafe.Pointer(&data)))
		if r == 0 {
			if e, ok := errno.(syscall.Errno); ok && e == 259 { // ERROR_NO_MORE_ITEMS
				break
			}
			return paths, v6WinErr("SetupDiEnumDeviceInterfaces", errno)
		}
		var need uint32
		pV6SetupDiGetDeviceInterfaceDetail.Call(h, uintptr(unsafe.Pointer(&data)), 0, 0,
			uintptr(unsafe.Pointer(&need)), 0)
		if need == 0 {
			continue
		}
		buf := make([]byte, need)
		*(*uint32)(unsafe.Pointer(&buf[0])) = v6DetailCbSize(unsafe.Sizeof(uintptr(0)))
		var need2 uint32
		r, _, _ = pV6SetupDiGetDeviceInterfaceDetail.Call(h,
			uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&buf[0])),
			uintptr(need), uintptr(unsafe.Pointer(&need2)), 0)
		if r == 0 {
			continue
		}
		// DevicePath comeca no offset 4 (depois do cbSize)
		u16 := make([]uint16, (len(buf)-4)/2)
		for i := range u16 {
			u16[i] = uint16(buf[4+2*i]) | uint16(buf[5+2*i])<<8
		}
		paths = append(paths, syscall.UTF16ToString(u16))
	}
	return paths, nil
}

type v6Device struct {
	file    syscall.Handle
	winusb  uintptr
	pipeIn  byte
	pipeOut byte
	closed  atomic.Bool
	baud    uint32 // 230400 Rev 1, 460800 Rev 2
	label   string // nome do aparelho nas mensagens de erro
}

func (d *v6Device) control(req v6ControlRequest) error {
	// WINUSB_SETUP_PACKET vai POR VALOR (8 bytes num registrador no
	// x64), nunca por ponteiro -- ver v6PackSetupPacket
	packed := v6PackSetupPacket(req)
	var transferred uint32
	var dataPtr uintptr
	if len(req.Data) > 0 {
		dataPtr = uintptr(unsafe.Pointer(&req.Data[0]))
	}
	r, _, errno := pV6WinUsbControlTransfer.Call(d.winusb,
		uintptr(packed), dataPtr, uintptr(len(req.Data)),
		uintptr(unsafe.Pointer(&transferred)), 0)
	if r == 0 {
		return v6WinErr("pedido de controle "+req.Desc, errno)
	}
	return nil
}

func openV6Device(path string) (serialPort, error) {
	return openUSBDevice(path, v6Baud, "WinCardio v6")
}

func openRev2Device(path string) (serialPort, error) {
	return openUSBDevice(path, rev2Baud, "WinCardio Rev 2")
}

// abre o aparelho, acha os endpoints bulk e configura o CP210x
// igual a abertura do programa original
func openUSBDevice(path string, baud uint32, label string) (serialPort, error) {
	p16, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	const genericRead, genericWrite = 0x80000000, 0x40000000
	const shareRead, shareWrite = 0x1, 0x2
	const openExisting = 3
	const fileFlagOverlapped = 0x40000000
	h, err := syscall.CreateFile(p16, genericRead|genericWrite,
		shareRead|shareWrite, nil, openExisting, fileFlagOverlapped, 0)
	if err != nil {
		return nil, fmt.Errorf("abrir o dispositivo: %v (o WinCardio esta fechado?)", err)
	}
	d := &v6Device{file: h, baud: baud, label: label}
	r, _, errno := pV6WinUsbInitialize.Call(uintptr(h), uintptr(unsafe.Pointer(&d.winusb)))
	if r == 0 {
		syscall.CloseHandle(h)
		return nil, v6WinErr("WinUsb_Initialize", errno)
	}
	if err := d.findPipes(); err != nil {
		d.Close()
		return nil, err
	}
	if err := d.configure(); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

func (d *v6Device) findPipes() error {
	var iface v6USBInterfaceDescriptor
	r, _, errno := pV6WinUsbQueryInterface.Call(d.winusb, 0, uintptr(unsafe.Pointer(&iface)))
	if r == 0 {
		return v6WinErr("WinUsb_QueryInterfaceSettings", errno)
	}
	for i := 0; i < int(iface.bNumEndpoints); i++ {
		var pipe v6WinUSBPipeInfo
		r, _, _ := pV6WinUsbQueryPipe.Call(d.winusb, 0, uintptr(i),
			uintptr(unsafe.Pointer(&pipe)))
		if r == 0 {
			continue
		}
		if pipe.pipeType == 2 && pipe.pipeId&0x80 != 0 {
			d.pipeIn = pipe.pipeId
		}
		if pipe.pipeType == 2 && pipe.pipeId&0x80 == 0 {
			d.pipeOut = pipe.pipeId
		}
	}
	if d.pipeIn == 0 || d.pipeOut == 0 {
		return fmt.Errorf("nao encontrei os endpoints bulk de entrada e saida do %s", d.label)
	}
	// timeout de leitura de 100 ms para o laco nao travar no Parar
	timeout := uint32(100)
	pV6WinUsbSetPipePolicy.Call(d.winusb, uintptr(d.pipeIn), 3, // PIPE_TRANSFER_TIMEOUT
		4, uintptr(unsafe.Pointer(&timeout)))
	return nil
}

// replica a abertura do original: pulso de DTR, baud, linha, purge
func (d *v6Device) configure() error {
	steps := []struct {
		req   v6ControlRequest
		sleep time.Duration
	}{
		{v6ReqIfcEnable(true), 0},
		{v6ReqSetMHS(true, false), 50 * time.Millisecond},
		{v6ReqSetMHS(false, false), 0},
		{v6ReqSetBaudRate(d.baud), 0},
		{v6ReqSetLineCtl8N1(), 50 * time.Millisecond},
		{v6ReqPurge(), 0},
	}
	for _, s := range steps {
		if err := d.control(s.req); err != nil {
			return err
		}
		if s.sleep > 0 {
			time.Sleep(s.sleep)
		}
	}
	return nil
}

func (d *v6Device) Read(buf []byte) (int, error) {
	var n uint32
	r, _, errno := pV6WinUsbReadPipe.Call(d.winusb, uintptr(d.pipeIn),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)),
		uintptr(unsafe.Pointer(&n)), 0)
	if r == 0 {
		if e, ok := errno.(syscall.Errno); ok && e == 121 { // ERROR_SEM_TIMEOUT: nada chegou
			return 0, nil
		}
		return int(n), v6WinErr("leitura USB do "+d.label, errno)
	}
	return int(n), nil
}

func (d *v6Device) Write(buf []byte) (int, error) {
	var n uint32
	r, _, errno := pV6WinUsbWritePipe.Call(d.winusb, uintptr(d.pipeOut),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)),
		uintptr(unsafe.Pointer(&n)), 0)
	if r == 0 {
		return int(n), v6WinErr("envio USB ao "+d.label, errno)
	}
	return int(n), nil
}

func (d *v6Device) Purge() {
	_ = d.control(v6ReqPurge())
}

// acorda um Read pendente para o Parar nao travar
func (d *v6Device) Cancel() {
	pV6WinUsbAbortPipe.Call(d.winusb, uintptr(d.pipeIn))
}

func (d *v6Device) DropControlLines() {
	_ = d.control(v6ReqSetMHS(false, false))
}

func (d *v6Device) Close() error {
	if !d.closed.CompareAndSwap(false, true) {
		return nil
	}
	if d.winusb != 0 {
		pV6WinUsbFree.Call(d.winusb)
	}
	if d.file != 0 {
		return syscall.CloseHandle(d.file)
	}
	return nil
}
