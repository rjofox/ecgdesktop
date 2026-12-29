package main

// v0.11.1: HTTPS isolado para verificacao, sem dominio da
// empresa. Certificado autoassinado gerado neste computador
// (localhost/127.0.0.1), servidor escutando so em 127.0.0.1 e
// login de teste real (demo desligada). A senha de teste nunca
// fica no codigo/repositorio: vem do ambiente do operador ou e
// gerada localmente e gravada num arquivo so deste computador.

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const httpsVerificacaoUsuario = "teste-https"

// gera (ou reaproveita) certificado autoassinado local.
// Retorna caminhos do certificado e da chave (0600).
func httpsVerificacaoCert(dir string) (certPath, keyPath string, err error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", "", err
	}
	certPath = filepath.Join(dir, "https-verificacao-cert.pem")
	keyPath = filepath.Join(dir, "https-verificacao-chave.pem")
	if _, err := tls.LoadX509KeyPair(certPath, keyPath); err == nil {
		return certPath, keyPath, nil
	}
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return "", "", err
	}
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   "localhost",
			Organization: []string{"ECG piloto - HTTPS isolado de verificacao"},
		},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		return "", "", err
	}
	keyDER, err := x509.MarshalECPrivateKey(priv)
	if err != nil {
		return "", "", err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	if err := os.WriteFile(certPath, certPEM, 0600); err != nil {
		return "", "", err
	}
	if err := os.WriteFile(keyPath, keyPEM, 0600); err != nil {
		return "", "", err
	}
	return certPath, keyPath, nil
}

// login de teste: ambiente do operador tem prioridade; sem ele,
// gera senha aleatoria local e grava arquivo 0600 neste
// computador. Demo (cliente/cliente2) e desligada neste modo.
func (s *pilotoServer) applyHTTPSVerificacaoUser(dir string) (user, loginFile string, err error) {
	user = strings.TrimSpace(os.Getenv("ECG_PILOTO_USUARIO"))
	pass := os.Getenv("ECG_PILOTO_SENHA")
	if user == "" || pass == "" {
		user = httpsVerificacaoUsuario
		pass = pilotoRandomHex(9) // 18 caracteres hex
		loginFile = filepath.Join(dir, "login-teste-https.txt")
		texto := "ECG - HTTPS ISOLADO DE VERIFICACAO (so neste computador)\n" +
			"Endereco: https://localhost:8443\n" +
			"Usuario: " + user + "\n" +
			"Senha de teste gerada localmente: " + pass + "\n\n" +
			"O navegador vai avisar que a conexao nao e privada: e o\n" +
			"certificado autoassinado local. Confira que o endereco e\n" +
			"https://localhost:8443, clique em Avancado e depois em\n" +
			"Prosseguir/Continuar para localhost. Nao faca isso em\n" +
			"site desconhecido. Apague este arquivo depois do teste.\n"
		if err := os.WriteFile(loginFile, []byte(texto), 0600); err != nil {
			return "", "", err
		}
	}
	salt := pilotoRandomHex(16)
	s.users = map[string]*pilotoUser{
		user: {Username: user, Role: pilotoRoleClient, Salt: salt,
			Hash: pilotoHashPassword(salt, pass)},
	}
	return user, loginFile, nil
}

func httpsVerificacaoAviso(port, loginFile string) string {
	var b strings.Builder
	fmt.Fprintf(&b, " HTTPS ISOLADO DE VERIFICACAO: https://localhost:%s\n", port)
	b.WriteString(" Escuta so neste computador (127.0.0.1), sem dominio\n")
	b.WriteString(" da empresa e sem expor exame na rede.\n")
	b.WriteString(" O navegador vai avisar \"conexao nao e privada\":\n")
	b.WriteString(" e o certificado autoassinado local. Confira o\n")
	b.WriteString(" endereco https://localhost:" + port + ", clique em\n")
	b.WriteString(" Avancado e depois Prosseguir/Continuar para\n")
	b.WriteString(" localhost. Nao faca isso em site desconhecido.\n")
	if loginFile != "" {
		fmt.Fprintf(&b, " Login de teste gerado localmente em: %s\n", loginFile)
		b.WriteString(" (arquivo so deste computador; apague depois)\n")
	} else {
		b.WriteString(" Login de teste: o definido no ambiente do operador.\n")
	}
	return b.String()
}
