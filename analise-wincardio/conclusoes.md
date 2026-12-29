# Análise WinCardio 6.0.1.1 + ConfigWin — protocolo serial Micromed

Data: 2026-12-28. Arquivos analisados sem executar: `WinCardio.exe` (7.951.360 bytes) e
`ConfigWin.exe` (739.328 bytes), extraídos dos zips enviados pelo usuário.

> **Correção do usuário (2026-12-28):** o WinCardio 6.0.1.1 é o programa do aparelho
> **v6**, não do v5. A análise foi ajustada: verificou-se se ele tem caminho serial/COM
> legado para o v5 (não tem — evidência abaixo) e o protocolo serial foi extraído do
> **ConfigWin.exe**, que é um programa de ensaio/calibração da Micromed. Não se presume
> que o protocolo do ConfigWin seja idêntico ao do v5 clínico sem teste no aparelho real.

## 1. Os dois executáveis

- Ambos PE32 GUI Intel 80386, ImageBase `0x400000`, **C++Builder** (símbolos exportados
  mangled `@...$qqr`, RTTI VCL, formulários DFM embutidos).
- `WinCardio.exe`: data interna 2010-07-09. `ConfigWin.exe`: 2010-05-12.

### WinCardio.exe — sem caminho serial (fato provado)

- **Não importa nenhuma API serial**: nada de `SetCommState`, `GetCommState`,
  `EscapeCommFunction`, `PurgeComm`, `SetupComm`, `ClearCommError` (imports KERNEL32
  conferidos um a um). Importa `CreateFileA`/`ReadFile`/`WriteFile` genéricos,
  `DeviceIoControl`, `SETUPAPI` e **`SIUSBXP.DLL` por ordinais 1, 2, 3, 4, 6, 7, 9, 12,
  13, 15, 16** (USBXpress da Silicon Labs).
- Strings: classe **`TCommEletroUSBExpress`** e `TEletro`; **nenhuma string `COMn`,
  baud ou porta serial**. `TSerialHD` é leitura de serial do HD para licença, não
  comunicação com aparelho. Exports: 3404 símbolos, nenhum de porta/serial de ECG.
- **Conclusão: o WinCardio 6.0.1.1 não tem caminho serial/COM legado para o v5.** O
  caminho de aparelho dele é USB via USBXpress.
- Caminho USB do v6 (registrado, não aprofundado): em `0x432d14` enumera dispositivos
  USBXpress (ordinal 1 = contagem, ordinal 2 = strings do produto), compara VID/PID com
  as strings **`14e6`** (`0x6ca8b0`) e **`0004`** (`0x6ca8b5`) — bate com o
  `VID_14E6&PID_0004` visto na varredura do v6 — abre (ordinal 3), configura fluxo
  (ordinal 16, 7 argumentos), velocidade **`0x38400` = 230400** (ordinal 13, em
  `0x432e15`) e buffer `0x800` (ordinal 15). Leitura/escrita por ordinais 6/7/9/12 nos
  wrappers em `0x432eb8`–`0x4330af`.
- Tensão registrada: na varredura o v6 aparece com driver **WinUSB**, enquanto este exe
  de 2010 usa **USBXpress (SIUSBXP.DLL)**. Não presumir que são o mesmo caminho sem
  evidência — pode haver driver mais novo substituindo a pilha.

### ConfigWin.exe — tem o caminho serial completo (fato provado)

- Importa `CreateFileA`, `GetCommState`, `SetCommState`, `SetCommTimeouts`,
  `SetupComm`, `PurgeComm`, `ClearCommError`, `EscapeCommFunction`, `ReadFile`,
  `WriteFile`. Sem FTDI D2XX, sem WinUSB.
- Formulário principal (DFM extraído): título **“Ensaios Cartão 50000502”**, relatório
  “.:: PCI MICROMED 50000502::.”, modelos **ErgoPC, Wincardio, Elite, CardioVET**,
  campos Data/Lote/Nro de Série/Executado por/Modelo, **9 canais 0–8** com
  Canal/Offset/Offset Dif/Min/Max/Ganho, radio de entrada **0 mV / 1 mV**, grupo
  “Porta Serial” com `TComboBoxPortas` listando **COM1: a COM9:**, botões Inicia/Para
  e Imprime.
