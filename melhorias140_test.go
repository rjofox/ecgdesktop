package main

import (
	"os"
	"strings"
	"testing"
)

func TestAssinaturaPreparada140(t *testing.T) {
	if appVersion != "0.19.11" {
		t.Fatalf("appVersion=%s", appVersion)
	}
	for _, f := range []string{
		"GUIA-ASSINATURA.txt", "Assinar-Tudo-ECG.bat",
		"Verificar-Assinatura-ECG.bat", "Gerar-Certificado-TESTE-ECG.bat",
		"gerar-certificado-teste-ecg.sh", "docs/09-assinatura-e-treinamento.md",
	} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		s := string(b)
		if strings.Contains(f, "TESTE") || strings.Contains(f, "teste") ||
			strings.Contains(f, "GUIA") || strings.Contains(f, "09-") {
			if !strings.Contains(s, "TESTE") && !strings.Contains(s, "teste") {
				t.Errorf("%s sem marca de teste", f)
			}
		}
	}
	guia, _ := os.ReadFile("GUIA-ASSINATURA.txt")
	for _, want := range []string{"OV", "EV", "ICP-Brasil", "NAO VALIDO PARA PRODUCAO"} {
		if !strings.Contains(string(guia), want) {
			t.Errorf("guia sem %q", want)
		}
	}
}

func TestSemVideoTreinamento150(t *testing.T) {
	for _, f := range []string{"ui.html", "piloto.html", "main.go", "piloto.go", "melhorias120.go", "montar-pacotes-piloto.sh"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{"trainingVideo", "trainingOverlay", "openTraining", "/treinamento.mp4", "Treinamento-Unidades-ECG.mp4"} {
			if strings.Contains(string(b), bad) {
				t.Errorf("%s ainda contem %q", f, bad)
			}
		}
	}
	for _, f := range []string{"treinamento.mp4", "treinamento.mp4.b64", "Treinamento-Unidades-ECG.mp4", "ROTEIRO-TREINAMENTO-UNIDADES.txt"} {
		if _, err := os.Stat(f); !os.IsNotExist(err) {
			t.Errorf("%s deveria ter sido removido", f)
		}
	}
	if len(manualEnfermeiroHTML) == 0 {
		t.Error("manual removido junto com o video")
	}
}

func TestLoginUnidade140(t *testing.T) {
	for _, seed := range pilotoSeedUsers {
		if seed.user == "cliente" || seed.user == "cliente2" || seed.user == "enfermeiro" {
			t.Errorf("conta demo antiga %q nao pode existir", seed.user)
		}
	}
	if pilotoRoleClient != "unidade" || !perfilFazExame(pilotoRoleClient) {
		t.Error("perfil que faz exame deve ser a unidade")
	}
	html, err := os.ReadFile("piloto.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Nome da unidade", "Senha da unidade", "nome da unidade"} {
		if !strings.Contains(string(html), want) {
			t.Errorf("tela de login sem %q", want)
		}
	}
}
