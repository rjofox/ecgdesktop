//go:build !windows && !linux

package main

import "fmt"

func pilotoAutostartStatusPlatform() (bool, error) {
	return false, fmt.Errorf("iniciar junto com o computador so esta pronto para Windows e Linux")
}

func pilotoAutostartSetPlatform(enabled bool) error {
	return fmt.Errorf("iniciar junto com o computador so esta pronto para Windows e Linux")
}
