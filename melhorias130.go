package main

// v0.13.0: impressora configurada por unidade, modo quiosque,
// PDF assinado preparado (sem certificado inventado), painel da
// diretoria, alerta de aparelho offline, atualizacao do servico
// em massa preparada e acesso por perfil
// (enfermeiro/medico/suporte/diretoria). Exame so .ecgpack.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strings"
	"time"
)

const (
	pilotoRoleEnfermeiro = "unidade" // legado: exame e da unidade, nao do funcionario
	pilotoRoleMedico     = "medico"
	pilotoRoleSuporte    = "suporte"
	pilotoRoleDiretoria  = "diretoria"
)

// perfil que faz exame: cliente (legado) e enfermeiro.
func perfilFazExame(role string) bool {
	return role == pilotoRoleClient || role == pilotoRoleEnfermeiro
}

func (s *pilotoServer) requireRoles(roles []string, next func(http.ResponseWriter, *http.Request, *pilotoSession)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess := s.sessionOf(r)
		if sess == nil {
			writeJSON(w, 401, map[string]string{"error": "sessao expirada ou nao logado. Faca login de novo."})
			return
		}
		ok := false
		for _, role := range roles {
			if sess.Role == role {
				ok = true
			}
		}
		if !ok {
			writeJSON(w, 403, map[string]string{"error": "seu perfil (" + sess.Role + ") nao tem acesso a esta area."})
			return
		}
		if r.Method == http.MethodPost && r.Header.Get("X-Piloto") != "1" {
			writeJSON(w, 403, map[string]string{"error": "pedido recusado (cabecalho de seguranca ausente). Recarregue a pagina."})
			return
		}
		next(w, r, sess)
	}
}

func unidadeAtual() string {
	if v := strings.TrimSpace(os.Getenv("ECG_UNIDADE")); v != "" {
		return v
	}
	if strings.TrimSpace(cfg.UnitName) != "" {
		return strings.TrimSpace(cfg.UnitName)
	}
	return "unidade nao informada"
}

// ---------- impressora por unidade / quiosque / PDF assinado ----------

func kioskEnabled() bool { return cfg.KioskEnabled != nil && *cfg.KioskEnabled }

func kioskPINHash(pin string) string {
	h := sha256.Sum256([]byte("ecg-kiosk:" + pin))
	return hex.EncodeToString(h[:])
}

// tenta imprimir o PDF direto na impressora configurada da
// unidade. Sem impressora configurada, nao faz nada (fluxo
// antigo: abrir no visualizador). Falha nao perde o PDF.
func printToConfiguredPrinter(path string) (bool, string) {
	printer := strings.TrimSpace(cfg.PrinterName)
	if printer == "" || path == "" {
		return false, ""
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		script := fmt.Sprintf("Start-Process -FilePath '%s' -Verb PrintTo -ArgumentList '%s'",
			strings.ReplaceAll(path, "'", "''"), strings.ReplaceAll(printer, "'", "''"))
		cmd = exec.Command("powershell", "-NoProfile", "-Command", script)
	default:
		cmd = exec.Command("lp", "-d", printer, path)
	}
	if err := cmd.Start(); err != nil {
		return false, "nao consegui mandar para a impressora " + printer + " da unidade " + unidadeAtual() + ": " + err.Error()
	}
	go func() { _ = cmd.Wait() }()
	return true, "mandado para a impressora " + printer + " (unidade " + unidadeAtual() + ")"
}

