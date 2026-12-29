//go:build windows

package main

// Associacao .ecgpack -> ECG Desktop no registro do usuario atual
// (HKCU\Software\Classes, sem administrador), gravada so quando a
// pessoa clica no botao da Configuracao. Inclui nome amigavel,
// icone do programa nos arquivos e o comando de abertura com o
// caminho clicado como argumento. Se o Windows ja tiver um padrao
// protegido escolhido pela pessoa, ele pode pedir confirmacao na
// primeira abertura — a tela orienta isso em portugues simples.

import (
	"fmt"
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	assocAdvapi32       = syscall.NewLazyDLL("advapi32.dll")
	assocRegCreateKeyEx = assocAdvapi32.NewProc("RegCreateKeyExW")
	assocRegSetValueEx  = assocAdvapi32.NewProc("RegSetValueExW")
	assocRegCloseKey    = assocAdvapi32.NewProc("RegCloseKey")
	assocShell32        = syscall.NewLazyDLL("shell32.dll")
	assocChangeNotify   = assocShell32.NewProc("SHChangeNotify")
)

const (
	assocHKCU      = uintptr(0x80000001)
	assocKeyAccess = 0xF003F
	assocRegSZ     = 1
	assocProgID    = "ECGDesktop.ecgpack"
)

// grava um valor texto (padrao da chave se nome == "")
func assocSetString(keyPath, name, value string) error {
	sub, err := syscall.UTF16PtrFromString(keyPath)
	if err != nil {
		return err
	}
	var key uintptr
	r, _, _ := assocRegCreateKeyEx.Call(assocHKCU, uintptr(unsafe.Pointer(sub)),
		0, 0, 0, assocKeyAccess, 0, uintptr(unsafe.Pointer(&key)), 0)
	if r != 0 {
		return fmt.Errorf("o Windows nao deixou gravar a associacao (erro %d). Tente de novo; se repetir, clique com o botao direito num .ecgpack, Abrir com, e escolha este programa.", r)
	}
	defer assocRegCloseKey.Call(key)
	var namePtr *uint16
	if name != "" {
		namePtr, err = syscall.UTF16PtrFromString(name)
		if err != nil {
			return err
		}
	}
	data, err := syscall.UTF16FromString(value)
	if err != nil {
		return err
	}
	r, _, _ = assocRegSetValueEx.Call(key, uintptr(unsafe.Pointer(namePtr)), 0,
		assocRegSZ, uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)*2))
	if r != 0 {
		return fmt.Errorf("o Windows nao deixou gravar a associacao (erro %d). Tente de novo; se repetir, clique com o botao direito num .ecgpack, Abrir com, e escolha este programa.", r)
	}
	return nil
}

func associateEcgpack(exe string) error {
	exeName := filepath.Base(exe)
	entries := []struct{ key, name, value string }{
		// extensao -> ProgID, e opcao em "Abrir com"
		{`Software\Classes\.ecgpack`, "", assocProgID},
		{`Software\Classes\.ecgpack\OpenWithProgids`, assocProgID, ""},
		// ProgID: nome, icone do programa e comando de abertura
		{`Software\Classes\` + assocProgID, "", "Exame ECG (.ecgpack)"},
		{`Software\Classes\` + assocProgID + `\DefaultIcon`, "", exe + ",0"},
		{`Software\Classes\` + assocProgID + `\shell\open\command`, "", `"` + exe + `" "%1"`},
		// aparece na lista "Abrir com" com nome amigavel
		{`Software\Classes\Applications\` + exeName, "FriendlyAppName", "ECG Desktop"},
		{`Software\Classes\Applications\` + exeName + `\shell\open\command`, "", `"` + exe + `" "%1"`},
		{`Software\Classes\Applications\` + exeName + `\SupportedTypes`, ".ecgpack", ""},
	}
	for _, e := range entries {
		if err := assocSetString(e.key, e.name, e.value); err != nil {
			return err
		}
	}
	// avisa o Explorer para atualizar icones/associacao na hora
	// SHCNE_ASSOCCHANGED = 0x08000000, SHCNF_IDLIST = 0
	assocChangeNotify.Call(0x08000000, 0, 0, 0)
	return nil
}
