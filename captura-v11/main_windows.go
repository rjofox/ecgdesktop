// Calibracao + captura do Micromed USB ECG Rev 2 (PID_0006,
// aparelho da versao 11) via WinUSB.
// Segue a sequencia do WinCardio 11 para este modelo: identificacao
// ('I' -> 'i'), versao ('V'), 'l', calibracao ('T', 36 bytes),
// 'S', flush, 'O', assentamento de 35 s e captura de 15 s, 'P'.
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type guid struct {
	Data1        uint32
	Data2, Data3 uint16
	Data4        [8]byte
}

// {3C5E1462-5695-4e18-876B-F3F3D08AAF18} GUID de interface USBXpress,
// confirmado no registro do PC do usuario (inspecao de 2026-12-28).
var guidUSBXpress = guid{0x3C5E1462, 0x5695, 0x4e18, [8]byte{0x87, 0x6B, 0xF3, 0xF3, 0xD0, 0x8A, 0xAF, 0x18}}

// {B4BFCC3A-DB2C-424C-B029-7FE99A87C641} FOLDERID_Desktop
var guidDesktop = guid{0xB4BFCC3A, 0xDB2C, 0x424C, [8]byte{0xB0, 0x29, 0x7F, 0xE9, 0x9A, 0x87, 0xC6, 0x41}}

