# Dynamis_ECG.exe — conclusões da análise (interoperabilidade)

Análise estática do arquivo apenas; nada foi enviado ao aparelho real.
Delphi 32-bit, ImageBase 0x400000. Unidade de identificação:
`HardwareID.pas` (string em 0xd4b9f8).

## 1. Identificação (OpenComm) — bytes enviados

A rotina aninhada de dump/validação em **0xd4c6fc** (chamada em 0xd4d7b0,
dentro de LocateAndTestHardware) faz até 5 tentativas; em cada uma escreve
na porta, via WriteBuffer **0xd46f08** (chamada em 0xd4c79f):

- buffer: constante em **0x1121f5c** (.data), tamanho **5** (ecx=5 em 0xd4c79a)
- **bytes enviados: `01 02 A3 00 00`**

Antes disso, LocateAndTestHardware (trecho 0xd4d6b4–0xd4d7b0): configura a
porta (nome, baud enum da tabela em 0x1121f61 = 0x0f, 0x0d, 0x0c — tenta
3 velocidades; 0x0f corresponde ao br460800 do log), registra o handler de
recepção OnRxChar = **0xd4c43c** (em 0xd4d6e5), abre a porta
(vtable+0x78 em 0xd4d760), espera 100 ms, limpa buffers
(0xd471a8/0xd471c4) e zera a string de resposta (obj+0x14).

Recepção: 0xd4c43c lê byte a byte (ReadBuffer 0xd4701c, chamada em
0xd4c486) e anexa à ShortString em obj+0x14. A validação (0xd4c6fc)
conta tentativa válida se a resposta tem ≥ 6 bytes (cmp em 0xd4c863) e
monta histograma dos 6 primeiros bytes (daí o formato do OpenCommDump.txt:
`#%0.3d-%d`, ValidAttempts, BestReplyStr).

Resposta observada no aparelho real: `06 00 01 12 00 52`. O 6º byte
(obj+0x1a, lido em 0xd4d7e6) é o byte de identificação do hardware:
tem o bit 5 mascarado (and 0xdf em 0xd4d7f1), é procurado o byte 0x06
(ACK) na resposta (string em 0xd4defc, Pos em 0xd4d81c) e o ID é
decodificado por **0xd4c16c**:

- obj+7 = bit 6; obj+6 = bit 5; obj+8 = bits 4–3; obj+9 = bits 2–0
- válido (obj+0xa, lido por 0xd4c434) se: byte ≠ 0xff, obj+7 < 2,
  obj+6 < 2, obj+8 < 3 e 2 ≤ obj+9 ≤ 5
- para 0x52 = 0101 0010b: obj+7=1, obj+6=0, obj+8=2, obj+9=2 → válido
- em seguida compara com 0x52 ignorando o bit 5 (**0xd4c544**, chamada em
  0xd4d849 com dl=0x52): é o modelo esperado neste programa.

## 2. LigaPIC — comandos AT (só para modelo Bluetooth)

LigaPIC (wrapper 0xc43628, chamado em 0xd4d602) só é executado se
obj+8 == 1 (cmp em 0xd4d5dd). No aparelho em questão obj+8 = 2 (USB/FTDI),
portanto **LigaPIC não roda nele**. Para registro, a sequência
(0xc448a0 → 0xc44654, 0xc44744, 0xc447bc, 0xc446cc; buffers em .data,
resposta esperada `\r\nOK\r\n` em 0x111ec5f):

1. `---` (0x111ec47, 3 bytes) — cCmdSetNinaConfigMode
2. `AT+UGPIOC=4,255\r` (0x111ec4f, 16 bytes) — cCmdGPIO4_PICPlus
3. `AT+UGPIOC=4,0\r` (0x111ec65, 14 bytes) — cCmdLigaPIC
4. `ATO1\r` (0x111ec4a, 5 bytes) — cCmdSetNinaDataMode

DesligaPIC (0xc4482c): `AT+UGPIOC=4,1\r` (0x111ec73, 14 bytes) no lugar
do passo 3. É controle de GPIO de módulo Bluetooth (Nina), não comando
do pré-amplificador de ECG.

## 3. Parar o stream (StopHardwareECGStream)

Função **0xd4b63c** (string de exceção em 0xd4b850; chamada em 0xd4d59f,
antes de testar cada porta/velocidade): abre a porta indicada, escreve
via WriteBuffer (chamada em 0xd4b703) **7 bytes** da constante em
**0x1121f50**:

- **bytes enviados: `06 01 03 A6 2F 00 7B`**

depois espera 100 ms e fecha. Ou seja, antes de identificar, o programa
manda parar qualquer stream em andamento.

## 4. Comando correlato: bateria (CmdUCBatReq)

Função 0xc44c7c envia **6 bytes** de 0x111ec34 (WriteBuffer em 0xc44ecd):

