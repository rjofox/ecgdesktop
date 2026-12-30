# ECG Desktop — WinCardio / Dynamis

Programa de computador que captura ECG direto de quatro
aparelhos (Dynamis, WinCardio v5, Micromed v6 e Rev 2), sem o
programa do fabricante: tela ao vivo das 12 derivações, registrar
traçado de 10 s, salvar em `.ecgpack`, imprimir em PDF e
enviar para uma API configurada. Também inclui um serviço
local que liga um site ao aparelho.

## Requisitos mínimos

- Windows 10/11 64 bits atualizado, Microsoft Edge WebView2
  Runtime, processador de 2 núcleos ou mais, 4 GB de RAM
  (8 GB recomendado), 500 MB livres mais espaço para exames,
  tela 1280×720 ou maior (1920×1080 recomendado) e 1 porta USB
  livre para o aparelho (Dynamis/WinCardio v5/v6/Rev 2) com o
  driver do modelo instalado.
- Internet só para enviar à API/site; sem internet o exame
  fica na fila e reenvia sozinho. Impressora opcional.
- Web/piloto: navegador atual no computador do aparelho com o
  serviço local ligado; Linux 64 bits atual suportado.
- Abaixo disso não foi testado.

## Comece por aqui

Guia de leitura para quem está chegando, em capítulos curtos:
**[docs/README.md](docs/README.md)**

1. [Começando](docs/01-comecando.md) — compilar e testar
2. [Arquitetura](docs/02-arquitetura.md) — onde fica cada parte
3. [Aparelhos e protocolos](docs/03-aparelhos-e-protocolos.md)
4. [Fluxo do exame, API e piloto](docs/04-fluxo-exame-api-piloto.md)
5. [Segurança e validação](docs/05-seguranca-e-validacao.md)
6. [Calibração, comparação e PC limpo](docs/06-calibracao-comparacao-pc-limpo.md)
7. [Assinatura, backup, qualidade, manual e vídeo](docs/07-assinatura-backup-qualidade.md)
8. [Unidade, quiosque, painel e perfis](docs/08-unidade-quiosque-painel-perfis.md)
9. [Assinatura completa e treinamento](docs/09-assinatura-e-treinamento.md)
10. [Layout da imagem e remoção do vídeo](docs/10-layout-sem-video.md)
11. [Layout exatamente como a imagem](docs/11-layout-exato-imagem.md)
12. [Registrar o traçado](docs/12-registrar-tracado.md)
13. [Dois programas: Unidade e Gestão](docs/13-dois-programas-unidade-gestao.md)
14. [Acesso remoto na Gestão e relatórios](docs/14-remoto-gestao-relatorios.md)
15. [Contraste em todas as janelas](docs/15-contraste-janelas.md)
16. [Suporte integrado: presença e tela inteira](docs/16-suporte-presenca-tela-inteira.md)
17. [Filtro no exame registrado](docs/17-filtro-exame-registrado.md)
18. [Unidade no topo, filtro padrão, derivação ampliada e impressora](docs/18-unidade-filtro-zoom-impressora.md)
19. [Enviar exame, paciente aberto e cadastro da unidade com logotipo](docs/19-enviar-exame-paciente-unidade-logo.md)
20. [Modo básico](docs/20-modo-basico.md)
21. [Teste de cabo](docs/21-teste-de-cabo.md)
22. [Recalibração curta entre pacientes](docs/22-recalibracao-entre-pacientes.md)

```bash
go test ./...   # suíte completa
go vet ./...
GOOS=windows GOARCH=amd64 go build -mod=vendor -ldflags "-H=windowsgui" -o ECGDesktop.exe .
```

Abaixo fica o histórico detalhado de cada versão, do mais
recente para o mais antigo.

---

## v0.19.14: folha do registro preenchendo a célula

- Snapshot da v0.19.13 antes:
  `ECG-Snapshot-v0.19.13-antes-folha-registro.zip`.
- Correção da visualização do registro antes de enviar/imprimir:
  a folha usava a taxa bruta do aparelho (1200 Hz no Dynamis)
  sobre amostras já reduzidas a ~300 Hz pelo servidor, e o
  traçado ocupava só 1/4 da largura da célula, com o resto
  vazio. Agora usa a taxa das amostras exibidas
  (`view_rate_hz`) e o terço do registro preenche a célula a
  25 mm/s, na escala de leitura do WinCardio. Mesmo acerto na
  derivação ampliada salva e no filtro do exame registrado.
  A web já estava certa. Só `.ecgpack`.

## v0.19.13: impressão estilo WinCardio

- Snapshot da v0.19.12 antes:
  `ECG-Snapshot-v0.19.12-antes-impressao-wincardio.zip`.
- Folha de impressão redesenhada a partir das fotos da nossa
  impressão e da do WinCardio: **escala física fixa no papel**
  (258 mm de largura no A4 paisagem), **um terço sequencial do
  registro por coluna** (~3,33 s), grade **pontilhada leve de
  1 mm** com linhas de 5 mm, fundo branco, **rótulo simples
  preto** ("V1  10") sem caixa azul/preta e traçado preto fino
  em alta resolução (3000x2080). Assim **25 mm/s e 10 mm/mV
  valem impressos**; antes os 10 s inteiros eram espremidos em
  cada célula. Desktop e web; Dynamis segue em contagens.

## v0.19.12: contagem da calibração bate com a espera real

- Snapshot da v0.19.11 antes:
  `ECG-Snapshot-v0.19.11-antes-contagem-calibracao.zip`.
- A **contagem regressiva** do aviso de preparação do WinCardio
  (v5/v6/Rev 2) mostrava o caminho rápido (~7 s) e **travava em
  0** enquanto o aviso só sumia no teto de 35 s sem estabilizar.
  Agora a contagem é a **espera real**: sem traçado estável conta
  até o teto de 35 s; com o traçado estável contando, conta até
  a liberação antecipada; se desestabilizar, volta ao teto.
  Desktop e web, aviso central e rodapé.

## v0.19.11: ajuste fino da barra do Teste de cabo

- Snapshot da v0.19.10 antes:
  `ECG-Snapshot-v0.19.10-antes-ajuste-barra.zip`.
- Só a barra inferior do **Teste de cabo**: grupos mais estreitos
  na horizontal e centrados na vertical, na mesma altura do modo
  padrão; sem FC duplicada no rodapé (a FC fica ao lado do Status)
  e aviso de registro sem sobrepor a barra. **Parâmetros** e
  **Velocidade** corretos, estado só **“Pronto”**.

## v0.19.10: barra do Teste de cabo na horizontal

- Snapshot da v0.19.9 antes:
  `ECG-Snapshot-v0.19.9-antes-barra-teste-cabo.zip`.
- No modo **Teste de cabo**, a **barra inferior** fica com a
  **mesma dimensão (altura) da barra do modo normal**:
  **Dispositivo** e **Parâmetros** deitados na **horizontal**
  no rodapé, sem empilhar na vertical nem esticar a barra.
- A **luz verde** fica **alinhada** com o texto e o estado foi
  renomeado para só **“Pronto”**. Desktop e web, claro e escuro.

## v0.19.9: FC ao lado do Status

- Snapshot da v0.19.8 antes:
  `ECG-Snapshot-v0.19.8-antes-fc-status.zip`.
- A **frequência cardíaca** saiu do painel lateral e fica no
  quadrado da barra do paciente, **ao lado do Status**, no modo
  **normal e no básico** (coração, número, bpm, regularidade e
  mini traçado). As demais funções laterais (Qualidade do
  Sinal, Dispositivo e Parâmetros) continuam como estavam.
  Desktop e web, claro e escuro.

## v0.19.8: FC no modo básico

- Snapshot da v0.19.7 antes:
  `ECG-Snapshot-v0.19.7-antes-fc-basico.zip`.
- No **modo básico**, a **frequência cardíaca** aparece na barra
  do paciente, **à esquerda do Status** (coração, número e bpm),
  já que o painel lateral e o rodapé somem nesse modo. Fora do
  modo básico, nada muda. Desktop e web, claro e escuro.

## v0.19.7: Teste de cabo sem o boneco

- Snapshot da v0.19.6 antes:
  `ECG-Snapshot-v0.19.6-antes-sem-boneco.zip`.
- No modo **Teste de cabo**, retirado o boneco com as marcações
  de posição do corpo (RA/LA/LL/RL/V1–V6 no desenho). Ficam o
  alerta de cabo danificado, o botão Troca de cabo, a lista
  Contato de eletrodos, a qualidade geral e a recomendação.
  Layout principal e demais modos sem alteração. Só exibição;
  exame só em `.ecgpack`.
- **Modo claro em todas as janelas/submenus**: Configuração
  (aba ativa clara, sem bloco azul), Novo Exame, Salvar,
  Opções avançadas, Diagnóstico, confirmação e derivação
  ampliada claras, desktop e web. Rótulos das derivações
  (DI, DII, V1…) com **fundo branco e nome preto** no modo
  claro (solto continua vermelho de alerta).
- **Configuração sempre abre rolada no topo**, desktop e web.

## v0.19.5: Recalibração curta entre pacientes

- Snapshot da v0.19.4 antes:
  `ECG-Snapshot-v0.19.4-antes-recalibracao.zip`.
- **Novo Exame recalibra sempre** entre um paciente e outro, sem
  fechar o programa: limpa trava/buffer do cabo anterior e refaz
  handshake + calibração completa (Dynamis reinicia a sessão).
  Corrige o defeito que persistia após trocar o cabo e só sumia
  fechando/reabrindo.
- **Botão Troca de cabo** no modo Teste de cabo dispara a mesma
  recalibração curta.
- **Aviso só no rodapé** ("Recalibrando…"), sem cartão grande.
- Liberação por estabilidade: mínimo de 5 s + 2 s de traçado
  estável após calibrar, sem esperar os 35 s fixos; sem
  estabilizar, teto de 35 s e aviso de qualidade continua.

## v0.19.4: Teste de cabo

- Snapshot da v0.19.3 antes:
  `ECG-Snapshot-v0.19.3-antes-teste-cabo.zip`.
- **Teste de cabo em Configuração** (junto ao modo básico,
  executável e web da Unidade), desligado por padrão e
  persistido. Desabilitado, **layout principal preservado**.
  Habilitado: lateral só Qualidade do Sinal com alerta de cabo
  danificado, contato/posição dos eletrodos e qualidade geral;
  FC lateral fora; Dispositivo e Parâmetros no rodapé;
  derivações como estavam. Suspeita por derivação isolada
  saturada/plana/ruidosa — verificar cabo e contato, não é
  confirmação. Só exibição; exame só em `.ecgpack`.

## v0.19.3: Modo básico

- Snapshot da v0.19.2 antes:
  `ECG-Snapshot-v0.19.2-antes-modo-basico.zip`.
