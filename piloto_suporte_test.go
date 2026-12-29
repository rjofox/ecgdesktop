package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func suporteBaixar(t *testing.T, url string) (int, http.Header, []byte) {
	t.Helper()
	resp, err := http.Get(url) // sem login, sem cookie
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, data
}

func suporteEntradas(t *testing.T, data []byte) map[string][]byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("pacote nao e ZIP valido: %v", err)
	}
	out := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		conteudo, _ := io.ReadAll(rc)
		_ = rc.Close()
		out[f.Name] = conteudo
		// nenhum binario de driver de terceiro nos pacotes
		baixo := strings.ToLower(f.Name)
		for _, proibido := range []string{".sys", ".inf", ".cat", ".dll", ".exe"} {
			if strings.HasSuffix(baixo, proibido) {
				t.Errorf("pacote contem binario de driver de terceiro: %s", f.Name)
			}
		}
	}
	return out
}

// area de Suporte na tela de login, sem logar: botao pequeno no
// canto, painel com downloads separados Windows/Linux e explicacao
// curta de quando usar cada um
func TestPilotoSuporteSemLogin(t *testing.T) {
	server, err := newPilotoServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(server.handler())
	defer ts.Close()

	code, _, pagina := suporteBaixar(t, ts.URL+"/")
	if code != 200 {
		t.Fatalf("pagina inicial sem login: %d", code)
	}
	html := string(pagina)
	for _, trecho := range []string{
		`id="btn-support"`, ">Suporte</button>",
		`id="view-support"`, "Voltar para o login",
		"Drivers para Windows", "Drivers para Linux",
		`href="/suporte/drivers-windows.zip"`,
		`href="/suporte/drivers-linux.zip"`,
		"não contém driver de terceiro",
		"driver já vem no sistema",
		"99-ecg-piloto.rules",
		// comunicacao site <-> aparelho e pacotes completos
		"Como o site conversa com o aparelho",
		"programa local",
		"link público de demonstração não acessa USB",
		"Programa + drivers para Windows",
		"Programa + drivers para Linux",
		`href="/suporte/pacote-windows.zip"`,
		`href="/suporte/pacote-linux.tar.gz"`,
		// segundo plano sempre ligado, sem janela/navegador sozinho
		"Programa em segundo plano, sempre ligado",
		"sem janela e sem abrir o navegador sozinho",
		"unicamente",
		"Não há opção de desligar/sair",
		"Perto do relógio",
		"Abrir o site",
		"Abrir site ECG",
		"Reiniciar conexão",
		// so cliente: fila/laudo na plataforma da empresa
		"aguardando laudo na plataforma",
		"INTEGRACAO-PLATAFORMA.txt",
	} {
		if !strings.Contains(html, trecho) {
			t.Errorf("pagina de suporte sem %q", trecho)
		}
	}
	// botao dentro da area de login (antes da secao do cliente)
	login := strings.Index(html, `id="view-login"`)
	suporte := strings.Index(html, `id="btn-support"`)
	cliente := strings.Index(html, `id="view-client"`)
	if !(login >= 0 && suporte > login && suporte < cliente) {
		t.Error("botao Suporte fora da area de login")
	}

	// Windows: coletor + instalador existentes, servidos pelo programa
	code, header, data := suporteBaixar(t, ts.URL+"/suporte/drivers-windows.zip")
	if code != 200 {
		t.Fatalf("download Windows sem login: %d", code)
	}
	if !strings.Contains(header.Get("Content-Type"), "application/zip") ||
		!strings.Contains(header.Get("Content-Disposition"), "Drivers-ECG-Windows.zip") {
		t.Errorf("cabecalhos do download Windows: %v", header)
	}
	entradas := suporteEntradas(t, data)
	if len(entradas) != 3 {
		t.Errorf("pacote Windows com %d arquivos, quer 3: %v", len(entradas), entradas)
	}
	for _, nome := range []string{
		"Coletar-Drivers-ECG.bat", "Instalar-Drivers-ECG.bat", "LEIAME-DRIVERS.txt"} {
		original, err := os.ReadFile(nome)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(entradas[nome], original) {
			t.Errorf("%s do pacote difere do arquivo existente", nome)
		}
	}
	for _, bat := range []string{"Coletar-Drivers-ECG.bat", "Instalar-Drivers-ECG.bat"} {
		if !bytes.Contains(entradas[bat], []byte("\r\n")) {
			t.Errorf("%s sem quebras CRLF", bat)
		}
	}

	// Linux: regra udev + instrucao simples, driver ja vem no sistema
	code, header, data = suporteBaixar(t, ts.URL+"/suporte/drivers-linux.zip")
	if code != 200 {
		t.Fatalf("download Linux sem login: %d", code)
	}
	if !strings.Contains(header.Get("Content-Disposition"), "Drivers-ECG-Linux.zip") {
		t.Errorf("cabecalhos do download Linux: %v", header)
	}
	entradas = suporteEntradas(t, data)
	if len(entradas) != 2 {
		t.Errorf("pacote Linux com %d arquivos, quer 2", len(entradas))
	}
	regraOriginal, err := os.ReadFile("99-ecg-piloto.rules")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(entradas["99-ecg-piloto.rules"], regraOriginal) {
		t.Error("regra udev do pacote difere da existente")
	}
	for _, id := range []string{`"0403"`, `"6001"`, `"14e6"`, `"0004"`, `"0006"`} {
		if !bytes.Contains(entradas["99-ecg-piloto.rules"], []byte(id)) {
			t.Errorf("regra udev sem %s", id)
		}
	}
	leiame := string(entradas["LEIAME-DRIVERS-LINUX.txt"])
	for _, trecho := range []string{
		"driver ja vem no sistema",
		"sudo cp 99-ecg-piloto.rules /etc/udev/rules.d/",
		"sudo udevadm control --reload-rules",
		"nao contem binario de driver de terceiro",
	} {
		if !strings.Contains(leiame, trecho) {
			t.Errorf("LEIAME Linux sem %q", trecho)
		}
	}

	// download nao cria sessao nem exige login; metodo errado recusa
	resp, err := http.Post(ts.URL+"/suporte/drivers-windows.zip", "text/plain", nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST no download: %d, quer 405", resp.StatusCode)
	}
}

