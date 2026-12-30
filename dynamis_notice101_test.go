package main

import (
	"os"
	"strings"
	"testing"
)

// v0.10.2: Dynamis rodando com cabo/derivacao solta nao mostra o
// aviso grande central de "Reconectando aparelho" (contagem do
// reset curto nem fallback fechar/reabrir); o aviso fica so no
// rodape, ao lado da FC estimada. Recuperacao curta da v0.10.0
// inalterada; detectar/calibrar/erro continuam com aviso grande.
func TestDynamisCaboSoltoSemAvisoGrande(t *testing.T) {
	if appVersion != "0.19.12" {
		t.Errorf("appVersion = %q, quer 0.19.12", appVersion)
	}
	b, err := os.ReadFile("ui.html")
	if err != nil {
		t.Fatal(err)
	}
	ui := string(b)
	for _, want := range []string{
		"function dynamisLooseRecovery(st)",
		"st.device==='dynamis'",
		"st.dynamis_recovery_stage>0",
		"st.dynamis_short_resetting",
		"st.dynamis_short_reset_evaluating",
		// sem cartao central rodando nem conectando (fallback)
		"if(dynamisLooseRecovery(st)&&(st.state==='rodando'||st.state==='conectando'))\n    return null;",
		// e sem "pronto" ao recuperar
		"noticeWasBusy=false;noticeReadyUntil=0;noticeSettleTotal=0;",
		// aviso no rodape, ao lado da FC estimada
		"' · FC estimada: '",
		"tentando recuperar sem fechar a porta",
		"ATENÇÃO: ",
		// aviso grande continua existindo para os outros casos
		"Reconectando aparelho…",
		"Detectando aparelho…",
		"calibrando…",
		"Aparelho não encontrado",
	} {
		if !strings.Contains(ui, want) {
			t.Errorf("ui.html sem %q", want)
		}
	}
	// a guarda vem antes dos ramos que montam o cartao central
	guard := strings.Index(ui, "return null; // cabo solto no Dynamis")
	busy := strings.Index(ui, "title:'Reconectando aparelho…'")
	if guard < 0 || busy < 0 || guard > busy {
		t.Errorf("guarda do cabo solto fora de ordem: guard=%d busy=%d", guard, busy)
	}
}
