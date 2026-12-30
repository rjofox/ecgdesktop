# Enviar exame, paciente aberto e cadastro da unidade com logotipo (v0.19.2)

- **Botão Enviar exame**: quando a API está configurada, aparece
  ao visualizar o traçado — na folha de Salvar exame e no exame
  registrado (executável) e no detalhe do exame enviado (web da
  Unidade). Sem API configurada, o botão não aparece. Na folha
  de Salvar, Enviar exame salva e já inicia o envio (se o envio
  automático já estiver ligado, não duplica). O status do envio
  continua em Configuração → API do site; falha guarda o exame
  para reenviar, como antes.
- **Aviso de exame salvo**: fica só **10 segundos** na tela
  inicial e sai sozinho depois de salvar.
- **Paciente continua aberto**: depois de visualizar o traçado e
  clicar Salvar, volta à tela inicial **sem fechar o paciente** —
  dá para registrar outro traçado do mesmo paciente. O paciente
  só fecha ao clicar **Novo Exame** (que limpa o cadastro e abre
  o novo). Na web da Unidade os campos já ficavam; agora é regra
  explícita nos dois.
- **Cadastro da unidade em Configuração**: nome da unidade e
  **logotipo opcional** (PNG ou JPG, até 512 KB), se a unidade
  tiver. O logotipo aparece **no topo da tela**, ao lado do nome
  da unidade, e **no cabeçalho da impressão** (PDF do executável
  e folha impressa da web), junto do nome da unidade. Sem
  logotipo, aparece só o nome. Dá para trocar ou remover em
  Configuração → Cadastro da unidade (executável: Pastas e modo
  assistido; web: Opções avançadas). O login continua sendo nome
  da unidade + senha da unidade.
