//go:build windows

package main

import (
	"encoding/base64"
	"syscall"
	"unsafe"
)

// Windows: token guardado com DPAPI do usuario atual
// (CryptProtectData), nunca em claro no config nem no log.
type dataBlob struct {
	cbData uint32
	pbData *byte
}

var (
	crypt32                  = syscall.NewLazyDLL("crypt32.dll")
	apiKernel32              = syscall.NewLazyDLL("kernel32.dll")
	procCryptProtectData     = crypt32.NewProc("CryptProtectData")
	procCryptUnprotectData   = crypt32.NewProc("CryptUnprotectData")
	procLocalFree            = apiKernel32.NewProc("LocalFree")
)

func protectAPIToken(token string) (string, error) {
	if token == "" {
		return "", nil
	}
	in := []byte(token)
	var out dataBlob
	r, _, err := procCryptProtectData.Call(
		uintptr(unsafe.Pointer(&dataBlob{cbData: uint32(len(in)), pbData: &in[0]})),
		0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(&out)),
	)
	if r == 0 {
		return "", err
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	data := unsafe.Slice(out.pbData, int(out.cbData))
	return "dpapi:" + base64.StdEncoding.EncodeToString(append([]byte{}, data...)), nil
}

func unprotectAPIToken(protected string) (string, error) {
	if protected == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(protected[len("dpapi:"):])
	if err != nil {
		return "", err
	}
	var out dataBlob
	r, _, callErr := procCryptUnprotectData.Call(
		uintptr(unsafe.Pointer(&dataBlob{cbData: uint32(len(raw)), pbData: &raw[0]})),
		0, 0, 0, 0, 0,
		uintptr(unsafe.Pointer(&out)),
	)
	if r == 0 {
		return "", callErr
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	data := unsafe.Slice(out.pbData, int(out.cbData))
	return string(append([]byte{}, data...)), nil
}
