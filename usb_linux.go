//go:build linux

package main

// Transporte USB direto do Micromed v6/Rev 2 no Linux, via usbfs
// (/dev/bus/usb), sem libusb e sem driver do fabricante: enumera
// pelo sysfs (VID_14E6, PID_0004/0006), abre o dispositivo, reivindica
// a interface (desconectando o driver do kernel se ele tiver
// assumido, e reconectando ao fechar), acha os endpoints bulk no
// descritor e configura o CP210x igual ao Windows/original (AN571:
// IFC_ENABLE, pulso de DTR, baud, linha 8N1, purge). Expoe o
// aparelho como serialPort. O numero de serie nunca e registrado.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// ioctls do usbfs (linux/usbdevice_fs.h)
const (
	usbfsControl          = 0xc0185500 // _IOWR('U', 0, ctrltransfer)
	usbfsBulk             = 0xc0185502 // _IOWR('U', 2, bulktransfer)
	usbfsClaimInterface   = 0x8004550f // _IOR('U', 15, unsigned int)
	usbfsReleaseInterface = 0x80045510 // _IOR('U', 16, unsigned int)
	usbfsDisconnect       = 0x5516     // _IO('U', 22)
	usbfsConnect          = 0x5517     // _IO('U', 23)
)

var linuxSysUSBDir = "/sys/bus/usb/devices"

// caminho sintetico que carrega VID/PID (o filtro de v6.go/rev2.go
// separa Rev 1 de Rev 2 por ele) e o arquivo usbfs, sem serial
func linuxUSBPath(vid, pid, devFile string) string {
	return "usb:vid_" + vid + "&pid_" + pid + ":" + devFile
}

func linuxUSBDevFile(path string) string {
	if i := strings.LastIndex(path, ":/dev/"); i >= 0 {
		return path[i+1:]
	}
	return path
}

// lista os Micromed presentes (VID_14E6, qualquer PID; o filtro por
// PID acontece em v6PresentPaths/rev2PresentPaths)
func listV6Paths() ([]string, error) {
	entries, err := os.ReadDir(linuxSysUSBDir)
	if err != nil {
		return nil, nil // sem sysfs USB: nenhum aparelho, sem erro
	}
	out := []string{}
	for _, e := range entries {
		dir := filepath.Join(linuxSysUSBDir, e.Name())
		vidB, errV := os.ReadFile(filepath.Join(dir, "idVendor"))
		pidB, errP := os.ReadFile(filepath.Join(dir, "idProduct"))
		if errV != nil || errP != nil {
			continue
		}
		vid := strings.ToLower(strings.TrimSpace(string(vidB)))
		pid := strings.ToLower(strings.TrimSpace(string(pidB)))
		if vid != "14e6" {
			continue
		}
		busB, errB := os.ReadFile(filepath.Join(dir, "busnum"))
		devB, errD := os.ReadFile(filepath.Join(dir, "devnum"))
		if errB != nil || errD != nil {
			continue
		}
		bus, err1 := strconv.Atoi(strings.TrimSpace(string(busB)))
		dev, err2 := strconv.Atoi(strings.TrimSpace(string(devB)))
		if err1 != nil || err2 != nil {
			continue
		}
		devFile := fmt.Sprintf("/dev/bus/usb/%03d/%03d", bus, dev)
		out = append(out, linuxUSBPath(vid, pid, devFile))
	}
	sort.Strings(out)
	return out, nil
}

// acha os endpoints bulk no descritor de configuracao lido do usbfs
// (descritor do dispositivo + configuracao + interfaces + endpoints)
func linuxParseBulkEndpoints(desc []byte) (in, out byte, iface int, ok bool) {
	iface = -1
	for i := 0; i+2 <= len(desc); {
		length := int(desc[i])
		if length < 2 || i+length > len(desc) {
			break
		}
		typ := desc[i+1]
		switch typ {
		case 4: // interface
			if length >= 9 && iface < 0 {
				iface = int(desc[i+2]) // bInterfaceNumber
			}
		case 5: // endpoint
			if length >= 7 {
				addr := desc[i+2]
				attr := desc[i+3]
				if attr&0x03 == 2 { // bulk
					if addr&0x80 != 0 && in == 0 {
						in = addr
					}
					if addr&0x80 == 0 && out == 0 {
						out = addr
					}
				}
			}
		}
		i += length
	}
	return in, out, iface, in != 0 && out != 0 && iface >= 0
}