- Ou seja: é programa de **ensaio/calibração de fábrica** de cartão PCI Micromed
  50000502, não necessariamente o programa clínico do v5. O protocolo serial dele é
  evidência forte da família Micromed, mas **não prova sozinho que o v5 usa exatamente
  o mesmo protocolo** — confirmar no aparelho real antes de integrar.
- A porta é escolhida manualmente no combo (texto do combo passado ao construtor do
  `TEletro` em `0x401bf5`); não foi encontrada gravação da porta em registro/config
  (imports de registro são só de leitura: `RegOpenKeyExA`/`RegQueryValueExA`).

## 2. Porta serial: velocidade e parâmetros (ConfigWin, fato provado)

Abertura em `0x40626c`:

- `CreateFileA(nome, GENERIC_READ|GENERIC_WRITE, share=0, OPEN_EXISTING, flags=0x80)`.
- DCB forçado após `GetCommState`: **BaudRate `0xE100` = 57600**, ByteSize **8**,
  Parity **0** (nenhuma), StopBits **0** (1 stop) → **57600 8N1**.
- Flags: `fBinary=1`, `fDtrControl=01` (DTR habilitado), `fRtsControl=01` (RTS
  habilitado), sem controle de fluxo (CTS/DSR/XON/XOFF desligados).
- `SetupComm(handle, in=0x8000, out=0x40)`.
- Timeouts: `ReadIntervalTimeout=MAXDWORD`, multiplicador 0, constante de leitura
  1000 ms, constante de escrita 1000 ms.
- Erros internos em `+0x30`: `0x1E` falha ao abrir, `0x28` falha no `SetCommState`
  (“Porta serial não disponível.”), `0x0A` falha de alocação.

## 3. Comandos (1 byte ASCII cada)

Despachante em `0x4064a8`: recebe código interno e escreve **1 byte** da tabela em
`0x491ce6` (`I O O P P O B B S U Z C I S Z B I B C I U S`). Mapeamento observado:

| Código | Byte | Efeito observado no código |
|---|---|---|
| 10 | `I` 0x49 | limpa FIFO, modo normal (`+0x170=20`) — **iniciar aquisição** |
| 20 | `P` 0x50 | modo 0, encerra thread — **parar** |
| 50 | `O` 0x4F | `+0x38=1` (zera saída dos canais no parser) |
| 60 | `B` 0x42 | `+0x38=0` |
| 70 | `B` 0x42 | sem efeito colateral visível |
| 80 | `S` 0x53 | radio entrada = 1 mV (handler `0x401ed4`) |
| 90 | `U` 0x55 | radio entrada = 0 mV |
| 100 | `Z` 0x5A | enviado antes de iniciar (ver sequência) |
| 110 | `O` 0x4F | modo coleta de calibração (`+0x170=30`) |
| 120 | `O` 0x4F | dorme 100 ms, `PurgeComm(0x0F)`, modo 0 — parar coleta e limpar |
| 130 | `P` 0x50 | reset por linhas: CLRDTR, CLRRTS, 100 ms, SETRTS, SETDTR, 100 ms, escreve `P` |

Não há comandos de ganho/filtro/derivações/bateria/identificação neste programa; ganho
e offsets são calculados no PC (seção 5). Significado exato de `O`/`B` (códigos 50/60)
desconhecido.

## 4. Sequências

### Iniciar (botão Inicia, `0x401b04`)

1. Cria `TEletro` com a porta do combo (abre a porta, 57600 8N1, DTR/RTS ligados).
2. Roda a sincronização/calibração `0x406744` (abaixo).
3. Envia **`U`**, depois **`Z`**, dorme 100 ms, envia **`I`** → aquisição normal.
4. Parar (botão Para): envia **`P`** (código 20) e destrói o objeto.

### Sincronização/calibração (`0x406744`)

