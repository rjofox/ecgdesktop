package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHTTPSVerificacaoCertLocal(t *testing.T) {
	dir := t.TempDir()
	cert, key, err := httpsVerificacaoCert(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tls.LoadX509KeyPair(cert, key); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(cert)
	block, _ := pem.Decode(data)
	parsed, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, name := range parsed.DNSNames {
		if name == "localhost" {
			found = true
		}
	}
	if !found {
		t.Error("certificado sem localhost")
	}
	if info, _ := os.Stat(key); info.Mode().Perm() != 0600 {
		t.Errorf("chave com permissao %v, quer 0600", info.Mode().Perm())
	}
	// reaproveita o mesmo certificado
	cert2, _, err := httpsVerificacaoCert(dir)
	if err != nil || cert2 != cert {
		t.Error("certificado nao reaproveitado")
	}
}

func TestHTTPSVerificacaoLoginSemDemo(t *testing.T) {
	t.Setenv("ECG_PILOTO_USUARIO", "")
	t.Setenv("ECG_PILOTO_SENHA", "")
	dir := t.TempDir()
	s := &pilotoServer{users: map[string]*pilotoUser{
		"cliente": {Username: "unidade1"},
	}}
	user, loginFile, err := s.applyHTTPSVerificacaoUser(dir)
	if err != nil {
		t.Fatal(err)
	}
	if user != httpsVerificacaoUsuario || s.users["unidade1"] != nil {
		t.Error("demo deveria sair no HTTPS de verificacao")
	}
	data, err := os.ReadFile(loginFile)
	if err != nil || !strings.Contains(string(data), "https://localhost:8443") ||
		!strings.Contains(string(data), "Avancado") {
		t.Error("arquivo de login de teste incompleto")
	}
	if info, _ := os.Stat(loginFile); info.Mode().Perm() != 0600 {
		t.Errorf("login com permissao %v, quer 0600", info.Mode().Perm())
	}
	if filepath.Dir(loginFile) != dir {
		t.Error("login fora da pasta local")
	}
}

func TestHTTPSVerificacaoServidorTLS(t *testing.T) {
	dir := t.TempDir()
	cert, key, err := httpsVerificacaoCert(dir)
	if err != nil {
		t.Fatal(err)
	}
	pair, err := tls.LoadX509KeyPair(cert, key)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewUnstartedServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			if r.TLS == nil {
				t.Error("sem TLS")
			}
			w.WriteHeader(200)
		}))
	ts.TLS = &tls.Config{Certificates: []tls.Certificate{pair}}
	ts.StartTLS()
	defer ts.Close()
	client := &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, // autoassinado local
	}}
	resp, err := client.Get(ts.URL)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("HTTPS local: %v %v", resp, err)
	}
	if appVersion != "0.19.11" {
		t.Errorf("appVersion = %q, quer 0.19.11", appVersion)
	}
}
