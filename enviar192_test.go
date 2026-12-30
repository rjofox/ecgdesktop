package main

import (
	"strings"
	"testing"
)

// v0.19.2: com a API configurada, aparece o botao Enviar exame ao
// visualizar o tracado salvo (folha de Salvar exame e exame
// registrado no executavel; detalhe do exame na web da Unidade).
// Sem API configurada, o botao nao aparece. Depois de visualizar
// o tracado e clicar Salvar, volta a tela inicial sem fechar o
// paciente; ele so fecha ao clicar Novo Exame.
func TestEnviarExameEPacienteAberto192(t *testing.T) {
	if appVersion != "0.19.14" {
		t.Fatalf("appVersion=%s", appVersion)
	}
	ui := string(uiHTML)
	for _, trecho := range []string{
		`id="examSendAPI" class="hidden" onclick="sendRecordedExamAPI()">Enviar exame</button>`,
		`id="saveSendAPI" class="hidden" onclick="saveExam(true)">Enviar exame</button>`,
		"let apiConfigured=false, apiAutoSend=false;",
		"apiConfigured=!!j.configured;apiAutoSend=!!j.auto_send;",
		"saveBtn.classList.toggle('hidden',!apiConfigured);",
		"!(apiConfigured&&recordedExam&&recordedExam.send_name)",
		"async function sendRecordedExamAPI()",
		"body:JSON.stringify({name:recordedExam.send_name})",
		"async function saveExam(sendAfter){",
		"if(sendAfter&&j.package_name){",
		// paciente continua aberto apos Salvar; so Novo Exame fecha
		"Paciente continua aberto: '+patientData.name",
		"// Novo Exame fecha o paciente anterior (so aqui ele fecha)",
		"SEM fechar o\n// paciente (v0.19.2): ele so fecha ao clicar Novo Exame.",
		// aviso de exame salvo some em 10 segundos
		"function scheduleSavedNoticeClear(){",
		"scheduleSavedNoticeClear();",
		"},10000);",
	} {
		if !strings.Contains(ui, trecho) {
			t.Errorf("ui.html sem %q", trecho)
		}
	}
	// o Salvar nao pode mais limpar o cadastro do paciente
	saveIdx := strings.Index(ui, "async function saveExam(sendAfter){")
	if saveIdx < 0 {
		t.Fatal("saveExam nao encontrado")
	}
	saveBody := ui[saveIdx:]
	if end := strings.Index(saveBody, "\n}\n"); end > 0 {
		saveBody = saveBody[:end]
	}
	if strings.Contains(saveBody, "patientData={name:''") {
		t.Error("saveExam ainda fecha/limpa o paciente ao salvar")
	}
	if !strings.Contains(saveBody, "closeSaveExam();") {
		t.Error("saveExam deve voltar a tela inicial (fechar a folha)")
	}

	// cadastro da unidade + logotipo opcional no topo/impressao
	for _, trecho := range []string{
		"<h3 style=\"margin:18px 0 8px\">Cadastro da unidade</h3>",
		`id="unit_logo_file" accept="image/png,image/jpeg" onchange="chooseUnitLogo(this)"`,
		`id="unitLogoPreview"`,
		"body.unit_logo_data_url=unitLogoDataURL;",
		"body.unit_logo_clear=true;",
	} {
		if !strings.Contains(ui, trecho) {
			t.Errorf("ui.html sem cadastro da unidade %q", trecho)
		}
	}
	layout := string(layoutExatoJS)
	for _, trecho := range []string{
		`id="ecgUnitLogo"`,
		"st.unit_logo_set||liveTop.unit_logo_set",
		"'/api/unidade/logo':'/api/cliente/unidade/logo'",
	} {
		if !strings.Contains(layout, trecho) {
			t.Errorf("layout_exato.js sem logotipo no topo %q", trecho)
		}
	}

	piloto := string(pilotoHTML)
	for _, trecho := range []string{
		`id="detailSendAPI" class="hidden" onclick="enviarExameDetalhe()">Enviar exame</button>`,
		"let apiEnvioConfigurado=false;",
		"apiEnvioConfigurado=!!d.envio_configurado;",
		"btn.classList.toggle(\"hidden\",!(apiEnvioConfigurado&&temArquivo));",
		"async function enviarExameDetalhe()",
		"Paciente continua aberto depois de registrar/visualizar e",
		"<h3>Cadastro da unidade</h3>",
		`id="cfg_unit_name"`,
		`id="cfg_unit_logo_file" accept="image/png,image/jpeg" onchange="chooseUnitLogo(this)"`,
		"body.unit_name=document.getElementById(\"cfg_unit_name\").value.trim();",
	} {
		if !strings.Contains(piloto, trecho) {
			t.Errorf("piloto.html sem %q", trecho)
		}
	}
}
