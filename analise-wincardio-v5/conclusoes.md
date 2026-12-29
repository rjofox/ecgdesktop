# Análise WinCardio v5 (5.5.1.3) + ConfigWin — protocolo serial Micromed

Data: 2026-12-28. Arquivos analisados sem executar, extraídos de
`WinCardio-08bcc52d.zip` e `ConfigWin-ff6fa1c1.zip` enviados pelo usuário após
desinstalar o programa do v6 e instalar o do v5.

## 1. Os executáveis e comparação com os anteriores

| Arquivo | Tamanho | Data interna PE | Versão | SHA-256 |
|---|---|---|---|---|
| `WinCardio.exe` (novo, v5) | 7.990.272 | 2010-07-16 | **FileVersion 5.5.1.3, ProductVersion 5.5** | `738cc430151db9d1d7c748ea1f26fbd2ad8729299ffbc49d7373ab727d387e53` |
| `WinCardio.exe` (anterior, v6) | 7.951.360 | 2010-07-09 | 6.0.1.1 | `21e14618abc8d162b5cacd3d1d359aee2c9432de0568af3fc329fc1aa0e76e99` |
| `ConfigWin.exe` (novo) | 739.328 | 2006-10-11 | sem recurso de versão | `9474427256f61e8dfbc1eb99d2548e9955a0f1f9c9a7d20302c374238bd22330` |
| `ConfigWin.exe` (anterior) | 739.328 | 2006-10-11 | idem | **mesmo hash — arquivo idêntico** |

- Ambos PE32 GUI Intel 80386, ImageBase `0x400000`, **C++Builder** (RTTI VCL,
  exports mangled, DFM embutidos). WinCardio novo: 3605 exports.
- O WinCardio 5.5.1.3 **não importa SIUSBXP.DLL** (sem USBXpress) e importa as
  APIs seriais completas: `CreateFileA`, `GetCommState`, `SetCommState`,
  `SetCommTimeouts`, `SetupComm`, `ClearCommError`, `EscapeCommFunction`,
  `ReadFile`, `WriteFile` (sem `PurgeComm`). Classe do aparelho: **`TEletro`**
  (não há `TCommEletroUSBExpress`, que era do v6). `TSerialHD` continua sendo
  serial do HD para licença, não comunicação.
- O código serial fica em `0x431000`–`0x4337a0`, mesma região da unidade
  `TEletro` do build v6 — é a mesma base de código compilada para serial.
- Como o ConfigWin é **bit a bit o mesmo** nos dois pacotes, a análise anterior
  (`../analise-wincardio/conclusoes.md`) vale para ele; abaixo, o foco é o
  programa clínico do v5, que confirma e corrige pontos do ConfigWin.

## 2. Porta serial: escolha, velocidade e parâmetros (fato provado)

- **Escolha da porta:** configuração salva em arquivo INI
  (`\Micromed\Wincardio\Wincardio.ini`), seção **`Geral`**, chave
  **`PortaSerial`**, padrão **1** (leitura em `0x403bf9`; tela de configuração
  com `pRadioGroupPortaSerial` "Porta Serial" e `pComboBoxVersaoDoEletro`).
  Ao iniciar (`0x40a841`), monta o nome **`"COM" + PortaSerial`** e passa ao
  construtor do `TEletro` (`0x430ef4` → abertura em `0x43120c`). Não há
  varredura automática de portas nem leitura de VID/PID: se o cabo mudar de
  COM, o programa abre a COM errada até reconfigurar. É exatamente o problema
  que a configuração automática do nosso programa precisa resolver.
- **Abertura** (`0x43120c`): `CreateFileA(nome, GENERIC_READ|GENERIC_WRITE,
  share=0, OPEN_EXISTING, flags=0x80)`. DCB forçado após `GetCommState`:
  **BaudRate `0xE100` = 57600**, ByteSize **8**, Parity **0**, StopBits **0**
  → **57600 8N1**; `fBinary=1`, `fDtrControl=01` (DTR habilitado),
  `fRtsControl=01` (RTS habilitado), sem controle de fluxo (CTS/DSR/XON/XOFF
  desligados). Idêntico ao ConfigWin.
- `SetupComm(handle, in=0x8000, out=0x40)`. Timeouts: intervalo `MAXDWORD`,
  multiplicador 0, constante de leitura 1000 ms, constante de escrita 1000 ms.