- **Modo básico em Configuração** (executável e web da Unidade,
  Opções avançadas), desligado por padrão e persistido: esconde
  o painel lateral (Qualidade do Sinal, FC, Dispositivo e
  Parâmetros) e o rodapé de medidas/filtros; o **traçado cobre
  toda a área** dos dois. Só exibição; exame só em `.ecgpack`.
- **Instância única**: abrir de novo com o programa já aberto
  (minimizado, ocupando a porta) não tenta a porta de novo:
  restaura e traz a janela existente para frente, com aviso
  "já está aberto" na tela.

## v0.19.2: Enviar exame, paciente aberto e logotipo da unidade

- Snapshot da v0.19.1 antes:
  `ECG-Snapshot-v0.19.1-antes-enviar-exame.zip`.
- Com a **API configurada**, aparece o botão **Enviar exame** ao
  visualizar o traçado: folha de Salvar exame e exame registrado
  (executável) e detalhe do exame (web da Unidade). Sem API
  configurada, não aparece.
- O aviso de exame salvo fica só **10 segundos** e sai sozinho.
- Depois de visualizar o traçado e clicar **Salvar**, volta à
  tela inicial **sem fechar o paciente**; ele só fecha ao clicar
  **Novo Exame**.
- **Cadastro da unidade em Configuração**: nome da unidade e
  logotipo opcional (PNG/JPG até 512 KB), mostrado no topo da
  tela e no cabeçalho da impressão (PDF e folha da web).

## v0.19.1: Unidade no topo, filtro padrão, derivação ampliada e impressora

- Snapshot da v0.19.0 antes:
  `ECG-Snapshot-v0.19.0-antes-unidade-filtro.zip`.
- Topo mostra **Unidade: nome da unidade** no lugar de
  "Médico não configurado" (executável e web).
- Traçado salvo abre somente com **Filtro 60Hz** habilitado;
  **Filtro Muscular desativado** por padrão.
- **Clique numa derivação amplia** como antes: na tela
  principal com o traçado **ao vivo passando** (não parado) e
  no traçado salvo (folha de Salvar exame, exame registrado,
  web da Unidade e Gestão).
- **Impressora em Configuração**: lista as impressoras do
  computador, escolhe qual imprime o traçado e testa com
  página de teste sem paciente (executável e web da Unidade).

## v0.19.0: suporte integrado na Gestão + contraste

- Snapshot da v0.18.0 antes:
  `ECG-Snapshot-v0.18.0-antes-contraste.zip`.
- **Unidade online/offline pelo serviço em segundo plano** na
  aba Acesso Remoto da Gestão (só Suporte): presença pelo
  sinal de vida do agente da unidade, último sinal, se inicia
  junto com o Windows e se a tela remota está disponível,
  atualizando sozinha a cada 5 s.
- **Iniciar com o Windows**: o serviço da unidade sobe no
  logon em segundo plano, sem abrir navegador (como já era),
  e agora a Gestão mostra esse estado por unidade.
- **Conectar vendo a área de trabalho inteira**: cadastro do
  ID RustDesk da unidade; com a sessão autorizada (aprovação
  na tela da unidade ou senha não supervisionada) e a unidade
  online, o botão **Conectar — área de trabalho inteira** abre
  o RustDesk do computador do suporte já no ID da unidade.
  Na unidade, o serviço mantém o RustDesk ativo em segundo
  plano, se instalado. Senha nunca vai na URL nem no registro;
  toda conexão de tela fica registrada.
- **Contraste em todas as janelas** (relatado no teste em
  computador): Cancelar, Voltar e Imprimir traçado visíveis e
  dados do paciente legíveis em Salvar exame — detalhe abaixo
  no capítulo 15 dos docs.
- **Filtro no exame registrado**: visualizar o traçado salvo
  também com filtro 60Hz/Muscular (abre com os filtros da
  leitura ao vivo), com opção dentro da visualização para
  desmarcar e ver o bruto — no executável, na web da Unidade,
  na Gestão e na folha de Salvar exame. Só visualização; o
  arquivo continua bruto.
- Testes novos `remoto190_test.go`, `contraste181_test.go` e
  `filtro_salvo190_test.go`.
- Aguardando aprovação dos prints reais antes de subir ao
  GitHub.

## v0.18.1: contraste em todas as janelas (incluído na v0.19.0)

- Snapshot da v0.18.0 antes:
  `ECG-Snapshot-v0.18.0-antes-contraste.zip`.
- Correção relatada no teste em computador: botão **Cancelar**
  com fundo branco e texto invisível, dados do paciente
  invisíveis na tela **Salvar exame**, e o mesmo em **Imprimir
  traçado** e **Voltar**.
- Causa: o tema escuro da v0.15.0 trocou o texto para branco,
  mas botões secundários e campos claros antigos continuaram
  com fundo claro.
- Correção em todas as janelas (executável, web da Unidade e
  Gestão): botão secundário azul-marinho com texto branco,
  campos do paciente escuros com texto branco, aviso de
  atualização com texto escuro no fundo amarelo, placeholders,
  opções de seleção, botões desativados e links legíveis.
- Teste novo `contraste181_test.go` trava as regras.
- Aguardando aprovação do print real antes de subir ao GitHub.

## v0.18.0: acesso remoto na Gestão e relatórios da Administração

- Snapshot da v0.17.0 antes:
  `ECG-Snapshot-v0.17.0-antes-remoto-gestao.zip`.
- O projeto/conversa do motor de acesso remoto continua
  separado; aqui a função foi integrada na Gestão para ver como
  ficaria.
- **Suporte — aba Acesso Remoto** (só Suporte): unidades
  cadastradas com endereço de acesso e modo de entrada —
  aprovação na tela da unidade (pedido vale 5 minutos) ou senha
  não supervisionada da unidade (só hash guardado, nunca
  mostrada). Cadastro/edição na própria aba. Toda tentativa
  fica registrada (suporte, unidade, modo, motivo, hora e
  resultado), sem dado de paciente e sem senha no registro/log.
  Demonstração: `unidade1` por aprovação, `unidade2` não
  supervisionada com senha de demonstração (trocar em produção).
- **Administração — aba Relatórios** (Administração e Suporte):
  exames por unidade/dia/mês, situação e envio; acessos remotos
  por unidade/suporte/resultado/modo; aparelhos offline;
  exportação CSV. Sem nome/CPF. Médico não vê as duas abas.
- Limite honesto: autorizar registra e libera a sessão; a tela
  da unidade é aberta pelo motor do projeto separado, ainda não
  ligado aqui — nenhuma sessão é marcada como tela aberta.
- Detalhe em [docs/14](docs/14-remoto-gestao-relatorios.md).
  Só `.ecgpack`.

## v0.17.0: dois programas — Unidade e Gestão

- Snapshot da v0.16.1 antes:
  `ECG-Snapshot-v0.16.1-antes-dois-programas.zip`.
- **Programa da Unidade** (`/` e `/unidade`, atalho Abrir ECG
  Unidade): o enfermeiro faz o exame, login com nome da unidade
  e senha da unidade, nunca por funcionário do cliente.
- **Programa de Gestão** separado (`/gestao`, atalho Abrir ECG
  Gestão): Suporte, Médico e Administração, com painel (exames
  por unidade/dia, sem dado de paciente), alertas de aparelho
  offline, histórico por unidade (sem nome/CPF; só o Médico vê
  o traçado) e perfis/contas.
- Login separa os programas: conta de unidade não entra na
  Gestão e conta interna não entra na Unidade.
- Detalhe em [docs/13](docs/13-dois-programas-unidade-gestao.md).
  Só `.ecgpack`.

## v0.16.1: Gravar virou Registrar

- Snapshot da v0.16.0 antes:
  `ECG-Snapshot-v0.16.0-antes-registrar.zip`.
- A função de capturar o traçado chama-se **Registrar** no
  desktop e na web: botão, menu Exame (Registrar traçado
  (10 s); na web, e enviar), avisos, manual e documentos.
- Atalho **Ctrl+R** (Ctrl+G continua como alias). Endereço
  web `/registrar`, com `/gravar` aceito por compatibilidade.
- Detalhe em [docs/12](docs/12-registrar-tracado.md). Só
  `.ecgpack`.

## v0.16.0: layout exatamente como a imagem, com as funções dela

- Snapshot da v0.15.0 antes: `ECG-Snapshot-v0.15.0-antes-layout-exato.zip`.
- Desktop e web idênticos (`layout_exato.js`): menus funcionais,
  botões grandes, aparelho/médico/relógio, barra paciente/exame/
  status, grade 4×3 azul + D2 Ritmo, painel lateral e rodapé.
- Qualidade do Sinal só aparece se habilitada em Configuração
  (persistido). FC/regularidade/mini D2 reais; bateria
  indisponível (aparelho não informa); memória = espaço livre
  real; Parâmetros velocidade/ganho/formato funcionais e salvos.
- PR/QRS/QT/QTc/eixos calculados do sinal ao vivo; sem sinal
  válido, `--`. Filtros rede/muscular/automático/baseline/notch,
  busca, zoom e grade funcionais, só na exibição.
- Cadastro com ID, médico solicitante e indicação; médico
  responsável/CRM em Configuração. Sem vídeo. Só `.ecgpack`.
- Detalhe em [docs/11](docs/11-layout-exato-imagem.md).

## v0.15.0: layout da imagem e sem vídeo de treinamento

- Snapshot da v0.14.0 antes: `ECG-Snapshot-v0.14.0-antes-layout.zip` e branch `snapshot-v0.14.0-antes-layout`.
- Desktop igual à imagem de referência: azul-marinho, botões grandes, paciente/status, grade 4×3 azul com traçado branco, D2 de ritmo, painel lateral de qualidade/parâmetros e rodapé. Web no mesmo visual.
- Vídeo de treinamento removido do programa e dos pacotes; manual mantido. Só `.ecgpack`.

## v0.14.0: assinatura completa preparada e treinamento

- Snapshot da v0.13.0 antes:
  `ECG-Snapshot-v0.13.0-antes-melhorias.zip` e branch
  `snapshot-v0.13.0-antes-melhorias` no GitHub público.
- Certificado de assinatura preparado completo para
  instalador e PDF, sem inventar certificado:
  `GUIA-ASSINATURA.txt` e `docs/09` (compra OV/EV e
  ICP-Brasil A1/A3, instalação, token/HSM),
  `Assinar-Tudo-ECG.bat`, `Verificar-Assinatura-ECG.bat`,
  `Assinar-PDF-ECG.bat` e teste com certificado local
  autoassinado marcado TESTE — NÃO VÁLIDO PARA PRODUÇÃO
  (`Gerar-Certificado-TESTE-ECG.bat` /
  `gerar-certificado-teste-ecg.sh`), verificado localmente.
- Treinamento gravado para unidades: vídeo de 96 s dentro
  do programa (botão Vídeo de treinamento, executável e
  web) e arquivo separado `Treinamento-Unidades-ECG.mp4`
  com `ROTEIRO-TREINAMENTO-UNIDADES.txt` nos pacotes, sem
  dado de paciente. Só `.ecgpack`.