1. Escreve **`C` (0x43)**, espera 50 ms, lê e procura resposta cujo **último byte seja
   `I` (0x49)**; repete a cada ~50 ms até 1000 ms, senão erro `0x3C`
   (“Falha na sincronização”).
2. Escreve `I`, espera 500 ms; `S`, 500 ms; `Z`, 500 ms.
3. Coleta com comando 110 (`O`) até **256 pacotes** ou 1500 ms (senão erro `0x5A`);
   para com comando 120 (`O`). Offsets da 1ª fase = soma de cada canal `>> 8` em `+0x78`.
4. Escreve `B`, espera resposta terminando em `I` (mesmo esquema 50 ms/1000 ms).
   Escreve `I`, 500 ms; `B`, 1000 ms. Coleta 256 pacotes; offsets da 2ª fase em `+0xAC`.
5. Escreve `C`, espera resposta terminando em `I`. Escreve `I`, 1000 ms. Coleta 256
   pacotes. Escreve **`U`** ao final.
6. Ganho de cada canal = `53687091200 / soma256`
   (`200 × 256 × 1048576`). Como o parser aplica `(raw − offset1 − offset2) × ganho >> 20`,
   isso calibra a saída para **200 contagens por mV = 5 µV por contagem** — bate com a
   sensibilidade conhecida do `.FWC`. Inferência forte: as fases com `Z`/`B`
   correspondem às entradas de 0 mV e 1 mV do radio; correspondência exata de cada
   letra ainda a confirmar.

### Loop de leitura (`0x406110`)

`ClearCommError`; se `cbInQue >= 14`, lê até `0x8000` bytes, empurra no FIFO e processa
enquanto houver mais de 14 bytes. Se `cbInQue < 14` por mais de 5 ciclos seguidos,
envia comando 130 (reset DTR/RTS + `P`). Dorme 20 ms por ciclo.

## 5. Formato do pacote de amostras (parser em `0x40702c`)

- **Pacote de 14 bytes, 9 canais de 12 bits com sinal, sem cabeçalho e sem checksum.**
- Canais 0–7 empacotados dois a dois em 3 bytes: para o par (par, ímpar),
  `byte0` = 8 bits altos do canal par; `byte1` = nibble alto com os 4 bits baixos do
  canal par e nibble baixo com os 4 bits altos do canal ímpar; `byte2` = 8 bits baixos
  do canal ímpar.
  - `par = ((int8)byte0 << 4) | (byte1 >> 4)`
  - `ímpar = ((byte1 & 0x0F com sinal de 4 bits) << 8) | byte2`
  - Faixa −2048 a 2047.
- Canal 8 usa os 2 últimos bytes: primeiro = 8 bits altos; segundo = nibble alto com os
  4 bits baixos do canal 8 e **nibble baixo com contador de sequência 0–15**,
  incrementando a cada pacote. A sincronização inicial exige sequência 0; depois confere
  o incremento módulo 16. É esse contador que permite ressincronizar sem cabeçalho.
- Correção por canal: `(raw − offset[canal] − offset2[canal]) × ganho[canal] >> 20`,
  ganho padrão `0x100000` (= 1,0). Se `+0x38=1`, a saída normal é zerada.
- No modo normal, ao fechar o pacote chama callback com os 9 valores corrigidos.
- **Taxa de amostragem não provada no código.** Com 57600 baud 8N1 e 14 bytes/pacote, o
  teto é ~411 pacotes/s; 300 Hz (taxa do `.FWC`) consumiria 42.000 bit/s e é plausível,
  mas é inferência. A coleta de calibração espera 256 pacotes em até 1500 ms
  (≥ ~171 pacotes/s), compatível com 300 Hz (853 ms).
- **Mapeamento dos 9 canais brutos para as 12 derivações: desconhecido.** O ConfigWin
  só mostra Canal 0–8. Não presumir ordem D1/D2/V1–V6 nem o papel do 9º canal sem
  captura com simulador no aparelho real.

## 6. O que falta confirmar no aparelho real (v5)

