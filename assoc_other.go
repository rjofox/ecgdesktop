//go:build !windows

package main

import "fmt"

// Associacao de arquivo e coisa do Windows; fora dele, erro claro.
func associateEcgpack(exe string) error {
	return fmt.Errorf("a associacao de arquivos .ecgpack so funciona no Windows, onde o programa e usado.")
}
