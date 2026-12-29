//go:build !windows && !linux

package main

import "fmt"

// Inicio automatico e coisa do Windows; fora dele, a pagina esconde
// o botao e qualquer pedido recebe erro claro.
func pilotoAutostartState() (bool, bool) { return false, false }

func pilotoSetAutostart(enabled bool) error {
	return fmt.Errorf("o inicio automatico com o Windows so funciona no Windows, onde o programa e usado.")
}
