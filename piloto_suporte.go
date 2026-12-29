package main

// Area de Suporte do piloto, acessivel da tela de login sem logar:
// downloads separados dos pacotes de drivers para Windows e Linux,
// servidos pelo proprio programa (sem depender de internet).
//
// Windows: coletor + instalador ja existentes. O pacote NAO contem
// binario de driver de terceiro: o coletor exporta os pacotes
// assinados ja instalados no PC onde os aparelhos funcionam e o
// instalador instala esses pacotes no PC novo.
// Linux: o driver ja vem no sistema; o pacote so traz a regra de
// permissao (udev) para instalar uma vez, com a instrucao simples.

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"net/http"
	"strconv"
)

//go:embed Coletar-Drivers-ECG.bat
var suporteColetarDriversBat []byte

//go:embed Instalar-Drivers-ECG.bat
var suporteInstalarDriversBat []byte

//go:embed LEIAME-DRIVERS.txt
var suporteLeiameDriversWindows []byte

//go:embed 99-ecg-piloto.rules
var suporteRegraUdevLinux []byte

const suporteLeiameDriversLinux = `DRIVERS DOS APARELHOS ECG NO LINUX
==================================

No Linux nao precisa instalar driver do fabricante nem programa do
aparelho: o driver ja vem no sistema.

- Dynamis e WinCardio v5 aparecem como porta serial do sistema
  (/dev/ttyUSB...), pelo driver FTDI incluido no Linux.
- WinCardio v6 e WinCardio Rev 2 sao acessados direto pelo USB,
  sem driver extra.

O unico passo e a permissao de acesso ao aparelho, uma vez so, na
instalacao do computador da unidade. Quem instala faz assim, na
pasta onde extraiu este pacote:

  sudo cp 99-ecg-piloto.rules /etc/udev/rules.d/
  sudo udevadm control --reload-rules

Depois desconecte e conecte o aparelho de novo. Pronto: no dia a
dia ninguem precisa de senha de administrador nem de root.

Este pacote nao contem binario de driver de terceiro: e so a
regra de permissao (99-ecg-piloto.rules) e esta instrucao.

Se a permissao faltar, a tela do sistema avisa com essa instrucao
em vez de fingir que nao ha aparelho.
`

type suporteArquivo struct {
	nome     string
	conteudo []byte
}

func suportePacoteWindows() []suporteArquivo {
	return []suporteArquivo{
		{"Coletar-Drivers-ECG.bat", suporteColetarDriversBat},
		{"Instalar-Drivers-ECG.bat", suporteInstalarDriversBat},
		{"LEIAME-DRIVERS.txt", suporteLeiameDriversWindows},
	}
}

func suportePacoteLinux() []suporteArquivo {
	return []suporteArquivo{
		{"99-ecg-piloto.rules", suporteRegraUdevLinux},
		{"LEIAME-DRIVERS-LINUX.txt", []byte(suporteLeiameDriversLinux)},
	}
}

// monta o ZIP do pacote na hora, so com os arquivos embutidos no
// programa: download funciona sem internet e sem pasta externa.
func suporteZip(arquivos []suporteArquivo) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, a := range arquivos {
		w, err := zw.Create(a.nome)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(a.conteudo); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (s *pilotoServer) handleSuporteDownload(nome string, arquivos []suporteArquivo) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "metodo nao permitido", http.StatusMethodNotAllowed)
			return
		}
		data, err := suporteZip(arquivos)
		if err != nil {
			http.Error(w, "nao consegui montar o pacote de drivers", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", "attachment; filename=\""+nome+"\"")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodGet {
			_, _ = w.Write(data)
		}
	}
}