type linuxUSBDevice struct {
	f            *os.File
	pipeIn       byte
	pipeOut      byte
	iface        uint32
	disconnected bool // driver do kernel foi desconectado por nos
	closed       atomic.Bool
	baud         uint32
	label        string
}

type usbfsCtrlTransfer struct {
	RequestType byte
	Request     byte
	Value       uint16
	Index       uint16
	Length      uint16
	Timeout     uint32
	Data        unsafe.Pointer
}

type usbfsBulkTransfer struct {
	Endpoint uint32
	Length   uint32
	Timeout  uint32
	Data     unsafe.Pointer
}

func (d *linuxUSBDevice) control(req v6ControlRequest) error {
	ct := usbfsCtrlTransfer{
		RequestType: req.RequestType,
		Request:     req.Request,
		Value:       req.Value,
		Index:       req.Index,
		Length:      uint16(len(req.Data)),
		Timeout:     1000,
	}
	if len(req.Data) > 0 {
		ct.Data = unsafe.Pointer(&req.Data[0])
	}
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, d.f.Fd(), usbfsControl,
		uintptr(unsafe.Pointer(&ct)))
	if errno != 0 {
		return fmt.Errorf("pedido de controle %s ao %s: %w", req.Desc, d.label, errno)
	}
	return nil
}

func openV6Device(path string) (serialPort, error) {
	return openLinuxUSBDevice(path, v6Baud, "WinCardio v6")
}

func openRev2Device(path string) (serialPort, error) {
	return openLinuxUSBDevice(path, rev2Baud, "WinCardio Rev 2")
}

func openLinuxUSBDevice(path string, baud uint32, label string) (serialPort, error) {
	devFile := linuxUSBDevFile(path)
	f, err := os.OpenFile(devFile, os.O_RDWR, 0)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return nil, fmt.Errorf("sem permissao para acessar o %s no USB: instale a regra de permissao uma vez (arquivo 99-ecg-piloto.rules, passo no LEIAME-LINUX) e reconecte o aparelho: %w", label, err)
		}
		return nil, fmt.Errorf("abrir o %s no USB (%s): %w", label, devFile, err)
	}
	d := &linuxUSBDevice{f: f, baud: baud, label: label}

	// descritores: o usbfs entrega dispositivo + configuracao na leitura
	desc := make([]byte, 4096)
	n, _ := f.Read(desc)
	desc = desc[:n]
	in, out, iface, ok := linuxParseBulkEndpoints(desc)
	if !ok {
		_ = f.Close()
		return nil, fmt.Errorf("nao encontrei os endpoints bulk de entrada e saida do %s", label)
	}
	d.pipeIn, d.pipeOut, d.iface = in, out, uint32(iface)

	if err := d.claim(); err != nil {
		_ = f.Close()
		return nil, err
	}
	if err := d.configure(); err != nil {
		d.Close()
		return nil, err
	}
	return d, nil
}