var (
	setupapi = syscall.NewLazyDLL("setupapi.dll")
	winusb   = syscall.NewLazyDLL("winusb.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pSetupDiGetClassDevs             = setupapi.NewProc("SetupDiGetClassDevsW")
	pSetupDiEnumDeviceInterfaces     = setupapi.NewProc("SetupDiEnumDeviceInterfaces")
	pSetupDiGetDeviceInterfaceDetail = setupapi.NewProc("SetupDiGetDeviceInterfaceDetailW")
	pSetupDiDestroyDeviceInfoList    = setupapi.NewProc("SetupDiDestroyDeviceInfoList")

	pWinUsbInitialize      = winusb.NewProc("WinUsb_Initialize")
	pWinUsbFree            = winusb.NewProc("WinUsb_Free")
	pWinUsbQueryDeviceDesc = winusb.NewProc("WinUsb_GetDescriptor")
	pWinUsbQueryInterface  = winusb.NewProc("WinUsb_QueryInterfaceSettings")
	pWinUsbQueryPipe       = winusb.NewProc("WinUsb_QueryPipe")
	pWinUsbSetPipePolicy   = winusb.NewProc("WinUsb_SetPipePolicy")
	pWinUsbControlTransfer = winusb.NewProc("WinUsb_ControlTransfer")
	pWinUsbReadPipe        = winusb.NewProc("WinUsb_ReadPipe")
	pWinUsbWritePipe       = winusb.NewProc("WinUsb_WritePipe")
	pWinUsbFlushPipe       = winusb.NewProc("WinUsb_FlushPipe")

	pSHGetKnownFolderPath = shell32.NewProc("SHGetKnownFolderPath")
	pCoTaskMemFree        = ole32.NewProc("CoTaskMemFree")
)

type spDeviceInterfaceData struct {
	cbSize             uint32
	interfaceClassGUID guid
	flags              uint32
	reserved           uintptr
}

type usbInterfaceDescriptor struct {
	bLength, bDescriptorType, bInterfaceNumber, bAlternateSetting                      byte
	bNumEndpoints, bInterfaceClass, bInterfaceSubClass, bInterfaceProtocol, iInterface byte
}

type winusbPipeInfo struct {
	pipeType      uint32
	pipeId        byte
	maxPacketSize uint16
	interval      byte
}

var logFile *os.File

func logf(format string, args ...interface{}) {
	line := fmt.Sprintf(format, args...)
	fmt.Println(line)
	if logFile != nil {
		fmt.Fprintln(logFile, line)
	}
}

func winErr(op string, err error) error {
	if errno, ok := err.(syscall.Errno); ok {
		return fmt.Errorf("%s falhou: erro do Windows %d (%s)", op, int(errno), errno.Error())
	}
	return fmt.Errorf("%s falhou: %v", op, err)
}

func desktopDir() string {
	var p *uint16
	r, _, _ := pSHGetKnownFolderPath.Call(
		uintptr(unsafe.Pointer(&guidDesktop)), 0, 0, uintptr(unsafe.Pointer(&p)))
	if r == 0 && p != nil {
		s := syscall.UTF16ToString((*[1 << 15]uint16)(unsafe.Pointer(p))[:])
		pCoTaskMemFree.Call(uintptr(unsafe.Pointer(p)))
		if s != "" {
			return s
		}
	}
	return ""
}

var outDir string
var outBase string

func openLog() string {
	outBase = "captura-aparelho-v11-" + time.Now().Format("20060102-150405")
	name := outBase + ".txt"
	dirs := []string{}
	if d := desktopDir(); d != "" {
		dirs = append(dirs, d)
	}
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	for _, d := range dirs {
		path := filepath.Join(d, name)
		if f, err := os.Create(path); err == nil {
			logFile = f
			outDir = d
			return path
		}
	}
	return ""
}

func enumeratePaths() ([]string, error) {
	const digcfPresent = 0x02
	const digcfDeviceInterface = 0x10
	h, _, errno := pSetupDiGetClassDevs.Call(
		uintptr(unsafe.Pointer(&guidUSBXpress)), 0, 0, digcfPresent|digcfDeviceInterface)
	if h == uintptr(^uintptr(0)) {
		return nil, winErr("SetupDiGetClassDevs", errno)
	}
	defer pSetupDiDestroyDeviceInfoList.Call(h)

	var paths []string
	for idx := 0; ; idx++ {
		var data spDeviceInterfaceData
		data.cbSize = uint32(unsafe.Sizeof(data))
		r, _, errno := pSetupDiEnumDeviceInterfaces.Call(h, 0,
			uintptr(unsafe.Pointer(&guidUSBXpress)), uintptr(idx),
			uintptr(unsafe.Pointer(&data)))
		if r == 0 {
			if e, ok := errno.(syscall.Errno); ok && e == 259 { // ERROR_NO_MORE_ITEMS
				break
			}
			return paths, winErr("SetupDiEnumDeviceInterfaces", errno)
		}
		// Primeira chamada, sem buffer, so para saber o tamanho
		// necessario (ela falha com ERROR_INSUFFICIENT_BUFFER).
		var need uint32
		pSetupDiGetDeviceInterfaceDetail.Call(h, uintptr(unsafe.Pointer(&data)), 0, 0,
			uintptr(unsafe.Pointer(&need)), 0)
		if need == 0 {
			logf("  interface %d: nao consegui saber o tamanho do caminho", idx)
			continue
		}
		buf := make([]byte, need)
		// cbSize de SP_DEVICE_INTERFACE_DETAIL_DATA: 8 no 64 bits,
		// 6 no 32 bits. Errar isso faz o Windows recusar o buffer.
		*(*uint32)(unsafe.Pointer(&buf[0])) = detailCbSize(unsafe.Sizeof(uintptr(0)))
		var need2 uint32
		r, _, errno = pSetupDiGetDeviceInterfaceDetail.Call(h,
			uintptr(unsafe.Pointer(&data)), uintptr(unsafe.Pointer(&buf[0])),
			uintptr(need), uintptr(unsafe.Pointer(&need2)), 0)
		if r == 0 {
			logf("  aviso: nao consegui ler o caminho da interface %d: %v", idx, errno)
			continue
		}
		// DevicePath comeca no offset 4 (depois do cbSize).
		u16 := make([]uint16, (len(buf)-4)/2)
		for i := range u16 {
			u16[i] = uint16(buf[4+2*i]) | uint16(buf[5+2*i])<<8
		}
		path := syscall.UTF16ToString(u16)
		vid, pid, ok := parseVIDPID(path)
		if ok {
			logf("  interface %d: VID_%s PID_%s  %s", idx, vid, pid, maskPath(path))
		} else {
			logf("  interface %d: sem VID/PID no caminho  %s", idx, maskPath(path))
		}
		paths = append(paths, path)
	}
	return paths, nil
}

type device struct {
	file    syscall.Handle
	winusb  uintptr
	pipeIn  byte
	pipeOut byte
}

func (d *device) control(req controlRequest) error {
	// WINUSB_SETUP_PACKET vai POR VALOR (8 bytes num registrador no
	// x64), nunca por ponteiro -- ver packSetupPacket em proto.go.
	packed := packSetupPacket(req)
	var transferred uint32
	var dataPtr uintptr
	if len(req.Data) > 0 {
		dataPtr = uintptr(unsafe.Pointer(&req.Data[0]))
	}
	r, _, errno := pWinUsbControlTransfer.Call(d.winusb,
		uintptr(packed), dataPtr, uintptr(len(req.Data)),
		uintptr(unsafe.Pointer(&transferred)), 0)
	if r == 0 {
		return winErr("pedido de controle "+req.Desc, errno)
	}
	return nil
}

func (d *device) writeByte(b byte) error {
	buf := []byte{b}
	var n uint32
	r, _, errno := pWinUsbWritePipe.Call(d.winusb, uintptr(d.pipeOut),
		uintptr(unsafe.Pointer(&buf[0])), 1, uintptr(unsafe.Pointer(&n)), 0)
	if r == 0 {
		return winErr(fmt.Sprintf("enviar byte %q", b), errno)
	}
	return nil
}

func (d *device) close() {
	if d.winusb != 0 {
		pWinUsbFree.Call(d.winusb)
	}
	if d.file != 0 {
		syscall.CloseHandle(d.file)
	}
}

func openDevice(path string) (*device, error) {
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
	d := &device{file: h}
	r, _, errno := pWinUsbInitialize.Call(uintptr(h), uintptr(unsafe.Pointer(&d.winusb)))
	if r == 0 {
		syscall.CloseHandle(h)
		return nil, winErr("WinUsb_Initialize", errno)
	}
	return d, nil
}

// stringDescriptor le um descritor de string USB (tipo 3) via
// WinUsb_GetDescriptor, no primeiro idioma que o aparelho anunciar.
func (d *device) stringDescriptor(index byte) string {
	if index == 0 {
		return ""
	}
	lang := uint16(0x0409)
	langs := make([]byte, 64)
	var got uint32
	r, _, _ := pWinUsbQueryDeviceDesc.Call(d.winusb, 3, 0, 0,
		uintptr(unsafe.Pointer(&langs[0])), uintptr(len(langs)),
		uintptr(unsafe.Pointer(&got)))
	if r != 0 && got >= 4 {
		lang = uint16(langs[2]) | uint16(langs[3])<<8
	}
	buf := make([]byte, 255)
	got = 0
	r, _, _ = pWinUsbQueryDeviceDesc.Call(d.winusb, 3, uintptr(index), uintptr(lang),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)),
		uintptr(unsafe.Pointer(&got)))
	if r == 0 || got < 2 {
		return ""
	}
	n := int(buf[0])
	if n > int(got) {
		n = int(got)
	}
	u16 := make([]uint16, 0, (n-2)/2)
	for i := 2; i+1 < n; i += 2 {
		u16 = append(u16, uint16(buf[i])|uint16(buf[i+1])<<8)
	}
	return syscall.UTF16ToString(u16)
}