- **bytes enviados: `01 03 A6 35 00 00`**
- resposta esperada começa com o modelo em 0x111ec3a:
  `04 36 00 00 4D 48 57 42 61 74 46` ("....MHWBatF", zeros são curingas
  na comparação em 0xc44fc0)
- checksum da resposta calculado por **0xc44940**: semente 0xae; para
  i=1..3: `chk = ((buf[i] + chk) & 0xff) ^ 0xaa`; resultado gravado em
  0x111ec3e e conferido contra o byte correspondente da resposta.

Padrão de enquadramento observado nos comandos do pré-amplificador:
`01 <cmd> <...> 00 00` no envio (identificação cmd=0x02, bateria
cmd=0x03) e respostas começando com um byte de tipo/comprimento
(0x06 na identificação, 0x04 na bateria).

## 5. Stream de ECG — o que foi e o que não foi isolado

- Não foi isolado um "comando de iniciar stream" análogo: todos os
  chamadores diretos de WriteBuffer (0xd46f08) são identificação
  (0xd4c79f), parada (0xd4b703), AT genérico (0xc43bf6), bateria
  (0xc44ecd) e o método Write do componente serial (0x8ff845). O início
  da aquisição provavelmente passa pelo método virtual Write do
  componente serial ou por outra unidade (PreComm.pas, strings em
  0xbdbdc8/0xbdbfe4).
- Recepção/processamento do traçado: `TPreComm.RxCmdADPac` (string de
  exceção em 0xbdcc50, xref em 0xbdcbd9) e `TPreComm.MsgADPac`
  (0xbdd20c). No trecho analisado (0xbdc400 em diante) as amostras são
  tratadas como valores de **12 bits** (comparações com 0xfff em
  0xbdc6ad, 0xbdc712, 0xbdc775, 0xbdc7d8, 0xbdc83a — saturação) e há
  12 canais (comparações com 0xc em 0xbdc623/0xbdc884).
- Formato exato do pacote do traçado (cabeçalho, empacotamento das
  amostras, checksum) ainda não foi fechado nesta análise.

## Resumo prático para replicar a identificação

1. Abrir a COM do aparelho a 460800 baud (8N1 presumido do componente).
2. Opcional, como o original: enviar `06 01 03 A6 2F 00 7B` e esperar
   ~100 ms (parar stream anterior).
3. Enviar `01 02 A3 00 00`; esperar resposta de 6 bytes
   `06 00 01 12 00 52` (último byte = ID do hardware, campos acima).
4. Repetir até 5 vezes se necessário, como o original.

Qualquer teste no aparelho real deve ser sem paciente e validado contra
o programa original antes de uso clínico.

## 6. Segunda fase — enquadramento, comandos de informação e pacote AD

### 6.1 Enquadramento geral (MakeCmd/SendStr) — fato provado

- `TUCComm.SendStr` (0x8ff91c) chama `MakeCmd` (0x8febb4) com cmd=1 e
  escreve o resultado pelo método virtual Write (VMT+0x98, 0x8ff83c ->
  WriteBuffer 0xd46f08). Não há chamadores diretos de SendStr: ele só é
  usado como callback do `TCmdTest` (ver 6.2).
- Formato do quadro montado por MakeCmd:
  `01 <len(payload)+1> <CRC(cabeçalho)> <payload> <CRC(payload)>`
- CRC (0x8feb0c / CRCCheck 0x8fea9c): acumulador começa em 0; para cada
  byte: `chk = (chk + byte) & 0xff` (com +1 se passar de 0xff, ou seja
  soma com carry) e depois `chk ^= 0xaa`. O byte de CRC a anexar é
  `0xaa - chk` se `chk <= 0xaa`, senão `0xa9 - chk` (módulo 256).
- Conferências:
  - payload `00`: quadro `01 02 A3 00 00` — exatamente o comando de
    identificação já provado no aparelho real.
  - resposta real `06 00 01 12 00 52 F1`: F1 é o CRC calculado sobre os
    6 primeiros bytes (chk final 0xb8; 0xa9-0xb8 = 0xf1). O byte extra
    está explicado: é o CRC do quadro de resposta.
  - parar stream `06 01 03 A6 2F 00 7B`: payload `2F 00`, CRC do
    cabeçalho A6, CRC do payload 7B — confere; o `06` inicial é prefixo
    fora do quadro padrão.
  - bateria `01 03 A6 35 00 00`: payload `35 00`, CRC do cabeçalho A6,
    mas o CRC do payload seria 0x75 e a constante traz 00 (constante
    montada à mão, divergente do MakeCmd).

### 6.2 Comandos de informação / início (TCmdTest) — fato provado no código

- No construtor do TUCComm (0x8fe2b8), o `TCmdTest` (0x8fd618) é criado
  com listas CmdSend/CmdRec de 4 payloads de 1 byte, constantes
  AnsiString em 0x8fe4a4/0x8fe4b4/0x8fe4c4/0x8fe4d4:
  `00` (SCmdPRInfo), `20` (SCmdSoftInfo), `21` (SCmdData),
  `22` (SCmdSerie). SendStr é o callback de envio; OnCmdResult é
  0x8fefa8.