1. Se o v5 responde neste protocolo: abrir a porta detectada a **57600 8N1**, DTR/RTS
   habilitados, latência 8 ms; enviar um comando por vez — primeiro `C` esperando
   resposta terminando em `I`, depois `I` esperando pacotes de 14 bytes — sem paciente,
   salvando txt/bin. Não enviar a sequência de calibração inteira sem necessidade.
2. Taxa real de pacotes/s (esperado ~300 se seguir o `.FWC`).
3. Mapeamento canal 0–8 → derivações, com simulador, um eletrodo por vez.
4. Escala absoluta: a calibração do ConfigWin mira 200 contagens/mV (5 µV), mas o ganho
   real do v5 sem calibração precisa de amplitude conhecida para confirmar.
5. Comportamento com eletrodo solto (saturação? flag?) — nada no código indica flag.
6. Se `U`/`Z` antes do `I` são necessários no v5 ou são só do ensaio de fábrica.

## 7. Análise profunda do v6 (2026-12-28, segunda passagem)

### 7.1 Chamadas SIUSBXP (ordinais mapeados pela assinatura e pela AN169)

O exe importa só os ordinais 1,2,3,4,6,7,9,12,13,15,16 da `SIUSBXP.DLL`.
Mapeamento pela ordem/assinatura da API USBXpress (AN169) e pelo uso no código:

| Ord | Função | Uso provado no WinCardio 6.0.1.1 |
|---|---|---|
| 1 | `SI_GetNumDevices(&n)` | enumera em `0x432d14` |
| 2 | `SI_GetProductString(i, buf, tipo)` | tipo 3 = VID, compara com `"14e6"`; tipo 4 = PID, compara com `"0004"` |
| 3 | `SI_Open(i, &handle)` | abre o primeiro que casar VID/PID |
| 4 | `SI_Close(handle)` | wrapper `0x432e54` |
| 6 | `SI_Read(handle, buf, n, &lidos, overlapped)` | wrapper `0x432ed4`; leitura em bloco até 0x8000 |
| 7 | `SI_Write(handle, &byte, 1, &escritos, 0)` | wrapper `0x432ef8`; comandos de 1 byte |
| 9 | `SI_FlushBuffers(handle, 1, 1)` | wrapper `0x432eb8`; limpa TX+RX ao iniciar/parar/resetar |
| 12 | `SI_CheckRXQueue(handle, &n, &status)` | wrapper `0x4330af`; usado pela thread de leitura |
| 13 | `SI_SetBaudRate(handle, 230400)` | em `0x432e15` — o aparelho é um CP210x (USB-UART) |
| 15 | `SI_SetLineControl(handle, 0x0800)` | 8 bits, sem paridade, 1 stop (**8N1**) |
| 16 | `SI_SetFlowControl(handle, CTS,RTS,DTR,DSR,DCD,XonXoff)` | ver abaixo |

Não usa `SI_SetTimeouts` (timeouts padrão da DLL), nem latch/GPIO
(`SI_ReadLatch`/`SI_WriteLatch`), nem `SI_GetPartNumber`, nem break.

Sequência de abertura do dispositivo (`0x432d14`): enumerar → casar
VID `14e6`/PID `0004` → `SI_Open` → `SI_SetFlowControl(0,0,1,0,0,0)`
(DTR ativo, RTS inativo, sem handshake, sem XON/XOFF) → espera 50 ms →
`SI_SetFlowControl(0,0,0,0,0,0)` (DTR inativo) → `SI_SetBaudRate(230400)` →
`SI_SetLineControl(0x0800)` → espera 50 ms. Ou seja, há um **pulso de DTR**
na abertura. A função de "reset" do despachante (código 130, `0x432f18`)
repete esse pulso de DTR (ativo 20 ms, inativo, espera 50 ms) e reenvia
`B`/`L` se estavam ativos, flush e `O`.

Conclusão importante: **o v6 é, por dentro, um UART serial atrás de um
CP210x** (baud/linha/fluxo são configurações do CP210x, que só existem
nessa família; F32x não tem baud). O protocolo de bytes é o mesmo tipo do
v5, só muda o transporte e o enquadramento (seção 7.3).

