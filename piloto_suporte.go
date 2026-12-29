package main

// Area de Suporte do piloto, acessivel da tela de login sem logar:
// como funciona a comunicacao site <-> aparelho, pacotes COMPLETOS
// (programa + drivers) separados para Windows e Linux, e tambem os
// pacotes so de drivers. Tudo servido pelo proprio programa, sem
// depender de internet.
//
// Windows: ECGPiloto.exe + LEIAME + roteiro + pasta Drivers-Windows
// (coletor + instalador ja existentes). O pacote NAO contem binario
// de driver de terceiro: o coletor exporta os pacotes assinados ja
// instalados no PC onde os aparelhos funcionam e o instalador
// instala esses pacotes no PC novo.
// Linux: ECGPiloto + LEIAME + roteiro + regra de permissao; o
// driver ja vem no sistema.
//
// O executavel de cada sistema vem de pacote-completo/ (copias
// colocadas so na montagem dos pacotes finais, ver
// montar-pacotes-piloto.sh) ou, no sistema onde o programa esta
// rodando, do proprio executavel.

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"embed"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"time"
)

//go:embed Coletar-Drivers-ECG.bat
var suporteColetarDriversBat []byte

//go:embed Instalar-Drivers-ECG.bat
var suporteInstalarDriversBat []byte

//go:embed LEIAME-DRIVERS.txt
var suporteLeiameDriversWindows []byte

//go:embed 99-ecg-piloto.rules
var suporteRegraUdevLinux []byte

//go:embed LEIAME-DRIVERS-LINUX.txt
var suporteLeiameDriversLinux []byte

//go:embed LEIAME-PILOTO.txt
var suporteLeiamePiloto []byte

//go:embed LEIAME-LINUX.txt
var suporteLeiameLinux []byte

//go:embed icone.png
var suporteIconePNG []byte

//go:embed INTEGRACAO-PLATAFORMA.txt
var suporteIntegracaoTxt []byte

// atalho discreto para a pessoa abrir o site (o executavel nao
// mostra nada nem abre navegador sozinho)
//
//go:embed Abrir-site-ECG.url
var suporteAtalhoSiteWindows []byte

//go:embed Abrir-site-ECG.desktop
var suporteAtalhoSiteLinux []byte

// atualizador: encerra so o servico antigo nosso e sobe o novo
// em segundo plano (versoes antigas sem substituicao automatica)
//
//go:embed Atualizar-Servico-ECG.bat
var suporteAtualizadorWindows []byte

//go:embed atualizar-servico-ecg.sh
var suporteAtualizadorLinux []byte

// copias do programa de cada sistema, so na montagem final
//
//go:embed all:pacote-completo
var suportePacoteCompletoFS embed.FS

type suporteArquivo struct {
	nome     string
	conteudo []byte
	modo     os.FileMode // 0 = arquivo comum
}

func suportePacoteWindows() []suporteArquivo {
	return []suporteArquivo{
		{nome: "Coletar-Drivers-ECG.bat", conteudo: suporteColetarDriversBat},
		{nome: "Instalar-Drivers-ECG.bat", conteudo: suporteInstalarDriversBat},
		{nome: "LEIAME-DRIVERS.txt", conteudo: suporteLeiameDriversWindows},
	}
}

func suportePacoteLinux() []suporteArquivo {
	return []suporteArquivo{
		{nome: "99-ecg-piloto.rules", conteudo: suporteRegraUdevLinux},
		{nome: "LEIAME-DRIVERS-LINUX.txt", conteudo: suporteLeiameDriversLinux},
	}
}

// executavel do sistema pedido: copia embutida na montagem final
// ou o proprio programa, se ele ja estiver rodando nesse sistema
func suporteBinario(sistema string) ([]byte, error) {
	arquivo := map[string]string{
		"windows": "pacote-completo/ECGPiloto.exe",
		"linux":   "pacote-completo/ECGPiloto-linux",
	}[sistema]
	// copia comprimida na montagem final (pacote menor)
	if data, err := fs.ReadFile(suportePacoteCompletoFS, arquivo+".gz"); err == nil && len(data) > 0 {
		gz, err := gzip.NewReader(bytes.NewReader(data))
		if err == nil {
			defer gz.Close()
			var buf bytes.Buffer
			if _, err := buf.ReadFrom(gz); err == nil && buf.Len() > 0 {
				return buf.Bytes(), nil
			}
		}
	}
	if data, err := fs.ReadFile(suportePacoteCompletoFS, arquivo); err == nil && len(data) > 0 {
		return data, nil
	}
	if runtime.GOOS == sistema {
		exe, err := os.Executable()
		if err != nil {
			return nil, err
		}
		return os.ReadFile(exe)
	}
	return nil, fmt.Errorf("este programa nao traz o executavel do outro sistema dentro dele: use o pacote completo entregue junto (ECG-Piloto-Windows-com-Drivers.zip ou ECG-Piloto-Linux-com-Drivers.tar.gz)")
}