func (d *device) describe() error {
	// Descritor do dispositivo (tipo 1, 18 bytes).
	desc := make([]byte, 18)
	var got uint32
	r, _, errno := pWinUsbQueryDeviceDesc.Call(d.winusb, 1, 0, 0,
		uintptr(unsafe.Pointer(&desc[0])), uintptr(len(desc)),
		uintptr(unsafe.Pointer(&got)))
	if r != 0 && got >= 18 {
		vid := uint16(desc[8]) | uint16(desc[9])<<8
		pid := uint16(desc[10]) | uint16(desc[11])<<8
		bcdUSB := uint16(desc[2]) | uint16(desc[3])<<8
		bcdDev := uint16(desc[12]) | uint16(desc[13])<<8
		logf("Descritor do dispositivo: VID=%04x PID=%04x (esperado 14e6/0006), USB %x.%02x, revisao %x.%02x, classe %02x/%02x/%02x, pacote EP0 %d",
			vid, pid, bcdUSB>>8, bcdUSB&0xff, bcdDev>>8, bcdDev&0xff, desc[4], desc[5], desc[6], desc[7])
		// Strings do fabricante/produto ajudam a confirmar o chip.
		// A de serie nao e registrada (so se existe).
		if s := d.stringDescriptor(desc[14]); s != "" {
			logf("  fabricante (string): %q", s)
		}
		if s := d.stringDescriptor(desc[15]); s != "" {
			logf("  produto (string): %q", s)
		}
		if desc[16] != 0 {
			logf("  string de serie: presente (nao registrada)")
		}
	} else {
		logf("Aviso: nao li o descritor do dispositivo: %v", errno)
	}

	var iface usbInterfaceDescriptor
	r, _, errno = pWinUsbQueryInterface.Call(d.winusb, 0, uintptr(unsafe.Pointer(&iface)))
	if r == 0 {
		return winErr("WinUsb_QueryInterfaceSettings", errno)
	}
	logf("Interface %d: classe %02x subclasse %02x protocolo %02x, %d endpoints",
		iface.bInterfaceNumber, iface.bInterfaceClass, iface.bInterfaceSubClass,
		iface.bInterfaceProtocol, iface.bNumEndpoints)

	for i := 0; i < int(iface.bNumEndpoints); i++ {
		var pipe winusbPipeInfo
		r, _, errno = pWinUsbQueryPipe.Call(d.winusb, 0, uintptr(i),
			uintptr(unsafe.Pointer(&pipe)))
		if r == 0 {
			logf("  aviso: nao li o pipe %d: %v", i, errno)
			continue
		}
		dir := "OUT (PC -> aparelho)"
		if pipe.pipeId&0x80 != 0 {
			dir = "IN (aparelho -> PC)"
		}
		kind := map[uint32]string{0: "controle", 1: "isocrono", 2: "bulk", 3: "interrupt"}[pipe.pipeType]
		logf("  endpoint 0x%02x: %s %s, pacote maximo %d bytes", pipe.pipeId, kind, dir, pipe.maxPacketSize)
		if pipe.pipeType == 2 && pipe.pipeId&0x80 != 0 {
			d.pipeIn = pipe.pipeId
		}
		if pipe.pipeType == 2 && pipe.pipeId&0x80 == 0 {
			d.pipeOut = pipe.pipeId
		}
	}
	if d.pipeIn == 0 || d.pipeOut == 0 {
		return fmt.Errorf("nao encontrei os endpoints bulk de entrada e saida")
	}
	// Timeout de leitura de 100 ms para o laco nao travar.
	timeout := uint32(100)
	pWinUsbSetPipePolicy.Call(d.winusb, uintptr(d.pipeIn), 3, /*PIPE_TRANSFER_TIMEOUT*/
		4, uintptr(unsafe.Pointer(&timeout)))
	return nil
}