### 7.2 Comandos (despachante em `0x430fac`, 1 byte ASCII)

Mesma família do v5, com letras novas `A F G J K L`:

| Código | Byte | Efeito |
|---|---|---|
| 10 | `O` | iniciar aquisição normal (flush, zera filtros, modo 20) |
| 20 | `P` | parar (flush, espera 100 ms) |
| 50 | `B` | flag interna = 1 (parser zera a saída) |
| 60 | `A` | flag interna = 0 (no v5 era `B` de novo) |
| 70 | `S` | enviado após calibrar e ao liberar a tela |
| 80 | `U` | referência de calibração |
| 90 | `Z` | referência de calibração |
| 100 | `C` | referência de calibração |
| 110 | `O` | modo coleta de calibração (modo 30) |
| 120 | `P` | parar coleta/aquisição (flush, espera 100 ms) |
| 130 | (reset) | pulso de DTR + flush + `O` (watchdog) |
| 140 | `F` | significado desconhecido |
| 150 | `G` | significado desconhecido |
| 160 | `J` | enviado pelo parser ao detectar saturação (ver 7.4) |
| 170 | `K` | enviado ~5400 amostras depois do `J` |
| 180 | `L` | alterna flag interna; enviado ao liberar se a opção estiver ligada |

### 7.3 Sincronização, calibração e pacote

- **Abertura do eletro** (`0x40a298`): até **3 tentativas** (recria o objeto,
  espera 200 ms). Cada tentativa: abre o dispositivo (7.1), sincroniza,
  calibra. Depois envia `S` (código 70) e, se a opção estiver ligada, `L`
  (código 180).
- **Sincronização** (`0x430e24`): escreve `I` repetidamente, lê 1 byte por
  vez contando bytes `I` **consecutivos**; sucesso com **mais de 19**;
  timeout **1500 ms** → erro `0x3C`. Igual ao v5 (sem o `P` inicial do v5).
- **Calibração** (`0x43145c`, a cada abertura): zera offsets/ganhos
  (ganho inicial `0x100000`); sincroniza com `I` (resposta terminando em
  `I`, timeout 1000 ms); envia `S`, `Z`, `B` com esperas de 500 ms; coleta
  **512 quadros** (código 110, timeout 1500 ms; para com código 120) →
  offsets = soma `>> 9`. Sincroniza de novo; `A`, `C` (espera 1000 ms);
  coleta 512 → somas da fase 2. Sincroniza; `U` (1000 ms); coleta 512 →
  somas da fase 3. Envia `S`, `B`, espera 500 ms, `A`. Ganho =
  `0xC800000 / delta_médio`, delta válido entre **100 e 400**, offset ≤ 200
  e soma da fase 2 ≤ 51200, senão erro `0x5A`. Se reprovar, envia `F`
  (código 140); se aprovar, envia `G` (código 150). Saída calibrada em
  **200 contagens/mV = 5 µV/contagem**, igual ao v5.
- **Pacote/quadro** (parser em `0x431e98`, máquina de estados byte a byte):
  sincronismo **`0x55 0xAA`** seguido imediatamente de **9 amostras de
  2 bytes** (sem byte descartado — correção de 2026-12-28 com o bruto
  real, ver nota no fim da seção; o estado 30 do parser lê o byte baixo
  da amostra e o estado 40 lê o byte alto): byte baixo + byte alto
  cujo **nibble alto é o índice do canal (0–8)** e nibble baixo são os 4
  bits altos do valor. Valor **sem sinal de 12 bits**, centrado subtraindo
  2048. Mapa de canais: 0→DI, 1→DII, **2→descartado** (índice interno 12;
  provável referência/status), 3→V1, 4→V2, 5→V3, 6→V4, 7→V5, 8→V6.
  O quadro fecha na amostra do canal 8 (V6) e volta a procurar `55 AA`.
  Quadro total: **20 bytes** (2 de sincronismo + 9×2). Sem checksum.
  DIII/aVR/aVL/aVF calculadas no PC a partir de DI/DII, igual ao v5.
