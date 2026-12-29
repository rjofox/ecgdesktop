// Calibracao + captura do Micromed v6 (WinCardio 6) via WinUSB.
// Segue a sequencia do programa original: handshake 'I', calibracao
// completa (S,Z,B / A,C / U, coletas de 512 quadros, F/G no fim),
// assentamento de 35 s e captura de 15 s com 'O'/'P'.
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
	outBase = "captura-wincardio-v6-" + time.Now().Format("20060102-150405")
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
		logf("Descritor do dispositivo: VID=%04x PID=%04x (esperado 14e6/0004), USB %x.%02x, revisao %x.%02x, classe %02x/%02x/%02x, pacote EP0 %d",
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
		{reqSetBaudRate(230400), 0},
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

// handshake: 'P' por seguranca, depois 'I' a cada 50 ms esperando
// mais de 19 bytes 'I' seguidos, timeout de 1500 ms (igual ao original).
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
					logf("  sucesso: %d bytes 'I' seguidos (enviados %d 'I', recebidos %d bytes no total)",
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
	logf("  timeout de 1500 ms: enviados %d 'I', recebidos %d bytes, maior sequencia de 'I' = %d",
		sent, counter.total, counter.max)
	if len(received) > 0 {
		logf("  recebido: [%s] %q", hexDump(received), textDump(received))
	} else {
		logf("  nada foi recebido do aparelho")
	}
	return false
}

// stream consome o canal do reader e entrega bytes com estatisticas.
type stream struct {
	ch     <-chan []byte
	parser frameParser
	raw    []byte // bytes brutos da fase atual (se record ligado)
	record bool
	bytes  int64

	// recuperacao J/K durante assentamento e captura (nao na
	// calibracao): watch liga a vigilancia de saturacao quadro a
	// quadro; onRecovery envia/loga o comando. Sobrevive ao reset
	// entre assentamento e captura, pois e o mesmo fluxo 'O'.
	watch       bool
	recovery    saturationRecovery
	onRecovery  func(cmd byte)
	framesTotal int64 // quadros desde o 'O' da aquisicao
	jCount      int
	kCount      int
}

func (s *stream) reset(record bool) {
	s.parser = frameParser{}
	s.raw = s.raw[:0]
	s.record = record
	s.bytes = 0
}

// pump le do canal ate o prazo ou ate juntar wantFrames quadros
// (wantFrames <= 0 = so pelo prazo). Devolve os quadros da fase.
func (s *stream) pump(deadline time.Time, wantFrames int) []frame {
	var frames []frame
	for {
		if wantFrames > 0 && len(frames) >= wantFrames {
			return frames
		}
		remain := time.Until(deadline)
		if remain <= 0 {
			return frames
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
					s.framesTotal++
					if cmd, ok := s.recovery.observe(f); ok {
						if cmd == 'J' {
							s.jCount++
						} else {
							s.kCount++
						}
						if s.onRecovery != nil {
							s.onRecovery(cmd)
						}
					}
				}
			}
			frames = append(frames, novos...)
		case <-time.After(remain):
			return frames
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
			// durante a espera, drena o que chegar (quadros velhos)
			n := s.drain(wait)
			if n > 0 {
				logf("    drenados %d bytes durante a espera", n)
			}
		}
	}
	return nil
}