// configure replica a abertura do original: pulso de DTR, baud, linha.
func (d *device) configure() error {
	steps := []struct {
		req   controlRequest
		sleep time.Duration
	}{
		{reqIfcEnable(true), 0},
		{reqSetMHS(true, false), 50 * time.Millisecond}, // DTR ativo
		{reqSetMHS(false, false), 0},                    // DTR inativo (pulso)
		{reqSetBaudRate(460800), 0},
		{reqSetLineCtl8N1(), 50 * time.Millisecond},
		{reqPurge(), 0},
	}
	for _, s := range steps {
		if err := d.control(s.req); err != nil {
			logf("  setup packet enviado: %016x (tipo %02x pedido %02x valor %04x indice %04x dados %d bytes)",
				packSetupPacket(s.req), s.req.RequestType, s.req.Request, s.req.Value, s.req.Index, len(s.req.Data))
			return err
		}
		logf("  %s: OK", s.req.Desc)
		if s.sleep > 0 {
			time.Sleep(s.sleep)
		}
	}
	return nil
}

// reader le do endpoint IN e manda os bytes para o canal ate fechar.
func (d *device) reader(ch chan<- []byte, stop <-chan struct{}) {
	buf := make([]byte, 65536)
	for {
		select {
		case <-stop:
			return
		default:
		}
		var n uint32
		r, _, errno := pWinUsbReadPipe.Call(d.winusb, uintptr(d.pipeIn),
			uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)),
			uintptr(unsafe.Pointer(&n)), 0)
		if r == 0 {
			if e, ok := errno.(syscall.Errno); ok && e == 121 { // ERROR_SEM_TIMEOUT: nada chegou
				continue
			}
			select {
			case <-stop:
			default:
				logf("  aviso: leitura parou: %v", errno)
			}
			return
		}
		if n > 0 {
			cp := make([]byte, n)
			copy(cp, buf[:n])
			select {
			case ch <- cp:
			case <-stop:
				return
			}
		}
	}
}

func hexDump(b []byte) string {
	parts := make([]string, len(b))
	for i, c := range b {
		parts[i] = fmt.Sprintf("%02x", c)
	}
	return strings.Join(parts, " ")
}