// reivindica a interface; se o driver do kernel (cp210x) assumiu,
// desconecta ele primeiro (e reconecta ao fechar)
func (d *linuxUSBDevice) claim() error {
	iface := d.iface
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, d.f.Fd(), usbfsClaimInterface,
		uintptr(unsafe.Pointer(&iface)))
	if errno == 0 {
		return nil
	}
	if errno != syscall.EBUSY {
		if errno == syscall.EACCES || errno == syscall.EPERM {
			return fmt.Errorf("sem permissao para acessar o %s no USB: instale a regra de permissao uma vez (arquivo 99-ecg-piloto.rules, passo no LEIAME-LINUX) e reconecte o aparelho: %w", d.label, errno)
		}
		return fmt.Errorf("reivindicar a interface do %s: %w", d.label, errno)
	}
	// USBDEVFS_DISCONNECT age sobre a interface indicada pelo
	// segundo argumento como inteiro (nao ponteiro) nas versoes
	// atuais do kernel; tentamos as duas formas conhecidas
	_, _, errno = syscall.Syscall(syscall.SYS_IOCTL, d.f.Fd(), usbfsDisconnect,
		uintptr(unsafe.Pointer(&iface)))
	if errno != 0 {
		_, _, errno = syscall.Syscall(syscall.SYS_IOCTL, d.f.Fd(), usbfsDisconnect,
			uintptr(iface))
	}
	if errno != 0 {
		return fmt.Errorf("o driver do sistema esta com o %s e nao consegui desconectar ele: %w", d.label, errno)
	}
	d.disconnected = true
	_, _, errno = syscall.Syscall(syscall.SYS_IOCTL, d.f.Fd(), usbfsClaimInterface,
		uintptr(unsafe.Pointer(&iface)))
	if errno != 0 {
		return fmt.Errorf("reivindicar a interface do %s: %w", d.label, errno)
	}
	return nil
}

// replica a abertura do original: pulso de DTR, baud, linha, purge
// (mesma sequencia provada no Windows)
func (d *linuxUSBDevice) configure() error {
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

func (d *linuxUSBDevice) bulk(ep byte, buf []byte, timeoutMS uint32) (int, error) {
	bt := usbfsBulkTransfer{
		Endpoint: uint32(ep),
		Length:   uint32(len(buf)),
		Timeout:  timeoutMS,
		Data:     unsafe.Pointer(&buf[0]),
	}
	r, _, errno := syscall.Syscall(syscall.SYS_IOCTL, d.f.Fd(), usbfsBulk,
		uintptr(unsafe.Pointer(&bt)))
	if errno != 0 {
		return 0, errno
	}
	return int(r), nil
}

// Read com timeout de 100 ms: sem dado retorna 0, nil (como o
// timeout de pipe do Windows), para o Parar nao travar
func (d *linuxUSBDevice) Read(buf []byte) (int, error) {
	if d.closed.Load() {
		return 0, nil
	}
	n, err := d.bulk(d.pipeIn, buf, 100)
	if err != nil {
		if errors.Is(err, syscall.ETIMEDOUT) || d.closed.Load() {
			return 0, nil
		}
		return 0, fmt.Errorf("leitura USB do %s: %w", d.label, err)
	}
	return n, nil
}

func (d *linuxUSBDevice) Write(buf []byte) (int, error) {
	n, err := d.bulk(d.pipeOut, buf, 1000)
	if err != nil {
		return n, fmt.Errorf("envio USB ao %s: %w", d.label, err)
	}
	return n, nil
}

func (d *linuxUSBDevice) Purge() {
	_ = d.control(v6ReqPurge())
}

// o Read ja volta em ate 100 ms pelo timeout do bulk
func (d *linuxUSBDevice) Cancel() {}

func (d *linuxUSBDevice) DropControlLines() {
	_ = d.control(v6ReqSetMHS(false, false))
}

func (d *linuxUSBDevice) Close() error {
	if !d.closed.CompareAndSwap(false, true) {
		return nil
	}
	iface := d.iface
	_, _, _ = syscall.Syscall(syscall.SYS_IOCTL, d.f.Fd(), usbfsReleaseInterface,
		uintptr(unsafe.Pointer(&iface)))
	if d.disconnected {
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, d.f.Fd(), usbfsConnect,
			uintptr(unsafe.Pointer(&iface)))
		if errno != 0 {
			_, _, _ = syscall.Syscall(syscall.SYS_IOCTL, d.f.Fd(), usbfsConnect,
				uintptr(iface))
		}
	}
	return d.f.Close()
}
