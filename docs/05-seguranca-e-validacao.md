# 5. Segurança e validação

## Nunca faça

- Não guarde exame identificável de paciente no repositório,
  nem captura, log, segredo, token ou serial de aparelho.
- Log e relatório de diagnóstico nunca levam nome, CPF ou nota
  do paciente, senha, chave/token ou serial (`diagnostico.go`
  sanitiza toda linha do relatório enviável).
- Não envie comando desconhecido ao aparelho. Só comandos
  provados do programa original, primeiro no simulador.
- Não afirme fidelidade clínica antes de comparar com o
  programa original: ordem das derivações, amplitude, tempo,
  ganho, velocidade, filtros e derivação solta.
- Não interpole nem copie outra derivação para "completar"
  um canal solto. Traçado não medido não entra em exame.
- O repositório é **privado**. Não torne público.

## Estado honesto

- Captura direta provada nos quatro aparelhos com simulador
  de paciente. Uso em paciente real exige teste controlado
  com autorização e caminho de validação/registro definido
  (software como dispositivo médico).
- Escala em mV do Dynamis ainda sem calibração.
- Linux com aparelho real ainda em validação.
- Redistribuir driver de terceiro para cliente externo pode
  exigir licença do fabricante.

## Antes de entregar uma mudança

1. `go test ./...` verde.
2. `go vet ./...` limpo (e `GOOS=windows go vet ./...`).
3. Build Windows conferido.
4. Nada de exame/log/segredo no que vai subir.
