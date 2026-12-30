# Suporte integrado: presença e tela inteira (v0.19.0)

Na aba **Acesso Remoto** da Gestão (só Suporte):

- **Online/offline pelo serviço em segundo plano**: o agente da
  unidade — o mesmo serviço que liga o site ao aparelho —
  manda sinal de vida contínuo e informa a unidade, se inicia
  junto com o Windows/Linux e se a tela remota (RustDesk) está
  disponível. A lista atualiza sozinha a cada 5 segundos e
  mostra o último sinal quando está offline.
- **Iniciar com o Windows**: o serviço da unidade sobe no
  logon em segundo plano, sem abrir navegador e sem botão de
  desligar no uso normal. A Gestão mostra esse estado por
  unidade ("inicia com o Windows" ou o aviso contrário).
- **Conectar vendo a área de trabalho inteira**: cadastre o
  **ID RustDesk** da unidade (o número que aparece no RustDesk
  instalado no computador dela). Depois da autorização —
  aprovação na tela da unidade ou senha não supervisionada —
  e com a unidade online, o botão **Conectar — área de
  trabalho inteira** abre o RustDesk do computador do suporte
  já nesse ID. Na unidade, o serviço mantém o RustDesk ativo
  em segundo plano, se instalado, para conectar sempre que a
  unidade estiver online.
- A senha nunca vai na URL nem no registro. Se o RustDesk
  pedir senha, o técnico digita a senha da unidade; no modo
  aprovação, a unidade aprova na tela dela.
- Toda tentativa e toda conexão de tela ficam registradas:
  quem do suporte, unidade, modo, motivo, hora e resultado,
  sem dado de paciente. Unidade offline ou sessão sem
  autorização não conecta a tela.

Pré-requisitos na unidade: RustDesk instalado (servidor
próprio da empresa em produção), serviço do ECG em segundo
plano rodando e nome da unidade configurado igual ao cadastro
da Gestão. No computador do suporte: RustDesk instalado.

Snapshot da v0.18.0 antes:
`ECG-Snapshot-v0.18.0-antes-contraste.zip`.
