package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMelhorias120Version(t *testing.T) {
	if appVersion != "0.13.0" {
		t.Errorf("appVersion = %q, quer 0.13.0", appVersion)
	}
}

func TestBackupAutomatico(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "exame-teste_1_2026-12-29.ecgpack")
	if err := os.WriteFile(src, []byte("ecgpack-teste"), 0600); err != nil {
		t.Fatal(err)
	}
	oldCfg := cfg
	defer func() { cfg = oldCfg }()
	enabled := true
	cfg.BackupEnabled = &enabled
	cfg.BackupFolder = filepath.Join(dir, "backup")
	dst, err := copyExamToBackup(src)
	if err != nil || dst == "" {
		t.Fatalf("copyExamToBackup = %q, %v", dst, err)
	}
	if data, err := os.ReadFile(dst); err != nil || string(data) != "ecgpack-teste" {
		t.Errorf("backup ilegivel: %q %v", data, err)
	}
	// segunda copia igual nao duplica nem sobrescreve
	dst2, err := copyExamToBackup(src)
	if err != nil || dst2 != dst {
		t.Errorf("segunda copia = %q, %v; quer %q", dst2, err, dst)
	}
	disabled := false
	cfg.BackupEnabled = &disabled
	if dst, err := copyExamToBackup(src); dst != "" || err != nil {
		t.Errorf("backup desligado = %q, %v", dst, err)
	}
	// web: bytes
	cfg.BackupEnabled = &enabled
	dst3, err := backupExamBytes("abc.ecgpack", []byte("dados"))
	if err != nil || dst3 == "" {
		t.Errorf("backupExamBytes = %q, %v", dst3, err)
	}
	if _, err := backupExamBytes("abc.WXML", []byte("x")); err == nil {
		t.Error("backup de WXML devia recusar (so .ecgpack)")
	}
}

func TestQualidadeSemSinal(t *testing.T) {
	q := signalQuality()
	if q["overall"] == nil || q["message"] == nil {
		t.Errorf("qualidade sem overall/message: %v", q)
	}
	leads, ok := q["leads"].([]leadQuality)
	if !ok || len(leads) != 12 {
		t.Errorf("qualidade leads = %v", q["leads"])
	}
}

func TestManualEVídeoEmbutidos(t *testing.T) {
	if !strings.Contains(string(manualEnfermeiroHTML), "Manual") &&
		!strings.Contains(string(manualEnfermeiroHTML), "manual") {
		t.Error("manual sem texto")
	}
	if len(treinamentoMP4) < 10000 || string(treinamentoMP4[4:8]) != "ftyp" {
		t.Errorf("treinamento.mp4 invalido: %d bytes", len(treinamentoMP4))
	}
	rec := httptest.NewRecorder()
	handleManual(rec, httptest.NewRequest("GET", "/manual", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "eletrodo") {
		t.Errorf("GET /manual = %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	handleTreinamento(rec, httptest.NewRequest("GET", "/treinamento.mp4", nil))
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "video/mp4" {
		t.Errorf("GET /treinamento.mp4 = %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
}

func TestTelas120(t *testing.T) {
	for _, file := range []string{"ui.html", "piloto.html"} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			"Qualidade do sinal", "signalQuality", "Modo apresentação",
			"Vídeo de treinamento", "trainingVideo", "/treinamento.mp4",
			"/manual", "togglePresentation", "Ctrl+G",
		} {
			if !strings.Contains(string(b), want) {
				t.Errorf("%s sem %q", file, want)
			}
		}
		if strings.Contains(string(b), "Formato do exame") {
			t.Errorf("%s voltou com aba de formato (WXML/FWC suspensos)", file)
		}
	}
	web, _ := os.ReadFile("piloto.html")
	for _, want := range []string{"cfg_backup_enabled", "backup_enabled", "desabilitar"} {
		if !strings.Contains(string(web), want) {
			t.Errorf("piloto.html sem %q (backup desabilitavel na Configuracao)", want)
		}
	}
	ui, _ := os.ReadFile("ui.html")
	for _, want := range []string{"backup_enabled", "backup_folder", "Backup automático"} {
		if !strings.Contains(string(ui), want) {
			t.Errorf("ui.html sem %q", want)
		}
	}
	if _, err := os.Stat("Assinar-ECG-Desktop.bat"); err != nil {
		t.Errorf("script de assinatura ausente: %v", err)
	}
}