- **Taxa: 600 amostras/s** — classe `TFiltro60Hz600Hz`, string "600Hz",
  buffer circular de **4400 amostras** por derivação (o dobro dos 2200 do
  v5; é o registro de ~7,33 s do `.WXML`). A 230400 baud, 20 bytes × 600/s
  = 12.000 bytes/s, folgado. Coleta de calibração de 512 quadros a 600 Hz
  leva ~853 ms, dentro do timeout de 1500 ms.
- **Thread de leitura** (`0x430372`): `SI_CheckRXQueue`; lê até 0x8000
  bytes para o FIFO; processa enquanto houver ≥ 20 bytes; se o FIFO ficar
  abaixo de 20 bytes por **mais de 50 ciclos**, dispara o reset (código
  130: pulso de DTR + `O`). Filtros 60 Hz/muscular no PC, como no v5.

### 7.4 Eletrodo solto/saturação

Não há flag de eletrodo no quadro. Mas o parser trata saturação: se o
valor bruto for **0 ou 0xFFF**, e o contador global estiver zerado, ele o
arma com **5400** (0x1518) e envia **`J`** (código 160); a cada amostra o
contador decrementa e, ao zerar, envia **`K`** (código 170). A 600 Hz,
5400 amostras ≈ 9 s. Inferência: `J`/`K` ligam/desligam alguma recuperação
de linha de base do front-end quando um canal satura (eletrodo solto).
Comportamento real (se volta sozinho ao reconectar) só no aparelho.

### 7.5 Comparação v5 × v6

| | v5 (5.5.1.3) | v6 (6.0.1.1) |
|---|---|---|
| Transporte | COM FTDI 57600 8N1, DTR/RTS ligados | USB CP210x via USBXpress, **230400 8N1**, pulso de DTR na abertura/reset |
| Sincronização | `P` + `I` repetido, >19 `I`, 1500 ms | `I` repetido, >19 `I`, 1500 ms |
| Calibração | `S,Z,B` + 256, `B,C` + 256, `U` + 256, `S` | `S,Z,B` + **512**, `A,C` + 512, `U` + 512, `S,B,A`, `F`/`G` no fim |
| Iniciar/parar | `O` / `P` | `O` / `P` (iguais) |
| Quadro | 14 bytes sem cabeçalho, 8 canais 12 bits com sinal + contador 0–15 | **20 bytes**: `55 AA` + 9 amostras 12 bits sem sinal com índice de canal no nibble |
| Canais | DI, DII, V1–V6 | DI, DII, (2 descartado), V1–V6 |
| Taxa | 300 Hz, buffer 2200 | **600 Hz**, buffer 4400 |
| Escala | 200 contagens/mV | 200 contagens/mV (igual) |
| Eletrodo solto | sem flag; saturação | sem flag; saturação dispara `J`/`K` |
| Watchdog | reset DTR/RTS + `O` após 5 ciclos vazios | pulso de DTR + `O` após 50 ciclos com FIFO < 20 |

### 7.6 Caminho de conexão direta sem a DLL da Silicon Labs

Fato que simplifica: o driver instalado no PC é **Micromed WinUSB
6.7.2.0**, que é exatamente a versão do **USBXpress Direct Access v4+**
(DriverVer 6.7.2.0), cuja pilha é o **WinUSB da Microsoft** com INF
customizado para o VID/PID do aparelho. Ou seja, a tensão registrada antes
(WinUSB × USBXpress) se resolve: são o mesmo caminho — a `SIUSBXP.DLL`
fala com o WinUSB por baixo.

Duas rotas para o nosso programa Go/Windows:

