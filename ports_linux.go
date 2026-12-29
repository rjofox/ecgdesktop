//go:build linux

package main

// Deteccao das portas FTDI presentes no Linux, pelo sysfs:
// /sys/class/tty/ttyUSB* cujo dispositivo USB pai e VID_0403/PID_6001
// (Dynamis e WinCardio v5). O driver ftdi_sio ja vem no kernel.
// Nao ha LatencyTimer no Linux: o ftdi_sio entrega com latencia
// baixa por padrao, entao o ajuste do Windows nao se aplica.

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type ftdiPort struct {
	Port         string // /dev/ttyUSB0
	InstancePath string // caminho sysfs do dispositivo (sem serial)
	LatencyMS    int    // -1: nao se aplica no Linux
}

var linuxSysTTYDir = "/sys/class/tty"

// sobe a arvore sysfs procurando idVendor/idProduct do dispositivo USB
func linuxUSBIDs(devicePath string) (vid, pid string, ok bool) {
	dir := devicePath
	for i := 0; i < 8 && dir != "/" && dir != "."; i++ {
		v, errV := os.ReadFile(filepath.Join(dir, "idVendor"))
		p, errP := os.ReadFile(filepath.Join(dir, "idProduct"))
		if errV == nil && errP == nil {
			return strings.ToLower(strings.TrimSpace(string(v))),
				strings.ToLower(strings.TrimSpace(string(p))), true
		}
		dir = filepath.Dir(dir)
	}
	return "", "", false
}

func listFTDIPorts() ([]ftdiPort, error) {
	entries, err := os.ReadDir(linuxSysTTYDir)
	if err != nil {
		return nil, err
	}
	out := []ftdiPort{}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "ttyUSB") {
			continue
		}
		devLink := filepath.Join(linuxSysTTYDir, name, "device")
		resolved, err := filepath.EvalSymlinks(devLink)
		if err != nil {
			continue
		}
		vid, pid, ok := linuxUSBIDs(resolved)
		if !ok || vid != "0403" || pid != "6001" {
			continue
		}
		out = append(out, ftdiPort{
			Port:         "/dev/" + name,
			InstancePath: resolved,
			LatencyMS:    -1,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Port < out[j].Port })
	return out, nil
}

func writeLatencyTimer(instancePath string, ms int) error {
	return errors.New("a latencia do driver FTDI e ajuste do Windows; no Linux o driver do sistema ja entrega rapido, sem ajuste")
}

func relaunchElevatedForLatency(p ftdiPort, ms int) error {
	return errors.New("a latencia do driver FTDI e ajuste do Windows; no Linux nao precisa")
}
