# Assinatura completa preparada e treinamento (v0.14.0)

Snapshot da v0.13.0 antes: `ECG-Snapshot-v0.13.0-antes-melhorias.zip`
e branch `snapshot-v0.13.0-antes-melhorias` no GitHub público.

## 4. Certificado de assinatura — instalador e PDF

Nenhum certificado foi inventado. Sem certificado de uma
autoridade, o Windows mostra "editor desconhecido" e nenhum
PDF é chamado de assinado. O caminho está pronto para quando
o certificado existir.

### Qual certificado comprar

São dois usos diferentes; um certificado pode não servir
para os dois:

1. **Assinatura de código (instalador/executáveis)** —
   certificado *code signing* OV ou EV de uma CA pública
   (ex.: DigiCert, Sectigo, SSL.com). Desde 2023 a chave
   privada fica em token/HSM ou serviço em nuvem da CA;
   não vem mais `.pfx` solto na maioria dos casos. EV dá
   reputação imediata no SmartScreen; OV constrói reputação
   com downloads/tempo. A empresa precisa passar pela
   validação de identidade da CA.
2. **Assinatura de PDF** — certificado ICP-Brasil A1
   (arquivo, com senha) ou A3 (token/cartão) da empresa ou
   do responsável, de uma AC credenciada, usado pela
   ferramenta de assinatura que a empresa já tiver.

### Instalação

- Code signing em token/nuvem: instale o software da CA,
  conecte o token e confira se o certificado aparece na
  loja do Windows (`certmgr.msc` → Pessoal → Certificados).
- A1: importe o `.pfx` na loja do Windows ou guarde o
  arquivo fora do repositório, com senha só na janela de
  assinatura. Nunca coloque certificado ou senha no GitHub.
- Instale o Windows SDK para ter o `signtool`.

### Assinar instalador e executáveis

```bat
set ECG_SIGN_THUMBPRINT=<impressao digital do certificado>
Assinar-Tudo-ECG.bat ECGDesktop.exe ECGPiloto.exe
```

Ou com `.pfx`: `ECG_SIGN_CERT` + `ECG_SIGN_PASS` (só nesta
janela). O script assina SHA-256 com carimbo de tempo e
confere no fim. Confira depois com
`Verificar-Assinatura-ECG.bat ECGDesktop.exe`.

### Assinar PDF

Defina `ECG_PDF_SIGN_CMD` com a ferramenta e o certificado
do operador e rode `Assinar-PDF-ECG.bat exame.pdf`. Sem a
variável, o script recusa e o PDF continua sem assinatura.

### Teste com certificado local (só verificação)

`Gerar-Certificado-TESTE-ECG.bat` (Windows) ou
`./gerar-certificado-teste-ecg.sh` (Linux) gera um
certificado autoassinado marcado **TESTE — NÃO VÁLIDO PARA
PRODUÇÃO**, só para verificar que o fluxo de assinatura e
conferência funciona. Ele **não** tira o aviso do Windows,
não prova identidade e nunca deve ir para uma unidade.
Apague o arquivo de teste depois de verificar.

## Login da unidade

O cliente loga na plataforma com **nome da unidade e senha
da unidade**, não por funcionário. Contas de demonstração:
`unidade1`/`unidade2`, senha `unidade123`. A auditoria do
exame identifica a unidade logada. Em produção, o operador
define nome e senha de cada unidade.

## 6. Treinamento gravado para as unidades

- Dentro do programa: botão **Vídeo de treinamento**
  (executável e web), agora com o treinamento completo das
  unidades (96 s, sem dado de paciente).
- Arquivo separado para enviar às unidades:
  `Treinamento-Unidades-ECG.mp4` + roteiro
  `ROTEIRO-TREINAMENTO-UNIDADES.txt`, incluídos nos pacotes.
- Capítulos: antes de começar, eletrodos, qualidade do
  sinal, novo exame, registrar, salvar/enviar e problemas
  comuns. Não interpreta ECG; laudo é do médico.