- Erros internos em `+0x34`: `0x1E` falha ao abrir, `0x28` falha no
  `SetCommState`, `0x0A` falha de alocação, `0x3C` falha de
  sincronização/calibração, `0x5A` falha de coleta/calibração.

## 3. Comandos (1 byte ASCII cada) — despachante em `0x431e8c`

O despachante recebe um código interno (múltiplos de 10) e escreve 1 byte.
Correção em relação à leitura do ConfigWin: **no programa clínico, quem inicia
a aquisição normal é `O`, não `I`**; `I` é o byte de sincronização/identificação.

| Código | Byte | Efeito provado no código |
|---|---|---|
| 10 | `O` 0x4F | limpa FIFO, zera filtros dos 12 canais, modo normal (`+0x20c=20`) — **iniciar aquisição** (botão "Iniciar ECG", `0x411ffb`) |
| 20 | `P` 0x50 | escreve `P` (usado no início da sincronização e ao fechar) |
| 50 | `B` 0x42 | `+0x54=1` (parser zera a saída dos canais) |
| 60 | `B` 0x42 | `+0x54=0` |
| 70 | `S` 0x53 | enviado logo após sincronizar+calibrar, antes de liberar a tela |
| 80 | `U` 0x55 | só via despachante; uso interno não localizado fora da calibração |
| 90 | `Z` 0x5A | idem |
| 100 | `C` 0x43 | idem |
| 110 | `O` 0x4F | modo coleta de calibração (`+0x20c=30`) |
| 120 | `P` 0x50 | modo 0 — **parar** (botão "Parar ECG", `0x411e4a`) |
| 130 | (reset) | CLRDTR, CLRRTS, 10 ms, SETRTS, SETDTR, 10 ms; se `+0x54`, escreve `B`; escreve `O` — recuperação automática quando param de chegar dados |

Não há comandos de ganho, filtro, derivações, bateria ou identificação de
modelo/número de série: ganho/offset/filtros são todos calculados no PC.
Significado exato de `B` (códigos 50/60, mesmo byte com flag interna espelhada)
e de `S`/`U`/`Z`/`C` fora da sequência de calibração: desconhecido. No
ConfigWin, o radio de entrada rotula `U`=0 mV e `S`=1 mV; no clínico, `S` é
enviado ao fim da calibração e de novo ao liberar — inferência: `S` seleciona
a entrada normal do paciente e `U`/`Z`/`B`/`C` selecionam entradas internas
de referência durante a calibração. Não presumir sem teste.

## 4. Sequência de abertura (fato provado, `0x40a82b` + `0x431cc8` + `0x4322a0`)

Ao abrir a tela do eletro ("Iniciando Eletro..."), com **até 3 tentativas**
(destrói e recria o `TEletro`, espera 200 ms entre elas) se der erro:

1. Abre a COM configurada a 57600 8N1, DTR/RTS habilitados.
2. **Sincronização** (`0x431cc8`, "Sincronizando Eletro..."): envia `P`
   (código 20); depois escreve **`I` (0x49) a cada 50 ms** e lê a resposta,
   contando bytes `0x49` **consecutivos**; sucesso com **mais de 19 `I`
   seguidos**; timeout de **1500 ms** → erro `0x3C`. Ou seja: o aparelho
   responde ao `I` com uma sequência de bytes `I`.
