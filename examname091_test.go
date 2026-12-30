package main

// v0.9.1: nome do arquivo do exame salvo =
// NomeDoPaciente_N_AAAA-MM-DD.ecgpack, N sequencial do dia para
// aquele paciente na pasta de exames, sem sobrescrever existente.

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestExamPackageFileName091(t *testing.T) {
	now := time.Date(2026, 12, 28, 15, 37, 0, 0, time.Local)
	cases := []struct {
		patient string
		n       int
		want    string
	}{
		{"Maria Silva", 1, "Maria-Silva_1_2026-12-28.ecgpack"},
		{"Maria Silva", 2, "Maria-Silva_2_2026-12-28.ecgpack"},
		{"João D'Ávila", 1, "João-D'Ávila_1_2026-12-28.ecgpack"},
		{`Ana: Souza/Santos?*"<|>\`, 3, "Ana-SouzaSantos_3_2026-12-28.ecgpack"},
		{"  José   Carlos  ", 1, "José-Carlos_1_2026-12-28.ecgpack"},
		{"Paciente...", 1, "Paciente_1_2026-12-28.ecgpack"},
		{"", 1, "Paciente_1_2026-12-28.ecgpack"},
		{"   ", 2, "Paciente_2_2026-12-28.ecgpack"},
		{"///", 1, "Paciente_1_2026-12-28.ecgpack"},
	}
	for _, c := range cases {
		if got := examPackageFileName(c.patient, now, c.n); got != c.want {
			t.Errorf("examPackageFileName(%q, %d) = %q, quer %q", c.patient, c.n, got, c.want)
		}
	}
	if appVersion != "0.19.11" {
		t.Errorf("appVersion = %q, quer 0.19.11", appVersion)
	}
}

func TestWriteExamPackageFileSequencial091(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 28, 15, 37, 0, 0, time.Local)

	name1, path1, err := writeExamPackageFile(dir, "Maria Silva", now, []byte("um"))
	if err != nil {
		t.Fatal(err)
	}
	if name1 != "Maria-Silva_1_2026-12-28.ecgpack" {
		t.Fatalf("primeiro = %q", name1)
	}
	name2, _, err := writeExamPackageFile(dir, "Maria Silva", now, []byte("dois"))
	if err != nil {
		t.Fatal(err)
	}
	if name2 != "Maria-Silva_2_2026-12-28.ecgpack" {
		t.Fatalf("segundo mesmo paciente/dia = %q, quer _2", name2)
	}
	// paciente diferente volta para _1
	name3, _, err := writeExamPackageFile(dir, "João Souza", now, []byte("tres"))
	if err != nil {
		t.Fatal(err)
	}
	if name3 != "João-Souza_1_2026-12-28.ecgpack" {
		t.Fatalf("paciente diferente = %q, quer _1", name3)
	}
	// outro dia volta para _1
	name4, _, err := writeExamPackageFile(dir, "Maria Silva", now.AddDate(0, 0, 1), []byte("quatro"))
	if err != nil {
		t.Fatal(err)
	}
	if name4 != "Maria-Silva_1_2026-12-29.ecgpack" {
		t.Fatalf("outro dia = %q, quer _1 com a data nova", name4)
	}
	// nunca sobrescreve: conteudo do primeiro intacto
	data, err := os.ReadFile(path1)
	if err != nil || string(data) != "um" {
		t.Fatalf("primeiro arquivo alterado: %q err=%v", data, err)
	}
	// nome vazio
	name5, _, err := writeExamPackageFile(dir, "", now, []byte("cinco"))
	if err != nil {
		t.Fatal(err)
	}
	if name5 != "Paciente_1_2026-12-28.ecgpack" {
		t.Fatalf("nome vazio = %q", name5)
	}
	if _, err := os.Stat(filepath.Join(dir, name5)); err != nil {
		t.Fatal(err)
	}
}