func textDump(b []byte) string {
	var sb strings.Builder
	for _, c := range b {
		if c >= 32 && c < 127 {
			sb.WriteByte(c)
		} else {
			sb.WriteByte('.')
		}
	}
	return sb.String()
}

// handshake: 'P' por seguranca, depois 'I' a cada 50 ms (leitor
// assincrono + ticker; nunca laco sincrono com leitura bloqueante)
// esperando mais de 10 bytes 'i' minusculos seguidos, timeout de
// 1500 ms -- igual a sincronizacao do original para o Rev 2, que
// envia 'I' a cada 100 ms e conta respostas 0x69 ('i').
func (d *device) handshake(ch <-chan []byte) bool {
	if err := d.control(reqPurge()); err != nil {
		logf("  aviso: %v", err)
	}
	if err := d.writeByte('P'); err != nil {
		logf("  %v", err)
		return false
	}
	logf("  enviado 'P' (parar, por seguranca); aguardando 100 ms e drenando...")
	time.Sleep(100 * time.Millisecond)
	drainUntil := time.Now().Add(200 * time.Millisecond)
	for time.Now().Before(drainUntil) {
		select {
		case b := <-ch:
			logf("  drenado apos 'P': %d bytes [%s] %q", len(b), hexDump(b), textDump(b))
		case <-time.After(20 * time.Millisecond):
		}
	}

	var counter handshakeCounter
	var received []byte
	deadline := time.Now().Add(1500 * time.Millisecond)
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	if err := d.writeByte('I'); err != nil {
		logf("  %v", err)
		return false
	}
	sent := 1
	for time.Now().Before(deadline) {
		select {
		case b := <-ch:
			received = append(received, b...)
			for _, c := range b {
				if counter.feed(c) {
					logf("  sucesso: %d bytes 'i' seguidos (enviados %d 'I', recebidos %d bytes no total)",
						counter.consecutive, sent, counter.total)
					logf("  resposta: [%s] %q", hexDump(received), textDump(received))
					return true
				}
			}
		case <-ticker.C:
			if err := d.writeByte('I'); err != nil {
				logf("  %v", err)
				return false
			}
			sent++
		}
	}
	logf("  timeout de 1500 ms: enviados %d 'I', recebidos %d bytes, maior sequencia de 'i' = %d",
		sent, counter.total, counter.max)
	if len(received) > 0 {
		logf("  recebido: [%s] %q", hexDump(received), textDump(received))
	} else {
		logf("  nada foi recebido do aparelho")
	}
	return false
}

// stream consome o canal do reader com estatisticas e a recuperacao
// de saturacao do original: a thread de UI (~2 s) envia 'J' ao ver
// bit de saturacao e 'K' quando some (0x58fc9b).
type stream struct {
	ch     <-chan []byte
	parser frameParser
	raw    []byte
	record bool
	bytes  int64

	watch      bool
	onRecovery func(cmd byte)
	jActive    bool
	satSeen    bool
	lastPoll   time.Time
	jCount     int
	kCount     int
	satFrames  int64
}

func (s *stream) reset(record bool) {
	s.parser = frameParser{}
	s.raw = s.raw[:0]
	s.record = record
	s.bytes = 0
}

// pump le do canal ate o prazo. Devolve os quadros da fase.
func (s *stream) pump(deadline time.Time) []frame {
	var frames []frame
	for {
		remain := time.Until(deadline)
		if remain <= 0 {
			return frames
		}
		wait := remain
		if s.watch && wait > 100*time.Millisecond {
			wait = 100 * time.Millisecond
		}
		select {
		case b := <-s.ch:
			s.bytes += int64(len(b))
			if s.record {
				s.raw = append(s.raw, b...)
			}
			novos := s.parser.feed(b)
			if s.watch {
				for _, f := range novos {
					if f.saturated() {
						s.satSeen = true
						s.satFrames++
					}
				}
			}
			frames = append(frames, novos...)
		case <-time.After(wait):
		}
		if s.watch && time.Since(s.lastPoll) >= 2*time.Second {
			s.lastPoll = time.Now()
			switch {
			case s.satSeen && !s.jActive:
				s.jActive = true
				s.jCount++
				if s.onRecovery != nil {
					s.onRecovery('J')
				}
			case !s.satSeen && s.jActive:
				s.jActive = false
				s.kCount++
				if s.onRecovery != nil {
					s.onRecovery('K')
				}
			}
			s.satSeen = false
		}
	}
}