1. **WinUSB direto (preferida, sem DLL de terceiro):** enumerar a interface
   pelo GUID registrado no INF/registro (o GUID padrão USBXpress é
   `{3C5E1462-5695-4e18-876B-F3F3D08AAF18}`, mas o INF da Micromed pode
   definir outro — o bat de inspeção coleta o real), abrir com
   `CreateFile` + `WinUsb_Initialize`, ler os descritores para confirmar
   endpoints (**bulk IN 0x81 / OUT 0x01** prováveis no CP210x de interface
   única; podem ser 0x82/0x02 — confirmar no descritor), e replicar a
   configuração do CP210x por pedidos de controle vendor (AN571):
   `IFC_ENABLE (0x00, wValue=1)`, `SET_BAUDRATE (0x1E, 230400)`,
   `SET_LINE_CTL (0x03, 0x0800)`, `SET_MHS (0x07)` para DTR/RTS (pulso de
   DTR da abertura/reset), `PURGE (0x12)` para flush. Dados pelos
   endpoints bulk. Tudo com `winusb.dll` + SetupAPI via syscall no Go,
   sem cgo.
2. **Usar a `SIUSBXP.DLL` oficial:** se ela estiver no PC (o bat procura em
   System32/SysWOW64 e pastas do WinCardio), dá para chamá-la por
   `LoadLibrary`/ordinais replicando exatamente o original. Contra: é
   binário de terceiro (redistribuição depende da licença da Silicon
   Labs), 32 bits no exe original — nosso exe é 64 bits e precisaria da
   DLL de 64 bits compatível com o driver 6.7.2.0; e some se o usuário
   desinstalar o programa do v6. Serve como plano B/diagnóstico, não como
   base.

O que falta confirmar no aparelho real: GUID de interface e caminho do
dispositivo; endpoints e interface number; se os pedidos de controle
AN571 respondem (é CP210x mesmo? qual modelo); resposta ao `I`
(>19 bytes `I`); formato do quadro (confirmado: 20 bytes, sem byte descartado);
taxa real (~600 quadros/s); calibração completa e delta; saturação com
`J`/`K` e retorno da derivação; assentamento necessário como no v5.

### 7.7 Plano de teste em etapas (igual ao Dynamis/v5)

1. **Inspeção somente leitura** — `Inspecionar-WinCardio-V6.bat` (raiz de
   `ecg-desktop/`): dispositivo, serviço/driver, GUID de interface,
   caminho, pacotes/INF, presença e versão da `SIUSBXP.DLL`, instalação e
   `Wincardio.ini`. Nenhum byte enviado, nenhum handle aberto no aparelho.
2. **Identificação** — bat/programa de teste abrindo via WinUSB, aplicando
   a configuração CP210x (baud/linha/DTR) e enviando só `I`, salvando a
   resposta; sucesso = sequência de bytes `I`.
3. **Captura sem calibração** — `O`, capturar ~15 s no simulador, conferir
   quadros `55 AA`, canais, taxa e morfologia contra a tela do original
   (reinstalar o WinCardio 6 se precisar do original lado a lado).
4. **Calibração completa** — sequência da seção 7.3, conferir deltas
   100–400 e escala de 200 contagens/mV; medir assentamento.
5. **Eletrodo solto** — desconectar uma derivação do simulador, observar
   saturação, `J`/`K` e retorno ao reconectar.
6. **Integração** — só depois, entrar no ECG Desktop como terceiro
   aparelho (600 Hz, quadro de 20 bytes), reaproveitando registros,
   folha e `.ecgpack`.

Nota (2026-12-28, rodada 12:47): o primeiro teste de identificação
enumerou e abriu o v6 via WinUSB (endpoints bulk IN 0x81/OUT 0x01),
mas o IFC_ENABLE falhou com erro 31. Causa: bug nosso —
`WinUsb_ControlTransfer` recebe o `WINUSB_SETUP_PACKET` **por valor**
(8 bytes num registrador no x64) e o código passava um ponteiro, então
o aparelho recebia lixo. O pacote AN571 em si estava certo
(bmRequestType 0x41 vendor/interface, wIndex 0). Corrigido empacotando
os 8 bytes num uint64 (`packSetupPacket`), com teste unitário; o teste
também passou a registrar strings de fabricante/produto do descritor.

