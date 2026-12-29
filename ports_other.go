//go:build !windows && !linux

package main

import "errors"

// Fora do Windows nao ha deteccao de porta FTDI nem latencia de driver:
// a captura direta retorna erro claro e a reproducao de .bin continua
// disponivel para teste.
type ftdiPort struct {
	Port         string
	InstancePath string
	LatencyMS    int
}

func listFTDIPorts() ([]ftdiPort, error) {
	return nil, errors.New("deteccao de porta COM disponivel no Windows; neste sistema use a reproducao de arquivo .bin para testar a tela")
}

func writeLatencyTimer(instancePath string, ms int) error {
	return errors.New("latencia do driver so existe no Windows")
}

func relaunchElevatedForLatency(p ftdiPort, ms int) error {
	return errors.New("latencia do driver so existe no Windows")
}
