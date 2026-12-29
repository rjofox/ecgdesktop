//go:build linux

package main

// Iniciar com o Linux: arquivo autostart XDG do usuario
// (~/.config/autostart/ecg-piloto.desktop), sem root. O comando
// roda o proprio executavel com "piloto --segundo-plano": sobe
// aguardando, sem abrir navegador.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func pilotoAutostartXDGPath() (string, error) {
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("nao consegui achar a pasta do usuario para o iniciar automatico")
		}
		config = filepath.Join(home, ".config")
	}
	return filepath.Join(config, "autostart", "ecg-piloto.desktop"), nil
}

func pilotoAutostartDesktopEntry(exe string) string {
	return "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Name=ECG Piloto (aguardando aparelho)\n" +
		"Comment=Sobe em segundo plano e conecta no aparelho quando o cliente loga no site\n" +
		"Exec=" + pilotoAutostartCommand(exe) + "\n" +
		"Terminal=false\n" +
		"X-GNOME-Autostart-enabled=true\n"
}

func pilotoAutostartStatusPlatform() (bool, error) {
	path, err := pilotoAutostartXDGPath()
	if err != nil {
		return false, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false, nil // sem arquivo: desligado
	}
	exe, err := pilotoAutostartExe()
	if err != nil {
		return false, err
	}
	conteudo := string(data)
	return strings.Contains(conteudo, exe) &&
		strings.Contains(conteudo, "--segundo-plano") &&
		!strings.Contains(conteudo, "Hidden=true"), nil
}

func pilotoAutostartSetPlatform(enabled bool) error {
	path, err := pilotoAutostartXDGPath()
	if err != nil {
		return err
	}
	if !enabled {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("nao consegui desligar o iniciar automatico: %v", err)
		}
		return nil
	}
	exe, err := pilotoAutostartExe()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("nao consegui criar a pasta de iniciar automatico: %v", err)
	}
	if err := os.WriteFile(path, []byte(pilotoAutostartDesktopEntry(exe)), 0644); err != nil {
		return fmt.Errorf("nao consegui ligar o iniciar automatico: %v", err)
	}
	return nil
}
