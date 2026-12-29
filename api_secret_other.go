//go:build !windows

package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
)

// Fora do Windows: token cifrado AES-GCM com chave local 0600 ao
// lado da configuracao. Nunca em claro no config nem no log.
func apiSecretKey() ([]byte, error) {
	path := filepath.Join(filepath.Dir(configPath), ".ecgdesktop-api.key")
	if data, err := os.ReadFile(path); err == nil && len(data) == 32 {
		return data, nil
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, key, 0600); err != nil {
		return nil, err
	}
	return key, nil
}

func protectAPIToken(token string) (string, error) {
	if token == "" {
		return "", nil
	}
	key, err := apiSecretKey()
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(token), nil)
	return "aesgcm:" + base64.StdEncoding.EncodeToString(sealed), nil
}

func unprotectAPIToken(protected string) (string, error) {
	if protected == "" {
		return "", nil
	}
	raw, err := base64.StdEncoding.DecodeString(protected[len("aesgcm:"):])
	if err != nil {
		return "", err
	}
	key, err := apiSecretKey()
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", err
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