## v0.13.0: unidade, quiosque, painel e perfis

- Snapshot da v0.12.0 antes: `ECG-Snapshot-v0.12.0-antes-melhorias.zip`
  e branch `snapshot-v0.12.0-antes-melhorias` no GitHub público.
- Impressora configurada por unidade e modo quiosque com PIN
  do suporte, em Configuração → Pastas.
- PDF assinado preparado: hash SHA-256 registrado; assinatura
  com certificado do operador (`ECG_PDF_SIGN_CMD`,
  `Assinar-PDF-ECG.bat`), nenhum certificado inventado.
- Web: painel da diretoria (exames por unidade/dia, sem
  paciente), alerta de aparelho offline com webhook do
  operador, atualização do serviço em massa preparada com
  manifesto e hash, acesso por perfil
  unidade (nome+senha da unidade)/médico/suporte/diretoria.
- Sem dois monitores. Exame novo só em `.ecgpack`.

Protótipo v0.13.0 do programa de computador de captura de ECG (24–28/12/2026).

## v0.12.0: snapshot da v0.11.1 + melhorias sugeridas

- Antes de mexer, a v0.11.1 ficou guardada à parte:
  `ECG-Snapshot-v0.11.1-antes-melhorias.zip` (fonte + pacotes
  + LEIAME-RESTAURAR + hashes) e branch
  `snapshot-v0.11.1-antes-melhorias` no GitHub público.
- Assinatura digital preparada: `Assinar-ECG-Desktop.bat`
  assina com `signtool` quando houver certificado de
  assinatura de código (variáveis do operador, nada no
  repositório). Sem certificado, o Windows avisa editor
  desconhecido e o programa funciona igual.
- Backup automático: ao salvar, cópia do `.ecgpack` na
  pasta de backup (Configuração → Pastas; web por
  `ECG_BACKUP_DIR`). Falha de backup avisa, não desfaz.
- Qualidade do sinal antes de gravar: painel verde/
  amarelo/vermelho por derivação no rodapé, executável e
  web, com o eletrodo a conferir. Não interpreta o ECG.
- Atalhos: Ctrl+N novo exame, Ctrl+G gravar, Ctrl+S
  salvar, Ctrl+P imprimir, Ctrl+M manual.
- Modo apresentação: oculta dados do paciente na tela.
- Manual do enfermeiro em 1 página (botão Manual,
  imprimível, com desenho dos eletrodos) e vídeo curto de
  treinamento dentro do programa (32 s, sem dado de
  paciente). Sem `.WXML`/`.FWC` novos; só `.ecgpack`.

## v0.11.1: HTTPS isolado de verificação

- Sem domínio da empresa: `Iniciar-HTTPS-Verificacao.bat`
  (Windows) ou `./iniciar-https-verificacao.sh` (Linux) sobe
  a web em `https://localhost:8443`, escutando só em
  `127.0.0.1`, com certificado autoassinado gerado neste
  computador e login de teste real (demo desligada). A senha
  de teste vem do ambiente do operador ou é gerada localmente
  em `dados-piloto/login-teste-https.txt` (0600), nunca no
  código/repositório. O navegador avisa "conexão não é
  privada": conferir o endereço, Avançado → Prosseguir para
  localhost. Não é produção nem expõe exame na rede.

## v0.11.0: eletrodo nomeado, busca, atualização, instalador

- Aviso de eletrodo solto por nome no rodapé (executável e
  web): "Confira o eletrodo V3"; nas derivações dos membros,
  nomeia os eletrodos que a formam (BD/BE/PE).
- Busca de exames por paciente/data no executável (recentes e
  salvos, alcançando exames antigos); a web já tinha.
- Aviso de versão nova: confere o canal de atualização ao
  abrir e a cada 6 h, com faixa discreta e botão em
  Configuração → Diagnóstico. Sem versão publicada, avisa
  isso sem travar nada.
- Instalador único: `Instalar-ECG-Desktop.bat` (atalhos +
  drivers assinados se a pasta coletada estiver junto) e
  `instalar-ecg-desktop.sh` no Linux, com desinstalador que
  mantém os exames.
- Web: serviço local com aviso/botão de atualização no
  Suporte, HTTPS e login de verdade preparados por ambiente
  (produção desliga a demo e recusa subir sem login real, sem
  credencial inventada), fila de envio offline com reenvio
  automático, histórico com busca paciente/data, tela
  pequena/PC fraco e auditoria da unidade que fez o exame e quando.
- Calibração do Dynamis preparada: Configuração →
  Diagnóstico analisa o registro da triangular (2 075) e
  gera o relatório com contagens/mV, sem aplicar; roteiro de
  conferência com o fabricante, comparação dos 4 aparelhos e
  teste em PC limpo em `docs/06`. Sem `.WXML`/`.FWC` novos.

## v0.10.9: `.WXML` e `.FWC` suspensos — só `.ecgpack`

A aba **Formato do exame** saiu da Configuração do executável
e da web. Exame novo sai sempre em **`.ecgpack`** (10 s
inteiros, sinal bruto e traçado decodificado), mesmo se uma
configuração antiga ainda tiver `.WXML`/`.FWC` gravado — o
valor é normalizado para `.ecgpack` ao abrir/salvar. Importar
arquivos originais `.FWC`/`.WXML` e baixar exames antigos já
gravados nesses formatos continua funcionando; só não se gera
mais exame novo neles. Motivo: o `.WXML` gerado não abre no
WinCardio original por falta da assinatura `Security` e o
`.FWC` gerado persistiu em erro de leitura no programa
original; não insistir por enquanto.

## Correção da v0.10.8: bloco final do `.FWC` pelo nº de registros

O `.FWC` corrigido da v0.10.7 (1 registro) ainda deu
"Stream read error" no WinCardio 6.0.1.1. Comparando a
estrutura completa com os 3 `.FWC` reais (3 registros cada):
cabeçalho, registros, notas RTF, tails entre registros e o
bloco final de metadados. Esse bloco também é dimensionado
pelo número de registros: nos reais são 149 bytes, contador
3 em três campos e 3 entradas de horário (uma por registro)
após o marcador "DH". A v0.10.7 gravava esse bloco fixo de
3 registros mesmo com 1 registro no cabeçalho; lendo
1 entrada, o WinCardio caía no meio das seguintes e
estourava a leitura. Agora o bloco é montado com o número
real de registros (1 registro = 107 bytes; 3 = 149, idêntico
ao template real), a data do exame vai no `int32` em
`post+39` (dias desde 30/12/1899, como nos reais; antes ia 1)
e a nota RTF usa o envelope genérico dos arquivos reais,
sem copiar texto de nota real. `FWC-antigo-para-teste.FWC`
regenerado sintético. Abertura no WinCardio original ainda
precisa ser confirmada em teste com o arquivo novo.

## Correção da v0.10.7: número de registros do `.FWC` no offset certo

O `.FWC` de teste da v0.10.6 deu "Stream read error" no
WinCardio 6.0.1.1. Comparando byte a byte esse arquivo
(53.591 bytes, 1 registro) com 3 `.FWC` reais (~159.880
bytes, 3 registros cada), a estrutura é idêntica
(cabeçalho, registro 12×2200 `int16` com `int32` 26400
antes, nota length-prefixed após cada registro, tail de
registro de 175 bytes entre registros e tail final de 149
bytes) — a única diferença estrutural era o número de
registros: nos reais ele fica no `int32` em `post+78`
(`post` = bloco de 394 bytes após o nome, ou seja
`samplecount-316`), com o byte `post+77` zerado. A v0.10.6
escrevia em `post+77`, o que zerava o `int32` em `post+78`.
Corrigido para o offset 78 (byte 77 garantido zero), FC do
primeiro registro conferida em `post+223` como nos reais, e
a nota após cada registro agora vai em RTF simples no mesmo
invólucro length-prefixed dos reais, sem copiar dado de
arquivo real e sem inventar assinatura. Teste de regressão
asserta `int32` em `post+78` igual ao número de registros,
byte 77 zero e o tamanho esperado com 1 registro.
`FWC-antigo-para-teste.FWC` foi regenerado sintético, sem
paciente real. Abertura no WinCardio original ainda precisa
ser confirmada em teste com o arquivo corrigido.

## Novidade da v0.10.6: formato antigo `.FWC` (WinCardio v5)

Análise de `.FWC` original: binário sem texto `Security` e sem
campo de assinatura aparente. Estrutura repetida em 3 arquivos
reais: cabeçalho com strings com comprimento, registros de
12 derivações × 2200 amostras `int16` a 300 Hz (7,33 s), nota
após cada registro e metadados no fim. As diferenças entre os
reais ficaram em identificadores, datas, horários, FC, número
de registros e nota — nenhum bloco aleatório/de assinatura.
**Configuração → Formato do exame** ganhou **só `.FWC` antigo**
e **`.ecgpack` + `.FWC`** (executável e web; gerador em
`fwc.go`), com identificadores neutros, sem copiar dado de
arquivo real e sem inventar assinatura. Limite: o `.FWC`
guarda 7,33 s a 300 Hz como o original; o `.ecgpack` continua
padrão e guarda os 10 s inteiros. Abertura no WinCardio
original ainda precisa ser confirmada em teste.

## Conclusão da v0.10.5: `.WXML` gerado não abre no WinCardio original

O `.WXML` corrigido na v0.10.4 foi testado no WinCardio
original e deu o mesmo erro: "Could not convert variant of
type (Null) into type (String)". Comparação estrutural com um
WXML real exportado 1.4 (200/1mV): o nosso tem exatamente os
mesmos elementos; a única diferença estrutural é o atributo
`Security` (assinatura), ausente no nosso. Um outro original
comparado, do Rev 2 (`Sensibilidade="384/1mV"`), tem ainda um
elemento extra vazio `<RR Formato="csv"/>` dentro de `Exame`,
ausente no original 200/1mV: ele passou a entrar no `.WXML`
gerado como `<RR Formato="csv"></RR>`, por completude
estrutural, sem prometer que resolve — o bloqueio continua
sendo o `Security` ausente (erro Null/String). Nos 4 WXML reais
disponíveis, `Security` tem sempre 139 caracteres (alfabeto
base64 + `-`, sem padding), com valor diferente por arquivo;
sem evidência do algoritmo/chave nas análises. Não inventamos
assinatura nem copiamos `Security` de arquivo real.

Conclusão marcada claramente na tela (executável e web,
**Configuração → Formato do exame**), no LEIAME e em
`docs/04`: **o `.WXML` gerado aqui abre só no nosso
leitor/programa; o WinCardio original recusa por falta da
assinatura `Security`. Recomendado: `.ecgpack` (padrão).**
A opção `.WXML` continua disponível para quem usa o nosso
leitor.

