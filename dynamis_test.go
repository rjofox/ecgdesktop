package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Capturas reais do simulador (28/12/2026), se estiverem no workspace.
func loadCapture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("../user/files/" + name)
	if err != nil {
		t.Skipf("captura de teste nao encontrada: %v", err)
	}
	return data
}

func TestDecodeCaptura4(t *testing.T) {
	data := loadCapture(t, "captura4-dynamis-20261228-085430.bin")
	p := &dynParser{}
	// alimenta em fatias irregulares, como a leitura serial em bloco
	var out []dynParsed
	for off := 0; off < len(data); {
		n := 9973
		if off+n > len(data) {
			n = len(data) - off
		}
		out = append(out, p.feed(data[off:off+n], off+n == len(data))...)
		off += n
	}
	if p.packets != 9559 {
		t.Errorf("pacotes = %d, esperado 9559", p.packets)
	}
	if p.lost != 0 {
		t.Errorf("perdidos = %d, esperado 0", p.lost)
	}
	if len(out) != 9559 {
		t.Errorf("amostras = %d, esperado 9559", len(out))
	}
	// D2 do simulador tem QRS positivo bem marcado
	maxD2 := int16(-2048)
	for _, s := range out {
		if s.sample.leads[1] > maxD2 {
			maxD2 = s.sample.leads[1]
		}
	}
	if maxD2 < 100 {
		t.Errorf("D2 maximo = %d contagens, esperado QRS positivo > 100", maxD2)
	}
	t.Logf("captura4: %d pacotes, %d perdidos, %d ressincronizacoes, D2 max %d", p.packets, p.lost, p.resyncs, maxD2)
}

func TestDecodeCaptura5Ressincroniza(t *testing.T) {
	data := loadCapture(t, "captura5-dynamis-20261228-090823.bin")
	p := &dynParser{}
	out := p.feed(data, true)
	// 30 s a 1200/s = ~36000; o bat perdeu trechos apos ~16 s, entao o
	// parser precisa ressincronizar e recuperar quase tudo
	if p.packets < 35000 {
		t.Errorf("pacotes recuperados = %d, esperado > 35000", p.packets)
	}
	if p.resyncs == 0 {
		t.Errorf("esperava ressincronizacoes na captura5")
	}
	if len(out) != int(p.packets) {
		t.Errorf("amostras %d != pacotes %d", len(out), p.packets)
	}
	t.Logf("captura5: %d pacotes, %d perdidos, %d ressincronizacoes, %d bytes descartados",
		p.packets, p.lost, p.resyncs, p.discarded)
}

// Captura6: 30 s com o V5 desconectado aos ~10 s. O aparelho nunca para de
// transmitir (36013 pacotes, sequencia sem falhas); o que muda sao as flags
// do 2o byte (2D/AD -> 6D/ED) e o canal do V5 (raw[3]) saturando em 0/4095.
// O parser tem que aceitar os pacotes com flags de eletrodo solto (antes
// rejeitava todos e a tela congelava em todas as derivacoes) e a deteccao
// tem que apontar o V5 saturado no trecho do meio, sem as outras.
func TestDecodeCaptura6DerivacaoSolta(t *testing.T) {
	data := loadCapture(t, "captura6-dynamis-20261228-092851.bin")
	p := &dynParser{}
	var out []dynParsed
	for off := 0; off < len(data); {
		n := 8191 // fatias irregulares, como a leitura serial em bloco
		if off+n > len(data) {
			n = len(data) - off
		}
		out = append(out, p.feed(data[off:off+n], off+n == len(data))...)
		off += n
	}
	if p.packets != 36013 {
		t.Errorf("pacotes = %d, esperado 36013", p.packets)
	}
	if p.lost != 0 {
		t.Errorf("perdidos = %d, esperado 0", p.lost)
	}
	if len(out) != 36013 {
		t.Fatalf("amostras = %d, esperado 36013", len(out))
	}
	// flags de eletrodo solto presentes e guardadas por pacote
	looseFlags := 0
	for _, item := range out {
		if item.sample.flags == 0x6D || item.sample.flags == 0xED {
			looseFlags++
		}
	}
	if looseFlags < 20000 {
		t.Errorf("pacotes com flags 6D/ED = %d, esperado > 20000", looseFlags)
	}
	// V5 e o indice 10; no trecho do meio (12-18 s) ele satura, e nenhuma
	// outra derivacao satura na captura inteira
	const v5 = 10
	midSat, otherSat := 0, 0
	for i, item := range out {
		if item.sample.sat&^(1<<v5) != 0 {
			otherSat++
		}
		if i >= 12*dynSampleRateHz && i < 18*dynSampleRateHz && item.sample.sat&(1<<v5) != 0 {
			midSat++
		}
	}
	if midSat < 5*dynSampleRateHz {
		t.Errorf("V5 saturado em %d amostras do trecho 12-18 s, esperado quase todas", midSat)
	}
	if otherSat != 0 {
		t.Errorf("outras derivacoes saturadas em %d amostras, esperado 0", otherSat)
	}
	// status no meio da captura aponta so o V5; no comeco, nenhuma
	c := &dynCapture{state: dynStateRunning}
	c.appendParsed(out[:15*dynSampleRateHz], p)
	if got := c.saturatedLeadsLocked(); len(got) != 1 || got[0] != "V5" {
		t.Errorf("saturadas aos 15 s = %v, esperado [V5]", got)
	}
	st := c.status()
	if st["flags_hex"] != "0x6D" {
		t.Errorf("flags_hex aos 15 s = %v, esperado 0x6D", st["flags_hex"])
	}
	if st["loose"] != true || st["flags_abnormal"] != true {
		t.Errorf("status aos 15 s: loose=%v flags_abnormal=%v, esperado true/true",
			st["loose"], st["flags_abnormal"])
	}
	c2 := &dynCapture{state: dynStateRunning}
	c2.appendParsed(out[:5*dynSampleRateHz], p)
	if got := c2.saturatedLeadsLocked(); len(got) != 0 {
		t.Errorf("saturadas aos 5 s = %v, esperado nenhuma", got)
	}
	if st2 := c2.status(); st2["loose"] != false || st2["flags_abnormal"] != false {
		t.Errorf("status aos 5 s: loose=%v flags_abnormal=%v, esperado false/false",
			st2["loose"], st2["flags_abnormal"])
	}
	t.Logf("captura6: %d pacotes, %d perdidos, %d com flags de eletrodo solto, V5 saturado no meio",
		p.packets, p.lost, looseFlags)
}

