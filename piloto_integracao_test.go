package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// integracao com o website da empresa: sem URL configurada nada sai;
// com URL, o exame vai em multipart com o .ecgpack e os campos do
// contrato (INTEGRACAO-PLATAFORMA.txt), sem endereco inventado
func TestPilotoIntegracaoEnvioPlataforma(t *testing.T) {
	recebido := make(chan map[string]string, 2)
	arquivo := make(chan []byte, 2)
	plataforma := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token-teste" {
			w.WriteHeader(401)
			return
		}
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			w.WriteHeader(400)
			return
		}
		campos := map[string]string{}
		for _, nome := range []string{"exame_id", "cliente", "unidade", "paciente_nome", "simulado"} {
			campos[nome] = r.FormValue(nome)
		}
		file, _, err := r.FormFile("arquivo")
		if err != nil {
			w.WriteHeader(400)
			return
		}
		defer file.Close()
		data, _ := io.ReadAll(file)
		recebido <- campos
		arquivo <- data
		w.WriteHeader(201)
	}))
	defer plataforma.Close()

	dir := t.TempDir()
	server, err := newPilotoServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	// exame gravado de teste, com arquivo .ecgpack no lugar
	if err := os.WriteFile(filepath.Join(dir, "exames", "ex1.ecgpack"),
		[]byte("conteudo-ecgpack-teste"), 0600); err != nil {
		t.Fatal(err)
	}
	server.exams["ex1"] = &pilotoExam{
		ID: "ex1", ClientUser: "unidade1", Status: pilotoStatusQueue,
		Patient:   Patient{Name: "Paciente Teste"},
		CreatedAt: "2026-12-29T09:00:00-03:00", Ecgpack: "ex1.ecgpack",
		Simulated: true,
	}

	// sem configuracao: fica aguardando integracao, nada enviado
	server.envioURL, server.envioToken = "", ""
	server.enviarExamePlataforma("ex1")
	if e := server.exams["ex1"]; e.EnvioStatus != pilotoEnvioAguardandoIntegracao {
		t.Fatalf("sem URL: envio_status=%q", e.EnvioStatus)
	}
	select {
	case <-recebido:
		t.Fatal("enviou sem URL configurada")
	default:
	}

	// com URL + token: envia e marca enviado
	server.envioURL, server.envioToken = plataforma.URL, "token-teste"
	server.enviarExamePlataforma("ex1")
	campos := <-recebido
	data := <-arquivo
	if campos["exame_id"] != "ex1" || campos["cliente"] != "unidade1" || campos["unidade"] != "unidade1" ||
		campos["paciente_nome"] != "Paciente Teste" || campos["simulado"] != "true" {
		t.Errorf("campos do envio: %v", campos)
	}
	if string(data) != "conteudo-ecgpack-teste" {
		t.Errorf("arquivo enviado: %q", data)
	}
	if e := server.exams["ex1"]; e.EnvioStatus != pilotoEnvioEnviado || e.EnviadoAt == "" {
		t.Errorf("apos enviar: %+v", e)
	}

	// plataforma recusando: falha marcada, exame guardado
	server.envioToken = "errado"
	server.enviarExamePlataforma("ex1")
	if e := server.exams["ex1"]; e.EnvioStatus != pilotoEnvioFalha ||
		!strings.Contains(e.EnvioDetalhe, "Reenviar") {
		t.Errorf("falha de envio nao marcada: %+v", e)
	}

	// contrato documentado no pacote
	contrato, err := os.ReadFile("INTEGRACAO-PLATAFORMA.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, trecho := range []string{"ECG_PILOTO_ENVIO_URL", "ECG_PILOTO_ENVIO_TOKEN",
		"multipart/form-data", ".ecgpack", "Nenhum endereco e inventado"} {
		if !strings.Contains(string(contrato), trecho) {
			t.Errorf("INTEGRACAO-PLATAFORMA.txt sem %q", trecho)
		}
	}
	if string(suporteIntegracaoTxt) != string(contrato) {
		t.Error("integracao embutida difere do arquivo do pacote")
	}
}