// syncCal sincroniza como o original dentro da calibracao: envia 'I'
// repetidamente ate receber um byte 'I' (timeout de 1000 ms).
func (d *device) syncCal(s *stream) bool {
	if err := d.control(reqPurge()); err != nil {
		logf("  aviso: %v", err)
	}
	s.drain(100 * time.Millisecond)
	deadline := time.Now().Add(1000 * time.Millisecond)
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	if err := d.writeByte('I'); err != nil {
		logf("  %v", err)
		return false
	}
	sent := 1
	for time.Now().Before(deadline) {
		select {
		case b := <-s.ch:
			for _, c := range b {
				if c == 'I' {
					logf("  sincronizado (enviados %d 'I')", sent)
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
	logf("  ERRO: sincronizacao da calibracao sem resposta em 1000 ms (enviados %d 'I')", sent)
	return false
}

// collect envia 'O' (modo coleta), junta 512 quadros e para com 'P'.
func (d *device) collect(s *stream, fase string) ([]frame, error) {
	s.reset(true)
	start := time.Now()
	if err := d.writeByte('O'); err != nil {
		return nil, err
	}
	logf("  enviado 'O' (iniciar coleta da %s)", fase)
	frames := s.pump(start.Add(3000*time.Millisecond), 512)
	elapsed := time.Since(start)
	if err := d.writeByte('P'); err != nil {
		logf("  aviso ao parar a coleta: %v", err)
	}
	s.drain(150 * time.Millisecond)
	logf("  %s: %d quadros em %.2f s, %d bytes brutos, descartados %d, ressincronizacoes %d",
		fase, len(frames), elapsed.Seconds(), s.bytes, s.parser.discarded, s.parser.resyncs)
	if len(frames) < 512 {
		return frames, fmt.Errorf("coleta da %s incompleta: %d de 512 quadros", fase, len(frames))
	}
	return frames[:512], nil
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

// calibrate roda a calibracao completa fiel ao original.
// Devolve o resultado e se foi aprovada.
func (d *device) calibrate(s *stream) (calResult, bool) {
	var fases [3][]frame
	// Fase 1: sincroniza, S, Z, B (esperas de 500 ms), coleta 512
	logf("Calibracao fase 1 de 3 (S, Z, B)...")
	if !d.syncCal(s) {
		return calResult{}, false
	}
	if err := d.send(s, "SZB", 500*time.Millisecond); err != nil {
		logf("ERRO: %v", err)
		return calResult{}, false
	}
	frames, err := d.collect(s, "fase 1")
	saveBytes("-cal1.bin", s.raw)
	if err != nil {
		logf("ERRO: %v", err)
		return calResult{}, false
	}
	fases[0] = frames

	// Fase 2: sincroniza, A (500 ms), C (1000 ms), coleta 512
	logf("Calibracao fase 2 de 3 (A, C)...")
	if !d.syncCal(s) {
		return calResult{}, false
	}
	if err := d.send(s, "A", 500*time.Millisecond); err != nil {
		logf("ERRO: %v", err)
		return calResult{}, false
	}
	if err := d.send(s, "C", 1000*time.Millisecond); err != nil {
		logf("ERRO: %v", err)
		return calResult{}, false
	}
	frames, err = d.collect(s, "fase 2")
	saveBytes("-cal2.bin", s.raw)
	if err != nil {
		logf("ERRO: %v", err)
		return calResult{}, false
	}
	fases[1] = frames

	// Fase 3: sincroniza, U (1000 ms), coleta 512
	logf("Calibracao fase 3 de 3 (U)...")
	if !d.syncCal(s) {
		return calResult{}, false
	}
	if err := d.send(s, "U", 1000*time.Millisecond); err != nil {
		logf("ERRO: %v", err)
		return calResult{}, false
	}
	frames, err = d.collect(s, "fase 3")
	saveBytes("-cal3.bin", s.raw)
	if err != nil {
		logf("ERRO: %v", err)
		return calResult{}, false
	}
	fases[2] = frames

	// Fim: S, B (espera 500 ms), A; depois F (reprovou) ou G (aprovou)
	if err := d.send(s, "SB", 500*time.Millisecond); err != nil {
		logf("ERRO: %v", err)
		return calResult{}, false
	}
	if err := d.send(s, "A", 0); err != nil {
		logf("ERRO: %v", err)
		return calResult{}, false
	}

	res, err := computeCalibration(fases[0], fases[1], fases[2])
	if err != nil {
		logf("ERRO: %v", err)
		return res, false
	}
	logf("Resultado da calibracao (criterio do original: delta 100-400, offset <= 200, soma fase2 <= 51200):")
	for _, ch := range usedChannels {
		logf("  canal %-5s offset %5d  delta %4d contagens/mV  medias fase1 %7.1f fase2 %7.1f fase3 %7.1f",
			channelNames[ch], res.Offsets[ch], res.Deltas[ch],
			res.Mean1[ch], res.Mean2[ch], res.Mean3[ch])
	}
	if res.OK {
		logf("Calibracao APROVADA. Enviando 'G' (aprovacao, como o original).")
		if err := d.send(s, "G", 0); err != nil {
			logf("  aviso: %v", err)
		}
	} else {
		for _, r := range res.Reasons {
			logf("  reprovado: %s", r)
		}
		logf("Calibracao REPROVADA. Enviando 'F' (reprovacao, como o original).")
		if err := d.send(s, "F", 0); err != nil {
			logf("  aviso: %v", err)
		}
	}
	return res, res.OK
}

func run() bool {
	logf("Calibracao + captura do Micromed v6 (WinCardio 6) - %s",
		time.Now().Format("02/01/2006 15:04:05"))
	logf("Simulador ligado, sem paciente, WinCardio fechado.")
	logf("Sequencia: identificacao, calibracao completa, 35 s de assentamento, captura de 15 s.")
	logf("Durante assentamento e captura, saturacao dispara a recuperacao 'J'/'K' do original.")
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
		if isMicromedV6(p) {
			chosen = p
		}
	}
	if chosen == "" {
		logf("ERRO: nenhuma das interfaces acima e o Micromed v6 (VID_14E6 PID_0004).")
		logf("Confira o cabo USB do v6 e se ele aparece no Gerenciador de Dispositivos.")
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

	var cal calResult
	approved := false
	for attempt := 1; attempt <= 3 && !approved; attempt++ {
		logf("")
		logf("=== Calibracao completa, tentativa %d de 3 ===", attempt)
		cal, approved = d.calibrate(s)
		if !approved && attempt < 3 {
			logf("Tentando a calibracao de novo em 1 s...")
			d.writeByte('P')
			time.Sleep(1 * time.Second)
		}
	}
	if !approved {
		d.writeByte('P')
		logf("")
		logf("RESULTADO: calibracao nao aprovada em 3 tentativas.")
		logf("Os arquivos -cal1/-cal2/-cal3.bin e este log ajudam a analisar. Me envie todos.")
		return false
	}

	// Liberar como o original: G (ja enviado na calibracao), S,
	// flush, O. ('L' so com opcao ligada no original; nasce
	// desligada e nao vai nesta rodada.)
	logf("")
	logf("Enviando 'S' (liberar), flush e 'O' (iniciar aquisicao)...")
	if err := d.send(s, "S", 200*time.Millisecond); err != nil {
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
	// Vigilancia de saturacao J/K igual ao original, do 'O' ate o
	// fim da captura (assentamento incluido, mesmo fluxo).
	acqStart := time.Now()
	s.watch = true
	s.onRecovery = func(cmd byte) {
		if err := d.writeByte(cmd); err != nil {
			logf("  recuperacao: ERRO ao enviar '%c' aos %.1f s da aquisicao (quadro %d): %v",
				cmd, time.Since(acqStart).Seconds(), s.framesTotal, err)
			return
		}
		logf("  recuperacao: enviado '%c' aos %.1f s da aquisicao (quadro %d)",
			cmd, time.Since(acqStart).Seconds(), s.framesTotal)
	}
	s.reset(false)
	if err := d.writeByte('O'); err != nil {
		logf("ERRO: %v", err)
		return false
	}
	logf("  enviado 'O'")

	// Assentamento: 35 s lendo e descartando, com contagem na tela.
	logf("Assentamento: lendo e descartando por 35 s (igual ao v5)...")
	settleStart := time.Now()
	var settleFrames int
	for sec := 35; sec > 0; sec-- {
		frames := s.pump(settleStart.Add(time.Duration(36-sec)*time.Second), 0)
		settleFrames += len(frames)
		fmt.Printf("\r  assentando... %2d s restantes (%d quadros lidos)   ", sec-1, settleFrames)
		if logFile != nil && sec%5 == 0 {
			fmt.Fprintf(logFile, "  assentando... %d s restantes (%d quadros lidos)\n", sec-1, settleFrames)
		}
	}
	fmt.Println()
	logf("Assentamento pronto: %d quadros em %.1f s (%.1f quadros/s), descartados %d bytes, ressincronizacoes %d",
		settleFrames, time.Since(settleStart).Seconds(),
		float64(settleFrames)/time.Since(settleStart).Seconds(),
		s.parser.discarded, s.parser.resyncs)

	// Captura: 15 s gravando o bruto, mesmo fluxo (sem reiniciar).
	logf("Capturando 15 s...")
	s.reset(true)
	capStart := time.Now()
	frames := s.pump(capStart.Add(15*time.Second), 0)
	capElapsed := time.Since(capStart)
	if err := d.writeByte('P'); err != nil {
		logf("  aviso ao parar a captura: %v", err)
	}
	logf("  enviado 'P' (parar)")
	s.drain(200 * time.Millisecond)

	saveBytes(".bin", s.raw)
	rate := float64(len(frames)) / capElapsed.Seconds()
	logf("Captura: %d bytes brutos, %d quadros de 20 bytes em %.2f s = %.1f quadros/s",
		s.bytes, len(frames), capElapsed.Seconds(), rate)
	logf("  bytes descartados fora de quadro: %d; ressincronizacoes: %d; quadros com indice errado: %d",
		s.parser.discarded, s.parser.resyncs, s.parser.badIndex)

	// Saturacao por canal.
	sat := [9]int{}
	for _, f := range frames {
		for _, ch := range usedChannels {
			if f.raw[ch] == 0 || f.raw[ch] == 4095 {
				sat[ch]++
			}
		}
	}
	for _, ch := range usedChannels {
		if sat[ch] > 0 {
			logf("  canal %s: %d amostras saturadas (0 ou 4095)", channelNames[ch], sat[ch])
		}
	}
	logf("  recuperacao J/K na aquisicao inteira (assentamento + captura): %d 'J', %d 'K'",
		s.jCount, s.kCount)
	// Saturacao por segundo da captura (blocos de 600 quadros ~= 1 s,
	// todos os canais incluindo a referencia), para ver se limpa.
	if len(frames) > 0 {
		logf("  saturacao por segundo da captura (quadros com saturacao / amostras saturadas):")
		for start := 0; start < len(frames); start += 600 {
			end := start + 600
			if end > len(frames) {
				end = len(frames)
			}
			quadrosSat, amostrasSat := 0, 0
			for _, f := range frames[start:end] {
				satFrame := false
				for _, v := range f.raw {
					if v == 0 || v == 4095 {
						amostrasSat++
						satFrame = true
					}
				}
				if satFrame {
					quadrosSat++
				}
			}
			logf("    segundo %2d: %d/%d quadros, %d amostras",
				start/600+1, quadrosSat, end-start, amostrasSat)
		}
	}
	// Amplitude corrigida de DII como sanidade da escala.
	if len(frames) > 0 {
		minV, maxV := 1e9, -1e9
		for _, f := range frames {
			v := cal.corrected(1, f.centered(1))
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
		logf("  DII corrigida: minimo %.0f, maximo %.0f contagens de 5 uV (pico a pico %.0f = %.2f mV)",
			minV, maxV, maxV-minV, (maxV-minV)/200)
	}

	logf("")
	logf("RESULTADO: SUCESSO - calibracao aprovada e captura gravada.")
	logf("Me envie o .bin da captura, os -cal1/-cal2/-cal3.bin e este log.")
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
		fmt.Println("Envie o log, o .bin da captura e os -cal1/-cal2/-cal3.bin para conferirmos.")
	} else {
		fmt.Println("Envie o log (e os arquivos gerados) para analisarmos a etapa que falhou.")
	}
	fmt.Println("Pressione Enter para fechar...")
	bufio.NewReader(os.Stdin).ReadString('\n')
}
