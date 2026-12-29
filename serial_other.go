//go:build !windows && !linux

package main

import "errors"

// Fora do Windows nao ha porta COM do Dynamis: a captura direta retorna erro
// claro e a reproducao de arquivo .bin continua disponivel para teste.
type serialPort interface {
	Read(buf []byte) (int, error)
	Write(buf []byte) (int, error)
	Close() error
	Purge()
	Cancel()
	DropControlLines()
}

func openSerial(port string, baud int) (serialPort, error) {
	return openSerialOpts(port, baud, false)
}

func openSerialOpts(port string, baud int, dtrRts bool) (serialPort, error) {
	return nil, errors.New("captura direta disponivel no Windows (porta COM); neste sistema use a reproducao de arquivo .bin para testar a tela")
}