## Ajuste da v0.10.4: Salvar configurações volta à tela principal

Ao clicar em **Salvar configurações** (executável e web), as
escolhas são salvas e o painel de Configuração fecha sozinho,
voltando para a tela principal. No executável, se salvar der
erro, o painel continua aberto para corrigir; as chamadas
internas (filtros, testar API, reenviar) não fecham o painel.

Na mesma versão, correção do `.WXML`: abrir o arquivo gerado no
WinCardio original mostrava "Falha na Leitura do Arquivo — Could
not convert variant of type (Null) into type (String)".
Comparando com um WXML real exportado 1.4, faltava o elemento
`NroDeSerieEcg` do Registro, as `Amostras` do real vêm em CDATA
e o ID da Clínica é hexadecimal de 32 caracteres; os três foram
completados (série vazia, sem inventar número de série; ID
zerado no mesmo formato). Depois disso, a única diferença
estrutural restante para o arquivo real é o atributo `Security`
(assinatura, algoritmo desconhecido, não inventada).
Conclusão na v0.10.5: testado no WinCardio original, mesmo
erro — o bloqueio é a ausência da assinatura; o `.WXML`
gerado abre só no nosso leitor/programa e o recomendado é o
`.ecgpack` (padrão).

## Novidade da v0.10.3: salvar em `.WXML` (padrão WinCardio)

**Configuração → Formato do exame** (executável e web): só
`.ecgpack` (padrão), só `.WXML` ou os dois, persistido com
**Salvar configurações** (`exam_format` na configuração local;
na web, comando ao agente). Mesmo nome/numeral, só muda a
extensão. O gerador (`wxml.go`) segue a estrutura do WXML
exportado versão 1.4 conferida contra arquivo real: 600 Hz,
`Sensibilidade="200/1mV"`, ganho 10, 25 mm/s, 12 canais
DI–V6, amostras separadas por `;`. Taxa e escala são
convertidas por aparelho (v5 300 Hz, v6 600 Hz, Rev 2
384→200 contagens/mV, Dynamis 1200 Hz) sem truncar os 10 s.
Dynamis sem calibração em mV: contagens do aparelho, com aviso
em `Observacoes`. Limite honesto (conclusão na v0.10.5): o
atributo `Security` (assinatura conferida pelo WinCardio) não
é gerado — algoritmo desconhecido, sem inventar nem copiar
assinatura; o `.WXML` gerado abre só no nosso leitor/programa,
o WinCardio original recusa, e o recomendado é o `.ecgpack`
(padrão). Web: download nos formatos gravados,
folha a partir do `.WXML` quando não há `.ecgpack`; envio
automático usa o `.ecgpack` se existir, senão o `.WXML`
(campo `formato`).

## Ajuste da v0.10.2: versão web igual ao executável + Configuração

A versão web/piloto recebeu as melhorias aprovadas do executável:
traçado rolando preenchendo a tela (grade 2×6 + D2 de ritmo),
fundo geral azul com traçado branco, rótulos sólidos captando e
vermelho desbotado solto, derivação ampliada ao clicar com leitura
ao vivo, filtros 60Hz/muscular ligáveis e persistidos, escala
25 mm/s · 10 mm/mV com grade 1/5 mm (folha do exame enviado rosa
igual), título "Exame Eletrocardiograma — Em Execução/Parado",
**Novo Exame** iniciando a leitura se parada (já lendo, só abre o
cadastro) e, no Dynamis com cabo solto, sem aviso grande central:
aviso só no rodapé, ao lado da FC, com a recuperação curta sem
fechar a porta (a mesma captura do executável; o status da
recuperação agora chega à página pelo agente).

**Configuração** virou abas nos dois, organizando as seções:
**Aparelho**, **API do site**, **Opções avançadas** e
**Diagnóstico** (no executável também **Pastas e modo
assistido**). O botão **Salvar configurações** fica no rodapé do
painel nos dois e persiste as escolhas (no executável: aparelho,
portas, API, filtros, ganho e pastas; na web: filtros e aba).
Opções avançadas e Diagnóstico saíram da tela principal; na web,
Diagnóstico inicia/finaliza a mesma captura sanitizada do
executável e baixa o relatório.

## Ajuste da v0.10.1: cabo solto no Dynamis sem aviso grande

Com o Dynamis rodando e cabo/derivação solta, não aparece mais o
cartão central de "Reconectando aparelho…" — nem na contagem do
reset curto, nem no fallback fechar/reabrir a porta (diagnóstico
de 29/12/2026). O aviso fica só no rodapé, ao lado da FC
estimada: derivação solta e tentativa de recuperação. A
recuperação curta da v0.10.0 continua igual; detectar, calibrar
e aparelho não encontrado continuam com o aviso grande.

## Ajuste da v0.10.0: reset curto do Dynamis repetido, sem fechar a porta cedo

O relatório de diagnóstico da v0.9.9 mostrou a causa: o reset
curto único disparava 5 s depois de a derivação soltar, ainda com
o cabo fora (flags anormais e canal saturado durante toda a
avaliação); as flags só normalizaram depois da avaliação vencida
e o programa fechou a porta 0–1 s depois, sem tentar o reset curto
com o cabo de volta — a condição provada no teste do simulador —
e sem dar tempo à plausibilidade assentar. Agora o reset curto
repete com pausas crescentes (500 ms, 1 s, 2 s), a próxima
tentativa sai logo que a avaliação vence e, com flags/saturação
limpas, há carência para o sinal assentar antes de confirmar
solto. Fechar/reabrir a porta só depois de esgotar as tentativas
curtas e confirmar a falha.

## Novidade da v0.9.9: botão Diagnóstico com captura e relatório

Botão discreto **Diagnóstico** na tela ao vivo. Dentro dele:
**Iniciar captura de diagnóstico**, reproduzir o problema (ex.:
soltar e reconectar a derivação — pode fechar o painel, a captura
continua e o botão fica marcado), depois **Finalizar gravação e
gerar relatório**. O relatório txt vai para Downloads, pronto para
baixar/enviar, com resumo, estado no início e no fim (aparelho,
porta, flags, saturadas, plausibilidade por derivação, etapa da
recuperação, tempos, pacotes/perdidos, último erro) e as linhas
de estado de 1 em 1 s + eventos (etapa 1/2 reset curto, etapa 2/2
fechar/reabrir, detecção, erros). Sem dado de paciente, CPF, nota,
senha, chave/token ou serial: toda linha passa por sanitização
antes de entrar no arquivo. Serve para investigar a falha da
recuperação curta do Dynamis no aparelho real. O botão antigo da
Configuração virou **Baixar log completo de diagnóstico**.

## Ajuste da v0.9.8: reset curto do Dynamis avaliado sem cair no fallback

No aparelho real a v0.9.7 ainda fechava a porta: amostras saturadas
anteriores ao reset curto continuavam no buffer e contaminavam a
avaliação, disparando o fallback antes de a trava limpar. Agora a
avaliação usa só amostras novas da sessão pós-reset e o fallback
fechar/reabrir fica proibido durante a janela de avaliação (8 s),
só liberado após confirmar que não recuperou, com log claro das
etapas 1/2 e 2/2 no diagnóstico.

## Ajuste da v0.9.7: recuperação do Dynamis sem fechar a porta

Provado no simulador: derivação solta do Dynamis não voltou ao
reconectar o eletrodo; **parar, esperar 500 ms e iniciar sem fechar
a porta** recuperou o canal. Agora essa é a primeira tentativa de
recuperação, automática e pelo botão Reconectar. Se continuar solto
confirmado, a tentativa seguinte fecha e reabre a porta com a pausa
de descarga (fallback). Aviso, trava de derivação solta e botão
Reconectar continuam iguais; a trava só limpa com sinal plausível e
estável.

## Ajuste da v0.9.6: fundo geral azul e rótulos sólidos

Fundo geral do programa azul, traçado branco sem mexer. Os rótulos D1, D2, D3, AVR, AVL, AVF, V1–V6 e D2 de ritmo, captando
normal, ficam em azul sólido e firme, desenhados depois da grade e
do traçado (antes a grade passava por cima e desbotava). Com status
solto, o rótulo continua vermelho desbotado como estava.

## Ajuste da v0.9.5: leitura rolando na largura toda, sem barra superior

A leitura ao vivo agora desenha continuamente da esquerda para a
direita e rola como o WinCardio, preenchendo toda a largura da
célula e do DII de ritmo, sem buracos (antes, com janela fixa de
5 s e px/mm limitado pela altura, o traçado aparecia só num trecho
à direita). A janela de tempo cresce conforme a largura mantendo
25 mm/s, 10 mm/mV e grade 1/5 mm, com buffer de 30 s; derivação
ampliada igual. Saiu a barra superior azul com o nome do programa
e o botão "Fechar programa": para fechar, só fechar a janela, com
confirmação se houver gravação em andamento ou registro não salvo.
Traçado branco, filtros 60Hz/muscular ligáveis, linha baixa sem
cabo e FC "--" sem sinal continuam iguais. O título da tela é
"Exame Eletrocardiograma" com o estado ao lado: "Em Execução"
com a leitura ativa e "Parado" quando parada. **Novo Exame**
com a leitura parada inicia a leitura e abre o cadastro; com a
leitura já em andamento, só abre o cadastro, sem reiniciar.

## Ajuste da v0.9.4: traçado ao vivo branco

A leitura do traçado ao vivo passou de verde para branco sobre fundo
preto, inclusive na derivação ampliada, com recorte por derivação.
Opções discretas **Filtro 60Hz** e **Filtro Muscular** na tela ao vivo,
ligadas por padrão e persistidas, iguais ao WinCardio: desligar mostra
o sinal sem aquele filtro. Com filtros, sem cabo/simulador a linha fica
baixa como no original e a FC fica "--" sem sinal válido/eletrodo
saturado, sem inventar número; aviso de derivação solta continua.
Escala igual ao WinCardio/folha salva: 25 mm/s, 10 mm/mV, grade
1 mm/5 mm (rosa na folha salva/impressão, escura na tela preta), mesmo
px por mm nos dois eixos, sem esticar. Filtro é só da tela:
gravação/.ecgpack com sinal bruto. Captura dos 4
aparelhos e API do site sem mudança.

## Novidade da v0.9.3: API do site dentro de Configuração

Dentro do botão **Configuração** há a área **API do site**: endereço
da API, chave/token, **Enviar automaticamente ao salvar o exame** e
**Testar conexão**. Sem endereço inventado: só envia se configurado e
ligado. Ao salvar, o `.ecgpack` sobe por POST multipart (campo
`arquivo` + campos do exame/paciente do manifest), com
`Authorization: Bearer <chave>` e `X-API-Key`. A chave fica guardada
protegida (DPAPI no Windows; AES-GCM com chave local 0600 fora dele),
nunca aparece inteira depois de salva e nunca vai para log; logs também
não levam paciente/CPF. Falha/sem internet: exame continua guardado,
status vira falha/pendente, reenvio automático a cada minuto e botão
**Reenviar pendentes**/reenviar por exame na Configuração. Tela
principal continua limpa. Captura dos 4 aparelhos sem mudança.