// drain descarta o que estiver no canal por um tempo curto.
func (s *stream) drain(d time.Duration) int64 {
	var n int64
	until := time.Now().Add(d)
	for time.Now().Before(until) {
		select {
		case b := <-s.ch:
			n += int64(len(b))
		case <-time.After(10 * time.Millisecond):
		}
	}
	return n
}

func (d *device) send(s *stream, cmds string, wait time.Duration) error {
	for _, c := range []byte(cmds) {
		if err := d.writeByte(c); err != nil {
			return err
		}
		logf("  enviado '%c'", c)
		if wait > 0 {
			if n := s.drain(wait); n > 0 {
				logf("    drenados %d bytes durante a espera", n)
			}
		}
	}
	return nil
}

// readVersion: flush, 'V', primeira leitura com bytes em 1500 ms
// (igual ao original; sem resposta ele aborta a abertura).
func (d *device) readVersion(s *stream) (string, error) {
	if err := d.control(reqPurge()); err != nil {
		logf("  aviso: flush antes do 'V': %v", err)
	}
	s.drain(100 * time.Millisecond)
	if err := d.writeByte('V'); err != nil {
		return "", err
	}
	logf("  enviado 'V' (versao); aguardando resposta...")
	deadline := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(deadline) {
		select {
		case b := <-s.ch:
			if len(b) > 0 {
				logf("  resposta do 'V': %d bytes [%s] %q", len(b), hexDump(b), textDump(b))
				return parseVersion(b), nil
			}
		case <-time.After(time.Until(deadline)):
		}
	}
	return "", fmt.Errorf("sem resposta ao 'V' em 1500 ms (o original aborta aqui)")
}

// calibrateT envia 'T' e acumula os 36 bytes exatos da resposta
// (timeout total de 20 s, igual ao original), salvando o bruto.
func (d *device) calibrateT(s *stream) (calibration, error) {
	if err := d.writeByte('T'); err != nil {
		return calibration{}, err
	}
	logf("  enviado 'T' (calibracao); aguardando 36 bytes (timeout de 20 s)...")
	var resp []byte
	deadline := time.Now().Add(20 * time.Second)
	for len(resp) < 36 && time.Now().Before(deadline) {
		select {
		case b := <-s.ch:
			resp = append(resp, b...)
			logf("  recebidos %d de 36 bytes da calibracao", len(resp))
		case <-time.After(time.Until(deadline)):
		}
	}
	saveBytes("-cal.bin", resp)
	if len(resp) < 36 {
		return calibration{}, fmt.Errorf("calibracao incompleta: %d de 36 bytes em 20 s", len(resp))
	}
	if len(resp) > 36 {
		logf("  aviso: vieram %d bytes; usando os 36 primeiros e drenando o resto", len(resp))
		s.drain(200 * time.Millisecond)
	}
	cal, err := parseCalibration(resp[:36])
	if err != nil {
		return cal, err
	}
	logf("Calibracao recebida (offset nao e usado pelo original; ganho = 0x1480000/delta):")
	for i, idx := range calIndices {
		nome := fmt.Sprintf("indice %d", idx)
		if i < 8 {
			nome = channelNames[i]
		}
		logf("  %-9s offset %5d  delta %5d  ganho %d (saida = bruto*328/delta)",
			nome, cal.Offsets[i], cal.Deltas[i], cal.Gains[i])
	}
	return cal, nil
}

func saveBytes(suffix string, data []byte) {
	if outDir == "" {
		logf("  aviso: sem pasta de saida, nao salvei %s", suffix)
		return
	}
	path := filepath.Join(outDir, outBase+suffix)
	if err := os.WriteFile(path, data, 0644); err != nil {
		logf("  ERRO ao salvar %s: %v", path, err)
		return
	}
	logf("  salvo: %s (%d bytes)", path, len(data))
}