3. Espera 100 ms. **Calibração completa** (`0x4322a0`, "Calibrando
   Eletro...") — roda **a cada abertura do eletro**, não a cada registro:
   - Zera offsets e ganhos (ganho inicial `0x100000` = 1,0).
   - Escreve `I`, espera resposta terminando em `I` (retry a cada 50 ms,
     timeout 1000 ms).
   - Escreve `S`, espera 500 ms; `Z`, 500 ms; `B`, 500 ms.
   - Coleta 1: código 110 (`O`, modo coleta) até **256 pacotes** ou 1500 ms
     (erro `0x5A`); para com código 120 (`P`). Offsets = soma de cada canal
     `>> 8` (média de 256), para DI, DII, V1–V6; offsets de DIII/aVR/aVL/aVF
     copiados do offset de DI.
   - Escreve `I` (espera terminar em `I`), `B` 500 ms, `C` 1000 ms.
     Coleta 2: 256 pacotes de (raw − offset); somas guardadas em `+0x1d0`.
   - Escreve `I` (espera terminar em `I`), `U` 1000 ms.
     Coleta 3: 256 pacotes de (raw − offset); somas em `+0x13c`.
   - Escreve `S` ao final.
   - Ganho de cada derivação = `0xC800000 / ((soma3 − soma2) >> 8)`
     (= 209.715.200 / delta médio), válido só se o delta médio estiver entre
     **100 e 400** contagens; fora disso, erro `0x5A`. Para DIII (índice 2),
     usa o delta do canal índice 6 (V1). Também reprova se offset > 200 ou
     soma da fase 2 > 51200. Com a correção `(raw − offset) × ganho >> 20`
     do parser, a saída fica calibrada em **200 contagens/mV = 5 µV por
     contagem**, igual ao `.FWC`/WXML ("5 microvolts" no exportador).
4. Envia `S` (código 70) e libera a tela. O botão **Iniciar ECG** envia `O`
   (código 10, modo normal); **Parar ECG** envia `P` (código 120).

## 5. Pacote de amostras e parser (`0x432ea0`, fato provado)

- **Pacote de 14 bytes, sem cabeçalho e sem checksum**, máquina de estados
  byte a byte sobre FIFO: estados 10/20/30 montam canais em pares de 3 bytes,
  estado 40 fecha o pacote.
- **8 canais brutos de 12 bits com sinal** (−2048..2047), dois por grupo de
  3 bytes: `par = ((int8)byte0 << 4) | (byte1 >> 4)`;
  `ímpar = ((byte1 & 0x0F com sinal de 4 bits) << 8) | byte2`.
- Bytes 13 e 14: o 13 é descartado e do 14 só o **nibble baixo** é usado —
  **contador de sequência 0–15**, incrementando a cada pacote. A sincronização
  inicial exige contador 0; depois confere o incremento módulo 16. É o que
  permite ressincronizar sem cabeçalho. (No ConfigWin esses 2 bytes formam um
  "canal 8"; no clínico, nenhum sinal é extraído deles.)
- **Mapeamento canal → derivação (provado):** o índice de derivação anda
  0, 1, depois pula para 6–11. Ou seja, os 8 canais brutos do pacote são, nesta
  ordem: **DI, DII, V1, V2, V3, V4, V5, V6**. As outras quatro são calculadas
  no PC ao fechar cada pacote, a partir dos buffers de DI/DII já corrigidos:
  - `DIII = DII − DI`
  - `aVR = −(DI/2) − (DII/2)`
  - `aVL = DI − (DII/2)`
  - `aVF = DII − (DI/2)`
  Ordem final das 12: DI, DII, DIII, aVR, aVL, aVF, V1–V6 — a mesma do `.FWC`.
- Correção por canal antes de gravar no buffer circular de **2200 amostras**
  (`0x898`) por derivação: `(raw − offset[deriv]) × ganho[deriv] >> 20`
  (arredondamento para negativos somando `0xFFFFF`). Se `+0x54=1` (código 50,
  `B`), a saída é zerada. Pulso de calibração de 1 mV (200 contagens) pode ser
  inserido na tela a cada 720 amostras quando o modo está ligado (`+0x254`) —
  é desenho do programa, não sinal do aparelho. Ganho de exibição 5/10/20
  mm/mV divide/multiplica a amostra por 2 (`+0x220` por derivação).
- **Taxa de amostragem: 300 amostras/s** — o exportador WXML grava
  "300 amostras por segundo" (`0x49d540`) e o buffer de 2200 amostras é o
  registro de ~7,33 s do `.FWC`. A 57600 baud 8N1, 14 bytes × 300/s =
  42.000 bit/s, dentro do teto de ~411 pacotes/s. A taxa real do aparelho
  ainda precisa ser medida na captura (o código não a impõe, só a presume).
- **Filtros no PC:** cada derivação tem objeto `TFiltro300Hz` (`+0x284`,
  processado a cada amostra em `0x4ee428`) e um segundo estágio (`+0x2b8`,
  `0x4345b0`, ativo se `+0x70`), ligados às opções "Filtro" (60 Hz/linha de
  base) e "FiltroMusc" da configuração (`Geral/Filtro`, `Geral/FiltroMusc` no
  INI; classes `TFiltro300Hz`/`TFiltroMuscular300Hz`). Nenhum comando de filtro
  vai ao aparelho. Coeficientes/resposta exata dos filtros não foram extraídos.
- Detector de QRS/FC embutido (`0x43156c`) sobre o canal configurado
  (`Geral/NumCanalFC`), com limiar adaptativo — só exibição/medição, não afeta
  a captura.

## 6. Leitura, watchdog e eletrodo solto

- Thread de leitura (`0x4310b8`): `ClearCommError`; se `cbInQue >= 14`, lê até
  `0x8000` bytes para o FIFO e processa enquanto houver mais de 14 bytes.
  Dorme conforme `+0x60` (intervalo vindo da configuração) via `SleepEx`.
- Se `cbInQue < 14` por **mais de 5 ciclos seguidos**, envia o código 130:
  derruba DTR/RTS por 10 ms, levanta, espera 10 ms, reenvia `B` se estava
  ativo e escreve `O` — ou seja, tenta reiniciar o stream sozinho.
- **Eletrodo solto/saturação: nenhum flag no protocolo.** O pacote não tem
  bit de status; canal solto só pode aparecer como saturação do valor bruto
  (±2048) ou ruído — comportamento real a confirmar com simulador. Não há
  comando de reset por derivação.

## 7. Configuração gravada

- Arquivo INI `\Micromed\Wincardio\Wincardio.ini` (também há
  `\Micromed\Telemedicina\WinTelemedicina.ini` e `DBC.INI` para o banco).
  Seção `Geral`: `PortaSerial` (padrão 1), `Filtro`, `FiltroMusc`,
  `NumCanalFC`, `TimerEletro`, `Versao Eletro`, tipo de registro, cores etc.
  (leitura em `0x403xxx`, gravação via `WritePrivateProfileStringA`).
- Registro do Windows: imports de leitura/escrita existem (licença/serviço),
  mas a porta do eletro **não** vai para o registro — só INI.

## 8. Fato, inferência e desconhecido

**Provado no código:** versão 5.5.1.3 serial sem USBXpress; ConfigWin idêntico
ao anterior; 57600 8N1 DTR/RTS sem fluxo; porta `COM`+`PortaSerial` do INI sem
detecção automática; sincronização com `P` + `I` repetido esperando >19 `I`
consecutivos (1500 ms); calibração completa a cada abertura do eletro
(`I,S,Z,B` + coleta 256, `I,B,C` + coleta, `I,U` + coleta, `S`), até 3
tentativas; `O` inicia, `P` para, `S` após calibrar; pacote de 14 bytes, 8
canais brutos de 12 bits DI/DII/V1–V6 + contador 0–15 no nibble baixo do
último byte, sem checksum; DIII/aVR/aVL/aVF calculadas; escala calibrada de
200 contagens/mV (5 µV); 300 amostras/s declaradas; filtros 60 Hz/muscular no
PC; watchdog com reset DTR/RTS + `O`; sem flag de eletrodo solto.

**Inferência forte:** `S` seleciona entrada normal e `U`/`Z`/`B`/`C` entradas
internas de referência (0 mV/1 mV) durante a calibração; as três coletas
medem offset e dois níveis de referência para o ganho; o aparelho transmite a
300 pacotes/s contínuos após o `O`.

**Desconhecido:** significado exato de cada letra fora da sequência; se a
calibração é indispensável para escala correta ou se o ganho nominal já basta;
comportamento com eletrodo solto (satura? volta sozinho?); coeficientes dos
filtros do PC; se o byte 13 carrega algum sinal/status aproveitável; latência
FTDI ideal neste aparelho (a usada é 8 ms).

## 9. O que falta testar no aparelho real (simulador, sem paciente)

1. Abrir a COM detectada a **57600 8N1**, DTR/RTS habilitados, latência 8 ms;
   enviar `P` e depois `I` a cada 50 ms, salvando tudo que voltar — confirmar
   a sequência de bytes `I` (>19 consecutivos) e em quanto tempo vem.
2. Enviar `O` e capturar o stream: confirmar pacotes de 14 bytes, contador
   0–15 no nibble baixo do último byte, taxa real de pacotes/s (esperado 300)
   e os 8 canais DI/DII/V1–V6 contra a tela do programa original no simulador.
3. Testar sem a calibração completa (só sincronizar + `O`) e comparar
   amplitude com a tela do original; depois, se preciso, rodar a sequência de
   calibração inteira e conferir offset/ganho resultantes (delta entre 100 e
   400, saída 200 contagens/mV).
4. Desconectar uma derivação do simulador: ver saturação, se as outras seguem,
   se volta sozinha ao reconectar e se o watchdog (reset DTR/RTS + `O`) entra.
5. Confirmar `P` parando o stream e um novo `O` retomando sem nova calibração.
