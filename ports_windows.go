//go:build windows

package main

// Deteccao das portas FTDI presentes e latencia do driver no Windows,
// via registro (sem dependencias externas):
//   - portas COM ativas: HKLM\HARDWARE\DEVICEMAP\SERIALCOMM
//   - instancias FTDI:   HKLM\SYSTEM\CurrentControlSet\Enum\FTDIBUS\
//     VID_0403+PID_6001+...\NNNN\Device Parameters (PortName, LatencyTimer)
// A intersecao das duas listas sao as portas FTDI realmente presentes
// (o registro guarda instancias antigas de outras portas USB).
//
// Gravar LatencyTimer exige administrador: o botao na tela relanca o
// proprio exe elevado (confirmacao do Windows) com argumentos internos
// --apply-latency, que grava so esse valor e sai. Nunca grava sem o
// usuario clicar e confirmar a elevacao.

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"unsafe"
)

var (
	advapi32          = syscall.NewLazyDLL("advapi32.dll")
	procRegOpenKeyExW = advapi32.NewProc("RegOpenKeyExW")
	procRegEnumKeyExW = advapi32.NewProc("RegEnumKeyExW")
	procRegEnumValueW = advapi32.NewProc("RegEnumValueW")
	procRegQueryValue = advapi32.NewProc("RegQueryValueExW")
	procRegSetValue   = advapi32.NewProc("RegSetValueExW")
	procRegCloseKey   = advapi32.NewProc("RegCloseKey")
	shell32           = syscall.NewLazyDLL("shell32.dll")
	procShellExecuteW = shell32.NewProc("ShellExecuteW")
)

const (
	hkeyLocalMachine = 0x80000002
	keyRead          = 0x20019
	keyWrite         = 0x20006
	regSZ            = 1
	regDWORD         = 4
)

type ftdiPort struct {
	Port         string // COM2
	InstancePath string // SYSTEM\...\Enum\FTDIBUS\...\0000
	LatencyMS    int    // -1: nao definido no registro
}

func regOpen(path string, access uint32) (syscall.Handle, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	var h syscall.Handle
	r, _, errno := procRegOpenKeyExW.Call(hkeyLocalMachine, uintptr(unsafe.Pointer(p)), 0, uintptr(access), uintptr(unsafe.Pointer(&h)))
	if r != 0 {
		return 0, errno
	}
	return h, nil
}

func regClose(h syscall.Handle) {
	procRegCloseKey.Call(uintptr(h))
}

func regSubKeys(h syscall.Handle) []string {
	out := []string{}
	for i := 0; ; i++ {
		buf := make([]uint16, 512)
		n := uint32(len(buf))
		r, _, _ := procRegEnumKeyExW.Call(uintptr(h), uintptr(i),
			uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)), 0, 0, 0, 0)
		if r != 0 {
			break
		}
		out = append(out, syscall.UTF16ToString(buf[:n]))
	}
	return out
}

func regString(h syscall.Handle, name string) (string, bool) {
	np, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return "", false
	}
	var typ uint32
	buf := make([]uint16, 512)
	n := uint32(len(buf) * 2)
	r, _, _ := procRegQueryValue.Call(uintptr(h), uintptr(unsafe.Pointer(np)), 0,
		uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if r != 0 || typ != regSZ {
		return "", false
	}
	return syscall.UTF16ToString(buf), true
}

func regDWORDValue(h syscall.Handle, name string) (uint32, bool) {
	np, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return 0, false
	}
	var typ, val, n uint32 = 0, 0, 4
	r, _, _ := procRegQueryValue.Call(uintptr(h), uintptr(unsafe.Pointer(np)), 0,
		uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&val)), uintptr(unsafe.Pointer(&n)))
	if r != 0 || typ != regDWORD {
		return 0, false
	}
	return val, true
}