func run() bool {
	logf("Calibracao + captura do Micromed USB ECG Rev 2 (aparelho versao 11) - %s",
		time.Now().Format("02/01/2006 15:04:05"))
	logf("Simulador ligado, sem paciente, WinCardio fechado.")
	logf("Sequencia: identificacao, versao, calibracao, 35 s de assentamento, captura de 15 s.")
	logf("")

	logf("Procurando o aparelho pelo GUID de interface USBXpress...")
	paths, err := enumeratePaths()
	if err != nil {
		logf("ERRO: %v", err)
		return false
	}
	logf("  total de interfaces USBXpress enumeradas: %d", len(paths))
	var chosen string
	for _, p := range paths {
		if isMicromedRev2(p) {
			chosen = p
		}
	}
	if chosen == "" {
		logf("ERRO: nenhuma das interfaces acima e o Micromed Rev 2 (VID_14E6 PID_0006).")
		logf("Confira o cabo USB do aparelho e se ele aparece no Gerenciador de Dispositivos.")
		return false
	}
	logf("Aparelho escolhido: %s", maskPath(chosen))

	d, err := openDevice(chosen)
	if err != nil {
		logf("ERRO: %v", err)
		return false
	}
	defer d.close()
	logf("Dispositivo aberto via WinUSB.")

	if err := d.describe(); err != nil {
		logf("ERRO: %v", err)
		return false
	}

	logf("Configurando o CP210x (igual a abertura do programa original)...")
	if err := d.configure(); err != nil {
		logf("ERRO: %v", err)
		return false
	}

	ch := make(chan []byte, 1024)
	stop := make(chan struct{})
	go d.reader(ch, stop)
	defer close(stop)

	s := &stream{ch: ch}

	identified := false
	for attempt := 1; attempt <= 3 && !identified; attempt++ {
		logf("Tentativa %d de 3 do handshake de identificacao...", attempt)
		identified = d.handshake(ch)
		if !identified && attempt < 3 {
			time.Sleep(200 * time.Millisecond)
		}
	}
	if !identified {
		logf("")
		logf("RESULTADO: FALHOU na identificacao. Me envie o log.")
		return false
	}

	// Sequencia do original apos o sync: 'V' versao, 'l', 'T'
	// calibracao, 'S', flush, 'O' (sem 'B'/'L': flags nascem
	// desligadas; 'L' so com a config Simulador do original).
	versao, err := d.readVersion(s)
	if err != nil {
		logf("ERRO na etapa da versao: %v", err)
		d.writeByte('P')
		return false
	}
	logf("Versao do aparelho: %q", versao)

	if err := d.send(s, "l", 10*time.Millisecond); err != nil {
		logf("ERRO: %v", err)
		return false
	}
	cal, err := d.calibrateT(s)
	if err != nil {
		logf("ERRO na etapa da calibracao: %v", err)
		d.writeByte('P')
		logf("Me envie o log e o -cal.bin para analisar.")
		return false
	}

	logf("")
	logf("Enviando 'S' (liberar), flush e 'O' (iniciar aquisicao)...")
	if err := d.send(s, "S", 100*time.Millisecond); err != nil {
		logf("ERRO: %v", err)
		return false
	}
	if err := d.control(reqPurge()); err != nil {
		logf("  aviso: flush antes do 'O': %v", err)
	} else {
		logf("  flush (PURGE RX+TX) antes do 'O': OK")
	}
	if n := s.drain(100 * time.Millisecond); n > 0 {
		logf("  drenados %d bytes apos o flush", n)
	}
	acqStart := time.Now()
	s.watch = true
	s.lastPoll = acqStart
	s.onRecovery = func(cmd byte) {
		if err := d.writeByte(cmd); err != nil {
			logf("  recuperacao: ERRO ao enviar '%c' aos %.1f s da aquisicao: %v",
				cmd, time.Since(acqStart).Seconds(), err)
			return
		}
		logf("  recuperacao: enviado '%c' aos %.1f s da aquisicao (saturacao %s)",
			cmd, time.Since(acqStart).Seconds(),
			map[byte]string{'J': "vista", 'K': "limpa"}[cmd])
	}
	s.reset(false)
	if err := d.writeByte('O'); err != nil {
		logf("ERRO: %v", err)
		return false
	}
	logf("  enviado 'O'")

	// Assentamento: 35 s lendo e descartando, com contagem na tela.
	logf("Assentamento: lendo e descartando por 35 s...")
	settleStart := time.Now()
	var settleFrames int
	for sec := 35; sec > 0; sec-- {
		frames := s.pump(settleStart.Add(time.Duration(36-sec) * time.Second))
		settleFrames += len(frames)
		fmt.Printf("\r  assentando... %2d s restantes (%d quadros lidos)   ", sec-1, settleFrames)
		if logFile != nil && sec%5 == 0 {
			fmt.Fprintf(logFile, "  assentando... %d s restantes (%d quadros lidos)\n", sec-1, settleFrames)
		}
	}
	fmt.Println()
	logf("Assentamento pronto: %d quadros em %.1f s (%.1f quadros/s), descartados %d bytes, ressincronizacoes %d, quadros com saturacao %d",
		settleFrames, time.Since(settleStart).Seconds(),
		float64(settleFrames)/time.Since(settleStart).Seconds(),
		s.parser.discarded, s.parser.resyncs, s.satFrames)

	// Captura: 15 s gravando o bruto, mesmo fluxo (sem reiniciar).
	logf("Capturando 15 s...")
	s.reset(true)
	capStart := time.Now()
	frames := s.pump(capStart.Add(15 * time.Second))
	capElapsed := time.Since(capStart)

	// Parar como o original: 'P', espera 1000 ms, flush.
	if err := d.writeByte('P'); err != nil {
		logf("  aviso ao parar a captura: %v", err)
	}
	logf("  enviado 'P' (parar); aguardando 1000 ms e flush...")
	s.drain(1000 * time.Millisecond)
	if err := d.control(reqPurge()); err != nil {
		logf("  aviso: flush apos o 'P': %v", err)
	}

	saveBytes(".bin", s.raw)
	rate := float64(len(frames)) / capElapsed.Seconds()
	logf("Captura: %d bytes brutos, %d quadros de 22 bytes em %.2f s = %.1f quadros/s (taxa declarada do original: 600 Hz)",
		s.bytes, len(frames), capElapsed.Seconds(), rate)
	logf("  bytes descartados fora de quadro: %d; ressincronizacoes: %d",
		s.parser.discarded, s.parser.resyncs)
	logf("  recuperacao J/K na aquisicao inteira (assentamento + captura): %d 'J', %d 'K'; quadros com bit de saturacao: %d",
		s.jCount, s.kCount, s.satFrames)

	if len(frames) > 0 {
		// Bits de status: eletrodo solto e saturacao.
		for _, sb := range statusBits {
			n := 0
			for _, f := range frames {
				if f.status&sb.bit != 0 {
					n++
				}
			}
			if n > 0 {
				logf("  status %s (eletrodo): %d de %d quadros marcados", sb.name, n, len(frames))
			}
		}
		satN := 0
		for _, f := range frames {
			if f.saturated() {
				satN++
			}
		}
		logf("  status saturacao (bits 12-14): %d de %d quadros", satN, len(frames))
		// Faixa bruta e corrigida por canal.
		for ch := 0; ch < 8; ch++ {
			mn, mx := int32(1<<30), int32(-1<<30)
			cmn, cmx := int32(1<<30), int32(-1<<30)
			extremos := 0
			for _, f := range frames {
				v := int32(f.raw[ch])
				if v < mn {
					mn = v
				}
				if v > mx {
					mx = v
				}
				if f.raw[ch] == 32767 || f.raw[ch] == -32768 {
					extremos++
				}
				cv := cal.corrected(ch, f.raw[ch])
				if cv < cmn {
					cmn = cv
				}
				if cv > cmx {
					cmx = cv
				}
			}
			logf("  canal %-3s bruto min %6d max %6d (extremos %d)  corrigido min %6d max %6d pico a pico %d",
				channelNames[ch], mn, mx, extremos, cmn, cmx, cmx-cmn)
		}
	}

	logf("")
	logf("RESULTADO: SUCESSO - calibracao recebida e captura gravada.")
	logf("Me envie o .bin da captura, o -cal.bin e este log.")
	return true
}

func main() {
	path := openLog()
	if path != "" {
		fmt.Println("Gravando o log em: " + path)
		fmt.Println()
	} else {
		fmt.Println("Aviso: nao consegui criar o arquivo de log; o resultado fica so nesta janela.")
		fmt.Println()
	}
	ok := run()
	if logFile != nil {
		logFile.Close()
	}
	fmt.Println()
	if path != "" {
		fmt.Println("Arquivo de log gerado em: " + path)
	}
	if ok {
		fmt.Println("Envie o log, o .bin da captura e o -cal.bin para conferirmos.")
	} else {
		fmt.Println("Envie o log (e os arquivos gerados) para analisarmos a etapa que falhou.")
	}
	fmt.Println("Pressione Enter para fechar...")
	bufio.NewReader(os.Stdin).ReadString('\n')
}