// Flags anormais sem saturacao (v0.3.5): apos o reset com o cabo ainda
// solto, o canal dessatura flutuando e a deteccao so por saturacao dizia
// "voltou" com o cabo solto (status invertido no teste real). As flags
// 6D sustentadas tem que manter o status solto e o vigia agendando, e a
// recuperacao so vale com flags normais e sem saturacao estaveis.
func TestFlagsAnormaisSemSaturacaoMantemSolto(t *testing.T) {
	mk := func(flags byte, n int) []dynParsed {
		out := make([]dynParsed, n)
		for i := range out {
			out[i].sample.flags = flags // sat zerado: nenhum canal saturado
		}
		return out
	}
	t0 := time.Date(2026, 12, 28, 9, 43, 0, 0, time.Local)
	c := &dynCapture{state: dynStateRunning}
	c.appendParsed(mk(0x6D, dynSampleRateHz), nil)
	if got := c.saturatedLeadsLocked(); len(got) != 0 {
		t.Fatalf("saturadas = %v, esperado nenhuma (sem saturacao)", got)
	}
	if !c.flagsAbnormalLocked() {
		t.Fatal("flags 6D sustentadas nao detectadas como anormais")
	}
	if !c.looseLocked(t0) {
		t.Fatal("status nao ficou solto com flags 6D sem saturacao")
	}
	st := c.status()
	if st["loose"] != true || st["flags_abnormal"] != true {
		t.Errorf("status: loose=%v flags_abnormal=%v, esperado true/true",
			st["loose"], st["flags_abnormal"])
	}
	if leads, _ := st["loose_leads"].([]string); len(leads) != 0 {
		t.Errorf("loose_leads = %v, esperado vazio (sem inventar derivacao)", leads)
	}
	// o vigia agenda a reconexao de 5 s a partir desse solto
	var a dynAutoState
	looseCount := 0
	if c.looseLocked(t0) {
		looseCount = 1
	}
	a.tick(t0, true, true, looseCount, false)
	a.tick(t0.Add(2*time.Second), true, true, looseCount, false)
	if left := a.secondsLeft(t0.Add(2 * time.Second)); left < 3 || left > 5 {
		t.Fatalf("vigia nao agendou com flags anormais: contagem %d s", left)
	}
	if !a.tick(t0.Add(5*time.Second), true, true, looseCount, false) {
		t.Fatal("vigia nao disparou aos 5 s com flags anormais")
	}
	// flags voltam ao normal mas sem reconexao e sem sinal (tracado
	// zerado): a trava NAO limpa (v0.3.6, status nao inverte pos-reset)
	c.appendParsed(mk(0x2D, dynSampleRateHz), nil)
	if c.flagsAbnormalLocked() {
		t.Fatal("flags 2D ainda anormais")
	}
	t1 := t0.Add(time.Minute)
	if !c.looseLocked(t1) || !c.looseLocked(t1.Add(time.Hour)) {
		t.Fatal("saiu de solto sem reconexao/sinal plausivel")
	}
	// transiente: poucas flags anormais na janela nao contam
	c2 := &dynCapture{state: dynStateRunning}
	transiente := mk(0x2D, 300)
	for i := 0; i < 10; i++ {
		transiente[i].sample.flags = 0x6D
	}
	c2.appendParsed(transiente, nil)
	if c2.flagsAbnormalLocked() || c2.looseLocked(t0) {
		t.Fatal("transiente de flags marcou solto")
	}
}

