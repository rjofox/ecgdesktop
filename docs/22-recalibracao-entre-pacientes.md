# Recalibração curta entre pacientes (v0.19.5)

Problema relatado em teste real: um cabo estava com defeito, foi
trocado por outro bom e o defeito parecia passar para o cabo novo;
no programa do fabricante funcionava e, fechando e reabrindo o
nosso, a leitura voltava normal. Era estado preso da sessão:
calibração/front-end assentado com o cabo ruim, trava de eletrodo
solto e buffer com amostras do cabo ruim.

## O que mudou

- **Novo Exame recalibra sempre**, entre um paciente e outro, sem
  fechar o programa: para a sessão, limpa trava e buffer, refaz
  handshake e **calibração completa** do aparelho (WinCardio
  v5/v6/Rev 2; no Dynamis, reinicia a sessão/stream). O cadastro
  do paciente abre enquanto recalibra.
- **Botão Troca de cabo** no modo **Teste de cabo** (lateral
  Qualidade do Sinal): dispara a mesma recalibração curta na hora,
  para quando trocar o cabo no meio do atendimento.
- **Aviso só no rodapé** ("Recalibrando…"), sem cartão grande no
  centro da tela. Erro de aparelho não encontrado continua com o
  aviso grande.
- **Liberação por estabilidade, sem esperar 35 s fixos:** depois de
  calibrar, mínimo de 5 s de leitura + 2 s de traçado estável nas
  12 derivações (sem saturação relevante, linha de base sem deriva
  e ruído baixo) libera o Registrar. Se não estabilizar (cabo
  ainda ruim, eletrodo solto), a espera continua até o teto de
  35 s e o aviso de qualidade/cabo continua valendo.
- Gravando um registro, a recalibração é recusada até terminar.
- Vale no executável e na web da Unidade (comando ao agente local
  e ponte do site). Exame continua só em `.ecgpack`.

## Tempo esperado

Calibração completa (alguns segundos, conforme o aparelho) + cerca
de 7 s de assentamento estável, em vez de calibração + 35 s. O
tempo real com aparelho/cabo trocado precisa ser conferido no
computador da unidade/simulador.

Snapshot da v0.19.4 antes:
`ECG-Snapshot-v0.19.4-antes-recalibracao.zip`.

## v0.19.12: contagem exibida = espera real

A contagem do aviso de preparação mostrava o caminho rápido
(~7 s) e travava em 0 enquanto a liberação só vinha no teto de
35 s sem estabilizar. Agora: sem traçado estável, conta até o
teto de 35 s; estável contando, conta até a liberação
antecipada; desestabilizou, volta ao teto. Snapshot da v0.19.11
antes: `ECG-Snapshot-v0.19.11-antes-contagem-calibracao.zip`.
