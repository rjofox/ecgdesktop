//go:build linux

package main

// Iniciar com o sistema no Linux, sem root: arquivo .desktop na
// pasta de autostart do usuario (XDG, ~/.config/autostart), que os
// ambientes graficos (GNOME, KDE, XFCE...) executam no login. Ligado,
// o programa sobe em segundo plano sem abrir navegador; para abrir a
// tela, dois cliques no programa de novo (instancia unica).

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const pilotoAutostartFile = "ecg-piloto.desktop"

func pilotoAutostartPath() (string, error) {
	cfg, err := os.UserConfigDir() // respeita XDG_CONFIG_HOME
	if err != nil || cfg == "" {
		home, herr := os.UserHomeDir()
		if herr != nil || home == "" {
			return "", fmt.Errorf("nao encontrei a pasta do usuario para o inicio automatico")
		}
		cfg = filepath.Join(home, ".config")
	}
	return filepath.Join(cfg, "autostart", pilotoAutostartFile), nil
}

// conteudo do .desktop de autostart (Exec com aspas para caminho
// com espacos; --segundo-plano nao abre navegador)
func pilotoAutostartDesktop(exe string) string {
	escaped := strings.ReplaceAll(exe, `"`, `\"`)
	return "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Name=ECG Piloto\n" +
		"Comment=Sistema de exames ECG (piloto)\n" +
		"Exec=\"" + escaped + "\" piloto --segundo-plano\n" +
		"Terminal=false\n" +
		"X-GNOME-Autostart-enabled=true\n"
}

func pilotoAutostartState() (bool, bool) {
	path, err := pilotoAutostartPath()
	if err != nil {
		return false, true
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false, true
	}
	return strings.Contains(string(data), "--segundo-plano"), true
}

func pilotoSetAutostart(enabled bool) error {
	path, err := pilotoAutostartPath()
	if err != nil {
		return err
	}
	if !enabled {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("o sistema nao deixou desligar o inicio automatico. Tente de novo.")
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("o sistema nao deixou ligar o inicio automatico. Tente de novo.")
	}
	if err := os.WriteFile(path, []byte(pilotoAutostartDesktop(exe)), 0644); err != nil {
		return fmt.Errorf("o sistema nao deixou ligar o inicio automatico. Tente de novo.")
	}
	return nil
}