func suportePacoteCompletoWindowsComExe(exe []byte) []suporteArquivo {
	return []suporteArquivo{
		{nome: "ECGPiloto.exe", conteudo: exe, modo: 0755},
		{nome: "Atualizar-Servico-ECG.bat", conteudo: suporteAtualizadorWindows},
		{nome: "Abrir site ECG.url", conteudo: suporteAtalhoSiteWindows},
		{nome: "LEIAME-PILOTO.txt", conteudo: suporteLeiamePiloto},
		{nome: "APRESENTACAO.txt", conteudo: pilotoApresentacaoTxt},
		{nome: "INTEGRACAO-PLATAFORMA.txt", conteudo: suporteIntegracaoTxt},
		{nome: "Drivers-Windows/Coletar-Drivers-ECG.bat", conteudo: suporteColetarDriversBat},
		{nome: "Drivers-Windows/Instalar-Drivers-ECG.bat", conteudo: suporteInstalarDriversBat},
		{nome: "Drivers-Windows/LEIAME-DRIVERS.txt", conteudo: suporteLeiameDriversWindows},
	}
}

func suportePacoteCompletoLinuxComExe(exe []byte) []suporteArquivo {
	raiz := "ECG-Piloto-Linux-com-Drivers/"
	return []suporteArquivo{
		{nome: raiz + "ECGPiloto", conteudo: exe, modo: 0755},
		{nome: raiz + "atualizar-servico-ecg.sh", conteudo: suporteAtualizadorLinux, modo: 0755},
		{nome: raiz + "Abrir site ECG.desktop", conteudo: suporteAtalhoSiteLinux},
		{nome: raiz + "LEIAME-LINUX.txt", conteudo: suporteLeiameLinux},
		{nome: raiz + "APRESENTACAO.txt", conteudo: pilotoApresentacaoTxt},
		{nome: raiz + "INTEGRACAO-PLATAFORMA.txt", conteudo: suporteIntegracaoTxt},
		{nome: raiz + "99-ecg-piloto.rules", conteudo: suporteRegraUdevLinux},
		{nome: raiz + "icone.png", conteudo: suporteIconePNG},
		{nome: raiz + "Drivers-Linux/99-ecg-piloto.rules", conteudo: suporteRegraUdevLinux},
		{nome: raiz + "Drivers-Linux/LEIAME-DRIVERS-LINUX.txt", conteudo: suporteLeiameDriversLinux},
	}
}

func suportePacoteCompletoWindows() ([]suporteArquivo, error) {
	exe, err := suporteBinario("windows")
	if err != nil {
		return nil, err
	}
	return suportePacoteCompletoWindowsComExe(exe), nil
}

func suportePacoteCompletoLinux() ([]suporteArquivo, error) {
	exe, err := suporteBinario("linux")
	if err != nil {
		return nil, err
	}
	return suportePacoteCompletoLinuxComExe(exe), nil
}

// monta o ZIP do pacote na hora, so com arquivos embutidos no
// programa: download funciona sem internet e sem pasta externa
func suporteZip(arquivos []suporteArquivo) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, a := range arquivos {
		hdr := &zip.FileHeader{Name: a.nome, Method: zip.Deflate}
		if a.modo != 0 {
			hdr.SetMode(a.modo)
		}
		w, err := zw.CreateHeader(hdr)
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

func suporteTarGz(arquivos []suporteArquivo) ([]byte, error) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, a := range arquivos {
		modo := int64(0644)
		if a.modo != 0 {
			modo = int64(a.modo)
		}
		hdr := &tar.Header{Name: a.nome, Mode: modo,
			Size: int64(len(a.conteudo)), ModTime: time.Unix(0, 0)}
		if err := tw.WriteHeader(hdr); err != nil {
			return nil, err
		}
		if _, err := tw.Write(a.conteudo); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (s *pilotoServer) handleSuporteDownload(nome string, arquivos []suporteArquivo) http.HandlerFunc {
	return s.handleSuportePacote(nome, "application/zip", func() ([]byte, error) {
		return suporteZip(arquivos)
	})
}

// download de pacote montado na hora (completo Windows/Linux)
func (s *pilotoServer) handleSuportePacote(nome, contentType string, montar func() ([]byte, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "metodo nao permitido", http.StatusMethodNotAllowed)
			return
		}
		data, err := montar()
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Content-Disposition", "attachment; filename=\""+nome+"\"")
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodGet {
			_, _ = w.Write(data)
		}
	}
}
