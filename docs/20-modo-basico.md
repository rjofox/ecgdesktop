# Modo básico (v0.19.3)

- **Opção em Configuração** (executável: Opções avançadas; web da
  Unidade: Opções avançadas): **Habilitar o modo básico**.
  Desligado por padrão; a escolha fica salva e vale ao reabrir.
- Com o modo básico ligado, **somem o painel lateral**
  (Qualidade do Sinal, FC, Dispositivo e Parâmetros) e o
  **rodapé de medidas/filtros** (FC, PR, QRS, QT, QTc, eixos,
  filtros e zoom). O **traçado cobre toda essa área**, maior,
  mantendo menu, botões grandes, barra do paciente/exame e a
  barra de status de baixo.
- É só exibição: registrar, salvar, imprimir e enviar continuam
  iguais, e o exame continua só em `.ecgpack`. Desmarcar em
  Configuração volta ao layout completo, com painel e rodapé.
- Snapshot da v0.19.2 antes:
  `ECG-Snapshot-v0.19.2-antes-modo-basico.zip`.
- **Instância única**: abrir o programa de novo com ele já aberto
  (inclusive minimizado, ocupando a porta local) não tenta a porta
  de novo nem abre segunda cópia: a janela existente é restaurada
  e trazida para frente, com o aviso **"O ECG Desktop já está
  aberto"** na tela por 10 segundos.
