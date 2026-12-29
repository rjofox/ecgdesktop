package main

// Iniciar junto com o computador, em segundo plano: o programa
// sobe sozinho ao ligar/logar, SEM abrir o navegador, e fica
// aguardando. Quando a pessoa abre o site e o cliente loga, o
// agente conecta no aparelho (detecta, calibra, tracado ao vivo).
// O executavel e sempre so agente em segundo plano, sem janela e
// sem abrir navegador: fechar o navegador volta a aguardar, com
// o iniciar automatico ligado ou desligado.
//
// Windows: valor na chave Run do usuario atual (HKCU, sem
// administrador). Linux: arquivo autostart XDG do usuario
// (~/.config/autostart), tambem sem root. A opcao fica no
// Suporte, sem poluir a tela principal, e so existe no modo
// unificado local (127.0.0.1).

import (
	"fmt"
	"net/http"
	"os"
	"runtime"
)

// comando que o sistema roda ao ligar: o proprio executavel, em
// segundo plano (sem abrir navegador sozinho)
func pilotoAutostartCommand(exe string) string {
	return `"` + exe + `" piloto --segundo-plano`
}

func pilotoAutostartExe() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("nao consegui descobrir onde o programa esta instalado")
	}
	return exe, nil
}

// substituiveis nos testes (sem tocar no registro/XDG de verdade)
var (
	pilotoAutostartStatusFunc = pilotoAutostartStatusPlatform
	pilotoAutostartSetFunc    = pilotoAutostartSetPlatform
)

func pilotoAutostartNomeSistema() string {
	switch runtime.GOOS {
	case "windows":
		return "Windows"
	case "linux":
		return "Linux"
	default:
		return runtime.GOOS
	}
}

// GET mostra o estado. Sempre ligado: nao ha opcao de desativar
// na interface, para nao desativarem o sistema no dia a dia.
func (s *pilotoServer) handlePilotoAutostart(w http.ResponseWriter, r *http.Request) {
	if !s.unified {
		writeJSON(w, 404, map[string]string{"error": "endereco nao encontrado"})
		return
	}
	sistema := pilotoAutostartNomeSistema()
	switch r.Method {
	case http.MethodGet:
		enabled, err := pilotoAutostartStatusFunc()
		if err != nil {
			writeJSON(w, 200, map[string]any{"enabled": false, "supported": false,
				"sistema": sistema, "detalhe": err.Error()})
			return
		}
		writeJSON(w, 200, map[string]any{"enabled": enabled, "supported": true,
			"sistema": sistema})
	default:
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
	}
}