// Sequencia relatada no aparelho real (v0.3.5): solta o cabo -> solto;
// reset automatico com cabo ainda solto -> nem saturacao nem flags, mas
// o sinal nao e ECG plausivel, entao a trava mantem solto e o vigia
// agenda de novo; reconecta o cabo -> satura; proximo reset -> sinal
// plausivel estavel -> limpa.
func TestTravaSoltoSequenciaRelatada(t *testing.T) {
	const v5 = 10
	mkSat := func(n int) []dynParsed { // V5 saturado + flags de solto
		out := make([]dynParsed, n)
		for i := range out {
			out[i].sample.flags = 0x6D
			out[i].sample.sat = 1 << v5
			out[i].sample.leads[v5] = 2047
		}
		return out
	}
	mkFlat := func(n int) []dynParsed { // pos-reset cabo fora: flags normais, linha reta
		out := make([]dynParsed, n)
		for i := range out {
			out[i].sample.flags = 0x2D
		}
		return out
	}
	mkECG := func(n int) []dynParsed { // sinal plausivel tipo captura4/6
		out := make([]dynParsed, n)
		for i := range out {
			out[i].sample.flags = 0x2D
			v := 200 * math.Sin(2*math.Pi*float64(i)/dynSampleRateHz) // ~60 bpm
			if i%dynSampleRateHz == 0 {
				v += 250 // QRS
			}
			out[i].sample.leads[v5] = int16(v)
			out[i].sample.leads[1] = int16(v / 2) // D2 tambem plausivel
		}
		return out
	}
	reset := func(c *dynCapture) { // reconexao: buffer novo, sessao nova
		c.resetLocked()
		c.state = dynStateRunning
		c.noteSessionStartedLocked()
	}
	t0 := time.Date(2026, 12, 28, 9, 46, 0, 0, time.Local)
	c := &dynCapture{state: dynStateRunning}

	// 1) soltou o cabo: V5 saturado, trava liga nomeando o V5
	c.appendParsed(mkSat(dynSampleRateHz), nil)
	if !c.looseLocked(t0) {
		t.Fatal("nao marcou solto com V5 saturado")
	}
	if st := c.status(); fmt.Sprint(st["loose_leads"]) != "[V5]" {
		t.Fatalf("loose_leads = %v, esperado [V5]", st["loose_leads"])
	}

	// 2) reset automatico com cabo ainda solto: sem saturacao/flags,
	// sinal implausivel -> continua solto, V5 continua nomeado, vigia agenda
	reset(c)
	c.appendParsed(mkFlat(3*dynSampleRateHz), nil)
	if len(c.saturatedLeadsLocked()) != 0 || c.flagsAbnormalLocked() {
		t.Fatal("pre-condicao errada: saturacao/flags deveriam ter sumido")
	}
	if !c.looseLocked(t0.Add(time.Minute)) || !c.looseLocked(t0.Add(2*time.Minute)) {
		t.Fatal("status saiu de solto apos reset com cabo solto (inversao da v0.3.5)")
	}
	if st := c.status(); fmt.Sprint(st["loose_leads"]) != "[V5]" || st["loose"] != true {
		t.Fatalf("status pos-reset cabo solto: loose=%v loose_leads=%v", st["loose"], st["loose_leads"])
	}
	var a dynAutoState
	a.tick(t0, true, true, 1, false)
	a.tick(t0.Add(2*time.Second), true, true, 1, false)
	if left := a.secondsLeft(t0.Add(2 * time.Second)); left < 3 || left > 5 {
		t.Fatalf("vigia nao agendou com a trava ligada: contagem %d s", left)
	}

	// 3) reconectou o cabo entre ciclos: satura de novo, trava espera reset
	c.appendParsed(mkSat(dynSampleRateHz), nil)
	if !c.looseLocked(t0.Add(3 * time.Minute)) {
		t.Fatal("nao voltou a solto saturado ao reconectar o cabo")
	}
	if !c.looseNeedsReconnect {
		t.Fatal("trava deveria esperar o proximo reset apos saturar de novo")
	}

	// 4) proximo reset: sinal plausivel estavel -> limpa apos a estabilidade
	reset(c)
	c.appendParsed(mkECG(4*dynSampleRateHz), nil)
	t1 := t0.Add(4 * time.Minute)
	if !c.looseLocked(t1) || !c.looseLocked(t1.Add(2*time.Second)) {
		t.Fatal("limpou antes da estabilidade do sinal plausivel")
	}
	if c.looseLocked(t1.Add(dynLooseRecoveredStableFor)) {
		t.Fatal("continuou solto apos reconexao com sinal plausivel estavel")
	}
	if st := c.status(); st["loose"] != false {
		t.Fatalf("status apos recuperar: loose=%v, esperado false", st["loose"])
	}
}

