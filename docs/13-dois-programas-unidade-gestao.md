# Dois programas: Unidade e Gestão (v0.17.0)

Snapshot antes: `ECG-Snapshot-v0.16.1-antes-dois-programas.zip`.

O sistema virou **dois programas separados**, cada um com seu
login e sua tela:

## 1. Programa da Unidade — quem faz o exame

- Endereço: `/` ou `/unidade` (`piloto.html`); no computador da
  unidade, o executável/serviço local de sempre, com o atalho
  **Abrir ECG Unidade**.
- Quem usa: o enfermeiro na unidade.
- Login: **nome da unidade + senha da unidade** — nunca por
  funcionário do cliente. Demonstração: `unidade1`/`unidade2`,
  senha `unidade123`.
- Faz: cadastro do paciente, traçado ao vivo com trava sem
  aparelho, **Registrar** o traçado de 10 s, salvar/enviar o
  exame (`.ecgpack`), histórico da própria unidade, manual e
  Suporte (drivers/conferência do aparelho).
- Conta interna (suporte/médico/administração) **não entra**
  aqui: o login recusa e manda para o programa de Gestão.

## 2. Programa de Gestão — Suporte, Médico e Administração

- Endereço: `/gestao` (`gestao.html`), com o atalho **Abrir ECG
  Gestão**. Não faz exame e não fala com aparelho.
- Login interno: `suporte`, `medico` ou `diretoria`
  (administração), senhas de demonstração no LEIAME-PILOTO.
  Conta de unidade **não entra** aqui.
- **Painel:** exames registrados, aguardando laudo e laudados,
  e exames por unidade e dia — sem dado de paciente.
- **Alertas** (Suporte e Administração): aparelho/serviço
  offline, envio do alerta (webhook do operador) e, só para o
  Suporte, atualização do serviço em massa preparada.
- **Histórico:** exames por unidade, data, situação e envio —
  sem nome nem CPF de paciente. Só o **Médico** abre o traçado
  de um exame do histórico, para ver; este programa não
  interpreta ECG nem assina laudo (fila e laudo continuam na
  plataforma da empresa).
- **Perfis:** o que cada perfil faz e em qual programa entra;
  a lista de contas (sem senha/hash) só para Suporte e
  Administração.

## Regras que continuam

- Exame novo só em `.ecgpack`; sem aparelho, o programa da
  Unidade fica travado, sem traçado sintético.
- Auditoria identifica a **unidade**, não funcionário.
- Produção: nome/senha de cada unidade e contas internas
  definidos pelo operador, demonstração fora, HTTPS com
  domínio/certificado da empresa.