- Ao habilitar (UCEnabled -> UCOpen 0x8ff6a8), o TCmdTest envia os
  comandos em sequência (SendCmd 0x8fdb5c, reenvio em 0x8ff041/0x8ff069
  conforme as respostas) e as respostas atualizam o UCInfo
  (SetFromSCmd 0x8fe210).
- Quadros resultantes (MakeCmd):
  - `00` -> `01 02 A3 00 00` (identificação, já provado)
  - `20` -> `01 02 A3 20 20`
  - `21` -> `01 02 A3 21 1F`
  - `22` -> `01 02 A3 22 1E`
- Não existe outro comando de "iniciar stream": todos os chamadores de
  WriteBuffer são identificação, parada, AT/Bluetooth, bateria e o
  Write do componente; AcqOpen (0xbdd534) e o setter AcqEnabled
  (0xbdbe90) não enviam bytes — só preparam recepção local (taxa
  gravada [ebx+0xab0]=1200, thread de aquisição, notificações).
  Inferência forte: após a sequência de informação (em especial
  SCmdData 0x21), o aparelho passa a transmitir os pacotes AD
  continuamente; o programa apenas passa a recebê-los. Isso ainda
  precisa de prova no aparelho real (receita na seção 7).
- Nenhum comando de configuração de ganho/filtro/derivações foi
  encontrado: Filters vem vazio no DFM do THardware e não há outros
  payloads de comando além de 00/20/21/22, 2F 00 (parar) e 35 00
  (bateria).

### 6.3 Modo de canais e tamanho do pacote — fato provado

- DFM do THardware (recurso em 0x168f805): TMPreComm "Pre" com
  UCEnabled, IsECG, AcqEnabled, ECGBinEnabled, **ADChMode=cm13**,
  Filters vazio, DetQRSCh=1.
- SetADChMode (~0xbdbed0) usa tabelas em .data: canais por modo
  (0x111c9f4) `7,8,9,12,13`; comprimento do pacote (0x111ca08)
  `12,14,15,20,18`. Para cm13: 13 canais, **pacote de 18 bytes**
  (gravado também como RxLenPack do UCComm). Para cm12 seriam
  12 canais / 20 bytes.
- fAcqEnabled = offset 0x9d8, fADChMode = 0x9db, fADLenPac = 0x9f4
  (tabela de campos RTTI em 0xbd9333).

### 6.4 Formato do pacote AD (RxCmdADPac, 0xbdc31c) — fato provado no código

- `Pac` é AnsiString 1-indexada; timeout de espera de 5000 ms antes do
  parse; MsgADPac (~0xbdcfa0) trata mensagens 0x5f4/0x5f5/0x5f6
  (0x5f6 -> AcqClose).
- Primeiros 12 bits (Pac[1] + nibble baixo de Pac[2], little-endian,
  máscara 0xfff): **número de sequência** de 12 bits, conferido contra
  o esperado em [ebx+0x9ee] e incrementado módulo 0xfff.
- Em seguida, **10 valores brutos de 12 bits** em fluxo contínuo
  little-endian de bits a partir do nibble alto de Pac[2]
  (valor par: `(Pac[2]>>4) | (Pac[3]<<4)`; valor ímpar: palavra LE dos
  dois bytes seguintes & 0xfff, e assim por diante).
  Sequência + 10 amostras = 11 x 12 bits = 132 bits, ocupando até o
  byte 17; no pacote cm13 de 18 bytes sobra ~1 byte final, compatível
  com CRC/trailer (a confirmar com captura real; o enquadramento
  externo é feito pelo interpretador do UCComm com RxLenPack=18).
- Os 10 valores são mapeados para até 13 canais em [ebx+0xa34], com
  inversão `0xfff - valor` nos canais habilitados pela máscara global
  (0x113f46c, conteúdo dinâmico). Derivações calculadas a partir dos
  canais [ebx+0xa36]/[ebx+0xa38] com diferenças/médias e clamp
  0..0xfff; verificações de saturação/faixa (ex.: valor bruto 9 entre
  0x58 e 0xfa8; limites 0x7d/0xf82/0x18a/0x4b0/0xb54/0xeb5/0x32/0xfcd);
  tabela de ordem de canais em 0x111cb2d:
  `03 00 01 0c 0a 05 04 07 08 09 06 0b 02`.
- Ordem de derivações no registro (inspeção anterior):
  D1, D2, V2, D3, AVR, AVL, AVF, V1, V3, V4, V5, V6.
- Taxa: 1200 amostras/s (campo gravado no AcqOpen e manual Cardios).

### 6.5 VMT do TUCComm/TPreComm (validado)