// Sequencia do log real da v0.3.6 (V1 solta): a trava manteve o solto
// atravessando as reconexoes, mas na sessao nova pos-reconexao a V1
// comecou saturada/flags 6D por ~2 s e depois voltou a ler (flags 2D,
// sem saturacao, sinal plausivel continuo) -- e a trava nao limpou,
// disparando outra reconexao com tudo normal. A saturacao no inicio da
// sessao rearmava looseNeedsReconnect. Desde a v0.3.7, flags normais +
// nenhum canal saturado + sinal plausivel estavel na derivacao nomeada
// limpam a trava na mesma sessao e cancelam o vigia. Contraponto:
// pos-reset com cabo fora e sinal implausivel continua travado.
func TestTravaLimpaComSinalPlausivelNaMesmaSessao(t *testing.T) {
	const v1 = 6
	mkSat := func(n int) []dynParsed { // V1 saturada + flags de solto
		out := make([]dynParsed, n)
		for i := range out {
			out[i].sample.flags = 0x6D
			out[i].sample.sat = 1 << v1
			out[i].sample.leads[v1] = 2047
		}
		return out
	}
	mkFlat := func(n int) []dynParsed { // pos-reset cabo fora: linha reta
		out := make([]dynParsed, n)
		for i := range out {
			out[i].sample.flags = 0x2D
		}
		return out
	}
	mkECG := func(n int) []dynParsed { // V1 voltou a ler, sinal plausivel
		out := make([]dynParsed, n)
		for i := range out {
			out[i].sample.flags = 0x2D
			v := 200 * math.Sin(2*math.Pi*float64(i)/dynSampleRateHz)
			if i%dynSampleRateHz == 0 {
				v += 250
			}
			out[i].sample.leads[v1] = int16(v)
			out[i].sample.leads[1] = int16(v / 2)
		}
		return out
	}
	reset := func(c *dynCapture) { // reconexao: buffer novo, sessao nova
		c.resetLocked()
		c.state = dynStateRunning
		c.noteSessionStartedLocked()
	}
	t0 := time.Date(2026, 12, 28, 9, 50, 5, 0, time.Local)
	c := &dynCapture{state: dynStateRunning}

	// 1) soltou o cabo: V1 saturada, trava liga nomeando a V1 e o vigia
	// agenda a reconexao de 5 s
	c.appendParsed(mkSat(dynSampleRateHz), nil)
	if !c.looseLocked(t0) {
		t.Fatal("nao marcou solto com V1 saturada")
	}
	if st := c.status(); fmt.Sprint(st["loose_leads"]) != "[V1]" {
		t.Fatalf("loose_leads = %v, esperado [V1]", st["loose_leads"])
	}
	var a dynAutoState
	a.tick(t0, true, true, 1, false)
	a.tick(t0.Add(2*time.Second), true, true, 1, false)
	if left := a.secondsLeft(t0.Add(2 * time.Second)); left < 3 || left > 5 {
		t.Fatalf("vigia nao agendou: contagem %d s", left)
	}

	// 2) reconexao automatica: sessao nova comeca com V1 saturada e
	// flags 6D por ~2 s (como no log), rearmando looseNeedsReconnect
	reset(c)
	c.appendParsed(mkSat(2*dynSampleRateHz), nil)
	t1 := t0.Add(time.Minute)
	if !c.looseLocked(t1) {
		t.Fatal("nao manteve solto no inicio saturado da sessao nova")
	}
	if !c.looseNeedsReconnect {
		t.Fatal("pre-condicao errada: saturacao inicial deveria rearmar looseNeedsReconnect")
	}

	// 3) na mesma sessao a V1 volta a ler: flags normais, sem saturacao,
	// sinal plausivel. Apos a estabilidade a trava limpa SEM nova
	// reconexao e o vigia e cancelado (nenhuma reconexao desnecessaria)
	c.appendParsed(mkECG(4*dynSampleRateHz), nil)
	if len(c.saturatedLeadsLocked()) != 0 || c.flagsAbnormalLocked() {
		t.Fatal("pre-condicao errada: saturacao/flags deveriam ter sumido")
	}
	if !c.looseSignalPlausibleLocked() {
		t.Fatal("pre-condicao errada: sinal da V1 deveria ser plausivel")
	}
	t2 := t1.Add(10 * time.Second)
	if !c.looseLocked(t2) || !c.looseLocked(t2.Add(2*time.Second)) {
		t.Fatal("limpou antes da estabilidade do sinal plausivel")
	}
	if c.looseLocked(t2.Add(dynLooseRecoveredStableFor)) {
		t.Fatal("continuou solto com sinal plausivel estavel na mesma sessao (bug da v0.3.6)")
	}
	if st := c.status(); st["loose"] != false {
		t.Fatalf("status apos recuperar: loose=%v, esperado false", st["loose"])
	}
	// vigia: com a trava limpa, a contagem cancela e nao dispara
	if a.tick(t2.Add(dynLooseRecoveredStableFor), true, true, 0, false) {
		t.Fatal("vigia disparou com a trava ja limpa")
	}
	if left := a.secondsLeft(t2); left != -1 || a.attempt != 0 {
		t.Fatalf("vigia nao cancelou: contagem %d s, tentativa %d", left, a.attempt)
	}
	if a.tick(t0.Add(time.Hour), true, true, 0, false) {
		t.Fatal("vigia disparou depois, sem derivacao solta")
	}

	// 4) contraponto: pos-reset com cabo fora e sinal implausivel
	// continua travado e o vigia continua tentando
	c2 := &dynCapture{state: dynStateRunning}
	c2.appendParsed(mkSat(dynSampleRateHz), nil)
	if !c2.looseLocked(t0) {
		t.Fatal("nao marcou solto com V1 saturada (contraponto)")
	}
	reset(c2)
	c2.appendParsed(mkFlat(4*dynSampleRateHz), nil)
	if !c2.looseLocked(t0.Add(time.Minute)) || !c2.looseLocked(t0.Add(time.Hour)) {
		t.Fatal("saiu de solto pos-reset com cabo fora e sinal implausivel")
	}
	var b dynAutoState
	b.tick(t0, true, true, 1, false)
	b.tick(t0.Add(2*time.Second), true, true, 1, false)
	if !b.tick(t0.Add(5*time.Second), true, true, 1, false) {
		t.Fatal("vigia nao disparou com cabo fora pos-reset")
	}
}