## Ajuste da v0.9.2: tela cabe inteira em qualquer resolução

Em outra CPU (monitor menor/escala do Windows maior) a tela
esticava na largura mas estourava na altura: as derivações de
baixo ficavam cortadas e precisava rolar. Agora o ajuste é
automático: a tela principal cabe inteira na janela, sem rolagem,
em qualquer resolução/escala (1366×768, 1600×900, 1920×1080,
escala 125%/150%). Cabeçalho e botões ocupam só o necessário, a
grade das 12 derivações + DII de ritmo recebe exatamente a altura
restante (canvas sem altura mínima e sem altura pela proporção da
largura), e em janela baixa o cabeçalho/botões compactam antes de
qualquer corte nas derivações. Redimensionar/maximizar reajusta na
hora, sem distorcer a escala do traçado; FC destacada, cartão
central, janelas sobrepostas e derivação ampliada também cabem na
janela. Rolagem só aparece com o exame gravado aberto. O demo foi
refeito com a mesma correção, mesmo vencimento (20/01/2027) e
mesma proteção.

Também na v0.9.2: **dois cliques num `.ecgpack` abrem o exame no
programa**. O exe aceita o caminho do exame como argumento e já
abre na visualização (paciente no topo, 12 derivações, seletor se
houver mais de um registro), sem impedir a leitura ao vivo; com o
programa já aberto, o segundo clique entrega o arquivo para a
instância aberta e traz a janela para frente, sem duplicar
processo. Na Configuração, o botão "Abrir arquivos .ecgpack com
este programa" grava a associação no registro do usuário atual
(HKCU, sem administrador), com o ícone do programa nos arquivos —
só ao clicar, nunca em silêncio; se o Windows pedir confirmação
para virar padrão, a tela orienta em português simples. Vale para
a completa e para o demo (vencido, o demo continua bloqueando,
inclusive abrindo por arquivo).

## Ajuste da v0.9.1: nome do arquivo do exame

