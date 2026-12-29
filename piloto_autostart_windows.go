//go:build windows

package main

// Iniciar com o Windows: valor "ECGPiloto" na chave Run do usuario
// atual (HKCU\Software\Microsoft\Windows\CurrentVersion\Run), sem
// administrador. O comando roda o proprio executavel com
// "piloto --segundo-plano": sobe aguardando, sem abrir navegador.

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"
)

var (
	autostartRegOpenKeyEx   = assocAdvapi32.NewProc("RegOpenKeyExW")
	autostartRegQueryValue  = assocAdvapi32.NewProc("RegQueryValueExW")
	autostartRegDeleteValue = assocAdvapi32.NewProc("RegDeleteValueW")
)

const (
	pilotoAutostartRunKey = `Software\Microsoft\Windows\CurrentVersion\Run`
	pilotoAutostartValue  = "ECGPiloto"
	autostartKeyRead      = 0x20019 // KEY_READ
	autostartKeyWrite     = 0x20006 // KEY_SET_VALUE
)

func pilotoAutostartOpenKey(access uintptr) (uintptr, error) {
	sub, err := syscall.UTF16PtrFromString(pilotoAutostartRunKey)
	if err != nil {
		return 0, err
	}
	var key uintptr
	r, _, _ := autostartRegOpenKeyEx.Call(assocHKCU, uintptr(unsafe.Pointer(sub)),
		0, access, uintptr(unsafe.Pointer(&key)))
	if r != 0 {
		return 0, fmt.Errorf("o Windows nao deixou abrir a lista de programas que iniciam com ele (erro %d)", r)
	}
	return key, nil
}

func pilotoAutostartStatusPlatform() (bool, error) {
	exe, err := pilotoAutostartExe()
	if err != nil {
		return false, err
	}
	key, err := pilotoAutostartOpenKey(autostartKeyRead)
	if err != nil {
		return false, err
	}
	defer assocRegCloseKey.Call(key)
	name, _ := syscall.UTF16PtrFromString(pilotoAutostartValue)
	var tipo uint32
	var size uint32
	r, _, _ := autostartRegQueryValue.Call(key, uintptr(unsafe.Pointer(name)),
		0, uintptr(unsafe.Pointer(&tipo)), 0, uintptr(unsafe.Pointer(&size)))
	if r != 0 || size == 0 {
		return false, nil // sem valor: desligado
	}
	buf := make([]uint16, size/2+1)
	r, _, _ = autostartRegQueryValue.Call(key, uintptr(unsafe.Pointer(name)),
		0, uintptr(unsafe.Pointer(&tipo)), uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)))
	if r != 0 {
		return false, nil
	}
	valor := syscall.UTF16ToString(buf)
	// ligado so se aponta para ESTE executavel, em segundo plano
	return strings.Contains(strings.ToLower(valor), strings.ToLower(exe)) &&
		strings.Contains(valor, "--segundo-plano"), nil
}

func pilotoAutostartSetPlatform(enabled bool) error {
	if enabled {
		exe, err := pilotoAutostartExe()
		if err != nil {
			return err
		}
		return assocSetString(pilotoAutostartRunKey, pilotoAutostartValue,
			pilotoAutostartCommand(exe))
	}
	key, err := pilotoAutostartOpenKey(autostartKeyWrite)
	if err != nil {
		return err
	}
	defer assocRegCloseKey.Call(key)
	name, _ := syscall.UTF16PtrFromString(pilotoAutostartValue)
	r, _, _ := autostartRegDeleteValue.Call(key, uintptr(unsafe.Pointer(name)))
	if r != 0 && r != 2 { // 2 = ja nao existia
		return fmt.Errorf("o Windows nao deixou desligar o iniciar automatico (erro %d)", r)
	}
	return nil
}
