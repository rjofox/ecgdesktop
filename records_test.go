package main

import (
	"archive/zip"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// Fluxo de varios registros: reproduz captura real em trechos,
// grava Registro 1/2/3, ve um deles e salva SO o escolhido no
// seletor (v0.5.6), com CPF valido no manifest; depois abre o
// salvo. Tambem: salvar dois de uma vez e CPF invalido recusados,
// excluir, descartar para novo exame, gravar sem tracado e fechar
// com registros nao salvos.
func TestVariosRegistrosPontaAPonta(t *testing.T) {
	data := loadCapture(t, "captura6-dynamis-20261228-092851.bin") // ~30 s

	dynCap.mu.Lock()
	savedState, savedReplay, savedPort := dynCap.state, dynCap.replay, dynCap.port
	dynCap.clearBufferLocked()
	dynCap.state = dynStateRunning
	dynCap.replay = true
	dynCap.port = "reproducao: captura6"
	dynCap.mu.Unlock()
	oldOut := cfg.OutputFolder
	cfg.OutputFolder = t.TempDir()
	clearPending()
	defer func() {
		cfg.OutputFolder = oldOut
		clearPending()
		dynCap.mu.Lock()
		dynCap.clearBufferLocked()
		dynCap.state, dynCap.replay, dynCap.port = savedState, savedReplay, savedPort
		dynCap.mu.Unlock()
	}()

	capture := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		handleCaptureRecord(rec, httptest.NewRequest("POST", "/api/dynamis/records/capture", strings.NewReader(`{"seconds":10}`)))
		return rec
	}

	// gravar sem tracado: erro claro, nada entra na lista
	if rec := capture(); rec.Code != 400 || !strings.Contains(rec.Body.String(), "tracado suficiente") {
		t.Fatalf("gravar registro sem buffer = %d: %s", rec.Code, rec.Body.String())
	}
	if pendingCount() != 0 {
		t.Fatalf("lista deveria estar vazia, tem %d", pendingCount())
	}

	// alimenta a captura em 3 trechos e grava um registro apos cada um
	p := &dynParser{}
	third := len(data) / 3
	ids := []int{}
	for i := 0; i < 3; i++ {
		end := (i + 1) * third
		if i == 2 {
			end = len(data)
		}
		dynCap.appendParsed(p.feed(data[i*third:end], i == 2), p)
		rec := capture()
		if rec.Code != 200 {
			t.Fatalf("gravar registro %d = %d: %s", i+1, rec.Code, rec.Body.String())
		}
		var resp struct {
			Record  map[string]any   `json:"record"`
			Records []map[string]any `json:"records"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if int(resp.Record["number"].(float64)) != i+1 {
			t.Fatalf("registro capturado inesperado: %v", resp.Record)
		}
		if len(resp.Records) != i+1 {
			t.Fatalf("lista com %d registros, esperado %d", len(resp.Records), i+1)
		}
		ids = append(ids, int(resp.Record["id"].(float64)))
	}

	// ver o tracado do Registro 2 antes de salvar
	vrec := httptest.NewRecorder()
	handleViewRecord(vrec, httptest.NewRequest("GET", "/api/dynamis/records/view?id="+itoa(ids[1]), nil))
	if vrec.Code != 200 {
		t.Fatalf("ver registro = %d: %s", vrec.Code, vrec.Body.String())
	}
	var vresp struct {
		Record ecgpackViewRecord `json:"record"`
	}
	if err := json.Unmarshal(vrec.Body.Bytes(), &vresp); err != nil {
		t.Fatal(err)
	}
	if vresp.Record.Index != 2 || len(vresp.Record.Leads) != 12 || len(vresp.Record.Leads["D2"]) == 0 {
		t.Fatalf("visualizacao do registro 2 incompleta: indice %d, derivacoes %d", vresp.Record.Index, len(vresp.Record.Leads))
	}

	// salvar dois registros de uma vez: recusado, lista mantida
	srec := httptest.NewRecorder()
	handleSaveExam(srec, httptest.NewRequest("POST", "/api/dynamis/records/save",
		strings.NewReader(`{"patient":{},"selected_ids":[`+itoa(ids[0])+`,`+itoa(ids[2])+`]}`)))
	if srec.Code != 400 || !strings.Contains(srec.Body.String(), "so um registro") || pendingCount() != 3 {
		t.Fatalf("salvar dois registros = %d pendentes %d: %s", srec.Code, pendingCount(), srec.Body.String())
	}
	// CPF invalido: recusado, lista mantida
	crec := httptest.NewRecorder()
	handleSaveExam(crec, httptest.NewRequest("POST", "/api/dynamis/records/save",
		strings.NewReader(`{"patient":{"cpf":"111.111.111-11"},"record_id":`+itoa(ids[1])+`}`)))
	if crec.Code != 400 || !strings.Contains(crec.Body.String(), "CPF") || pendingCount() != 3 {
		t.Fatalf("salvar com CPF invalido = %d pendentes %d: %s", crec.Code, pendingCount(), crec.Body.String())
	}

	// fechar o programa com registros nao salvos: 409, nao fecha
	shrec := httptest.NewRecorder()
	handleShutdown(shrec, httptest.NewRequest("POST", "/api/shutdown", strings.NewReader(`{"force":false}`)))
	if shrec.Code != 409 || !strings.Contains(shrec.Body.String(), "nao salvo") {
		t.Fatalf("shutdown com registros pendentes = %d: %s", shrec.Code, shrec.Body.String())
	}

	// salvar so o Registro 2 (escolhido no seletor), com cadastro e CPF
	body := `{"patient":{"name":"Paciente Teste Registros","cpf":"52998224725","birth_date":"1980-05-17","sex":"Feminino","note":"nota dos registros"},` +
		`"record_id":` + itoa(ids[1]) + `}`
	rec := httptest.NewRecorder()
	handleSaveExam(rec, httptest.NewRequest("POST", "/api/dynamis/records/save", strings.NewReader(body)))
	if rec.Code != 200 {
		t.Fatalf("salvar exame = %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		PackageName  string   `json:"package_name"`
		PackagePath  string   `json:"package_path"`
		DownloadURL  string   `json:"download_url"`
		RecordsSaved int      `json:"records_saved"`
		OK           string   `json:"ok"`
		Manifest     Manifest `json:"manifest"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.RecordsSaved != 1 || len(resp.Manifest.Records) != 1 || resp.DownloadURL == "" {
		t.Fatalf("resposta do salvar incompleta: %+v", resp)
	}
	if pendingCount() != 0 {
		t.Fatalf("lista nao limpou apos salvar: %d", pendingCount())
	}
	man := resp.Manifest
	if man.Patient.Name != "Paciente Teste Registros" || man.Patient.CPF != "529.982.247-25" || man.Patient.BirthDate != "17/05/1980" ||
		man.Patient.Sex != "Feminino" || man.Patient.Note != "nota dos registros" {
		t.Fatalf("paciente no manifest = %+v", man.Patient)
	}
	for i, r := range man.Records {
		if r.Index != i+1 || r.CapturedAt == "" || r.SamplingRateHz != 1200 || len(r.Leads) != 12 ||
			r.OriginalFileName == "" || r.OriginalSHA256 == "" {
			t.Fatalf("registro %d do manifest incompleto: %+v", i+1, r)
		}
	}

	// confere o pacote: 1 CSV + 1 binario, sem registro-02
	zr, err := zip.OpenReader(resp.PackagePath)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		files[f.Name] = b
	}
	zr.Close()
	if _, ok := files["signals/registro-02.csv"]; ok {
		t.Fatal("registro nao escolhido entrou no pacote (registro-02.csv)")
	}
	for i, r := range man.Records {
		csvName := "signals/registro-0" + itoa(i+1) + ".csv"
		lines := strings.Split(strings.TrimSpace(string(files[csvName])), "\n")
		if len(lines) != r.SamplesPerLead+1 || len(strings.Split(lines[0], ",")) != 13 {
			t.Fatalf("%s com %d linhas, esperado %d", csvName, len(lines), r.SamplesPerLead+1)
		}
		if got := len(files["original/"+r.OriginalFileName]); got != r.SamplesPerLead*dynPacketSize {
			t.Fatalf("binario do registro %d = %d bytes, esperado %d", i+1, got, r.SamplesPerLead*dynPacketSize)
		}
	}
	if !strings.Contains(string(files["LEIAME.txt"]), "Registros salvos: 1") || !strings.Contains(string(files["LEIAME.txt"]), "CPF: 529.982.247-25") {
		t.Fatal("LEIAME interno sem a quantidade de registros")
	}

	// abrir o exame salvo: 1 registro, paciente com CPF no topo
	pkgData, err := os.ReadFile(resp.PackagePath)
	if err != nil {
		t.Fatal(err)
	}
	view, err := parseEcgpackForView(pkgData)
	if err != nil {
		t.Fatalf("abrir exame salvo: %v", err)
	}
	if len(view.Records) != 1 || view.Patient.Name == "" || view.Patient.CPF != "529.982.247-25" || view.Patient.BirthDate == "" ||
		view.Patient.Sex == "" || view.Patient.Note == "" {
		t.Fatalf("visualizacao do salvo: %d registros, paciente %+v", len(view.Records), view.Patient)
	}
	for i, vr := range view.Records {
		if vr.Index != i+1 || len(vr.Leads) != 12 || vr.CapturedAtBR == "" {
			t.Fatalf("registro %d da visualizacao incompleto: %+v", i+1, vr.Index)
		}
	}

	// salvar sem escolher registro (havendo 1, ele e o escolhido;
	// com id inexistente, aviso claro e lista mantida)
	if rec := capture(); rec.Code != 200 {
		t.Fatalf("gravar apos salvar = %d: %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	handleSaveExam(rec, httptest.NewRequest("POST", "/api/dynamis/records/save",
		strings.NewReader(`{"patient":{},"record_id":999999}`)))
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "escolha no seletor") {
		t.Fatalf("salvar sem escolher = %d: %s", rec.Code, rec.Body.String())
	}
	if pendingCount() != 1 {
		t.Fatalf("lista deveria manter o registro apos salvar falhar: %d", pendingCount())
	}

	// excluir o registro ruim da lista
	summaries := pendingSummaries()
	drec := httptest.NewRecorder()
	handleDeleteRecord(drec, httptest.NewRequest("POST", "/api/dynamis/records/delete",
		strings.NewReader(`{"id":`+itoa(summaries[0]["id"].(int))+`}`)))
	if drec.Code != 200 || pendingCount() != 0 {
		t.Fatalf("excluir registro = %d, pendentes %d", drec.Code, pendingCount())
	}

	// descartar nao salvos para novo exame (endpoint do Novo Exame)
	if rec := capture(); rec.Code != 200 {
		t.Fatalf("gravar para descartar = %d: %s", rec.Code, rec.Body.String())
	}
	clrec := httptest.NewRecorder()
	handleClearRecords(clrec, httptest.NewRequest("POST", "/api/dynamis/records/clear", strings.NewReader(`{}`)))
	if clrec.Code != 200 || pendingCount() != 0 || !strings.Contains(clrec.Body.String(), `"discarded":1`) {
		t.Fatalf("descartar registros = %d pendentes %d: %s", clrec.Code, pendingCount(), clrec.Body.String())
	}

	// log sem dado de paciente
	dynCap.diagMu.Lock()
	logText := strings.Join(dynCap.diagLines, "\n")
	dynCap.diagMu.Unlock()
	if strings.Contains(logText, "Paciente Teste Registros") || strings.Contains(logText, "nota dos registros") || strings.Contains(logText, "529.982.247-25") {
		t.Fatal("log de diagnostico vazou dado de paciente")
	}
	if !strings.Contains(logText, "exame salvo com o registro 2 escolhido") {
		t.Fatal("log sem registro do exame salvo")
	}
	t.Logf("salvou %s so com o registro escolhido; lista limpa; abrir ok", resp.PackageName)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

// CPF opcional: valido com/sem mascara formata; invalido, repetido
// ou curto devolve vazio (a tela e o salvar recusam com aviso).
func TestFormatCPF(t *testing.T) {
	if got := formatCPF("52998224725"); got != "529.982.247-25" {
		t.Fatalf("CPF sem mascara = %q", got)
	}
	if got := formatCPF("529.982.247-25"); got != "529.982.247-25" {
		t.Fatalf("CPF com mascara = %q", got)
	}
	for _, bad := range []string{"", "111.111.111-11", "529.982.247-24", "123", "abcdefghijk"} {
		if got := formatCPF(bad); got != "" {
			t.Fatalf("CPF %q deveria ser invalido, veio %q", bad, got)
		}
	}
}