Base 0x8fc5f0: BeforeChange +0x48, AfterChange +0x4c, BeforeClose
+0x68, UCOpen +0x90, UCClose +0x94, Write +0x98, Read +0x9c,
Reset +0xb0, SendStr +0xb4. Chamadas +0x74 com cl=5/6 e edx=-1
existem na abertura/fechamento; função não identificada com segurança
(não afirmar que é DTR/RTS).

## 7. Receita de teste sugerida (sem paciente, com simulador)

1. Fechar o programa original; conectar o Dynamis (COM9) ao simulador
   de paciente ou sem eletrodos em pessoa.
2. Abrir a COM a 460800 baud, 8N1, sem controle de fluxo.
3. Opcional: enviar parar stream `06 01 03 A6 2F 00 7B`, esperar
   ~100 ms, descartar o que chegar.
4. Enviar `01 02 A3 00 00` e conferir a resposta
   `06 00 01 12 00 52 F1` (CRC F1).
5. Enviar em sequência, esperando resposta de cada um (timeout ~1 s,
   reenviar se não responder, como o TCmdTest):
   `01 02 A3 20 20`, depois `01 02 A3 21 1F`, depois
   `01 02 A3 22 1E`. Registrar todas as respostas em hexadecimal.
6. Depois disso, escutar por 5-10 s e gravar tudo que chegar:
   esperado, se a inferência estiver certa, é um fluxo contínuo de
   pacotes de 18 bytes a ~1200 pacotes/s (sequência de 12 bits
   incrementando, 10 amostras de 12 bits por pacote). Conferir
   tamanho, sequência, taxa e o byte final (CRC?).
7. Parar com `06 01 03 A6 2F 00 7B` e fechar a porta.
8. Comparar o traçado decodificado com o do programa original no
   mesmo simulador antes de qualquer uso clínico. Se o fluxo não
   começar após o passo 5, registrar as respostas dos comandos
   20/21/22 — elas dizem o próximo passo da análise.

## 8. Terceira fase — por que a sequência separada não iniciou (teste real 28/12)

Resultado real (COM9, 460800, simulador ligado), duas tentativas:
`01 02 A3 00 00` -> `06 00 01 12 00 52 F1`; `01 02 A3 20 20`,
`01 02 A3 21 1F`, `01 02 A3 22 1E` -> sem resposta; escuta 8 s = 0
bytes. Ressalva registrada depois: o programa original estava aberto
minimizado durante esses testes e o teste será refeito com ele
fechado — se o novo teste (mesmo que com a receita antiga) iniciar o
stream, a sequência estava certa e o resultado anterior estava
contaminado. Independentemente disso, a reanálise abaixo achou um
erro de interpretação na seção 6.2 que explica o silêncio.

### 8.1 CRCs conferidos (MakeCmd 0x8febb4 / CRC 0x8feb0c)

Recalculados byte a byte pela rotina: payload `00` -> `01 02 A3 00 00`
(certo, provado no aparelho); `20` -> `01 02 A3 20 20` (certo);
`21` -> `01 02 A3 21 1F` (certo); **`22` -> `01 02 A3 22 22`**
(a seção 6.2 trazia `...22 1E`, CRC errado: chk de `22` é 0x88 e
0xaa-0x88 = 0x22). Ou seja, um dos quatro quadros do teste estava com
CRC inválido — mas `20` e `21` estavam corretos e também não
responderam, então o CRC não é a causa principal.

### 8.2 O TCmdTest envia os 4 payloads NUM QUADRO SÓ — fato provado

- No construtor do TCmdTest (0x8fd618), o laço em 0x8fd705 monta
  `[ebx+0x20]` concatenando todos os payloads de envio:
  `00 20 21 22` (4 bytes).
- `SendCmd` (0x8fdb5c) passa exatamente essa string ao callback
  SendStr (chamada em 0x8fdb6e). Logo o quadro que o programa
  original envia é MakeCmd(payload=`00 20 21 22`):
  **`01 05 90 00 20 21 22 C2`** (CRC cabeçalho 0x90, CRC payload 0xC2).
  Nunca são enviados quadros separados de `20`, `21` ou `22` na
  abertura — daí o aparelho ignorar os quadros individuais do teste
  (ele só responde ao `00` isolado, que é o comando de identificação
  do HardwareID, outro caminho).
- Respostas: o tratador em 0x8fdcb0 casa o 1º byte do payload de
  cada quadro recebido com `00/20/21/22`, conta por comando e, ao
  completar os 4, posta a mensagem 0x5fb e chama OnCmdResult
  (0x8fefa8) com contagem 4. Espera-se, portanto, 4 quadros de
  resposta (um por informação), não um ACK único.
- OnCmdResult: valida UCInfo (SetFromSCmd 0x8fe210) e a versão;
  `[ebx+0x158]` começa em 3 (0x8ff615) e a cada rodada completa
  decrementa e **reenvia o quadro combinado** (0x8ff041/0x8ff069),
  até zerar, quando marca CommIsOk ([eax+0x10a]=1 em 0x8fef5c).
  Ou seja, o original envia `01 05 90 00 20 21 22 C2` **até 3 vezes**,
  esperando as 4 respostas de cada rodada.
