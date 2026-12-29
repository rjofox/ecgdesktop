//go:build demo && !windows

package main

// Fora do Windows (teste/smoke): dois arquivos, sem registro.

import (
	"fmt"
	"os"
	"path/filepath"
)

func demoStores() []demoStore {
	stores := []demoStore{}
	if base, err := os.UserCacheDir(); err == nil && base != "" {
		stores = append(stores, demoFileStore{path: filepath.Join(base, "ECGDesktop", "cache.dat")})
	}
	if base, err := os.UserConfigDir(); err == nil && base != "" {
		stores = append(stores, demoFileStore{path: filepath.Join(base, "ECGDesktop", "cache.dat")})
	}
	if len(stores) == 0 {
		stores = append(stores, demoFileStore{path: filepath.Join(os.TempDir(), "ECGDesktop", "cache.dat")})
	}
	return stores
}

func demoNotify(text string) {
	fmt.Println(text)
}
