package main

// Ponto de integracao com o website da empresa: esta versao e so
// do cliente (cadastrar, gravar e enviar). Fila e conclusao do
// laudo ficam na plataforma que a empresa ja tem.
//
// Sem endereco inventado: o envio automatico so acontece se quem
// instala configurar ECG_PILOTO_ENVIO_URL (e, se precisar,
// ECG_PILOTO_ENVIO_TOKEN). Contrato em INTEGRACAO-PLATAFORMA.txt.
// Sem configuracao, o exame fica guardado, baixavel no formato escolhido,
// com status "aguardando laudo na plataforma".

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

const (
	pilotoEnvioAguardandoIntegracao = "aguardando_integracao"
	pilotoEnvioEnviando             = "enviando"
	pilotoEnvioEnviado              = "enviado"
	pilotoEnvioFalha                = "falha_envio"
)

func pilotoEnvioConfig() (url, token string) {
	return os.Getenv("ECG_PILOTO_ENVIO_URL"), os.Getenv("ECG_PILOTO_ENVIO_TOKEN")
}

// chamado quando o exame termina de gravar (e no reenvio manual)
func (s *pilotoServer) enviarExamePlataforma(examID string) {
	s.mu.Lock()
	exam := s.exams[examID]
	if exam == nil || (exam.Ecgpack == "" && exam.Wxml == "" && exam.Fwc == "") {
		s.mu.Unlock()
		return
	}
	if s.envioURL == "" {
		exam.EnvioStatus = pilotoEnvioAguardandoIntegracao
		exam.EnvioDetalhe = "Envio automatico ainda nao configurado: exame guardado e baixavel no formato escolhido."
		s.saveExamsLocked()
		s.mu.Unlock()
		return
	}
	exam.EnvioStatus = pilotoEnvioEnviando
	exam.EnvioDetalhe = ""
	copia := *exam
	s.saveExamsLocked()
	s.mu.Unlock()

	erro := s.postExamePlataforma(&copia)

	s.mu.Lock()
	defer s.mu.Unlock()
	exam = s.exams[examID]
	if exam == nil {
		return
	}
	if erro != nil {
		exam.EnvioStatus = pilotoEnvioFalha
		exam.EnvioTentativas++
		exam.ProximaTentativaEnvio = time.Now().Add(envioBackoff(exam.EnvioTentativas)).Format(time.RFC3339)
		exam.EnvioDetalhe = "Sem conexao com a plataforma agora: exame guardado na fila e reenviado sozinho quando a internet voltar (ou use Reenviar)."
		pilotoLog("exame %s: falha no envio para a plataforma (%v)", examID, erro)
	} else {
		exam.EnvioStatus = pilotoEnvioEnviado
		exam.EnvioDetalhe = ""
		exam.ProximaTentativaEnvio = ""
		exam.EnviadoAt = time.Now().Format(time.RFC3339)
		pilotoLog("exame %s: enviado para a plataforma da empresa", examID)
	}
	s.saveExamsLocked()
}

func (s *pilotoServer) postExamePlataforma(exam *pilotoExam) error {
	arquivo, formato := exam.Ecgpack, "ecgpack"
	if arquivo == "" && exam.Fwc != "" {
		arquivo, formato = exam.Fwc, "fwc"
	}
	if arquivo == "" {
		arquivo, formato = exam.Wxml, "wxml"
	}
	data, err := os.ReadFile(filepath.Join(s.dir, "exames", filepath.Base(arquivo)))
	if err != nil {
		return fmt.Errorf("arquivo do exame nao encontrado")
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	parte, err := mw.CreateFormFile("arquivo", filepath.Base(arquivo))
	if err != nil {
		return err
	}
	if _, err := parte.Write(data); err != nil {
		return err
	}
	campos := map[string]string{
		"exame_id":            exam.ID,
		"cliente":             exam.ClientUser, // nome da unidade (login da unidade)
		"unidade":             exam.ClientUser,
		"paciente_nome":       exam.Patient.Name,
		"paciente_cpf":        exam.Patient.CPF,
		"paciente_nascimento": exam.Patient.BirthDate,
		"paciente_sexo":       exam.Patient.Sex,
		"nota":                exam.Patient.Note,
		"criado_em":           exam.CreatedAt,
		"simulado":            strconv.FormatBool(exam.Simulated),
		"formato":             formato,
	}
	for nome, valor := range campos {
		if err := mw.WriteField(nome, valor); err != nil {
			return err
		}
	}
	if err := mw.Close(); err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, s.envioURL, &buf)
	if err != nil {
		return fmt.Errorf("endereco de envio invalido")
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if s.envioToken != "" {
		req.Header.Set("Authorization", "Bearer "+s.envioToken)
	}
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("sem resposta do endereco de envio")
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("plataforma respondeu %d", resp.StatusCode)
	}
	return nil
}
