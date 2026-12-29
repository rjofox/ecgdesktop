//go:build linux

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// autostart XDG: liga, confere e desliga sem root, na pasta do usuario
func TestPilotoAutostartXDG(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	if enabled, err := pilotoAutostartStatusPlatform(); err != nil || enabled {
		t.Fatalf("estado inicial XDG: enabled=%v err=%v", enabled, err)
	}
	if err := pilotoAutostartSetPlatform(true); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, ".config", "autostart", "ecg-piloto.desktop")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "piloto --segundo-plano") ||
		!strings.Contains(string(data), "X-GNOME-Autostart-enabled=true") {
		t.Errorf("arquivo autostart XDG inesperado:\n%s", data)
	}
	if enabled, err := pilotoAutostartStatusPlatform(); err != nil || !enabled {
		t.Fatalf("estado ligado XDG: enabled=%v err=%v", enabled, err)
	}
	if err := pilotoAutostartSetPlatform(false); err != nil {
		t.Fatal(err)
	}
	if enabled, _ := pilotoAutostartStatusPlatform(); enabled {
		t.Error("autostart XDG continuou ligado apos desligar")
	}
}
