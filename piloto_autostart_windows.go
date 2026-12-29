//go:build windows

package main

// Iniciar com o Windows sem administrador: valor na chave Run do
// usuario atual (HKCU\...\CurrentVersion\Run), gravado/apagado so
// quando a pessoa clica no botao da pagina do sistema. O comando
// sobe em segundo plano, sem abrir navegador sozinho.

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

var (
	pilotoAdvapi32       = syscall.NewLazyDLL("advapi32.dll")
	pilotoRegOpenKeyEx   = pilotoAdvapi32.NewProc("RegOpenKeyExW")
	pilotoRegQueryValue  = pilotoAdvapi32.NewProc("RegQueryValueExW")
	pilotoRegDeleteValue = pilotoAdvapi32.NewProc("RegDeleteValueW")
)

const (
	pilotoRunKeyPath = `Software\Microsoft\Windows\CurrentVersion\Run`
	pilotoRunValue   = "ECGPiloto"
	pilotoKeyRead    = 0x20019 // KEY_READ
)

// estado atual: (ligado, suportado neste sistema)
func pilotoAutostartState() (bool, bool) {
	sub, err := syscall.UTF16PtrFromString(pilotoRunKeyPath)
	if err != nil {
		return false, true
	}
	var key uintptr
	r, _, _ := pilotoRegOpenKeyEx.Call(assocHKCU, uintptr(unsafe.Pointer(sub)),
		0, pilotoKeyRead, uintptr(unsafe.Pointer(&key)))
	if r != 0 {
		return false, true
	}
	defer assocRegCloseKey.Call(key)
	name, err := syscall.UTF16PtrFromString(pilotoRunValue)
	if err != nil {
		return false, true
	}
	var dataType uint32
	var size uint32
	r, _, _ = pilotoRegQueryValue.Call(key, uintptr(unsafe.Pointer(name)),
		0, uintptr(unsafe.Pointer(&dataType)), 0, uintptr(unsafe.Pointer(&size)))
	return r == 0 && size > 0, true
}

func pilotoSetAutostart(enabled bool) error {
	if enabled {
		exe, err := os.Executable()
		if err != nil || exe == "" {
			return fmt.Errorf("nao consegui descobrir onde o programa esta para ligar o inicio automatico.")
		}
		if err := assocSetString(pilotoRunKeyPath, pilotoRunValue, pilotoAutostartCommand(exe)); err != nil {
			return fmt.Errorf("o Windows nao deixou ligar o inicio automatico. Tente de novo.")
		}
		return nil
	}
	sub, err := syscall.UTF16PtrFromString(pilotoRunKeyPath)
	if err != nil {
		return err
	}
	var key uintptr
	r, _, _ := pilotoRegOpenKeyEx.Call(assocHKCU, uintptr(unsafe.Pointer(sub)),
		0, assocKeyAccess, uintptr(unsafe.Pointer(&key)))
	if r != 0 {
		return nil // chave nem existe: ja esta desligado
	}
	defer assocRegCloseKey.Call(key)
	name, err := syscall.UTF16PtrFromString(pilotoRunValue)
	if err != nil {
		return err
	}
	r, _, _ = pilotoRegDeleteValue.Call(key, uintptr(unsafe.Pointer(name)))
	if r != 0 && r != 2 { // 2 = valor nao existe, ja desligado
		return fmt.Errorf("o Windows nao deixou desligar o inicio automatico. Tente de novo.")
	}
	return nil
}