A pedido dele ("quando salvar o arquivo do exame, salvar o arquivo
com nome do paciente e numeral com data hoje"): o `.ecgpack` salvo
agora se chama `NomeDoPaciente_N_AAAA-MM-DD.ecgpack`, com N
sequencial a partir de 1 para aquele paciente naquele dia na pasta
de exames (segundo exame do mesmo paciente no dia vira `_2`, e
assim por diante; nunca sobrescreve exame existente — a gravação
usa criação exclusiva). Espaços viram `-`, acentos ficam,
caracteres proibidos no Windows e pontos finais saem, e nome vazio
vira `Paciente`. Vale para a captura direta e para a importação
assistida; a cópia do "Baixar" mantém o mesmo nome. Manifest e
conteúdo do pacote inalterados. No mesmo ajuste, a tela principal
deixou a coluna central estreita e passou a enquadrar a janela
toda (margens mínimas): a grade das 12 derivações + DII de ritmo
aproveita largura e altura disponíveis, o canvas segue o tamanho
real exibido (resolução interna até 2×) e redimensiona junto ao
maximizar/restaurar, sem distorcer a escala (segundos por célula e
meia célula = 3 mV calibrado continuam os mesmos); derivação
ampliada e janelas sobrepostas acompanham a largura.

## Versão de demonstração (build separado, `-tags demo`)

Pacote `ECGDesktop-Demo-20dias.zip`, baseado na v0.11.0, com
vencimento em data fixa pedida por ele: funciona até o fim de
**20/01/2027** no horário local; a partir de 21/01/2027 não abre a
leitura, mostra mensagem clara em português e fecha, sem apagar
exames salvos. A tela mostra "Versão de demonstração — restam X
dias". O registro do prazo (primeira abertura e maior data vista)
vai criptografado (AES-GCM) em mais de um local
(`%LOCALAPPDATA%`, `%APPDATA%` e registro do Windows HKCU):
adulterar qualquer cópia bloqueia, apagar uma não zera a contagem
e relógio voltado para trás além de 48 h bloqueia com mensagem.
Sem internet. A versão completa não tem esse código
(`demo_off.go`); o mecanismo só existe com `-tags demo`
(`demo.go`, `demo_windows.go`, `demo_other.go`, testes em
`demo_test.go` com relógio falso). Build do demo: garble
`-literals` (ofuscação de código e literais) + `-trimpath` +
`-ldflags "-s -w -H=windowsgui"`. Limite honesto: nenhum
executável local é 100% à prova de engenharia reversa; a
proteção dificulta a burla casual e o prazo é o controle
principal.

## Novidade da v0.9.0: janela própria do programa, sem navegador

Decisão dele em 28/12 ("janela própria do programa, sem
navegador"): clicar no exe abre a janela do ECG Desktop direto
(WebView2 embutido via `github.com/jchv/go-webview2`, vendorizado
em `vendor/`; não é aba nem janela de navegador), com título e
ícone próprios na barra de tarefas. Fechar a janela encerra tudo,
sem processo escondido; com gravação em andamento ou registro não
salvo, pede confirmação antes. Abrir o exe de novo traz a janela
existente para frente, sem duplicar a leitura; se a instância
aberta for de versão anterior (tela no navegador), avisa para
fechar aquela primeiro. Mesma tela e funções da v0.8.1. Downloads
na janela própria não dependem de aba: exame salvo fica na pasta
de exames e o link abre a pasta com o arquivo selecionado,
"Baixar" copia para a pasta Downloads, o diagnóstico grava em
Downloads e o PDF de impressão é salvo na pasta de exames e
aberto no visualizador padrão do Windows. Sem o runtime do
WebView2 no computador, mostra mensagem clara em português
(instrução de instalar o Microsoft Edge WebView2 Runtime
gratuito) e só abre no navegador se a pessoa escolher isso no
diálogo — nunca em silêncio. `ECG_DESKTOP_BROWSER=1` força o
navegador (desenvolvimento) e `ECG_DESKTOP_NO_BROWSER=1` segue
headless para teste; o padrão do exe entregue é a janela própria.
Dados do WebView2 em `%LOCALAPPDATA%\ECGDesktop\WebView2`.

## Ajuste de tela da v0.8.1: FC destacada e menos texto

A pedido dele a partir do print da v0.8.0 funcionando: saiu o
parágrafo explicativo abaixo de "Aparelho: ..." e acima dos botões
da tela ao vivo, e entrou a frequência cardíaca destacada ao lado
do botão "Opções avançadas", na mesma linha de botões ("FC 60 bpm",
número grande, atualizando ao vivo pelo `heart_rate` que o status
já calcula). Sem leitura válida — parado, preparando, sem aparelho
ou FC zerada — mostra "-- bpm" discreto, sem número inventado nem
resto da leitura anterior. Em janela estreita o indicador quebra
para a linha de baixo, sem sobrepor os botões. No mesmo ajuste,
clicar numa derivação da tela ao vivo (inclusive o DII de ritmo)
abre janela sobreposta grande com aquela derivação ampliada,
igual ao visualizador WinCardio, com o traçado atualizando ao
vivo enquanto aberta, grade coerente com a escala (0,1 mV /
0,2 s no aparelho calibrado) e fechamento por Voltar, clique
fora ou Esc, sem interromper leitura nem gravação. Todo o resto
igual.

## Novidade da v0.8.0: captura direta do Micromed Rev 2 integrada

O Micromed USB ECG Rev 2 (PID_0006, o "aparelho versão 11"),
validado no aparelho real com simulador em 28/12/2026
(identificação, calibração e captura limpa a 600 Hz, FC 59,8,
QRS de DII 268–271 contagens = 0,70–0,71 mV), entrou no ECG
Desktop como quarto aparelho: opção "WinCardio Rev 2 (versão 11)"
no seletor da Configuração e detecção no Automático pela presença
USB + handshake exato de mais de 10 letras "i" minúsculas, sem
confundir com o Rev 1 (PID_0004, "I" maiúsculo) nem com os FTDI e
sem calibrar antes de confirmar; com mais de um conectado, usa o
último que funcionou e avisa. Sessão igual às outras: versão ('V')
e calibração ('T', 36 bytes) ao abrir com progresso no cartão
central, assentamento de 35 s com contagem, gravar só depois de
pronto, tela ao vivo 12 derivações + DII a 600 Hz com escala de
384 contagens/mV (folha/impressão a 10 mm/mV), derivação solta em
vermelho pelos bits de status, recuperação J/K com polling de
~2 s como o original, Parar manda `P`, reconectar repete
handshake + calibração + assentamento, sem reconexão automática
por derivação solta. Registros/.ecgpack com origem
`wincardio-rev2`, 600 Hz, quadros brutos de 22 bytes preservados,
calibração e versão do aparelho no manifest. Transporte WinUSB
direto a 460800 baud (`rev2.go`), sem a DLL do fabricante e sem
registrar o serial do aparelho.

## Correção da v0.7.1: handshake do v6 com leitor assíncrono

Na v0.7.0 o v6 não conectava no aparelho real ("não respondeu no
USB"): o laço síncrono de handshake escrevia 'I' e lia em seguida,
mas a leitura WinUSB bloqueia até o timeout de 100 ms do pipe, então
os 'I' saíam a cada ~100 ms e em 1500 ms chegavam só ~13 respostas,
nunca as >19 seguidas exigidas. O teste captura-v6 provado usava
leitor assíncrono + ticker de 50 ms (20 'I' em ~1 s). A v0.7.1
replica isso na integração e registra no log de diagnóstico (e na
mensagem de erro) enviados/recebidos/maior sequência por tentativa.

## Novidade da v0.7.0: captura direta do Micromed v6 integrada

A captura direta do WinCardio v6, provada no aparelho real com
simulador em 28/12/2026 (identificação, calibração aprovada com
deltas 196–198 e captura limpa a 600 Hz, FC 59,8), entrou no ECG
Desktop: opção "WinCardio v6" no seletor da Configuração e detecção
no Automático pela presença USB (VID_14E6/PID_0004) + handshake
exato de mais de 19 letras "I", sem confundir com Dynamis/v5 (FTDI)
e sem calibrar antes de confirmar a identidade; com mais de um
aparelho conectado, usa o último que funcionou e avisa. Sessão igual
à do v5: calibração completa ao abrir com progresso no cartão
central, assentamento de 35 s com contagem, gravar só depois de
pronto, tela ao vivo 12 derivações + DII a 600 Hz, derivação solta
por saturação em vermelho sem congelar as outras, recuperação J/K
do original durante a aquisição, Parar manda `P` e reconectar repete
handshake + calibração + assentamento; sem reconexão automática por
derivação solta. Registros/.ecgpack com origem `wincardio-v6`,
600 Hz, quadros brutos de 20 bytes preservados, calibração no
manifest, folha rosa 10 mm/mV e impressão em PDF de 1 folha.
Transporte WinUSB direto (`v6.go`, `v6_windows.go`), sem a DLL do
fabricante e sem registrar o serial do aparelho.

## Correção da v0.6.0: impressão em PDF de 1 folha + Opções avançadas

Na v0.5.9 o traçado já aparecia, mas a pré-visualização mostrava
"3 folhas de papel" em retrato (cabeçalho numa página, folha
quebrada nas seguintes): o `@page` paisagem não foi respeitado no
navegador/impressora. A impressão não é mais a página no
navegador: "Imprimir traçado" manda a folha rosa já desenhada no
canvas para o programa (`POST /api/print/pdf`), que gera um **PDF
de uma página A4 paisagem** (MediaBox 841,89 × 595,28 pt) com o
cabeçalho enxuto em texto (nome, CPF se houver, nascimento, sexo,
nota se houver, registro, FC, 25 mm/s, ganho, data/hora) e a
folha 3×4 completa embutida como imagem, margens pequenas. O PDF
abre em nova aba (visualizador de PDF), onde imprime em 1 folha
paisagem; nome amigável `ECG-<paciente>-<data-hora>.pdf`. Se a
geração falhar, erro em português na tela e nenhuma aba em branco
fica aberta. PDF mínimo escrito à mão só com a biblioteca padrão
do Go (`print_pdf.go`; FlateDecode é zlib), sem biblioteca nova.
Prova com a captura real do v5 assentada (110214): 1 página,
imagem 1500×1040 embutida com grade rosa e traçado, renderizado
com pdftoppm e conferido visualmente.

Na mesma versão, botão **"Opções avançadas"** discreto ao lado de
Configuração: as seções "Exames recentes nas pastas
configuradas", "Resultado" e "Exames salvos (.ecgpack)" saíram da
tela principal e só aparecem nessa janela sobreposta, com todas
as funções funcionando lá dentro (importar exame recente/manual,
ver resultado/prévia, baixar e abrir .ecgpack salvo — abrir usa
`POST /api/ecgpack/open-saved`, só nome base dentro da pasta de
exames). A confirmação de exame salvo continua visível na tela
principal, como na v0.5.8.

## Correção da v0.5.9: impressão da folha em branco + aviso centralizado

Na v0.5.8, "Imprimir traçado" mostrava só o cabeçalho e a folha
vazia na pré-visualização: a imagem da folha (PNG 1500×1040 em data
URL) era inserida numa área `display:none` e o `window.print()` era
chamado no mesmo instante, antes de o navegador
carregar/decodificar a imagem. Correção: a área de impressão fica
renderizada fora da tela (não `display:none`), o programa confere
que a folha desenhada tem tinta (grade+traçado) e só chama o print
depois de a imagem decodificar (`img.decode()`/onload, com timeout
e erro em português se falhar) e de dois quadros de tela;
`@page` A4 paisagem, imagem em bloco com largura total e
`print-color-adjust:exact`. O aviso de detectando/calibrando/
preparando agora fica **centralizado no meio da tela** (antes no
topo), mantendo `pointer-events:none`, fases, contagem e barra.
Ícone novo no modelo enviado pelo usuário: quadrado **preto** com
pulso de ECG branco, recriado limpo (`gerar-icone.py` →
`icone.png`/`icone.ico` 16–256), embutido no exe como recurso
Windows (`icone.rc` + `resource_windows_amd64.syso` via
llvm-windres) e servido como favicon da tela (`/favicon.ico`).

## Novidade da v0.5.8: aviso de detecção/preparação sobre a tela

Enquanto detecta o aparelho (automático sondando), calibra/prepara
o v5 (assentamento de 35 s), reconecta o Dynamis (pausa de
descarga e reconexão automática por derivação solta) ou aguarda a
nova tentativa após erro, um cartão sobreposto sobre a tela
principal mostra a fase em linguagem simples ("Detectando
aparelho…", "WinCardio v5 detectado · COM2 · calibrando…",
"Preparando o aparelho para o exame", "Reconectando aparelho…"),
contagem regressiva grande dos segundos para liberar gravar e
barra de progresso. Ao liberar, confirma "Aparelho pronto para o
exame" por 4 s. Erro/sem aparelho mostra o motivo e a contagem da
nova tentativa em destaque. O aviso tem `pointer-events:none`
(Configuração/Parar utilizáveis por baixo), lê só o status que o
poll já busca e não usa `confirm()` nativo nem congela timers.
Ao salvar o exame com sucesso, a janela de Salvar exame fecha
sozinha e volta à tela principal com a confirmação e o link de
download do `.ecgpack` (download automático mantido); se salvar
falhar, continua na janela com o erro.

## Correção da v0.5.7: salvar não falha mais e impressão do traçado

Causa raiz do "Failed to fetch" ao salvar na v0.5.6: as confirmações
usavam o `confirm()` nativo do navegador, que congela os timers da
página — inclusive o heartbeat de presença (2 s). Lendo a pergunta
por mais de 8 s, o vigia achava que a tela sumiu e encerrava o
processo; o POST de salvar seguinte não alcançava servidor nenhum.
Correções: confirmações dentro da própria tela (`confirmDialog`, sem
congelar timers), timeout de heartbeat de 8 s para 60 s (fechar a aba
segue encerrando rápido pelo beacon), programa nunca encerra
sozinho com registro capturado não salvo, middleware de recover
(nenhum handler derruba o processo; erro 500 em português e log de
diagnóstico sem dado de paciente) e mensagem de falha de rede em
português claro no lugar de "Failed to fetch".

Na janela de Salvar exame: lista "Registros capturados" removida
(escolher registro é só pelo seletor da barra da folha; botão
discreto "Excluir registro" perto do seletor; avisos do escolhido
como mensagem abaixo da folha) e botão **"Imprimir traçado"** —
imprime só o registro do seletor, folha rosa 3×4 em paisagem numa
página, cabeçalho enxuto (nome, CPF se houver, nascimento, sexo,
nota se houver, FC, 25 mm/s, ganho, data/hora), sem botões/lista.

## Novidade da v0.5.6: Novo Exame com CPF e salvar só o registro escolhido

- Botão "Paciente" removido; "Iniciar Exame" virou **"Novo Exame"**:
  abre o cadastro (nome, CPF opcional com máscara e validação dos
  dígitos verificadores, nascimento, sexo, nota); salvar volta à tela
  inicial com o paciente identificado e a leitura rodando/iniciando.
  Com registros não salvos do exame anterior, avisa e pede confirmação
  antes de descartar (descarte só ao salvar o cadastro; cancelar não
  altera nada; endpoint `POST /api/dynamis/records/clear`).
- Janela de Salvar exame salva **só o registro escolhido no seletor**
  da folha (sem marcar vários; servidor recusa mais de um e CPF
  inválido); os outros são descartados após salvar. CPF vai ao
  manifest (`patient.cpf`), aparece na janela de salvar e na
  visualização; nunca em log/config. Exame antigo sem CPF abre normal.
- Ordem da tela principal: Novo Exame, Parar, Gravar registro (10 s),
  Salvar exame, Abrir exame gravado, Configuração.

## Novidade da v0.5.5: automático como padrão e folha estilo WinCardio

Programa recém-baixado, sem configuração salva, já vem em
**Automático (detectar aparelho)** no seletor da Configuração e
detecta sozinho ao abrir; quem já tem escolha salva mantém a sua
(configuração antiga sem o campo mantém o padrão histórico Dynamis).

A janela de **Salvar exame** mostra o traçado do registro selecionado
numa folha estilo tela de Registros do WinCardio: grade rosa contínua,
3 colunas × 4 linhas (DI, DII, DIII / aVR, aVL, aVF / V1, V2, V3 /
V4, V5, V6), rótulos com ganho ("DI 10"), barra superior com FC
(bpm), 25 mm/s e data/hora do registro, e **seletor de registro**
(Registro 1, 2, 3...) para trocar o traçado. Na mesma janela seguem
cadastro resumido, marcar/desmarcar, excluir, salvar e voltar sem
salvar, com confirmação/download. Escala: WinCardio v5 calibrado a
200 contagens/mV com ganho 10 mm/mV e grade de 1 mm; Dynamis sem
calibração em mV desenha com o ganho atual da tela e rótulo em
contagens, sem inventar mV (o 25 mm/s vale só para o tempo). A FC do
registro vem do mesmo estimador de picos de D2 da tela ao vivo,
exposto em `heart_rate_bpm` no endpoint de visualização do registro,
junto de `device` e `calibrated`.

## Novidade da v0.5.4: botão Paciente e contador de registros

Só tela: nome, nascimento, sexo e nota saíram da tela inicial e
moram na janela sobreposta do botão **"Paciente"** (entre
"Iniciar Exame" e "Parar"); Salvar guarda o cadastro (só na memória
da tela, nada em log/config) e volta, Voltar sem alterar descarta a
edição. A tela inicial mostra "Paciente: <nome>" ou "Paciente: não
cadastrado". O contador virou linha visível **"Registros
capturados: N"** atualizando a cada gravação/exclusão/salvamento, e
o botão "Salvar exame" segue mostrando marcados/total e abrindo a
janela de registros da v0.5.3. Ordem: Iniciar Exame, Paciente,
Parar, Gravar registro (10 s), Salvar exame, Abrir exame gravado,
Configuração.

## Novidade da v0.5.3: ajustes de tela (pedidos do usuário)

Só tela, sem mudar captura/detecção/registros: botão
**"Iniciar Exame"** (antes "Conectar e iniciar", mesma função);
ordem da tela principal: Iniciar Exame, Parar, Gravar registro
(10 s), Salvar exame, Abrir exame gravado, Configuração.
**"Salvar exame"** abre janela sobreposta (modal) com cadastro
resumido e a lista de registros (marcar/desmarcar, Ver traçado,
Excluir) e o botão final de salvar, com Voltar sem salvar; a lista
saiu da tela principal, que mostra só um contador discreto de
registros capturados. Salvar pela janela mantém o comportamento
(só marcados, confirmação/download na janela, limpar só após
sucesso, erro claro sem marcados) e a leitura ao vivo continua
atrás da janela. **"Reconectar aparelho"** saiu da tela principal
e foi para o início da Configuração (clicar fecha o painel para
mostrar o andamento).

## Novidade da v0.5.2: detecção automática do aparelho

Opção **Automático (detectar aparelho)** no seletor da Configuração,
ao lado de Dynamis e WinCardio v5, a critério do usuário: a escolha
salva continua valendo e o automático só entra se ele selecionar
(`device: "auto"` no config; `last_device` guarda o último que
funcionou). Ao abrir/iniciar/reconectar, `autodetect.go` sonda as
FTDI presentes identificando pela assinatura exata — v5: >19 bytes
`I` seguidos a 57600; Dynamis: resposta completa de 23 bytes ao
quadro combinado a 460800 com a estrutura conhecida
(`dynSignatureValid`, também exigida agora na sessão manual do
Dynamis). Resposta parcial/lixo não identifica nada; a sondagem é só
de identidade (nunca calibra o v5 nem inicia stream antes de
confirmar; porta fechada entre tentativas) e a sessão do aparelho
identificado repete o próprio handshake. Um só conectado: usa ele e
a tela mostra "(detectado automaticamente) · COMn". Os dois: usa o
último que funcionou e avisa no status (`both_detected`/`detect_note`).
Nenhum: erro claro com nova tentativa automática, sem chutar.
Latência de 8 ms só após identificar o v5, na porta dele. Log de
diagnóstico registra cada sondagem (porta, aparelho, assinatura
OK/falha), sem dado de paciente. Testes com serial falsa: só v5, só
Dynamis, os dois (escolhe o último), nenhum, parcial/lixo sem
identificar e sem calibrar/iniciar (`autodetect_test.go`).

## Novidade da v0.5.0: captura direta do WinCardio v5

Seletor de aparelho (Dynamis / WinCardio v5) dentro do painel
**Configuração** (a tela principal fica só com o essencial do
enfermeiro; porta COM, latência, reconexão automática, ganho,
diagnóstico e reprodução de teste também foram para lá; abrir/fechar
o painel não para a leitura). A escolha persiste (`device` no config)
e ao abrir lê o aparelho salvo; trocar para o anterior com segurança
(comando de parar dele) e inicia o novo se estava lendo.

Os dois aparelhos são FTDI `VID_0403&PID_6001` e a COM muda por porta
USB: `ports_windows.go` lista as FTDI presentes (registro
`SERIALCOMM` × `Enum\FTDIBUS...\Device Parameters`, sem dependências)
e cada sessão sonda as candidatas (porta salva primeiro) com o
handshake do aparelho selecionado — Dynamis pelo quadro combinado,
v5 pelo `I` — usando só a que responder; a COM que respondeu vai para
status/log e fica salva. No v5 a calibração só roda depois do
handshake confirmado.

v5 (`wincardio.go`, protocolo provado no aparelho em 28/12/2026):
57600 8N1, DTR/RTS ligados; `P`/`I` até >19 `I`; calibração completa
até 3 tentativas (`I,S,Z,B` / `I,B,C` / `I,U`, coletas de 256 pacotes,
offset/ganho pela fórmula do original, delta válido 100–400);
assentamento de 35 s com contagem visível e gravar liberado só depois
de pronto (registro usa só amostras assentadas); `O` inicia, `P` para;
pacote de 14 bytes, 8 canais de 12 bits a ~300/s, derivadas calculadas,
saída corrigida a 200 contagens/mV (5 µV). Parser ressincroniza pela
assinatura do byte 13 desempatada pela continuidade do sinal (a
assinatura sozinha empata na captura assentada real). Derivação solta:
aviso por saturação, sem reconexão automática (recalibrar+assentar
~45 s), só botão manual. Registros/.ecgpack iguais aos do Dynamis,
com origem `wincardio-v5`, 300 Hz e calibração
(offsets/deltas/ganhos) no manifest; reprodução de `.bin` do v5 para
teste sem aparelho.

Latência: lê o `LatencyTimer` da porta do v5 (alvo 8 ms; Dynamis não
mexe). Se diferente, botão na Configuração relança o próprio exe como
administrador (`--apply-latency`, argumentos validados) para gravar só
esse valor, com a confirmação do Windows; nunca grava sem clique.

## Novidade da v0.4.1: vários registros estilo WinCardio

Pedido: capturar **Registro 1, 2 ou mais** e o enfermeiro escolher
quais salvar. Botão **"Gravar registro (10 s)"**
(`POST /api/dynamis/records/capture`) guarda os últimos 10 s numa
lista em memória (só no programa, nada de paciente em log/config),
com hora, duração, avisos do trecho (derivação solta/saturada,
descontinuidade de reconexão, registro curto), caixa marcada por
padrão, **Ver traçado** (reaproveita a visualização da v0.4.0, com o
cadastro da tela no topo) e **Excluir**. **"Salvar exame"**
(`POST /api/dynamis/records/save`) grava **um** `.ecgpack` só com os
marcados, renumerados (`signals/registro-01.csv`, `registro-02.csv`…),
cada um com seu binário bruto em `original/` e, no manifest, índice,
`captured_at`, amostras, taxa, `warnings` e SHA-256 por registro;
confirmação perto do botão + download como antes. Não marcados são
descartados só após salvar com sucesso (falha mantém lista e
cadastro); salvar sem marcados e gravar sem traçado são erros claros;
fechar o programa com registros não salvos pede confirmação na tela e
o `POST /api/shutdown` responde 409 sem `force`. Teto de 20 registros
pendentes. O endpoint antigo `POST /api/dynamis/record` (um registro
só) continua funcionando por compatibilidade. "Abrir exame gravado"
abre o arquivo multi-registro e o seletor troca entre eles.

## Novidade da v0.4.0: abrir exame gravado

Botão **"Abrir exame gravado"** na tela ao vivo: seletor de arquivo
`.ecgpack`, leitura local do `manifest.json` + `signals/registro-XX.csv`
(`POST /api/ecgpack/open`, só 127.0.0.1, limites de tamanho, sem dado
de paciente em log/config) e visualização na própria tela sem parar a
captura ao vivo. No topo, bem visíveis acima dos traçados como no site
de leitura: **nome do paciente, data de nascimento, sexo e nota do
exame**; abaixo, data/hora da gravação, grade das 12 derivações na
ordem da tela ao vivo + D2 de ritmo do registro inteiro, aviso de
escala em contagens sem calibração em mV e warnings do manifest.
Registros adicionais ganham seletor simples; arquivo inválido ou sem
sinal decodificado mostra erro claro. A tela desenha ~300 pontos/s por
derivação (decimação só da visualização; o CSV original fica intacto).

## Novidade da v0.3.9: reconexão em 5 s, gravar exame e cadastro do paciente

Reconexão automática com derivação solta de 20 s para **5 s**
(`dynAutoReconnectEvery`), a pedido, para testar no aparelho. Com o
ciclo curto, o vigia só agenda/dispara com solto **confirmado**
(saturação, flags anormais, sinal implausível ou trava só pelas flags
esperando reconexão — `looseConfirmed`): trava em recuperação limpa
(flags normais, sem saturação, sinal plausível contando os 3 s de
estabilidade) não agenda nem dispara, para não interromper a
recuperação em andamento; a tela mostra "voltando a ler, conferindo o
sinal…" nesse trecho.

Gravar exame corrigido de ponta a ponta. Causas encontradas: a
confirmação/erro aparecia só na seção Resultado, no fim da página,
longe do botão (e sem download pelo navegador — o arquivo ia só para
a pasta configurada); e cada reconexão zerava o buffer de 60 s, então
gravar logo após um reset falhava ou gravava só um pedaço. Agora: o
buffer atravessa reconexões (fronteira registrada; janela que cruza a
reconexão gera aviso de descontinuidade no manifest e na tela),
confirmação/erro claros perto do botão com nome do arquivo e pasta,
download do `.ecgpack` pelo navegador
(`GET /api/dynamis/record/download`, só nome simples dentro da pasta
de exames) com link visível, botão desabilitado durante a gravação,
contador de gravação sempre liberado no fim (erro inclusive) e log de
diagnóstico com início/fim/erro da gravação, sem dado de paciente.
Exame mais curto que o pedido (buffer enchendo) grava avisando os
segundos reais; menos de 1 s de traçado é erro claro pedindo esperar.

Cadastro do paciente na tela perto do botão Gravar (nome, nascimento,
sexo e nota do exame para medicação/informações, igual ao visualizador
WinCardio): vai para `manifest.json` (`patient.name/birth_date/sex/note`,
nascimento convertido para DD/MM/AAAA) e para o LEIAME interno do
pacote; o nome do arquivo inclui o nome do paciente saneado (sem
caracteres inválidos). Nome vazio pede confirmação em vez de bloquear;
campos limpam só após gravar com sucesso. Nada do paciente persiste em
configuração nem no log de diagnóstico.

## Novidade da v0.3.8: botão "Fechar programa" + pausa de descarga escalonada

No aparelho real, fechar a janela/aba nem sempre encerrava o processo
(beacon/heartbeat não confiável no navegador dele, ou outra aba da
interface aberta mantendo o heartbeat) e, sem console
(`-H=windowsgui`), não havia CMD para fechar na mão: ao abrir de novo,
voltava a mesma instância escondida com o status antigo. Agora há um
botão vermelho bem visível "Fechar programa" no topo da tela:
confirmação simples, `POST /api/shutdown` para a captura, libera a
porta COM e encerra o processo, mostrando "Programa fechado. Pode
fechar esta aba."; com gravação de exame em andamento o endpoint
responde 409 e a tela pede confirmação extra (`force`). O beacon de
fechamento da aba foi reforçado (`sendBeacon` + `fetch` keepalive em
`pagehide` e `beforeunload`), encerrando poucos segundos depois sem
heartbeat novo, sem matar no F5. O log de diagnóstico registra o
motivo de cada encerramento (botão, aba fechada, sem heartbeat,
nenhuma tela) e quando uma segunda abertura reaproveita a instância
existente. Sem console, leitura automática ao abrir, instância única
e trava/reconexão automática como na v0.3.7.

Pausa de descarga escalonada (aprovado para testar pausa menor sem
perder a recuperação que os 4 s já provaram): a primeira tentativa de
reconexão com a trava de solto ligada espera 2 s de porta fechada; se
continuar saturado/solto, as seguintes escalam para 4 s e depois 6 s
(teto, `dynDwellSteps`/`takeDwellLocked`), valendo para reconexão
automática, manual e Parar→Iniciar com a trava ligada. A contagem na
tela mostra "X s de Y s", a linha de status mostra a pausa da próxima
tentativa (`discharge_pause_seconds`/`next_discharge_pause_seconds`) e
o log de diagnóstico registra a pausa de cada tentativa
(`pausa_descarga=` + evento). Ao recuperar e limpar a trava, o degrau
zera e a próxima ocorrência volta a começar em 2 s.

## Novidade da v0.3.7: abre lendo sozinho, fecha por completo

Uso por enfermeiro em unidade médica, à prova de leigo. Ao abrir, o
programa já começa a ler o Dynamis na porta salva (padrão COM9), sem
clique, respeitando a caixa de reconexão automática salva. Se a porta
não abrir ou o aparelho não responder, a tela mostra o erro claro e o
programa tenta de novo sozinho a cada 15 s (`want_running`,
`retry_in_seconds`/`retry_attempt` no status), sem travar a tela;
Parar cancela as tentativas (não reinicia sozinho até Iniciar ou
reabrir), Iniciar/Reconectar funcionam como antes, e leitura que cai
(cabo retirado) também entra no ciclo de novas tentativas. O exe
Windows é compilado sem janela de console (`-H=windowsgui`) e fechar a
tela encerra o processo por completo, liberando a porta COM: heartbeat
da interface a cada 2 s (`POST /api/heartbeat`), beacon no fechamento
da aba (`POST /api/ui-closed`), sem heartbeat por 8 s encerra; F5 não
mata (a página nova volta a mandar heartbeat dentro da tolerância de
3 s) e gravação de exame em andamento adia o encerramento. Instância
única por porta local fixa (8765, com alternativas se ocupada por outro
programa; `GET /api/ping` identifica a instância): abrir de novo só
abre a tela existente.

## Correção da v0.3.7: trava limpa quando a derivação volta a ler

No log de diagnóstico real da v0.3.6 (V1 solta), a trava manteve o
solto atravessando as reconexões, mas não limpou quando a derivação
voltou a ler: a sessão nova pós-reconexão começou com a V1 saturada e
flags `0x6D` por ~2 s, o que rearmava a exigência de outra reconexão;
depois vieram flags `0x2D`, nenhuma saturação e sinal plausível
contínuo, e mesmo assim a contagem seguiu até disparar uma reconexão
desnecessária com tudo normal. Agora flags normais + nenhum canal
saturado + sinal plausível estável por 3 s na derivação nomeada limpam
a trava na mesma sessão e cancelam a contagem automática — a
plausibilidade estável é o critério decisivo. Com o cabo ainda fora, o
sinal pós-reset não é plausível, então a trava continua e o vigia segue
tentando a cada 5 s. Trava só pelas flags, sem derivação nomeada,
continua exigindo uma reconexão (a plausibilidade dela é julgada em D2).

## Novidade da v0.3.6: trava de estado solto + log de diagnóstico

No aparelho real a v0.3.5 deu a mesma inversão: após o reset com o cabo
ainda solto, nem saturação nem flags indicam solto (o aparelho
"esquece" o eletrodo; só satura de novo quando o cabo volta). Agora o
estado solto é uma **trava**: detectada a derivação solta, ela fica
marcada (nome guardado em `loose_leads`) atravessando as reconexões, e
só limpa depois de uma reconexão seguida de sinal plausível e estável
por 3 s na derivação que estava solta (pico a pico, desvio e variação
amostra a amostra em faixas calibradas nas capturas 4/6: V5 normal
pico a pico 607–747, desvio 62–76; linha reta de cabo fora e ruído de
canal flutuando ficam fora). Cabo reconectado entre ciclos satura de
novo e o reset seguinte recupera e limpa. Log de diagnóstico de
1 linha/s (flags, saturadas, trava, contagem/tentativa da automática,
eventos de reconexão; sem dado de paciente) em memória, no arquivo
`ecg-desktop-diagnostico.log` ao lado do executável e no botão
"Baixar diagnóstico" (`GET /api/dynamis/diaglog`).

## Novidade da v0.3.5: status solto também pelas flags do aparelho

No teste real da v0.3.4 o status invertia: após a reconexão automática
com o cabo ainda solto, o canal dessaturava (flutuando) e a detecção só
por saturação dizia que tinha voltado; ao reconectar o cabo, saturava de
novo até o reset seguinte. Agora flags fora de `2D/AD` de forma
sustentada (≥ metade das últimas 300 amostras) também contam como
eletrodo solto/saturado: o status (`loose`, `flags_abnormal`) continua
solto e o vigia de 5 s continua tentando mesmo sem canal saturado, com
a tela mostrando "eletrodo solto/saturado (flags do aparelho)" sem
inventar mapeamento bit→derivação (derivação nomeada continua vindo da
saturação do canal). Recuperado só com flags normais e nenhum canal
saturado por 3 s estáveis observados com a captura rodando (a trava
atravessa a reconexão).

## Novidade da v0.3.4: reconexão automática com derivação solta

Com alguma derivação "solto" estável por 2 s, o programa executa o
Reconectar aparelho sozinho 5 s depois da detecção e repete a cada
ciclo enquanto continuar solta (tentativa numerada na tela, com
contagem regressiva), para a leitura voltar sem clique depois que o
eletrodo é reconectado. Caixa de seleção liga/desliga (ligada por
padrão, persistida na config); clique manual zera o relógio; Parar
cancela; reprodução de .bin nunca dispara; gravação de exame em
andamento adia o disparo até terminar.

## Novidade da v0.3.3: reconectar sem fechar o programa

Derivação que soltou e foi reconectada continuava saturada; Parar→Iniciar
imediato não recuperava, só fechar o programa inteiro. A diferença era o
tempo com a porta fechada. Agora o ciclo interno derruba DTR/RTS, fecha o
handle e impõe pausa de 4 s com a porta fechada antes de reabrir (status
mostra a contagem), e há o botão "Reconectar aparelho" que faz o ciclo
completo num clique.

## Novidade da v0.3.2: derivação solta não congela a tela

Com um eletrodo solto o aparelho continua transmitindo, mas muda as flags
do 2º byte do pacote (`2D/AD` → `6D/ED`; captura6 de 28/12/2026: 36013
pacotes, sequência sem falhas, V5 saturando em 0/4095). O parser só
aceitava `2D/AD` e rejeitava todos os pacotes, congelando as 12
derivações. Agora aceita qualquer flag com nibble baixo `0xD`
(`byte0=0x14 && byte1&0x0F==0x0D`), mantendo a confirmação pelo pacote
seguinte e a contagem de perdidos contra cabeçalho falso nos dados. As
flags são guardadas por pacote e expostas no status (`flags_hex`); a
derivação solta é indicada pela saturação do canal bruto (0/4095, sem
inventar mapeamento bit→derivação) em `saturated_leads`/`loose_leads`,
com rótulo vermelho na tela e aviso no `.ecgpack` se gravar saturado.

## Novidade da v0.3.1: captura direta do Dynamis com tela ao vivo

O protocolo do Dynamis ECG foi decodificado e validado no aparelho real com
simulador de paciente em 28/12/2026 (detalhes em
`analise-dynamis/conclusoes.md`, seções 10–12). Agora o ECG Desktop conecta
direto no aparelho, sem o programa original no meio:

- porta COM configurável na tela (padrão COM9), 460800 baud, 8N1, sem fluxo;
- sequência: parar → quadro combinado de informações (3 rodadas) → iniciar;
- pacotes de 21 bytes a ~1200/s, leitura em goroutine dedicada com buffer
  grande no driver, ressincronização por cabeçalho e contagem de pacotes
  perdidos pela sequência de 12 bits;
- tela ao vivo igual à do original: grade 2×6 (D1,V1,D2,V2,D3,V3,AVR,V4,
  AVL,V5,AVF,V6) + D2 de ritmo, fundo preto, traço verde, rolando;
- indicador de pacotes/perdidos/ressincronizações e FC estimada por picos
  em D2;
- botões **Gravar registro (10 s)** + **Salvar exame**: vários registros
  estilo WinCardio, salva `.ecgpack` só com os marcados (12 derivações a
  1200 Hz em CSV por registro e o binário bruto de cada um preservado);
- reprodução de arquivo `.bin` de captura, para testar a tela sem aparelho.

Serial no Windows via syscall (kernel32: CreateFile, DCB, timeouts,
PurgeComm, SetupComm), sem dependências externas. Fora do Windows, a captura
direta retorna erro claro e a reprodução de `.bin` continua funcionando.

Endpoints locais (127.0.0.1): `POST /api/dynamis/start|stop|record|replay`,
`POST /api/dynamis/records/capture|select|delete|save`,
`GET /api/dynamis/records`, `GET /api/dynamis/records/view?id=N`,
`GET /api/dynamis/status`, `GET /api/dynamis/samples?since=N` (decimado
por 4, 300 Hz, para a tela).

## Captura assistida (v0.1/v0.2, continua funcionando)

O WinCardio ou o Dynamis ECG já instalado captura; o ECG Desktop abre o
programa original, monitora a pasta de exames, importa o arquivo novo
(WinCardio .FWC/.WXML decodificado) e salva no formato **.ecgpack**,
preservando o original. O botão de varredura completa dos aparelhos
(portas COM, USB/VID/PID, drivers, programas, DLLs, pastas) também segue.

## Formato .ecgpack

ZIP com extensão própria:

- `manifest.json` — origem, modo de captura (direta/assistida/reprodução),
  paciente (se lido do arquivo), taxa, derivações, nº de amostras e
  SHA-256 do original;
- `original/<arquivo>` — arquivo do programa original ou, na captura
  direta, os pacotes brutos exatamente como vieram do aparelho;
- `signals/registro-XX.csv` — amostras por derivação;
- `LEIAME.txt` — explicação do pacote.

## Limites honestos da v0.4.1

- **Escala em mV ainda não calibrada.** Na captura direta os valores são
  contagens do aparelho (centradas, ±2048). Falta calibrar contagens/mV com
  amplitude conhecida do simulador ou pulso de 1 mV, e validar ganho,
  velocidade e filtros contra o programa original antes de uso para laudo.
- A captura direta não lê cadastro do programa original: o paciente do
  `.ecgpack` é o que for preenchido na tela ao gravar (nada inventado).
- Micromed v5 (COM) e v6 (WinUSB) ainda não têm captura direta: seguem
  pela captura assistida/importação.
- **Plataforma web:** envio e download do laudo ainda não estão ligados;
  faltam endereço, fluxo e autorização da empresa.
- Uso clínico exige validação e as regras aplicáveis a software de apoio a
  laudo. O médico continua responsável pelo laudo.

## Testes

`go test ./...` decodifica as capturas reais do simulador:
`captura4` (9559 pacotes, 0 perdidos, FC ≈ 59,8 bpm), `captura5` de 30 s
(35888 pacotes recuperados com ressincronização, 123 perdidos nos trechos
que o bat de teste corrompeu) e `captura6` de 30 s com o V5 desconectado
no meio (36013 pacotes, 0 perdidos, V5 detectado saturado no trecho do
meio e nenhuma outra derivação). Os arquivos ficam em `../user/files/`; sem
eles, os testes são pulados.

## Compilar

Toolchain Go local em `~/workspace/tools/go/bin/go`:

```sh
cd ~/workspace/ecg-desktop
~/workspace/tools/go/bin/go test ./...
GOOS=windows GOARCH=amd64 ~/workspace/tools/go/bin/go build -ldflags "-H=windowsgui" -o ECGDesktop.exe .
```

## Rodar

Windows: `ECGDesktop.exe` (abre a interface no navegador, só em 127.0.0.1).
Na primeira execução o Windows pode avisar que o programa não tem assinatura
digital: "Mais informações" → "Executar assim mesmo". Para a captura direta,
feche o programa original do Dynamis antes (a porta COM fica ocupada).