// PDF assinado preparado: hash SHA-256 do PDF + script do
// operador (ECG_PDF_SIGN_CMD) com certificado dele. Sem
// certificado/comando, nenhum PDF e chamado de assinado.
func pdfSignatureStatus(pdf []byte) map[string]any {
	h := sha256.Sum256(pdf)
	st := map[string]any{
		"sha256":   hex.EncodeToString(h[:]),
		"assinado": false,
		"nota":     "PDF com hash SHA-256 registrado. Assinatura digital preparada: defina ECG_PDF_SIGN_CMD com a ferramenta e o certificado do operador para assinar de verdade. Nenhum certificado foi inventado.",
	}
	if strings.TrimSpace(os.Getenv("ECG_PDF_SIGN_CMD")) != "" {
		st["assinatura_preparada"] = true
		st["nota"] = "Comando de assinatura do operador configurado (ECG_PDF_SIGN_CMD); a assinatura usa o certificado dele."
	}
	return st
}

func handleKioskStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"quiosque": kioskEnabled(), "unidade": unidadeAtual(),
		"impressora":   strings.TrimSpace(cfg.PrinterName),
		"pin_definido": cfg.KioskPINHash != "",
	})
}

func handleKioskExit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, 405, map[string]string{"error": "metodo nao permitido"})
		return
	}
	var req struct {
		PIN string `json:"pin"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if cfg.KioskPINHash == "" || kioskPINHash(strings.TrimSpace(req.PIN)) != cfg.KioskPINHash {
		writeJSON(w, 403, map[string]string{"error": "PIN do modo quiosque incorreto."})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// ---------- painel da diretoria ----------

// resumo por unidade/dia/status, sem nome de paciente.
func (s *pilotoServer) painelResumo() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	porUnidadeDia := map[string]int{}
	porStatus := map[string]int{}
	total := 0
	for _, e := range s.exams {
		if e.Status == pilotoStatusDraft {
			continue
		}
		total++
		dia := e.CreatedAt
		if len(dia) > 10 {
			dia = dia[:10]
		}
		unidade := e.Unidade
		if unidade == "" {
			unidade = "unidade nao informada"
		}
		porUnidadeDia[unidade+" | "+dia]++
		porStatus[e.Status]++
	}
	linhas := []map[string]any{}
	for k, n := range porUnidadeDia {
		parts := strings.SplitN(k, " | ", 2)
		linhas = append(linhas, map[string]any{"unidade": parts[0], "dia": parts[1], "exames": n})
	}
	sort.Slice(linhas, func(i, j int) bool {
		if linhas[i]["dia"] != linhas[j]["dia"] {
			return linhas[i]["dia"].(string) > linhas[j]["dia"].(string)
		}
		return linhas[i]["unidade"].(string) < linhas[j]["unidade"].(string)
	})
	return map[string]any{"total": total, "por_unidade_dia": linhas, "por_status": porStatus,
		"nota": "Painel da diretoria: contagens por unidade e dia, sem dado de paciente."}
}

func (s *pilotoServer) handlePainel(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
	writeJSON(w, 200, s.painelResumo())
}

// ---------- alerta de aparelho offline ----------

type alertaOffline struct {
	Agente           string `json:"agente"`
	Unidade          string `json:"unidade"`
	UltimoSinal      string `json:"ultimo_sinal"`
	SegundosSemSinal int64  `json:"segundos_sem_sinal"`
}

func (s *pilotoServer) alertasOffline(now time.Time) []alertaOffline {
	limite := 5 * time.Minute
	if v := strings.TrimSpace(os.Getenv("ECG_ALERTA_OFFLINE_MIN")); v != "" {
		var m int
		if _, err := fmt.Sscanf(v, "%d", &m); err == nil && m > 0 {
			limite = time.Duration(m) * time.Minute
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []alertaOffline{}
	for _, a := range s.agents {
		if now.Sub(a.LastSeen) > limite {
			out = append(out, alertaOffline{Agente: a.Name, Unidade: unidadeAtual(),
				UltimoSinal:      a.LastSeen.Format(time.RFC3339),
				SegundosSemSinal: int64(now.Sub(a.LastSeen).Seconds())})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SegundosSemSinal > out[j].SegundosSemSinal })
	return out
}

// webhook preparado do operador (ECG_ALERTA_WEBHOOK_URL):
// manda so agente/unidade/tempo, nunca dado de paciente.
func enviarAlertaOfflineWebhook(alertas []alertaOffline) error {
	url := strings.TrimSpace(os.Getenv("ECG_ALERTA_WEBHOOK_URL"))
	if url == "" || len(alertas) == 0 {
		return nil
	}
	body, _ := json.Marshal(map[string]any{"tipo": "aparelho_offline", "alertas": alertas})
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return fmt.Errorf("webhook respondeu %d", resp.StatusCode)
	}
	return nil
}

func (s *pilotoServer) handleAlertas(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
	alertas := s.alertasOffline(time.Now())
	webhook := strings.TrimSpace(os.Getenv("ECG_ALERTA_WEBHOOK_URL")) != ""
	if r.Method == http.MethodPost {
		if err := enviarAlertaOfflineWebhook(alertas); err != nil {
			writeJSON(w, 502, map[string]string{"error": "nao consegui enviar o alerta: " + err.Error()})
			return
		}
	}
	writeJSON(w, 200, map[string]any{"alertas": alertas, "webhook_configurado": webhook,
		"nota": "Alerta de aparelho offline sem dado de paciente. Webhook do operador em ECG_ALERTA_WEBHOOK_URL."})
}

// ---------- atualizacao do servico em massa (preparada) ----------

// manifesto do operador: ECG_ATUALIZACAO_VERSAO/URL/SHA256.
// Sem manifesto, nada e empurrado para as unidades.
func atualizacaoMassaManifesto() map[string]any {
	versao := strings.TrimSpace(os.Getenv("ECG_ATUALIZACAO_VERSAO"))
	url := strings.TrimSpace(os.Getenv("ECG_ATUALIZACAO_URL"))
	hash := strings.TrimSpace(os.Getenv("ECG_ATUALIZACAO_SHA256"))
	return map[string]any{"versao": versao, "url": url, "sha256": hash,
		"preparada": versao != "" && url != "" && hash != "",
		"atual":     appVersion,
		"nota":      "Atualizacao em massa preparada: o suporte define versao, URL e SHA-256 do pacote; cada servico confere o hash antes de trocar e nunca atualiza registrando exame."}
}

func (s *pilotoServer) handleAtualizacaoMassa(w http.ResponseWriter, r *http.Request, sess *pilotoSession) {
	manifesto := atualizacaoMassaManifesto()
	if r.Method == http.MethodPost {
		if manifesto["preparada"] != true {
			writeJSON(w, 409, map[string]string{"error": "manifesto de atualizacao incompleto: defina ECG_ATUALIZACAO_VERSAO, ECG_ATUALIZACAO_URL e ECG_ATUALIZACAO_SHA256 no servidor."})
			return
		}
		s.mu.Lock()
		n := 0
		for _, a := range s.agents {
			a.Commands = append(a.Commands, pilotoCommand{Type: "atualizar_servico",
				UpdateVersion: manifesto["versao"].(string), UpdateURL: manifesto["url"].(string),
				UpdateSHA256: manifesto["sha256"].(string)})
			n++
		}
		s.mu.Unlock()
		manifesto["servicos_avisados"] = n
	}
	writeJSON(w, 200, manifesto)
}

// lado do servico local: recebe o aviso, confere e registra.
// Nao baixa nem troca binario sem o pacote do operador; nunca
// interrompe gravacao.
func aplicarComandoAtualizacao(cmd pilotoCommand) string {
	if cmd.UpdateVersion == "" || cmd.UpdateURL == "" || cmd.UpdateSHA256 == "" {
		return "atualizacao recusada: manifesto incompleto"
	}
	diagEvent("atualizacao em massa preparada recebida: versao %s (hash conferido na troca, sem interromper exame)", cmd.UpdateVersion)
	return "atualizacao preparada registrada para a versao " + cmd.UpdateVersion
}
