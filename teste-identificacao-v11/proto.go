package main

import (
	"encoding/binary"
	"regexp"
	"strings"
)

// Pedidos de controle vendor do CP210x (AN571), interface 0.
// bmRequestType 0x41 = host->device, vendor, interface.
type controlRequest struct {
	RequestType byte
	Request     byte
	Value       uint16
	Index       uint16
	Data        []byte
	Desc        string
}

const reqTypeVendorOut = 0x41

func reqIfcEnable(enable bool) controlRequest {
	v := uint16(0)
	if enable {
		v = 1
	}
	return controlRequest{reqTypeVendorOut, 0x00, v, 0, nil, "IFC_ENABLE (ligar UART)"}
}

func reqSetBaudRate(baud uint32) controlRequest {
	d := make([]byte, 4)
	binary.LittleEndian.PutUint32(d, baud)
	return controlRequest{reqTypeVendorOut, 0x1E, 0, 0, d, "SET_BAUDRATE"}
}

// 8N1: byte alto = 8 bits de dados, paridade 0, stop 0 (1 bit) => 0x0800.
func reqSetLineCtl8N1() controlRequest {
	return controlRequest{reqTypeVendorOut, 0x03, 0x0800, 0, nil, "SET_LINE_CTL 8N1"}
}

// SET_MHS: bit0 DTR, bit1 RTS; byte alto = mascara do que alterar.
func reqSetMHS(dtr, rts bool) controlRequest {
	v := uint16(0x0300) // mascara DTR+RTS
	if dtr {
		v |= 0x0001
	}
	if rts {
		v |= 0x0002
	}
	return controlRequest{reqTypeVendorOut, 0x07, v, 0, nil, "SET_MHS (DTR/RTS)"}
}

// PURGE: bit0 TX, bit1 RX.
func reqPurge() controlRequest {
	return controlRequest{reqTypeVendorOut, 0x12, 0x0003, 0, nil, "PURGE RX+TX"}
}

// packSetupPacket monta os 8 bytes do WINUSB_SETUP_PACKET num uint64.
//
// CRITICO: WinUsb_ControlTransfer recebe o WINUSB_SETUP_PACKET POR VALOR
// (struct de 8 bytes, num registrador no x64), nao por ponteiro. Passar
// o endereco da struct faz o aparelho receber lixo como setup packet e
// recusar com erro 31 (ERROR_GEN_FAILURE) -- foi a falha da rodada de
// 2026-12-28 12:47, com o IFC_ENABLE. Layout little-endian:
// bmRequestType, bRequest, wValue, wIndex, wLength.
func packSetupPacket(req controlRequest) uint64 {
	return uint64(req.RequestType) |
		uint64(req.Request)<<8 |
		uint64(req.Value)<<16 |
		uint64(req.Index)<<32 |
		uint64(uint16(len(req.Data)))<<48
}

// handshakeCounter conta bytes 'i' consecutivos; sucesso com mais de 10.
// ATENCAO: no Rev 2 (PID_0006) a resposta e 'i' minusculo (0x69), nao
// 'I' como no Rev 1 -- conferido na sincronizacao do WinCardio 11
// (0x59e854: cmp ecx,0x69; sucesso com contador > 10, timeout 1500 ms).
type handshakeCounter struct {
	consecutive int
	max         int
	total       int
}

func (h *handshakeCounter) feed(b byte) bool {
	h.total++
	if b == 'i' {
		h.consecutive++
		if h.consecutive > h.max {
			h.max = h.consecutive
		}
	} else {
		h.consecutive = 0
	}
	return h.consecutive > 10
}

// detailCbSize e o cbSize de SP_DEVICE_INTERFACE_DETAIL_DATA:
// DWORD + WCHAR[1] = 6 bytes, arredondado para 8 no 64 bits pelo
// alinhamento. Valor errado faz o Windows recusar o buffer com
// ERROR_INVALID_USER_BUFFER (foi o bug da primeira rodada).
func detailCbSize(ptrSize uintptr) uint32 {
	if ptrSize >= 8 {
		return 8
	}
	return 6
}

var reVIDPID = regexp.MustCompile(`(?i)vid_([0-9a-f]{4})&pid_([0-9a-f]{4})`)

// parseVIDPID extrai VID/PID do caminho da interface
// (ex.: \\?\usb#vid_14e6&pid_0006#...#{guid}).
func parseVIDPID(path string) (vid, pid string, ok bool) {
	m := reVIDPID.FindStringSubmatch(path)
	if m == nil {
		return "", "", false
	}
	return strings.ToLower(m[1]), strings.ToLower(m[2]), true
}

func isMicromedRev2(path string) bool {
	vid, pid, ok := parseVIDPID(path)
	return ok && vid == "14e6" && pid == "0006"
}

// maskPath esconde o numero de serie no caminho do dispositivo.
func maskPath(p string) string {
	parts := strings.Split(p, "#")
	for i, s := range parts {
		if i >= 2 && len(s) > 0 && s[0] != '{' {
			parts[i] = "*"
		}
	}
	return strings.Join(parts, "#")
}