// portas COM ativas agora (presentes), pelo SERIALCOMM
func activeCOMPorts() map[string]bool {
	out := map[string]bool{}
	h, err := regOpen(`HARDWARE\DEVICEMAP\SERIALCOMM`, keyRead)
	if err != nil {
		return out
	}
	defer regClose(h)
	for i := 0; ; i++ {
		nameBuf := make([]uint16, 512)
		nameLen := uint32(len(nameBuf))
		dataBuf := make([]uint16, 128)
		dataLen := uint32(len(dataBuf) * 2)
		var typ uint32
		r, _, _ := procRegEnumValueW.Call(uintptr(h), uintptr(i),
			uintptr(unsafe.Pointer(&nameBuf[0])), uintptr(unsafe.Pointer(&nameLen)), 0,
			uintptr(unsafe.Pointer(&typ)),
			uintptr(unsafe.Pointer(&dataBuf[0])), uintptr(unsafe.Pointer(&dataLen)))
		if r != 0 {
			break
		}
		if typ == regSZ {
			port := strings.ToUpper(syscall.UTF16ToString(dataBuf))
			if strings.HasPrefix(port, "COM") {
				out[port] = true
			}
		}
	}
	return out
}

// portas FTDI (VID_0403&PID_6001) presentes, com latencia do registro
func listFTDIPorts() ([]ftdiPort, error) {
	active := activeCOMPorts()
	base := `SYSTEM\CurrentControlSet\Enum\FTDIBUS`
	h, err := regOpen(base, keyRead)
	if err != nil {
		return nil, fmt.Errorf("nao consegui ler as portas FTDI do registro: %w", err)
	}
	devices := regSubKeys(h)
	regClose(h)
	out := []ftdiPort{}
	for _, dev := range devices {
		if !strings.HasPrefix(strings.ToUpper(dev), "VID_0403+PID_6001") {
			continue
		}
		dh, err := regOpen(base+`\`+dev, keyRead)
		if err != nil {
			continue
		}
		instances := regSubKeys(dh)
		regClose(dh)
		for _, inst := range instances {
			path := base + `\` + dev + `\` + inst
			ph, err := regOpen(path+`\Device Parameters`, keyRead)
			if err != nil {
				continue
			}
			port, ok := regString(ph, "PortName")
			lat := -1
			if v, ok2 := regDWORDValue(ph, "LatencyTimer"); ok2 {
				lat = int(v)
			}
			regClose(ph)
			port = strings.ToUpper(strings.TrimSpace(port))
			if !ok || !active[port] {
				continue // instancia antiga, aparelho nao esta nessa porta agora
			}
			out = append(out, ftdiPort{Port: port, InstancePath: path, LatencyMS: lat})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Port < out[j].Port })
	return out, nil
}

var (
	instancePathRe = regexp.MustCompile(`(?i)^SYSTEM\\CurrentControlSet\\Enum\\FTDIBUS\\VID_0403\+PID_6001[^\\]*\\[^\\]+$`)
)

// grava o LatencyTimer de uma instancia FTDI (exige administrador)
func writeLatencyTimer(instancePath string, ms int) error {
	if !instancePathRe.MatchString(instancePath) {
		return fmt.Errorf("instancia FTDI invalida")
	}
	if ms < 1 || ms > 255 {
		return fmt.Errorf("latencia invalida: %d ms", ms)
	}
	h, err := regOpen(instancePath+`\Device Parameters`, keyWrite)
	if err != nil {
		return fmt.Errorf("sem permissao para gravar a latencia (precisa de administrador): %w", err)
	}
	defer regClose(h)
	np, _ := syscall.UTF16PtrFromString("LatencyTimer")
	val := uint32(ms)
	r, _, errno := procRegSetValue.Call(uintptr(h), uintptr(unsafe.Pointer(np)), 0,
		regDWORD, uintptr(unsafe.Pointer(&val)), 4)
	if r != 0 {
		return fmt.Errorf("RegSetValueEx LatencyTimer: %w", errno)
	}
	return nil
}

// relanca o proprio exe como administrador para gravar a latencia;
// o Windows mostra a confirmacao e o usuario decide
func relaunchElevatedForLatency(p ftdiPort, ms int) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	verb, _ := syscall.UTF16PtrFromString("runas")
	file, _ := syscall.UTF16PtrFromString(exe)
	params, _ := syscall.UTF16PtrFromString(fmt.Sprintf(`--apply-latency %s %d "%s"`, p.Port, ms, p.InstancePath))
	r, _, errno := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)), uintptr(unsafe.Pointer(params)), 0, 0 /* SW_HIDE */)
	if r <= 32 {
		return fmt.Errorf("nao consegui pedir a confirmacao de administrador: %w", errno)
	}
	return nil
}
