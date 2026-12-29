//go:build demo

package main

// Versao de demonstracao (build com -tags demo): funciona ate o
// fim de 20/01/2027 no horario local (data fixa pedida por ele);
// a partir de 21/01/2027 nao abre mais. Depois disso o
// programa nao abre a leitura, mostra mensagem clara e fecha, sem
// apagar exames ja salvos. A versao completa nao tem este codigo
// (ver demo_off.go).
//
// Registro do prazo: primeira abertura e maior data vista, em
// JSON curto criptografado (AES-GCM) e guardado em mais de um
// local (arquivos + registro do Windows). Adulterar qualquer
// copia bloqueia; apagar uma copia nao zera a contagem (a outra
// manda e a apagada e reescrita); relogio voltado para tras alem
// da tolerancia bloqueia. Sem internet.
//
// Limite honesto: nenhum executavel local e 100% a prova de
// engenharia reversa. Isto dificulta a burla casual; o controle
// principal e o prazo.

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	demoClockTolerance = 48 * time.Hour
	demoRecordVersion  = 1
)

// fim do dia 20/01/2027 local: vencimento a partir de
// 21/01/2027 00:00 no horario do computador
func demoExpiry(now time.Time) time.Time {
	return time.Date(2027, 1, 21, 0, 0, 0, 0, now.Location())
}

type demoState int

const (
	demoOK demoState = iota
	demoExpired
	demoBlocked // registro adulterado ou relogio regredido
)

type demoRecord struct {
	First int64 `json:"a"` // primeira abertura (unix)
	Last  int64 `json:"b"` // maior data vista (unix)
	V     int   `json:"v"`
}

type demoStore interface {
	load() (string, bool, error) // conteudo, presente, erro
	save(string) error
}

type demoFileStore struct{ path string }

func (s demoFileStore) load() (string, bool, error) {
	data, err := os.ReadFile(s.path)
	if os.IsNotExist(err) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return strings.TrimSpace(string(data)), true, nil
}

func (s demoFileStore) save(v string) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0755); err != nil {
		return err
	}
	return os.WriteFile(s.path, []byte(v), 0600)
}

// chave montada de fragmentos ofuscados (nada em texto claro)
func demoKey() []byte {
	frag := [][]byte{
		{0x19, 0x3c, 0x77, 0x02, 0x5a, 0x11, 0x6e, 0x48},
		{0x63, 0x0d, 0x29, 0x7f, 0x35, 0x5c, 0x08, 0x71},
		{0x4a, 0x66, 0x1b, 0x30, 0x59, 0x04, 0x7d, 0x22},
		{0x0e, 0x51, 0x68, 0x3f, 0x17, 0x7a, 0x45, 0x2c},
	}
	var material []byte
	for _, f := range frag {
		for _, b := range f {
			material = append(material, b^0x5a)
		}
	}
	sum := sha256.Sum256(material)
	return sum[:]
}

func demoSeal(rec demoRecord) (string, error) {
	plain, err := json.Marshal(rec)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(demoKey())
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
	sealed := gcm.Seal(nonce, nonce, plain, nil)
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

func demoOpen(blob string) (demoRecord, error) {
	var rec demoRecord
	sealed, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(blob))
	if err != nil {
		return rec, err
	}
	block, err := aes.NewCipher(demoKey())
	if err != nil {
		return rec, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return rec, err
	}
	if len(sealed) <= gcm.NonceSize() {
		return rec, fmt.Errorf("registro curto")
	}
	plain, err := gcm.Open(nil, sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():], nil)
	if err != nil {
		return rec, err
	}
	dec := json.NewDecoder(bytes.NewReader(plain))
	if err := dec.Decode(&rec); err != nil {
		return rec, err
	}
	if rec.V != demoRecordVersion || rec.First <= 0 || rec.Last < rec.First {
		return rec, fmt.Errorf("registro invalido")
	}
	return rec, nil
}

// Avalia o prazo contra os registros guardados e o relogio atual.
// Devolve os dias restantes ate 20/01/2027 (1 no ultimo dia) e o
// estado. Atualiza a maior data vista e reescreve todas as copias.
func demoEvaluate(stores []demoStore, now time.Time) (int, demoState) {
	var found *demoRecord
	for _, st := range stores {
		blob, present, err := st.load()
		if err != nil {
			return 0, demoBlocked
		}
		if !present {
			continue
		}
		rec, err := demoOpen(blob)
		if err != nil {
			return 0, demoBlocked // adulterado
		}
		if found == nil {
			r := rec
			found = &r
		} else {
			// copias divergentes: vale a mais restritiva
			if rec.First < found.First {
				found.First = rec.First
			}
			if rec.Last > found.Last {
				found.Last = rec.Last
			}
		}
	}
	if found == nil {
		found = &demoRecord{First: now.Unix(), Last: now.Unix(), V: demoRecordVersion}
	}
	first := time.Unix(found.First, 0)
	last := time.Unix(found.Last, 0)
	// relogio voltado para tras alem da tolerancia
	if now.Before(last.Add(-demoClockTolerance)) || now.Before(first.Add(-demoClockTolerance)) {
		return 0, demoBlocked
	}
	if now.After(last) {
		found.Last = now.Unix()
	}
	blob, err := demoSeal(*found)
	if err != nil {
		return 0, demoBlocked
	}
	saved := 0
	for _, st := range stores {
		if err := st.save(blob); err == nil {
			saved++
		}
	}
	if saved == 0 {
		return 0, demoBlocked
	}
	_ = first
	expiry := demoExpiry(now)
	if !now.Before(expiry) {
		return 0, demoExpired
	}
	remaining := expiry.Sub(now)
	days := int((remaining + 24*time.Hour - time.Second) / (24 * time.Hour))
	if days < 1 {
		days = 1
	}
	return days, demoOK
}

var demoDaysLeft = -1

// Portao de abertura do demo: true = pode abrir. Vencido ou
// bloqueado mostra a mensagem e devolve false (o programa fecha
// sem iniciar a leitura e sem apagar exame nenhum).
func startupGate() bool {
	days, state := demoEvaluate(demoStores(), time.Now())
	switch state {
	case demoOK:
		demoDaysLeft = days
		return true
	case demoExpired:
		demoNotify("O período de demonstração terminou em 20/01/2027.\n\n" +
			"Os exames já salvos continuam na pasta de exames, sem apagar nada.\n" +
			"Para continuar usando o programa, fale com quem forneceu esta demonstração.")
		return false
	default:
		demoNotify("Não foi possível confirmar o período de demonstração neste computador " +
			"(registro alterado ou relógio do computador voltado para trás).\n\n" +
			"Confira a data e a hora do Windows e abra o programa de novo. " +
			"Os exames já salvos não foram apagados.")
		return false
	}
}

// Tela do demo com o aviso discreto de dias restantes no topo.
func serveUIHTML(base []byte) []byte {
	if demoDaysLeft < 0 {
		return base
	}
	label := "dias"
	if demoDaysLeft == 1 {
		label = "dia"
	}
	banner := fmt.Sprintf(`<div id="demoBanner" style="background:#fff3cd;color:#664d03;border-bottom:1px solid #ffecb5;`+
		`padding:7px 16px;font-size:14px;text-align:center">Versão de demonstração — restam %d %s</div>`,
		demoDaysLeft, label)
	return bytes.Replace(base, []byte("<header>"), []byte(banner+"<header>"), 1)
}
