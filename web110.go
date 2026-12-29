package main

// v0.11.0 (web): HTTPS/login de verdade preparados sem inventar
// dominio nem credencial, fila de envio offline com reenvio
// automatico e auditoria de quem fez o exame e quando.

import (
	"context"
	"os"
	"strings"
	"time"
)

// Producao: ECG_PILOTO_PRODUCAO=1 desliga os usuarios de
// demonstracao. O operador cria o login real por variavel de
// ambiente (nunca no codigo): ECG_PILOTO_USUARIO e
// ECG_PILOTO_SENHA (guardada so com hash salgado). HTTPS:
// ECG_PILOTO_TLS_CERT e ECG_PILOTO_TLS_KEY apontando para o
// certificado do dominio da empresa (ou --tls-cert/--tls-key).
func pilotoProducao() bool {
	return os.Getenv("ECG_PILOTO_PRODUCAO") == "1"
}

func pilotoTLSConfig(args []string) (cert, key string) {
	cert = pilotoFlagValue(args, "--tls-cert", os.Getenv("ECG_PILOTO_TLS_CERT"))
	key = pilotoFlagValue(args, "--tls-key", os.Getenv("ECG_PILOTO_TLS_KEY"))
	return cert, key
}

// aplica usuario real do ambiente; retorna erro claro em
// producao sem login configurado (nada de credencial inventada).
func (s *pilotoServer) applyRealUser() error {
	user := strings.TrimSpace(os.Getenv("ECG_PILOTO_USUARIO"))
	pass := os.Getenv("ECG_PILOTO_SENHA")
	if user != "" && pass != "" {
		salt := pilotoRandomHex(16)
		s.users[user] = &pilotoUser{Username: user, Role: pilotoRoleClient,
			Salt: salt, Hash: pilotoHashPassword(salt, pass)}
		// em producao, demo sai
		if pilotoProducao() {
			for name := range s.users {
				if name != user {
					delete(s.users, name)
				}
			}
		}
		return nil
	}
	if pilotoProducao() {
		return errProducaoSemLogin
	}
	return nil
}

var errProducaoSemLogin = &producaoError{}

type producaoError struct{}

func (*producaoError) Error() string {
	return "modo producao (ECG_PILOTO_PRODUCAO=1) sem login real: defina ECG_PILOTO_USUARIO e ECG_PILOTO_SENHA no servidor (a senha fica so com hash). Nenhuma credencial foi inventada."
}

// ---------- fila de envio offline ----------

// proxima tentativa com espera crescente: 1, 2, 5, 10, 30 min.
func envioBackoff(tentativas int) time.Duration {
	steps := []time.Duration{time.Minute, 2 * time.Minute, 5 * time.Minute,
		10 * time.Minute, 30 * time.Minute}
	if tentativas < 1 {
		tentativas = 1
	}
	if tentativas > len(steps) {
		tentativas = len(steps)
	}
	return steps[tentativas-1]
}

// processa a fila: exames com falha de envio cuja hora chegou
// sao reenviados sozinhos (internet voltou, plataforma voltou).
func (s *pilotoServer) processarFilaEnvio(now time.Time) int {
	if s.envioURL == "" {
		return 0
	}
	s.mu.Lock()
	ids := []string{}
	for _, e := range s.exams {
		if e.EnvioStatus != pilotoEnvioFalha {
			continue
		}
		if e.ProximaTentativaEnvio != "" {
			if t, err := time.Parse(time.RFC3339, e.ProximaTentativaEnvio); err == nil && now.Before(t) {
				continue
			}
		}
		ids = append(ids, e.ID)
	}
	s.mu.Unlock()
	for _, id := range ids {
		s.enviarExamePlataforma(id)
	}
	return len(ids)
}

func (s *pilotoServer) filaEnvioWorker(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			s.processarFilaEnvio(now)
		}
	}
}
