package main

import (
	"encoding/json"
	"math"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// v0.9.9: botao Diagnostico com captura delimitada (iniciar /
// finalizar e gerar relatorio txt), para investigar a falha da
// recuperacao curta do Dynamis no aparelho real.

func TestDiagnosticoUI(t *testing.T) {
	if appVersion != "0.19.14" {
		t.Errorf("appVersion = %q, quer 0.19.14", appVersion)
	}
	html := string(uiHTML)
	for _, trecho := range []string{
		`id="diagOpen"`, ">Diagnóstico</span></button>", // aba na Configuracao
		`id="pane-diagnostico"`, `id="diagStart"`, "Iniciar captura de diagnóstico",
		`id="diagFinish"`, "Finalizar gravação e gerar relatório",
		"/api/diagnostico/iniciar", "/api/diagnostico/finalizar", "/api/diagnostico/status",
		"a captura continua",
	} {
		if !strings.Contains(html, trecho) {
			t.Errorf("ui.html sem %q (botao/painel Diagnostico)", trecho)
		}
	}
}

func TestSanitizarDiagnostico(t *testing.T) {
	entrada := "paciente=Nome Secreto cpf=123.456.789-09 token=abc123def456 senha: segredo " +
		"Authorization: Bearer xyz987 serial=SN123456 email pessoa@exemplo.com " +
		`caminho C:\Users\PessoaSecreta\Downloads\exame.ecgpack ` +
		"usb#vid_14e6&pid_0006#SERIALUSB123#{guid} https://site.exemplo/api?token=abc " +
		"documento 12345678901 hex 0123456789abcdef0123456789abcdef"
	saida := sanitizarDiagnostico(entrada)
	for _, vazou := range []string{
		"Nome", "Secreto", "123.456.789-09", "abc123def456", "segredo",
		"xyz987", "SN123456", "pessoa@exemplo.com", "PessoaSecreta",
		"SERIALUSB123", "site.exemplo", "12345678901",
		"0123456789abcdef0123456789abcdef",
	} {
		if strings.Contains(saida, vazou) {
			t.Errorf("sanitizarDiagnostico vazou %q em %q", vazou, saida)
		}
	}
	// linha normal de estado nao pode ser mutilada
	normal := "2026-12-29 13:05:00 aparelho=dynamis/auto estado=rodando porta=COM9 flags=0x6D saturadas=[V1] etapa_recuperacao=1"
	if sanitizarDiagnostico(normal) != normal {
		t.Errorf("linha normal alterada: %q", sanitizarDiagnostico(normal))
	}
}

func TestCapturaDiagnosticoGeraRelatorio(t *testing.T) {
	// log de diagnostico e Downloads em pasta temporaria
	oldLog := dynDiagLogPath
	dynDiagLogPath = filepath.Join(t.TempDir(), "diag.log")
	defer func() { dynDiagLogPath = oldLog }()
	downloads := t.TempDir()
	t.Setenv("ECG_DESKTOP_DOWNLOADS", downloads)

	// estado conhecido: Dynamis rodando, V1 saturada/solta
	dynCap.mu.Lock()
	oldState, oldDevice, oldPort := dynCap.state, dynCap.device, dynCap.port
	oldSelection, oldPhase := dynCap.selection, dynCap.phase
	dynCap.clearBufferLocked()
	dynCap.state, dynCap.device, dynCap.port = dynStateRunning, deviceDynamis, "COM9"
	dynCap.selection, dynCap.phase = deviceAuto, ""
	dynCap.mu.Unlock()
	defer func() {
		dynCap.mu.Lock()
		dynCap.clearBufferLocked()
		dynCap.state, dynCap.device, dynCap.port = oldState, oldDevice, oldPort
		dynCap.selection, dynCap.phase = oldSelection, oldPhase
		dynCap.looseLatched, dynCap.looseLeadNames = false, nil
		dynCap.looseConfirmed, dynCap.looseNeedsReconnect = false, false
		dynCap.recoveryStage = 0
		dynCap.mu.Unlock()
		dynCap.diagCaptureOn.Store(false)
	}()
	parsed := make([]dynParsed, 0, 2400)
	for i := 0; i < 2400; i++ {
		var s dynSample
		s.flags = 0x6D
		s.sat = 1 << 6 // V1
		s.leads[1] = int16(200 * math.Sin(2*math.Pi*float64(i)/1200))
		s.leads[6] = 2047
		parsed = append(parsed, dynParsed{sample: s})
	}
	dynCap.appendParsed(parsed, nil)
	dynCap.mu.Lock()
	dynCap.lastFlags = 0x6D
	dynCap.looseLatched = true
	dynCap.looseLeadNames = []string{"V1"}
	dynCap.looseConfirmed = true
	dynCap.recoveryStage = 1
	dynCap.shortResetEvalUntil = time.Now().Add(8 * time.Second)
	dynCap.diagLastAt = time.Time{}
	dynCap.mu.Unlock()

	// finalizar sem iniciar: erro claro
	rec := httptest.NewRecorder()
	handleDiagnosticoFinalizar(rec, httptest.NewRequest("POST", "/api/diagnostico/finalizar", nil))
	if rec.Code != 409 {
		t.Fatalf("finalizar sem captura = %d, quer 409", rec.Code)
	}

	// iniciar
	rec = httptest.NewRecorder()
	handleDiagnosticoIniciar(rec, httptest.NewRequest("POST", "/api/diagnostico/iniciar", nil))
	if rec.Code != 200 {
		t.Fatalf("iniciar = %d: %s", rec.Code, rec.Body.String())
	}
	if !dynCap.diagCaptureOn.Load() {
		t.Fatal("captura nao ligou")
	}
	// iniciar de novo: 409, sem perder a captura
	rec = httptest.NewRecorder()
	handleDiagnosticoIniciar(rec, httptest.NewRequest("POST", "/api/diagnostico/iniciar", nil))
	if rec.Code != 409 {
		t.Fatalf("iniciar de novo = %d, quer 409", rec.Code)
	}

	// eventos da recuperacao + linha de estado + tentativa de vazamento
	diagEvent("recuperacao Dynamis etapa 1/2: reset curto SEM fechar a porta (parar, 500 ms, iniciar; tentativa 1, porta COM9)")
	diagEvent("recuperacao Dynamis etapa 1/2 nao recuperou apos avaliar amostras novas (derivacoes [V1], porta COM9); liberado fallback etapa 2/2 fechar/reabrir a porta")
	diagEvent("teste de vazamento token=NAOPODEVAZAR cpf=123.456.789-09")
	dynCap.mu.Lock()
	linha := dynCap.diagLineLocked(time.Now().Add(2 * time.Second))
	dynCap.mu.Unlock()
	if linha == "" {
		t.Fatal("linha de estado vazia durante a captura")
	}
	for _, campo := range []string{"aparelho=dynamis/auto", "porta=COM9", "flags=0x6D", "saturadas=[V1]",
		"solto_confirmado=true", "etapa_recuperacao=1", "avaliando_reset_curto=true", "amostras_sessao="} {
		if !strings.Contains(linha, campo) {
			t.Errorf("linha de estado sem %q: %s", campo, linha)
		}
	}
	dynCap.diagAppend(linha)

	// status durante a captura
	rec = httptest.NewRecorder()
	handleDiagnosticoStatus(rec, httptest.NewRequest("GET", "/api/diagnostico/status", nil))
	var st map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil || st["active"] != true {
		t.Fatalf("status durante captura = %s (err %v)", rec.Body.String(), err)
	}

	// finalizar: gera txt em Downloads
	rec = httptest.NewRecorder()
	handleDiagnosticoFinalizar(rec, httptest.NewRequest("POST", "/api/diagnostico/finalizar", nil))
	if rec.Code != 200 {
		t.Fatalf("finalizar = %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	path, _ := resp["path"].(string)
	if !strings.HasPrefix(path, downloads) || !strings.HasSuffix(path, ".txt") {
		t.Fatalf("relatorio fora de Downloads ou sem .txt: %q", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	rel := string(data)
	for _, trecho := range []string{
		"Relatorio de diagnostico", "versao do programa: 0.19.14",
		"RESUMO", "etapa 1/2 (reset curto", "etapa 2/2",
		"ESTADO NO INICIO DA CAPTURA", "ESTADO NO FIM DA CAPTURA",
		"aparelho=dynamis", "porta=COM9", "flags=0x6D", "saturadas=[V1]",
		"V1   pico_a_pico=", "plausivel=", "captura de diagnostico INICIADA",
		"captura de diagnostico FINALIZADA", "Envie este arquivo txt",
	} {
		if !strings.Contains(rel, trecho) {
			t.Errorf("relatorio sem %q", trecho)
		}
	}
	for _, vazou := range []string{"NAOPODEVAZAR", "123.456.789-09"} {
		if strings.Contains(rel, vazou) {
			t.Errorf("relatorio vazou %q", vazou)
		}
	}
	if dynCap.diagCaptureOn.Load() {
		t.Error("captura continuou ligada apos finalizar")
	}

	// ultimo relatorio baixavel de novo
	rec = httptest.NewRecorder()
	handleDiagnosticoUltimo(rec, httptest.NewRequest("GET", "/api/diagnostico/ultimo.txt", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Relatorio de diagnostico") ||
		!strings.Contains(rec.Header().Get("Content-Disposition"), ".txt") {
		t.Fatalf("ultimo relatorio = %d, disposicao %q", rec.Code, rec.Header().Get("Content-Disposition"))
	}
}