func TestHeartRateCaptura4(t *testing.T) {
	data := loadCapture(t, "captura4-dynamis-20261228-085430.bin")
	p := &dynParser{}
	out := p.feed(data, true)
	c := &dynCapture{}
	c.appendParsed(out, p)
	hr := c.heartRate()
	if hr < 50 || hr > 70 {
		t.Errorf("FC estimada = %.1f bpm, esperado ~60 (simulador)", hr)
	}
	t.Logf("FC estimada: %.1f bpm", hr)
}

// Consumidor lento nao pode acumular atraso: se a tela pedir amostras muito
// velhas, o servidor descarta o atraso e entrega so o trecho mais recente.
func TestSamplesDescartaAtraso(t *testing.T) {
	data := loadCapture(t, "captura5-dynamis-20261228-090823.bin") // 30 s
	p := &dynParser{}
	out := p.feed(data, true)
	dynCap.mu.Lock()
	dynCap.resetLocked()
	dynCap.mu.Unlock()
	dynCap.appendParsed(out, p)

	req := httptest.NewRequest("GET", "/api/dynamis/samples?since=0", nil)
	rec := httptest.NewRecorder()
	start := time.Now()
	handleDynamisSamples(rec, req)
	elapsed := time.Since(start)
	var resp struct {
		Total   int64            `json:"total"`
		From    int64            `json:"from"`
		Dropped int64            `json:"dropped"`
		Leads   map[string][]int `json:"leads"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Dropped <= 0 {
		t.Errorf("esperava descarte de atraso, dropped=%d", resp.Dropped)
	}
	if got := resp.Total - resp.From; got > dynSampleRateHz+4 {
		t.Errorf("entregou %d amostras atrasadas, esperado no maximo ~1 s (%d)", got, dynSampleRateHz)
	}
	if n := len(resp.Leads["D2"]); n > dynSampleRateHz/4+2 {
		t.Errorf("D2 com %d pontos, esperado <= %d", n, dynSampleRateHz/4+2)
	}
	t.Logf("atraso descartado: %d amostras; entregues %d; resposta em %v", resp.Dropped, resp.Total-resp.From, elapsed)
}

// Parar -> iniciar -> parar repetido na reproducao, sem travar e sem
// reiniciar o programa (era o travamento relatado na v0.3).
func TestReplayPararIniciarRepetido(t *testing.T) {
	data := loadCapture(t, "captura4-dynamis-20261228-085430.bin")
	waitState := func(want string, timeout time.Duration) {
		t.Helper()
		deadline := time.Now().Add(timeout)
		for time.Now().Before(deadline) {
			if dynCap.status()["state"] == want {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("estado nao virou %q em %v (atual: %v)", want, timeout, dynCap.status()["state"])
	}
	for cycle := 0; cycle < 3; cycle++ {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		fw, _ := mw.CreateFormFile("file", "captura4.bin")
		_, _ = fw.Write(data)
		_ = mw.Close()
		req := httptest.NewRequest("POST", "/api/dynamis/replay", &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		rec := httptest.NewRecorder()
		t0 := time.Now()
		handleDynamisReplay(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("ciclo %d: replay HTTP %d", cycle, rec.Code)
		}
		if d := time.Since(t0); d > 500*time.Millisecond {
			t.Errorf("ciclo %d: handler de iniciar demorou %v", cycle, d)
		}
		waitState(dynStateRunning, 2*time.Second)
		time.Sleep(400 * time.Millisecond) // deixa o tracado andar
		if pk := dynCap.status()["packets"].(int64); pk == 0 {
			t.Errorf("ciclo %d: nenhum pacote apos 400 ms de reproducao", cycle)
		}
		rec = httptest.NewRecorder()
		t0 = time.Now()
		handleDynamisStop(rec, httptest.NewRequest("POST", "/api/dynamis/stop", nil))
		if d := time.Since(t0); d > 500*time.Millisecond {
			t.Errorf("ciclo %d: handler de parar demorou %v", cycle, d)
		}
		waitState(dynStateStopped, 2*time.Second)
	}
	t.Log("3 ciclos reproduzir/parar sem travar")
}

// Reconexao automatica (v0.3.4): logica do vigia com relogio simulado.
func TestAutoReconnectLogic(t *testing.T) {
	t0 := time.Date(2026, 12, 28, 9, 40, 0, 0, time.Local)
	var a dynAutoState
	// transiente de 1 s nao agenda nada
	if a.tick(t0, true, true, 1, false) || a.tick(t0.Add(time.Second), true, true, 0, false) {
		t.Fatal("transiente disparou reconexao")
	}
	if a.secondsLeft(t0) != -1 {
		t.Fatal("relogio nao zerou apos a derivacao voltar")
	}
	// solto estavel: agenda para 5 s da deteccao, dispara no prazo
	a.tick(t0, true, true, 1, false)
	a.tick(t0.Add(2*time.Second), true, true, 1, false)
	if left := a.secondsLeft(t0.Add(2 * time.Second)); left < 3 || left > 5 {
		t.Fatalf("contagem errada: %d s", left)
	}
	if a.tick(t0.Add(4*time.Second), true, true, 1, false) {
		t.Fatal("disparou antes dos 5 s")
	}
	if !a.tick(t0.Add(5*time.Second), true, true, 1, false) {
		t.Fatal("nao disparou aos 5 s")
	}
	if a.attempt != 1 {
		t.Fatalf("tentativa = %d, esperava 1", a.attempt)
	}
	// continua solto depois da reconexao: novo ciclo de 5 s, tentativa 2
	t1 := t0.Add(30 * time.Second)
	a.tick(t1, true, true, 1, false)
	a.tick(t1.Add(2*time.Second), true, true, 1, false)
	if !a.tick(t1.Add(5*time.Second), true, true, 1, false) || a.attempt != 2 {
		t.Fatalf("segundo ciclo falhou (attempt=%d)", a.attempt)
	}
	// derivacao voltou: para de tentar e zera as tentativas
	a.tick(t1.Add(10*time.Second), true, true, 0, false)
	if a.attempt != 0 || a.secondsLeft(t1) != -1 {
		t.Fatal("nao zerou quando a derivacao voltou")
	}
	// desligado, parado ou reproducao: nunca dispara
	for _, tc := range []struct{ enabled, running bool }{{false, true}, {true, false}} {
		var b dynAutoState
		b.tick(t0, tc.enabled, tc.running, 1, false)
		if b.tick(t0.Add(time.Minute), tc.enabled, tc.running, 1, false) {
			t.Fatalf("disparou com enabled=%v running=%v", tc.enabled, tc.running)
		}
	}
	// gravacao em andamento adia, e dispara quando ela termina
	var c dynAutoState
	c.tick(t0, true, true, 1, false)
	c.tick(t0.Add(2*time.Second), true, true, 1, false)
	if c.tick(t0.Add(5*time.Second), true, true, 1, true) || !c.deferred {
		t.Fatal("nao adiou durante a gravacao")
	}
	if !c.tick(t0.Add(6*time.Second), true, true, 1, false) {
		t.Fatal("nao disparou apos a gravacao terminar")
	}
}

// Pausa de descarga escalonada (v0.3.8): primeira tentativa com
// derivacao solta espera 2 s de porta fechada; continuando solto,
// escala 4 s, 6 s e mantem 6 s. Ao recuperar e limpar a trava, a
// proxima ocorrencia volta a comecar em 2 s. Sem trava, sempre 2 s.
func TestPausaDescargaEscalonada(t *testing.T) {
	c := &dynCapture{state: dynStateRunning}

	// sem trava de solto: pausa base de 2 s, sem escalar
	for i := 0; i < 3; i++ {
		if d := c.takeDwellLocked(); d != 2*time.Second {
			t.Fatalf("sem trava, tentativa %d: pausa %v, esperado 2s", i+1, d)
		}
	}

	// com trava ligada (continuou saturado/solto): 2, 4, 6, 6, 6...
	c.looseLatched = true
	c.looseLeadNames = []string{"V5"}
	for i, want := range []time.Duration{2, 4, 6, 6, 6} {
		if d := c.takeDwellLocked(); d != want*time.Second {
			t.Fatalf("com trava, tentativa %d: pausa %v, esperado %v", i+1, d, want*time.Second)
		}
		if c.dwellUsed != want*time.Second {
			t.Fatalf("dwellUsed = %v, esperado %v (tela/log mostram a pausa usada)", c.dwellUsed, want*time.Second)
		}
	}
	if st := c.status(); st["discharge_pause_seconds"] != 6 || st["next_discharge_pause_seconds"] != 6 {
		t.Fatalf("status pausa atual/proxima = %v/%v, esperado 6/6",
			st["discharge_pause_seconds"], st["next_discharge_pause_seconds"])
	}

	// recuperou: sinal plausivel estavel limpa a trava e zera o degrau
	const v5 = 10
	out := make([]dynParsed, 4*dynSampleRateHz)
	for i := range out {
		out[i].sample.flags = 0x2D
		v := 200 * math.Sin(2*math.Pi*float64(i)/dynSampleRateHz)
		if i%dynSampleRateHz == 0 {
			v += 250
		}
		out[i].sample.leads[v5] = int16(v)
		out[i].sample.leads[1] = int16(v / 2)
	}
	c.resetLocked()
	c.state = dynStateRunning
	c.noteSessionStartedLocked()
	c.appendParsed(out, nil)
	t0 := time.Date(2026, 12, 28, 10, 5, 0, 0, time.Local)
	if !c.looseLocked(t0) {
		t.Fatal("limpou a trava antes da estabilidade")
	}
	if c.looseLocked(t0.Add(dynLooseRecoveredStableFor)) {
		t.Fatal("trava nao limpou com sinal plausivel estavel")
	}
	if c.dwellStep != 0 {
		t.Fatalf("dwellStep apos recuperar = %d, esperado 0", c.dwellStep)
	}
	// proxima ocorrencia: comeca de novo em 2 s e escala de novo
	c.looseLatched = true
	for i, want := range []time.Duration{2, 4, 6} {
		if d := c.takeDwellLocked(); d != want*time.Second {
			t.Fatalf("nova ocorrencia, tentativa %d: pausa %v, esperado %v", i+1, d, want*time.Second)
		}
	}
}

// Ciclo curto de 5 s (v0.3.9) nao pode interromper recuperacao em
// andamento: trava ligada mas sinal limpo/plausivel contando a
// estabilidade nao e solto confirmado, entao o vigia nao agenda nem
// dispara; a trava limpa nos 3 s estaveis.
func TestCiclo5sNaoInterrompeRecuperacao(t *testing.T) {
	const v1 = 6
	mkSat := func(n int) []dynParsed {
		out := make([]dynParsed, n)
		for i := range out {
			out[i].sample.flags = 0x6D
			out[i].sample.sat = 1 << v1
			out[i].sample.leads[v1] = 2047
		}
		return out
	}
	mkECG := func(n int) []dynParsed {
		out := make([]dynParsed, n)
		for i := range out {
			out[i].sample.flags = 0x2D
			v := 200 * math.Sin(2*math.Pi*float64(i)/dynSampleRateHz)
			if i%dynSampleRateHz == 0 {
				v += 250
			}
			out[i].sample.leads[v1] = int16(v)
			out[i].sample.leads[1] = int16(v / 2)
		}
		return out
	}
	t0 := time.Date(2026, 12, 28, 10, 8, 0, 0, time.Local)
	c := &dynCapture{state: dynStateRunning}
	c.appendParsed(mkSat(dynSampleRateHz), nil)
	if !c.looseLocked(t0) || !c.looseConfirmed {
		t.Fatal("V1 saturada deveria ser solto confirmado")
	}
	// reconexao: sessao nova, V1 volta a ler plausivel
	c.resetLocked()
	c.state = dynStateRunning
	c.noteSessionStartedLocked()
	c.appendParsed(mkECG(4*dynSampleRateHz), nil)
	var a dynAutoState
	// vigia alimentado como no autoTick: so confirmado conta
	for _, dt := range []time.Duration{0, time.Second, 2 * time.Second, 4 * time.Second, 6 * time.Second, 10 * time.Second} {
		loose := c.looseLocked(t0.Add(dt))
		confirmed := 0
		if loose && c.looseConfirmed {
			confirmed = 1
		}
		if dt < dynLooseRecoveredStableFor && (!loose || c.looseConfirmed) {
			t.Fatalf("em +%v: loose=%v confirmado=%v, esperado trava em recuperacao limpa", dt, loose, c.looseConfirmed)
		}
		if a.tick(t0.Add(dt), true, true, confirmed, false) {
			t.Fatalf("vigia de 5 s disparou em +%v interrompendo a recuperacao", dt)
		}
	}
	if c.looseLatched {
		t.Fatal("trava nao limpou apos sinal plausivel estavel")
	}
	if a.attempt != 0 || a.secondsLeft(t0) != -1 {
		t.Fatalf("vigia deveria estar zerado: tentativa %d contagem %d", a.attempt, a.secondsLeft(t0))
	}
}

// Gravar exame de ponta a ponta (v0.3.9): reproduz captura real no
// buffer, grava com cadastro do paciente, valida o .ecgpack gerado
// (manifest com paciente, CSV 12 derivacoes, binario bruto), o
// download pelo navegador e que o log nao guarda dado de paciente.
func TestGravarExamePontaAPonta(t *testing.T) {
	for _, tc := range []struct {
		capture string
		minSecs float64
	}{
		{"captura4-dynamis-20261228-085430.bin", 7},  // ~8 s: mais curto que 10 s, avisa
		{"captura6-dynamis-20261228-092851.bin", 10}, // 30 s: grava os 10 s cheios
	} {
		data := loadCapture(t, tc.capture)
		p := &dynParser{}
		out := p.feed(data, true)

		dynCap.mu.Lock()
		savedState, savedReplay, savedPort := dynCap.state, dynCap.replay, dynCap.port
		dynCap.clearBufferLocked()
		dynCap.state = dynStateRunning
		dynCap.replay = true
		dynCap.port = "reproducao: " + tc.capture
		dynCap.mu.Unlock()
		dynCap.appendParsed(out, p)
		oldOut := cfg.OutputFolder
		cfg.OutputFolder = t.TempDir()
		defer func() {
			cfg.OutputFolder = oldOut
			dynCap.mu.Lock()
			dynCap.clearBufferLocked()
			dynCap.state, dynCap.replay, dynCap.port = savedState, savedReplay, savedPort
			dynCap.mu.Unlock()
		}()

		body := `{"seconds":10,"patient":{"name":"Paciente Teste / Silva: Jr","birth_date":"1980-05-17","sex":"Masculino","note":"medicacao de teste"}}`
		rec := httptest.NewRecorder()
		handleDynamisRecord(rec, httptest.NewRequest("POST", "/api/dynamis/record", strings.NewReader(body)))
		if rec.Code != 200 {
			t.Fatalf("%s: gravar = %d: %s", tc.capture, rec.Code, rec.Body.String())
		}
		var resp struct {
			PackageName string   `json:"package_name"`
			PackagePath string   `json:"package_path"`
			DownloadURL string   `json:"download_url"`
			Seconds     float64  `json:"seconds"`
			OK          string   `json:"ok"`
			Manifest    Manifest `json:"manifest"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("%s: resposta invalida: %v", tc.capture, err)
		}
		if resp.Seconds < tc.minSecs || resp.OK == "" || resp.DownloadURL == "" {
			t.Fatalf("%s: resposta incompleta: %+v", tc.capture, resp)
		}
		if strings.ContainsAny(resp.PackageName, `/\:*?"<>| `) || !strings.Contains(resp.PackageName, "Paciente-Teste") {
			t.Fatalf("%s: nome de arquivo nao saneado/com paciente: %q", tc.capture, resp.PackageName)
		}
		if resp.Manifest.Patient.Name != "Paciente Teste / Silva: Jr" ||
			resp.Manifest.Patient.BirthDate != "17/05/1980" ||
			resp.Manifest.Patient.Sex != "Masculino" ||
			resp.Manifest.Patient.Note != "medicacao de teste" {
			t.Fatalf("%s: paciente no manifest = %+v", tc.capture, resp.Manifest.Patient)
		}
		// valida o pacote em disco
		zr, err := zip.OpenReader(resp.PackagePath)
		if err != nil {
			t.Fatalf("%s: abrir .ecgpack: %v", tc.capture, err)
		}
		files := map[string][]byte{}
		for _, f := range zr.File {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(rc)
			rc.Close()
			files[f.Name] = b
		}
		zr.Close()
		var man Manifest
		if err := json.Unmarshal(files["manifest.json"], &man); err != nil {
			t.Fatalf("%s: manifest.json invalido: %v", tc.capture, err)
		}
		if man.Patient.Name == "" || len(man.Records) != 1 || len(man.Records[0].Leads) != 12 {
			t.Fatalf("%s: manifest sem paciente/12 derivacoes: %+v", tc.capture, man.Patient)
		}
		n := man.Records[0].SamplesPerLead
		csvLines := strings.Split(strings.TrimSpace(string(files["signals/registro-01.csv"])), "\n")
		if len(csvLines) != n+1 || len(strings.Split(csvLines[0], ",")) != 13 {
			t.Fatalf("%s: CSV com %d linhas/cabecalho %q, esperado %d linhas e 13 colunas", tc.capture, len(csvLines), csvLines[0], n+1)
		}
		rawName := "original/" + man.Original.FileName
		if len(files[rawName]) != n*dynPacketSize {
			t.Fatalf("%s: binario bruto %d bytes, esperado %d", tc.capture, len(files[rawName]), n*dynPacketSize)
		}
		if !strings.Contains(string(files["LEIAME.txt"]), "Paciente Teste") ||
			!strings.Contains(string(files["LEIAME.txt"]), "medicacao de teste") {
			t.Fatalf("%s: LEIAME interno sem cadastro do paciente", tc.capture)
		}
		// download pelo navegador
		drec := httptest.NewRecorder()
		handleDynamisRecordDownload(drec, httptest.NewRequest("GET", resp.DownloadURL, nil))
		if drec.Code != 200 || drec.Body.Len() == 0 ||
			!strings.Contains(drec.Header().Get("Content-Disposition"), ".ecgpack") {
			t.Fatalf("%s: download = %d, %d bytes, disposicao %q", tc.capture, drec.Code, drec.Body.Len(), drec.Header().Get("Content-Disposition"))
		}
		// log de diagnostico: registra a gravacao, sem dado de paciente
		dynCap.diagMu.Lock()
		logText := strings.Join(dynCap.diagLines, "\n")
		dynCap.diagMu.Unlock()
		if !strings.Contains(logText, "gravacao de exame concluida") {
			t.Fatalf("%s: log sem registro da gravacao", tc.capture)
		}
		if strings.Contains(logText, "Paciente Teste") || strings.Contains(logText, "medicacao de teste") {
			t.Fatalf("%s: log de diagnostico vazou dado de paciente", tc.capture)
		}
		// contador de gravacao nao fica preso
		dynCap.mu.Lock()
		stuck := dynCap.recording
		dynCap.mu.Unlock()
		if stuck != 0 {
			t.Fatalf("%s: recording preso em %d", tc.capture, stuck)
		}
		_ = filepath.Base(resp.PackagePath)
		t.Logf("%s: gravou %.1f s, %d amostras, pacote %s", tc.capture, resp.Seconds, n, resp.PackageName)
	}
}

// Buffer vazio/curto: erro claro, sem pacote, contador nao preso.
func TestGravarSemTracadoErroClaro(t *testing.T) {
	dynCap.mu.Lock()
	savedState := dynCap.state
	dynCap.clearBufferLocked()
	dynCap.state = dynStateRunning
	dynCap.mu.Unlock()
	defer func() {
		dynCap.mu.Lock()
		dynCap.clearBufferLocked()
		dynCap.state = savedState
		dynCap.mu.Unlock()
	}()
	rec := httptest.NewRecorder()
	handleDynamisRecord(rec, httptest.NewRequest("POST", "/api/dynamis/record", strings.NewReader(`{"seconds":10}`)))
	if rec.Code != 400 || !strings.Contains(rec.Body.String(), "tracado suficiente") {
		t.Fatalf("gravar sem buffer = %d: %s", rec.Code, rec.Body.String())
	}
	dynCap.mu.Lock()
	stuck := dynCap.recording
	dynCap.mu.Unlock()
	if stuck != 0 {
		t.Fatalf("recording preso em %d apos erro", stuck)
	}
}
