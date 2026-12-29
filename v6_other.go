//go:build !windows && !linux

package main

import "errors"

// Fora do Windows nao ha WinUSB: o v6 nao aparece na deteccao e a
// sessao dele retorna erro claro. A reproducao de .bin do v6
// continua disponivel para teste.
func listV6Paths() ([]string, error) {
	return nil, nil
}

func openV6Device(path string) (serialPort, error) {
	return nil, errors.New("captura direta do WinCardio v6 disponivel no Windows (USB); neste sistema use a reproducao de arquivo .bin para testar a tela")
}

func openRev2Device(path string) (serialPort, error) {
	return nil, errors.New("captura direta do WinCardio Rev 2 disponivel no Windows (USB); neste sistema use a reproducao de arquivo .bin para testar a tela")
}
