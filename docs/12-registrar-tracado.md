# 12. Registrar o traçado (v0.16.1)

A função de capturar o traçado mudou de nome para ficar mais
clara para quem opera: **Gravar** virou **Registrar**, no
executável e na web.

- Botão grande: **Registrar**.
- Menu Exame (desktop): **Registrar traçado (10 s)**.
- Menu Exame (web): **Registrar traçado (10 s) e enviar**.
- Atalho: **Ctrl+R** (Ctrl+G continua funcionando como alias).
- Avisos acompanham: "Pronto para registrar", "Registrando
  traçado…", "Qualidade do sinal antes de registrar",
  "Abrir exame registrado".
- Endereço web novo `/api/cliente/exames/{id}/registrar`; o
  antigo `/gravar` continua aceito por compatibilidade.
- Snapshot da v0.16.0 antes:
  `ECG-Snapshot-v0.16.0-antes-registrar.zip`.
- Só `.ecgpack` para exame novo, como antes.