// pacote completo: programa + drivers juntos, separados por sistema
func TestPilotoPacotesCompletos(t *testing.T) {
	win := suportePacoteCompletoWindowsComExe([]byte("exe-fake"))
	nomes := map[string]bool{}
	for _, a := range win {
		nomes[a.nome] = true
		baixo := strings.ToLower(a.nome)
		for _, proibido := range []string{".sys", ".inf", ".cat", ".dll"} {
			if strings.HasSuffix(baixo, proibido) {
				t.Errorf("pacote completo Windows com binario de driver de terceiro: %s", a.nome)
			}
		}
	}
	for _, want := range []string{"ECGPiloto.exe", "Abrir site ECG.url", "LEIAME-PILOTO.txt", "APRESENTACAO.txt",
		"Drivers-Windows/Coletar-Drivers-ECG.bat",
		"Drivers-Windows/Instalar-Drivers-ECG.bat",
		"Drivers-Windows/LEIAME-DRIVERS.txt", "INTEGRACAO-PLATAFORMA.txt"} {
		if !nomes[want] {
			t.Errorf("pacote completo Windows sem %s", want)
		}
	}
	leiame := ""
	for _, a := range win {
		if a.nome == "LEIAME-PILOTO.txt" {
			leiame = string(a.conteudo)
		}
	}
	for _, trecho := range []string{"COMO O SITE CONVERSA COM O APARELHO",
		"SEMPRE LIGADO, EM SEGUNDO PLANO",
		"ECG-Piloto-Windows-com-Drivers.zip"} {
		if !strings.Contains(leiame, trecho) {
			t.Errorf("LEIAME-PILOTO sem %q", trecho)
		}
	}

	lin := suportePacoteCompletoLinuxComExe([]byte("bin-fake"))
	nomes = map[string]bool{}
	for _, a := range lin {
		nomes[a.nome] = true
		if strings.HasSuffix(a.nome, "/ECGPiloto") && a.modo != 0755 {
			t.Error("ECGPiloto do pacote Linux sem permissao de execucao")
		}
	}
	for _, want := range []string{
		"ECG-Piloto-Linux-com-Drivers/ECGPiloto",
		"ECG-Piloto-Linux-com-Drivers/Abrir site ECG.desktop",
		"ECG-Piloto-Linux-com-Drivers/LEIAME-LINUX.txt",
		"ECG-Piloto-Linux-com-Drivers/APRESENTACAO.txt",
		"ECG-Piloto-Linux-com-Drivers/99-ecg-piloto.rules",
		"ECG-Piloto-Linux-com-Drivers/Drivers-Linux/LEIAME-DRIVERS-LINUX.txt",
		"ECG-Piloto-Linux-com-Drivers/INTEGRACAO-PLATAFORMA.txt"} {
		if !nomes[want] {
			t.Errorf("pacote completo Linux sem %s", want)
		}
	}
	data, err := suporteTarGz(lin)
	if err != nil {
		t.Fatal(err)
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	achouExe := false
	for {
		hdr, err := tr.Next()
		if err != nil {
			break
		}
		if strings.HasSuffix(hdr.Name, "/ECGPiloto") {
			achouExe = hdr.Mode == 0755
		}
	}
	if !achouExe {
		t.Error("tar.gz Linux sem ECGPiloto executavel")
	}
}
