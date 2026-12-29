package main

import (
	"os"
	"strings"
	"testing"
)

func TestAssinaturaPreparada140(t *testing.T) {
	if appVersion != "0.14.0" {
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

func TestTreinamentoUnidades140(t *testing.T) {
	if len(treinamentoMP4) < 100000 || string(treinamentoMP4[4:8]) != "ftyp" {
		t.Fatalf("video embutido invalido: %d bytes", len(treinamentoMP4))
	}
	b, err := os.ReadFile("Treinamento-Unidades-ECG.mp4")
	if err != nil || len(b) != len(treinamentoMP4) {
		t.Fatalf("arquivo separado difere do embutido: %v", err)
	}
	r, err := os.ReadFile("ROTEIRO-TREINAMENTO-UNIDADES.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Eletrodos", "Qualidade", "Gravar", "Salvar", "sem dado de paciente"} {
		if !strings.Contains(string(r), want) {
			t.Errorf("roteiro sem %q", want)
		}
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
