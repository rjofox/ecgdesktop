//go:build demo && windows

package main

// Locais do registro de prazo no Windows: dois arquivos
// (%LOCALAPPDATA% e %APPDATA%) e o registro do Windows
// (HKCU). Apagar ou alterar um deles nao zera a contagem.

import (
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

func demoStores() []demoStore {
	stores := []demoStore{}
	for _, env := range []string{"LOCALAPPDATA", "APPDATA"} {
		if base := os.Getenv(env); base != "" {
			stores = append(stores, demoFileStore{
				path: filepath.Join(base, "ECGDesktop", "cache.dat"),
			})
		}
	}
	stores = append(stores, demoRegistryStore{})
	return stores
}

func demoNotify(text string) {
	messageBox(text, windowTitle+" — demonstração", mbOK|mbIconWarning)
}

// Registro do Windows via advapi32 (sem dependencia nova).
type demoRegistryStore struct{}

var (
	demoAdvapi32DLL          = syscall.NewLazyDLL("advapi32.dll")
	demoProcRegCreateKeyExW  = demoAdvapi32DLL.NewProc("RegCreateKeyExW")
	demoProcRegQueryValueExW = demoAdvapi32DLL.NewProc("RegQueryValueExW")
	demoProcRegSetValueExW   = demoAdvapi32DLL.NewProc("RegSetValueExW")
	demoProcRegCloseKey      = demoAdvapi32DLL.NewProc("RegCloseKey")
)

const (
	demoRegKeyPath   = `Software\ECGDesktop`
	demoRegValueName = "Cache"
	demoHKCU         = uintptr(0x80000001)
	demoRegNonVol    = 0
	demoKeyAccess    = 0xF003F
	demoRegSZ        = 1
	demoErrOK        = 0
	demoErrNotFound  = 2
)

func (demoRegistryStore) openKey() (uintptr, error) {
	sub, err := syscall.UTF16PtrFromString(demoRegKeyPath)
	if err != nil {
		return 0, err
	}
	var key uintptr
	r, _, _ := demoProcRegCreateKeyExW.Call(
		demoHKCU,
		uintptr(unsafe.Pointer(sub)),
		0, 0, demoRegNonVol, demoKeyAccess, 0,
		uintptr(unsafe.Pointer(&key)), 0,
	)
	if r != demoErrOK {
		return 0, syscall.Errno(r)
	}
	return key, nil
}

func (s demoRegistryStore) load() (string, bool, error) {
	key, err := s.openKey()
	if err != nil {
		return "", false, err
	}
	defer demoProcRegCloseKey.Call(key)
	name, err := syscall.UTF16PtrFromString(demoRegValueName)
	if err != nil {
		return "", false, err
	}
	var typ uint32
	var size uint32
	r, _, _ := demoProcRegQueryValueExW.Call(key, uintptr(unsafe.Pointer(name)), 0,
		uintptr(unsafe.Pointer(&typ)), 0, uintptr(unsafe.Pointer(&size)))
	if r == demoErrNotFound {
		return "", false, nil
	}
	if r != demoErrOK {
		return "", false, syscall.Errno(r)
	}
	if typ != demoRegSZ || size == 0 || size > 8192 {
		return "", true, nil // presente mas invalido: bloqueia na leitura
	}
	buf := make([]uint16, size/2+1)
	r, _, _ = demoProcRegQueryValueExW.Call(key, uintptr(unsafe.Pointer(name)), 0,
		uintptr(unsafe.Pointer(&typ)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(unsafe.Pointer(&size)))
	if r != demoErrOK {
		return "", false, syscall.Errno(r)
	}
	return syscall.UTF16ToString(buf), true, nil
}

func (s demoRegistryStore) save(v string) error {
	key, err := s.openKey()
	if err != nil {
		return err
	}
	defer demoProcRegCloseKey.Call(key)
	name, err := syscall.UTF16PtrFromString(demoRegValueName)
	if err != nil {
		return err
	}
	data, err := syscall.UTF16FromString(v)
	if err != nil {
		return err
	}
	r, _, _ := demoProcRegSetValueExW.Call(key, uintptr(unsafe.Pointer(name)), 0, demoRegSZ,
		uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)*2))
	if r != demoErrOK {
		return syscall.Errno(r)
	}
	return nil
}
