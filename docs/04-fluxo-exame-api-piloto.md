# 4. Fluxo do exame, API e piloto

## Fluxo no programa

1. Abrir: detecta o aparelho sozinho, calibra e assenta com
   aviso central e contagem regressiva.
2. **Novo Exame**: cadastra o paciente (nome, CPF opcional,
   nascimento, sexo, nota). Se a leitura estiver parada, ele
   também inicia a leitura.
3. **Registrar traçado (10 s)**: pode registrar vários traçados.
4. **Salvar exame**: folha estilo WinCardio (grade rosa 3×4,
   25 mm/s, 10 mm/mV); salva **só o registro escolhido** no
   seletor, como `NomeDoPaciente_N_AAAA-MM-DD.ecgpack`.
   Desde a v0.10.9, `.WXML` e `.FWC` estão suspensos: sem aba
   de formato na Configuração e exame novo só em `.ecgpack`
   (configuração antiga é normalizada). Importar originais e
   baixar exames antigos nesses formatos continua.
5. Imprimir gera PDF de uma folha A4 paisagem.

## Diagnóstico (`diagnostico.go`)

Aba **Diagnóstico** dentro de **Configuração** (executável e web;
fora da tela principal): **Iniciar captura de diagnóstico** →
reproduzir o problema (fechar a Configuração não para a captura) →
**Finalizar gravação e gerar relatório**. Gera txt em
Downloads com resumo, estado no início/fim e linhas de 1 em 1 s +
eventos (etapas da recuperação do Dynamis, flags, saturação,
plausibilidade, tempos, erros), sanitizado: sem paciente, CPF,
senha, chave/token ou serial.

## Formato antigo `.FWC` (`fwc.go`, histórico; suspenso na v0.10.9)

Binário do WinCardio v5 sem texto `Security` e sem campo de
assinatura aparente, estrutura repetida em 3 arquivos reais:
12 derivações × 2200 amostras `int16` a 300 Hz (7,33 s), nota
após cada registro e metadados no fim. Houve opções só `.FWC` e `.ecgpack` + `.FWC`
(executável e web), com identificadores neutros, sem copiar
dado real nem inventar assinatura. Guarda 7,33 s como o
original. **Suspenso na v0.10.9** após erro persistente de
leitura no WinCardio original; gerador e testes ficam no
código, sem opção na tela.

**Correção da v0.10.7:** o `.FWC` da v0.10.6 deu "Stream read
error" no WinCardio 6.0.1.1. Na comparação byte a byte com 3
`.FWC` reais, a única diferença estrutural era o número de
registros: `int32` em `post+78` (`post` = bloco de 394 bytes
após o nome, `samplecount-316`), byte `post+77` zerado — a
v0.10.6 escrevia em `post+77` e zerava o campo. FC do
primeiro registro em `post+223`, como nos reais; nota após
cada registro em RTF simples no mesmo invólucro
length-prefixed dos reais, sem copiar dado real. Teste de
regressão cobre offset, byte 77 e tamanho com 1 registro.

**Correção da v0.10.8:** o arquivo da v0.10.7 (1 registro)
ainda deu "Stream read error". O bloco final de metadados
também é dimensionado pelo número de registros: nos reais
(3 registros) são 149 bytes, contador 3 em três campos e
3 entradas de horário após "DH"; gravar esse bloco fixo com
1 registro fazia a leitura cair no meio das entradas
seguintes. Agora o bloco sai com o número real de registros
(1 = 107 bytes; 3 = 149), data do exame no `int32` em
`post+39` e nota RTF no envelope genérico dos reais.

## Formato `.WXML` (`wxml.go`, histórico; suspenso na v0.10.9)

Estrutura do exportado WinCardio 1.4: 600 Hz, 200 contagens/mV,
ganho 10, 25 mm/s, 12 canais DI–V6. Converte taxa/escala de
cada aparelho sem truncar os 10 s; Dynamis sem calibração em
mV vai em contagens, com aviso em `Observacoes`.

**Conclusão (v0.10.5, confirmado em teste): o `.WXML` gerado
aqui abre só no nosso leitor/programa. O WinCardio original
recusa esse arquivo** (erro "Could not convert variant of type
(Null) into type (String)"), porque falta a assinatura
`Security` do WXML original. Comparação estrutural com WXML
real 1.4 (200/1mV): mesmos elementos; única diferença é o
`Security` ausente. Um original Rev 2 (384/1mV) tem ainda um
elemento extra vazio `<RR Formato="csv"/>` dentro de `Exame`,
ausente no original 200/1mV: ele entra no gerado como
`<RR Formato="csv"></RR>` por completude estrutural, sem
prometer que resolve — o bloqueio continua sendo o
`Security` ausente (nos 4 reais disponíveis: 139 caracteres, alfabeto
base64 + `-`, sem padding, valor diferente por arquivo; sem
evidência do algoritmo/chave). Não inventamos assinatura nem
copiamos `Security` de arquivo real. **Suspenso na v0.10.9 junto com o `.FWC`: exame novo só em
`.ecgpack` e sem aba de formato na Configuração.**

## Formato `.ecgpack`

ZIP com extensão própria: `manifest.json` (metadados),
sinal bruto original intacto e traçado decodificado das
12 derivações. Não é só metadados.

## API do site (`api_envio.go`)

Dentro de **Configuração → API do site**: endereço, chave,
testar conexão e enviar automaticamente ao salvar. Sem
endereço configurado, nada é enviado — nenhum endereço é
inventado no código. Falha de rede: exame fica guardado e
reenvia sozinho. A chave nunca aparece inteira nem vai para
log.

## Configuração em abas

No executável e na web, **Configuração** organiza as seções em
abas: **Aparelho**, **API do site**, **Opções avançadas**,
**Diagnóstico** (e, no executável, **Pastas e modo assistido**).
Opções avançadas e Diagnóstico não ficam mais na tela principal.

## Piloto web / serviço local (`piloto*.go`)

Serviço sempre ligado em segundo plano (ícone perto do
relógio, só "Abrir o site" e "Reiniciar conexão", sem função
desligar). O cliente loga no site e a página conversa com o
serviço local em `127.0.0.1` (ponte em `piloto_ponte.go`),
que detecta, calibra e captura do aparelho. Sem aparelho, o
exame fica travado — sem traçado sintético.

Contrato completo da integração: `INTEGRACAO-PLATAFORMA.txt`.
Roteiro de demonstração: `APRESENTACAO.txt`.
