# Acesso remoto na Gestão e relatórios (v0.18.0)

Snapshot antes: `ECG-Snapshot-v0.17.0-antes-remoto-gestao.zip`.

A conversa/projeto do **motor** de acesso remoto continua
separada. Nesta versão a função foi **integrada na Gestão para
ver como ficaria**, sem misturar os projetos:

## Suporte — aba Acesso Remoto (só Suporte)

- Lista as unidades cadastradas para acesso remoto, com endereço
  de acesso e modo de entrada de cada uma:
  - **Aprovação na tela da unidade**: o suporte solicita com o
    motivo; a unidade aprova ou recusa na tela dela
    (`GET /api/cliente/remoto`, `POST /api/cliente/remoto/decidir`).
    O pedido vale 5 minutos.
  - **Senha não supervisionada**: entra com a senha da unidade,
    conferida na hora. A senha fica guardada só com hash salgado
    (`acesso-remoto.json`, permissão 0600) e nunca é mostrada.
- Cadastro/edição de unidade de acesso remoto na própria aba.
  Modo não supervisionado exige senha definida.
- **Toda tentativa fica registrada**: quem do suporte, unidade,
  endereço, modo, motivo, hora, resultado (aguardando aprovação,
  autorizada, recusada, encerrada, expirada) e detalhe. Sem dado
  de paciente e sem senha no registro nem no log.
- Sessão autorizada pode ser encerrada pelo suporte; sem encerrar,
  encerra sozinha após 2 horas.
- Demonstração: `unidade1` por aprovação; `unidade2` não
  supervisionada com senha de demonstração `remoto123` — **trocar
  em produção**, junto com as senhas de demonstração dos logins.

**Limite honesto:** autorizar aqui registra e libera a sessão; a
tela da unidade em si é aberta pelo motor de acesso remoto do
projeto separado, ainda não ligado neste programa. Nenhuma sessão
é marcada como "tela aberta" sem esse motor.

## Administração — aba Relatórios (Administração e Suporte)

- Exames por unidade, dia e mês; por situação e por envio.
- Acessos remotos por unidade, por suporte, por resultado e por
  modo; aparelhos offline agora.
- Exportação **CSV** (`/api/gestao/relatorios?formato=csv`).
- Sem nome nem CPF de paciente. Médico não vê Acesso Remoto nem
  Relatórios; unidade não entra na Gestão.

## Regras que continuam

- Login da unidade é nome da unidade + senha da unidade, nunca
  funcionário do cliente.
- Exame novo só em `.ecgpack`; sem aparelho, Unidade travada.
- Produção: senhas próprias por unidade (login e não
  supervisionada), HTTPS com domínio/certificado da empresa e
  autorização formal para acesso remoto às unidades.