Nota (2026-12-28, rodada 12:49): identificação do v6 PROVADA no
aparelho real via WinUSB direto (sem SIUSBXP.DLL): enumeração pelo
GUID USBXpress, endpoints bulk IN 0x81/OUT 0x01, configuração AN571
toda OK, handshake com 20 bytes 'I' seguidos na 1ª tentativa; dreno
após 'P' de 1 byte 0xF8. Fabricante "Silicon Labs", produto
"Micromed USB ECG Rev 1.1". Próximo teste entregue:
Captura-WinCardio-V6.zip (calibração completa fiel ao original —
delta = -(soma3+soma2)/512, critérios delta 100–400, offset ≤ 200,
soma2 ≤ 51200, F/G no fim — assentamento de 35 s e captura de 15 s).
Fontes em captura-v6/.

Nota (2026-12-28, rodada 12:52): a primeira calibração/captura recebeu
34.180 bytes na fase 1 em 3,00 s, mas 0 quadros válidos com o parser de
21 bytes. O bruto prova o quadro real de **20 bytes**: `55 AA` a cada
20 bytes (1.709 sincronismos, autocorrelação 0,85 no lag 20), índices
de canal 0–8 válidos nos 1.709 quadros, valores ~2026–2028 na fase 1
(centrado ≈ −21, ruído de ±1) — ex.: `55 AA EA 07 EB 17 EB 27 ...`
= canal 0 valendo 0x7EA. Não há byte descartado: a análise tinha
lido o estado 30 do parser (que lê o byte baixo de cada amostra) como
descarte. Parser corrigido para 20 bytes com fixture real em
`captura-v6/frame_test.go` e zip reempacotado. A taxa exata segue a
confirmar na captura (1.709 quadros na janela de coleta de 3 s com
timeout; a 600 Hz seriam 2,85 s de fluxo).

Nota (2026-12-28, WinCardio 11.1.0.0): ele enviou os executáveis da
versão 11 que roda o v6 (análise em `analise-wincardio-v11/conclusoes.md`).
Confirma integralmente o protocolo acima: quadro de 20 bytes `55 AA` +
9 amostras (parser `0x570dbc`), 600 Hz declarado (TFiltro60Hz600Hz,
"600 amostras por segundo", buffer 4400 — os 1.709 quadros em 3,00 s
são 2,85 s de fluxo a 600 Hz, não 570 Hz), abertura USBXpress
VID 14e6/PID 0004 com pulso de DTR, baud 230400, linha 8N1,
sincronização >19 `I`/1500 ms, calibração S/Z/B/A/C/U com 512 quadros
e mesmos critérios (delta 100–400, offset ≤ 200, soma2 ≤ 51200, F/G),
saturação J/K com contador 5400 e watchdog de 50 ciclos. Ordinais
extras 10/19/20 (SetTimeouts/latch) são só do eletro USB R2
(PID 0008, baud 460800), não do nosso v6.

Nota (2026-12-28, rodada limpa 13:02): com flush (PURGE RX+TX) antes do
'O' pós-calibração e vigilância J/K ativa, a captura veio limpa:
calibração aprovada (deltas 196–198, offsets −20/−21), 9.003 quadros
em 15,00 s (600,1/s), ZERO saturação em todos os segundos e J/K nunca
disparou (0 J, 0 K) — ou seja, a recuperação não foi necessária nesta
rodada; o que mudou em relação à rodada saturada das 12:55 foi o flush
antes do 'O' e/ou contato refeito na ligação (não dá para separar os
dois). Decodificação: FC 59,8 bpm (15 batimentos, RR ~1,004 s), QRS em
DII 138–146 contagens (0,69–0,73 mV) acima da base, igual ao v5
assentado (0,71–0,72 mV); linha de base enquadrada desde o 1º segundo
(mediana de DII −1 a −2 contagens em todos os segundos, medianas das
12 derivações entre −5 e +5); rede residual pequena (60 Hz em DII
≈3,8 contagens ≈19 µV de amplitude, sem filtro do PC); morfologia do
simulador como esperado (aVL quase plana, aVR invertida, V1/V2 com S
profundo, V4–V6 com R alto). Folha em
`wincardio-v6-12-derivacoes.html` (substitui a saturada). Captura
direta do v6 validada no simulador; falta eletrodo solto/retorno
(J/K em ação) e integração ao ECG Desktop.