- Retry parcial: timer de 200 ms (criado em 0x8fd6b3, callback
  0x8fdbac); se após >5 ticks (~1,2 s) faltarem respostas, reenvia
  um quadro só com os payloads pendentes concatenados (montagem em
  0x8fdc02–0x8fdc59). É o único caso em que payloads vão em quadro
  menor — e mesmo assim concatenados, nunca um a um por iniciativa.
- Momento do envio: UCOpen (0x8ff6a8) abre a porta
  (Enabled setter 0xd498a8), chama Reset (+0xb0, 0x8ff8d4: limpa
  contadores e reinicia interpreter/CmdTest) e a rotina 0x8ff608,
  que habilita o TCmdTest (0x8fdb18 -> 0x8fde1c -> SendCmd) e espera
  até 1000 ms ([ebx+0x120]=0x3e8) processando mensagens, até
  CommIsOk ou erro. AcqOpen (0xbdd534) só chama UCEnabled=1
  (0x8fe5a8 -> UCOpen), desabilita o CmdTest em seguida e prepara a
  recepção local — nenhum byte além do quadro combinado (x até 3).

### 8.3 Chamada virtual +0x74 (cl=5/6, edx=-1) — identificada

+0x74 da VMT (0x8fc5f0) = **0xd4a7e4**, método de erro do componente
serial (TCCustomComm): registra o erro (0xd4a2f0), dispara o evento
se o código estiver na máscara de erros críticos ([eax+0xe8],
configurada com 0x64 no construtor) e, conforme o código, levanta
exceção ("Erro no tratador de eventos...", "o dispositivo não está
ativo!") ou chama o tratador padrão (+0x54). cl=5 = erro de
comunicação com o pré-amplificador (timeout do UCOpen, 0x8ff698;
OnCmdResult falho, 0x8fef94), cl=6 = erro de versão (0x8fef80).
**Não gera byte nenhum, não é DTR/RTS/break.**

### 8.4 DTR/RTS, break, baud, payloads vizinhos

- Nenhuma chamada a SetDTRState/SetRTSState/SetBREAKState no caminho
  UCOpen/AcqOpen; os únicos atos na porta são abrir (DCB do
  componente: 460800, 8N1), purge de buffers e o quadro combinado.
  EscapeCommFunction só é alcançável pelos setters de linha, não
  usados aqui. Baud não muda após a abertura.
- Payloads de comando existentes continuam sendo só `00 20 21 22`
  (combinados), `2F 00` (parar) e `35 00` (bateria). Não há payload
  "start" vizinho (2E/30 etc.) em nenhum chamador de WriteBuffer/
  SendStr. O início do stream, se a inferência estiver certa, é
  consequência de o aparelho receber o quadro combinado (em especial
  o item `21` SCmdData dentro dele) — a provar no teste revisado.

### 8.5 Sequência completa do original, do zero ao stream

1. (LocateAndTestHardware, antes) parar stream
   `06 01 03 A6 2F 00 7B`, abrir, identificar `01 02 A3 00 00`,
   fechar.
2. AcqOpen/UCOpen: abrir COM a 460800 8N1, purge, enviar
   **`01 05 90 00 20 21 22 C2`**, esperar 4 quadros de resposta
   (payloads começando com 00, 20, 21, 22); repetir o envio até
   3 rodadas completas (timeout total ~1 s no original; retry de
   pendentes após ~1,2 s).
3. CommIsOk; CmdTest desabilitado; recepção dos pacotes AD de
   18 bytes a 1200/s passa a ser processada (RxCmdADPac).
4. Parar: `06 01 03 A6 2F 00 7B` e fechar (UCClose 0x8ff77c).

## 9. Receita de teste revisada (simulador, programa original FECHADO)

1. Fechar de vez o programa original (não só minimizar); Dynamis na
   COM9 ligado ao simulador de paciente.
2. Abrir COM9 a 460800, 8N1, sem fluxo; descartar buffer.
   Opcional: enviar parar `06 01 03 A6 2F 00 7B`, esperar 100 ms,
   descartar o que chegar.
3. Enviar **`01 05 90 00 20 21 22 C2`** e escutar até 1,5 s gravando
   tudo em hex/binário. Esperado: 4 quadros de resposta.
4. Repetir o passo 3 mais 2 vezes (total 3 rodadas, como o
   original), registrando cada rodada separada.
5. Escutar 8 s gravando tudo: esperado fluxo de pacotes de 18 bytes
   a ~1200/s. Conferir tamanho/sequência/taxa/byte final.
6. Enviar parar `06 01 03 A6 2F 00 7B`, fechar a porta.
7. Se o passo 3 não trouxer resposta nenhuma: repetir com DTR e RTS
   ligados desde a abertura (variante B) e registrar; se responder
   mas não houver stream no passo 5, as respostas dos itens
   00/20/21/22 dizem o próximo passo. Comparar o decodificado com o
   programa original no mesmo simulador antes de uso clínico.

## 10. Quarta fase — o comando de INICIAR o stream existe: payload `30 00`

Resultado real novo (COM9, 460800, simulador ligado, programa
original fechado, duas execuções idênticas): parar
`06 01 03 A6 2F 00 7B` -> 0 bytes; identificação -> `06 00 01 12 00
52 F1`; quadro combinado `01 05 90 00 20 21 22 C2` -> 23 bytes
`06 00 01 12 00 52 F1 0F 20 00 01 33 21 FF FF FF FF 22 FF FF FF FF
F4`, repetido nas 3 rodadas; escuta 8 s = 0 bytes. Informações OK,
stream não começou sozinho — porque falta o comando de início, que
as seções 6.2/8.4 afirmaram não existir. **Correção: ele existe** e
foi achado reexaminando o AcqOpen.

### 10.1 O envio que faltava (fato provado no código)

- `AcqOpen` (0xbdd534), depois de UCEnabled=1 (0xbdd564 ->
  0x8fe5a8 -> UCOpen + quadro combinado x3) e de desabilitar o
  CmdTest (0xbdd57e), prepara a recepção local e em **0xbdd5cb
  chama 0xbdd3c8**.
- 0xbdd3c8 chama o método virtual **SendStr** (VMT+0xb4, chamada em
  0xbdd3e7) com a constante AnsiString em **0xbdd428**: comprimento
  2, payload **`30 00`**. Quadro MakeCmd resultante:
  **`01 03 A6 30 00 7A`** (CRC cabeçalho A6, CRC payload 7A —
  recalculado pela rotina da seção 6.1 e conferido).
- É o par exato do parar: a função gêmea 0xbdd42c envia, pelo mesmo
  SendStr (0xbdd44b), a constante em 0xbdd48c, payload **`2F 00`**
  (quadro `01 03 A6 2F 00 7B`; o `06` inicial da constante do
  StopHardwareECGStream é prefixo daquele caminho). 0xbdd42c é
  chamada no AcqClose (0xbdd750, em 0xbdd774) quando UCEnabled e
  não-demo. Ou seja: **2F = parar, 30 = iniciar** — vizinhos, como
  suspeitado, mas o 30 não aparece em chamador direto de
  WriteBuffer/MakeCmd: só via virtual SendStr, por isso escapou das
  buscas anteriores (MakeCmd só tem 1 chamador direto, dentro do
  próprio SendStr 0x8ff964; SendStr não tem chamador direto).
- Varredura de todas as chamadas virtuais +0xb4 no .text: no
  TPreComm (0xbdd3e7, 0xbdd44b, 0xbddad8, 0xbddbd2, 0xbddd95,
  0xbdde13, 0xbddf27, 0xbde03d) os demais são RCom* (comunicação
  remota: payloads dinâmicos começando com 01, e 0xbddaec =
  `05 10 28`), não usados na abertura da aquisição local. Nenhum
  outro payload de aquisição além de `00 20 21 22`, `30 00`,
  `2F 00` e `35 00` (bateria).

### 10.2 Depois do CommIsOk / OnCmdResult — nenhum envio novo ali

OnCmdResult (0x8fefa8): valida UCInfo (SetFromSCmd 0x8fe210),
compara versão, decrementa [ebx+0x158] e reenvia o combinado
(0x8ff041) ou, ao zerar, copia o UCInfo e chama o virtual +0x84
(0x8ff033, notificação local CommIsOk). Nenhum SendStr/WriteBuffer
nesse caminho. O envio seguinte é só o `30 00` do AcqOpen, após o
UCOpen retornar (o UCOpen espera o CommIsOk até ~1 s, seção 8.2).
Setter AcqEnabled (0xbdbe90) só despacha AcqOpen/AcqClose.
Chamadores do AcqOpen: setter (0xbdbea2) e telas de aquisição
(0xc4ae2f, 0xc4eab3, 0xc76664 — esta última só chama se já
UCEnabled, [eax+0x108]≠0 em 0xc7664c), sempre com o PreComm global
([0x113f7bc]+0x6c) e parâmetro de [0x11411b0]+4. Nenhum byte extra
antes/depois nessas telas no trecho examinado.

### 10.3 Leitura das respostas reais

Os 23 bytes são **2 quadros**, não 4: (a) `06 00 01 12 00 52 F1`
(len 6, payload `00 01 12 00 52`, CRC F1 confere); (b)
`0F 20 00 01 33 21 FF FF FF FF 22 FF FF FF FF F4` (len 0x0F=15,
payload `20 00 01 33 21 FF FF FF FF 22 FF FF FF FF`, CRC F4
confere pela mesma rotina). Ou seja, o aparelho agrupa: item 20 =
`00 01 33` (versão/software: 0x33 = '3'), item 21 (Data) =
`FF FF FF FF`, item 22 (Serie) = `FF FF FF FF` — data e número de
série não gravados/vazios (0xFFFFFFFF), comum em aparelho sem
serialização; não é sinal de modo que não transmite, nem de
eletrodo/simulador não detectado: o original aceita essas respostas
(SetFromSCmd só valida estrutura/versão) e segue para o `30 00`.
O stream não começou simplesmente porque o `30 00` não foi enviado
no teste.

### 10.4 Sequência exata da tela de aquisição até o 1º pacote AD

1. (Antes, LocateAndTestHardware) parar `06 01 03 A6 2F 00 7B`,
   identificar `01 02 A3 00 00`, fechar.
2. AcqOpen: ECGBinOpen se habilitado (0xbdd54c, arquivo local),
   UCEnabled=1 -> abrir COM 460800 8N1, purge, enviar
   `01 05 90 00 20 21 22 C2` esperando as respostas, até 3 rodadas
   (CommIsOk).
3. CmdTest desabilitado; recepção local preparada (taxa 1200,
   thread, buffers).
4. **Enviar iniciar: `01 03 A6 30 00 7A`** (0xbdd3c8).
5. Pacotes AD de 18 bytes a 1200/s passam a chegar (RxCmdADPac).
6. AcqClose: enviar parar via SendStr `01 03 A6 2F 00 7B`, fechar.

DTR/RTS: nenhum toggling explícito nesse caminho (seção 8.4 segue
válida); se o passo 4 não iniciar no teste, a variante B (DTR/RTS
ligados desde a abertura) continua como hipótese secundária, pois
o DCB padrão do componente não foi fechado byte a byte.

## 11. Receita de teste revisada 2 (simulador, programa original FECHADO)

1. Fechar de vez o programa original; Dynamis na COM9 ligado ao
   simulador de paciente.
2. Abrir COM9 a 460800, 8N1, sem fluxo; descartar buffer.
   Opcional: parar `06 01 03 A6 2F 00 7B`, esperar 100 ms, descartar.
3. Enviar `01 05 90 00 20 21 22 C2`, escutar até 1,5 s; repetir até
   3 rodadas registrando cada uma (esperado: os mesmos 23 bytes).
4. **Enviar iniciar `01 03 A6 30 00 7A`** e escutar 8 s gravando
   tudo em binário+hex. Esperado: fluxo contínuo de pacotes de
   18 bytes a ~1200/s (sequência de 12 bits incrementando + 10
   amostras de 12 bits; conferir tamanho, taxa e byte final).
5. Enviar parar `01 03 A6 2F 00 7B` (ou com prefixo 06), fechar.
6. Se o passo 4 der 0 bytes: repetir tudo com DTR e RTS ligados
   desde a abertura (variante B) e registrar; se ainda assim nada,
   testar enviar o `30 00` logo após a 1ª rodada do combinado
   (sem esperar as 3). Comparar o decodificado com o programa
   original no mesmo simulador antes de qualquer uso clínico.

## 12. Quinta fase — mapeamento dos canais, derivações e validação na captura

### 12.1 Máscara de inversão e canais internos (fato provado)

Em RxCmdADPac (0xbdc31c), os 10 valores brutos `raw[0..9]` (12 bits,
após a sequência) são distribuídos para o array interno de 13 canais
`fADPac` ([ebx+0xa34]) pelo laço em 0xbdc5de–0xbdc645: para cada canal
interno `i` (0..12), se a máscara global (ponteiro [0x113f46c], valor
inicial 0x11188b0) tiver `mask[i] == 1`, consome o próximo valor bruto
e grava `ch[i] = 0xfff - raw[j]`; se `mask[i] == 0`, o canal fica com
o valor inicial 0x800 e é preenchido depois por cálculo.
Máscara cm13 em 0x11188b0: `00 01 01 01 01 00 00 01 01 01 01 01 00`.

Consumo dos brutos, na ordem:

| bruto | canal interno | destino final |
|---|---|---|
| raw[0] | ch[1] | D1 |
| raw[1] | ch[2] | D2 |
| raw[2] | ch[3] (provisório) | entrada do cálculo do ch[3] final (XXX) |
| raw[3] | ch[4] | V5 |
| raw[4] | ch[7] | V2 |
| raw[5] | ch[8] | V3 |
| raw[6] | ch[9] | V4 |
| raw[7] | ch[10] | V1 |
| raw[8] | ch[11] | V6 |
| raw[9] | — | não entra em canal; só conferência de faixa (0x58..0xfa8 em 0xbdc852; fora disso marca erro 0x0d). Na captura vale ~2951 constante: referência/status do aparelho, não sinal. |

Todos os 9 brutos de sinal sofrem a mesma inversão `0xfff - raw`.
Não há ganho/coeficiente por canal nesta etapa.

### 12.2 Canais calculados (fato provado, 0xbdc647–0xbdc84e)

Com `a = ch[1]` (D1) e `b = ch[2]` (D2), constantes float em
0xbdcc38=2.0, 0xbdcc3c=4095.0, 0xbdcc40=1024.0, arredondamento
Delphi (call 0x4086a8) e clamp 0..0xfff em todos:

- `ch[12] = clamp(round(b - a) + 0x800)` → D3 = D2 − D1
- `ch[0]  = clamp(round(4095 - (a + b)/2))` → AVR = −(D1 + D2)/2
- `ch[6]  = clamp(round(a - b/2 + 1024))` → AVL = D1 − D2/2
- `ch[5]  = clamp(round(b - a/2 + 1024))` → AVF = D2 − D1/2
- `ch[3]  = clamp(ch[4] - ch[3]_provisório + 0x800)` → XXX = V5 − raw[2] invertido

São exatamente as relações de Einthoven/Goldberger, o que confirma
ch[1]=D1 e ch[2]=D2 e, por consequência, a leitura da tabela abaixo.

### 12.3 Ordem final AD12 (fato provado)

A conversão para o pacote entregue ao restante do programa é
0xbdd324 (chamada em 0xbdce52): para i=0..12,
`AD12[ fADToAD12[i] ] = ch[i] - 0x800`, onde fADToAD12 ([ebx+0xa82],
copiado em SetADChMode de 0x111caa8, modo cm13) e fADChIdx
([ebx+0xa68], de 0x111ca26) valem, para cm13:
`[3, 0, 1, 12, 10, 5, 4, 7, 8, 9, 6, 11, 2]`.
A mesma tabela é usada como bytes em 0x111cb2d para mapear os flags
de saturação (fCanaisSaturados) em 0xbdc87d.
Os nomes por índice AD12 (array de ShortString em 0x1118980):
`0:D1 1:D2 2:D3 3:AVR 4:AVL 5:AVF 6:V1 7:V2 8:V3 9:V4 10:V5 11:V6 12:XXX`.

Fórmulas prontas, em contagens centradas (AD12, faixa ±2048):

```
D1  = 2047 - raw[0]
D2  = 2047 - raw[1]
V5  = 2047 - raw[3]
V2  = 2047 - raw[4]
V3  = 2047 - raw[5]
V4  = 2047 - raw[6]
V1  = 2047 - raw[7]
V6  = 2047 - raw[8]
D3  = D2 - D1
AVR = -1 - round((D1 + D2) / 2)     (o -1 vem do 4095 da fórmula original)
AVL = round(D1 - D2 / 2)
AVF = round(D2 - D1 / 2)
XXX = V5 - (2047 - raw[2])
```
(antes do −0x800 final, cada ch[i] sofre clamp 0..0xfff; na prática,
clamp do AD12 em −2048..+2047.)

### 12.4 Escala contagens/mV — não encontrada no código

Nenhuma constante de calibração (contagens por mV ou µV por contagem)
foi encontrada no caminho PreComm → AD12: a saída é contagem assinada
centrada em 0 (0x800 = zero), 12 bits, sem fator de escala. As
constantes de ganho encontradas (0x1118938 em diante: 1, 2, 0.5, 0.25
para 10/20/5/2,5 mm/mV) são fatores relativos de exibição. A escala
absoluta terá de vir de calibração externa (simulador com amplitude
conhecida ou pulso de 1 mV) comparando com a tela do original.

### 12.5 Validação contra a captura do simulador (28/12)

Captura `captura4-dynamis-20261228-085430.bin`: 9559 pacotes,
sequência sem falhas, RR médio 1204 amostras → FC ≈ 59,8 bpm
(tela do original em outro instante: 61). Morfologia média por
derivação calculada pelas fórmulas acima bate com a tela:
D1 pequena positiva, D2 média positiva, D3 média, AVR invertida
pequena, AVL quase plana, AVF média, V1 com S profundo,
V2/V3 com S profundo e onda T, V4 com R alto.
V5/V6 não servem de validação morfológica nesta captura: as saídas
V5/V6 do simulador estão ruins e V1/V2 foram ligados nos lugares de
V5/V6, o que explica V5/V6 invertidas na tela do original.
Duplicações nos brutos: raw[2] e raw[8] (V6) são praticamente o
mesmo sinal (correlação 1,00, mesma RMS ~195, offset constante de
~83 contagens, resíduo RMS ~13) — mesma fonte do simulador
alimentando a entrada V6 e a entrada extra raw[2], coerente com a
ligação improvisada; raw[3] (V5) e raw[6] (V4) também são fortemente
correlacionados (1,00, razão de amplitude ~1,21). Isso não indica
erro de mapeamento: o mapeamento vem das tabelas do código e as
relações de Einthoven/Goldberger fecham exatamente.
