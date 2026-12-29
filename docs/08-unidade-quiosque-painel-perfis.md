# Unidade, quiosque, painel e perfis (v0.13.0)

- **Impressora por unidade:** Configuração → Pastas: nome da
  unidade e impressora exata. Ao imprimir, o PDF vai direto
  para ela; sem impressora, abre no visualizador como antes.
- **Modo quiosque:** Configuração → Pastas: travar em tela
  cheia, sair só com PIN do suporte (guardado só com hash).
- **PDF assinado preparado:** o PDF exportado registra o hash
  SHA-256. Assinatura de verdade usa `ECG_PDF_SIGN_CMD` e o
  certificado do operador (`Assinar-PDF-ECG.bat`). Sem
  certificado, nenhum PDF é chamado de assinado.
- **Painel da diretoria:** exames por unidade e dia, sem dado
  de paciente (`/api/painel/resumo`).
- **Alerta de aparelho offline:** suporte/diretoria veem
  agentes sem sinal; webhook do operador em
  `ECG_ALERTA_WEBHOOK_URL`, limiar em `ECG_ALERTA_OFFLINE_MIN`.
- **Atualização em massa preparada:** suporte define
  `ECG_ATUALIZACAO_VERSAO`, `ECG_ATUALIZACAO_URL` e
  `ECG_ATUALIZACAO_SHA256`; sem manifesto completo, nada é
  empurrado. Nunca atualiza gravando exame.
- **Perfis:** enfermeiro faz exame; médico e diretoria veem o
  painel; suporte vê painel, alertas e atualização em massa.
  Demonstração: enfermeiro/medico/suporte/diretoria com senha
  do perfil + 123. Produção: login real do operador, demo fora.
- Sem dois monitores. Exame novo só em `.ecgpack`.
