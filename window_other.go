//go:build !windows

package main

// Fora do Windows (desenvolvimento/teste) nao ha janela propria:
// a tela abre no navegador como antes. O exe entregue e Windows e
// abre na janela do programa (window_windows.go).
func runAppWindow(url string) (bool, bool) { return false, true }

func notifyOldInstance() {}

func notifyPilotoError(err error) {}
