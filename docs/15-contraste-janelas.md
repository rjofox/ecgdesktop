# Contraste em todas as janelas (v0.18.1)

Relatado no teste em computador: botão **Cancelar** com fundo
branco e texto invisível na janela Novo Exame; dados do
paciente invisíveis na tela **Salvar exame** (só apareciam
selecionando com o mouse); o mesmo em **Imprimir traçado** e
**Voltar**.

Causa: o tema escuro da v0.15.0 trocou a cor do texto para
branco (`--text`), mas estilos antigos continuaram com fundo
claro: `button.secondary` (`#e7eef3`) e os campos do paciente
(`.exam-patient .field`, `#f8fafc`). Branco sobre claro some.

Correção, em todas as janelas (executável `ui.html`, web da
Unidade `piloto.html`, Gestão `gestao.html` e o layout exato):

- Botão secundário azul-marinho com texto branco e borda —
  vale para Cancelar, Voltar, Imprimir traçado, Excluir
  registro, Fechar, Procurar e sair do quiosque.
- Campos do paciente escuros com nome/valor em branco e
  rótulo azul-claro.
- Painéis Configuração, Novo Exame, Salvar exame, Opções
  avançadas, Diagnóstico e confirmação no mesmo fundo escuro.
- Aviso de atualização: fundo amarelo claro com texto escuro.
- Caixa de FC vazia escura; selos coloridos da web com texto
  escuro; selo PILOTO com texto escuro no amarelo.
- Placeholders, opções de seleção, autofill, links, erros e
  botões desativados legíveis; `color-scheme: dark` para os
  controles nativos (calendário, listas).

Regra que fica: fundo escuro pede texto claro; fundo claro,
texto escuro. O teste `contraste181_test.go` trava as regras.

Snapshot da v0.18.0 antes:
`ECG-Snapshot-v0.18.0-antes-contraste.zip`.
