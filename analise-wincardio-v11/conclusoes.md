# Análise do WinCardio versão 11 (2026-12-28)

Arquivos enviados por ele, extraídos nesta pasta, análise somente estática
(nenhum binário executado):

| Arquivo | Versão real | Tamanho | SHA-256 (prefixo) |
|---|---|---|---|
| `WinCardio.exe` | **11.1.0.0** (ProductVersion 11.1.0, compilado 2020-09-02) | 9.042.976 | `6fdd0342…` |
| `ConfigUsbExpress.exe` | 1.2.0.7 (ensaio de fábrica "Ensaios 50004103", 2010) | 763.392 | `63f55e70…` |
| `SiUSBXp.dll` | 3.1 (Silicon Labs USBXpress, 2007) | 90.112 | `2610f305…` |

O WinCardio 11.1 é C++ Builder, suporta vários eletros: **USB** (o nosso
v6, VID `14e6`/PID `0004`), **USB R2** (VID `14e6`/PID `0008`),
Bluetooth e Blueair. Classes `TEletroUSB`/`TCommEletroUSBExpress` são as
mesmas do ConfigUsbExpress de fábrica (conferência apenas).

## O que a versão 11 confirma do v6 (igual ao 6.0.1.1)

- **Quadro de 20 bytes confirmado no código** (parser em `0x570dbc`):
  estados 10/20/30/40, sincronismo `55 AA`, depois 9 amostras de
  2 bytes (baixo, alto com índice de canal no nibble alto), valor
  12 bits sem sinal centrado em 2048. Mapa: 0→DI, 1→DII, 2→descartado
  (índice interno 12), 3–8→V1–V6 (índice +3). Sem byte descartado,
  sem checksum. Fecha na amostra do canal 8. Bate com o bruto real.
- **Taxa declarada 600 Hz**: classes `TFiltro60Hz600Hz` e
  `TFiltro50Hz600Hz`, string "600 amostras por segundo", buffer de
  4400 amostras/derivação. Os 1.709 quadros na janela de 3,00 s da
  fase 1 são compatíveis com 600 Hz (2,85 s de fluxo + partida);
  não é 570 Hz — a taxa exata se mede na captura de 15 s.
- **Abertura/transporte iguais** (`0x571324`): enumera USBXpress, casa
  VID `14e6`/PID `0004`, abre, pulso de DTR (ativo, 50 ms, inativo),
  `SI_SetBaudRate(230400)`, `SI_SetLineControl(0x0800)` 8N1, espera
  50 ms. Diferença menor: também lê a string de série (tipo 0) para
  exibir. Continua USBXpress por cima do WinUSB — nosso caminho direto
  segue válido.
- **Sincronização igual** (`0x56e410`): envia `I` a cada 100 ms, conta
  `I` consecutivos, sucesso com mais de 19, timeout 1500 ms.
- **Calibração igual** (`0x57043c`): sincroniza (resposta terminando em
  `I`, timeout 1000 ms), `S`,`Z`,`B` com esperas de 500 ms, coleta
  **512 quadros** (timeout 1500 ms), offsets = soma `>> 9`; sincroniza,
  `A` (500 ms), `C` (1000 ms), coleta 512; sincroniza, `U` (1000 ms),
  coleta 512; fim `S`,`B` (500 ms), `A`. Delta =
  `-(soma3+soma2) >> 9`, válido **100–400**, `|offset| ≤ 200`,
  `|soma2| ≤ 51200`; reprova → `F`, aprova → `G`. Ganho para
  200 contagens/mV. Despachante com as mesmas letras
  `O P B A S U Z C F G J K L` (`0x570000`).
- **Saturação J/K igual**: valor bruto 0 ou `0xFFF` com contador zerado
  arma **5400** e envia `J` (código 160); decrementa por amostra
  processada e ao zerar envia `K` (código 170).
- **Watchdog igual**: FIFO abaixo de 20 bytes por mais de 50 ciclos →
  reset (código 130, pulso de DTR 20/50 ms + flush + `O`); na v11 o
  reset tem fallback de reabrir o dispositivo se o pulso falhar.
- **Filtros/derivações**: filtro de rede 50/60 Hz a 600 Hz e filtro
  muscular no PC; DIII/aVR/aVL/aVF calculadas de DI/DII no PC
  (`0x56e568`), mesma ordem de canais do 6.0.1.1.

## Diferenças (não afetam o nosso v6)

- Ordinais SIUSBXP extras 10, 19 e 20 são só da classe **USB R2**
  (PID `0008`): `SI_SetTimeouts(300,300)`, `SI_ReadLatch` e
  `SI_WriteLatch` (máscara/valor 8), baud 460800 e fluxo diferente.
  O caminho do PID `0004` não usa nenhum deles.
- A v11 lê a string de série do eletro para exibição; nada muda no
  protocolo.

## Conclusão

A versão 11.1.0.0 **confirma integralmente** o protocolo do v6 já
extraído do 6.0.1.1 e corrigido pelo bruto real (quadro de 20 bytes).
Nada a corrigir na seção 7 de `analise-wincardio/conclusoes.md` além
desta confirmação. Próximo passo segue sendo rodar a
calibração/captura corrigida no aparelho e medir a taxa real.

## Aparelho Rev 2 (PID `0006`) — análise de 2026-12-28

A inspeção somente leitura do aparelho "versão 11" (etiqueta
Eletrocardiógrafo USB/WinCardio, 2021) mostrou **Micromed USB ECG
Rev 2, VID_14E6/PID_0006**, WinUSB 6.7.2.0, GUID USBXpress presente,
sem COM. No WinCardio 11.1.0.0 ele é o tipo 2 da fábrica
(`0x419093`/`0x419586`): classe `TEletroUSBR2` (vptr `0x93d2ec`,
tamanho `0x26de8`, ctor `0x59e62c`) com objeto de comunicação
próprio (ctor `0x59f7ec`, vptr `0x93d27c`) que casa `14e6`/`0006`
(strings em `0x93cf2e`/`0x93cf33`). Não confundir com o PID `0008`
(ctor `0x59fd30`, abertura `0x5a0024`, com `SI_SetTimeouts(300,300)`
e latch) nem com o Rev 1 PID `0004`. Slots virtuais do eletro:
`+0x8` parser `0x59f408`, `+0xc` despachante `0x59eb0c`, `+0x10`
calibração `0x59f10c`, `+0x14` sincronização `0x59e854`. Slots do
comm: `+0` abrir `0x59f850`, `+4` fechar `0x59f9f8`, `+8` flush
`0x59fa5c`, `+0x10` ler, `+0x14` escrever, `+0x18` escrever 1 byte,
`+0x1c` reset `0x59fad8`, `+0x20` bytes disponíveis.

### Sequência completa de abertura/aquisição

1. **Ctor/init** (`0x59e62c` → base `0x56df14`, comm `0x59f7ec`,
   campo `+0x27c = 384`, init `0x56e214`): abre o comm
   (`0x59f850`: enumera USBXpress casando `14e6`/`0006`, lê a string
   de série tipo 0 para `comm+8`, abre, pulso de DTR ativo 50 ms →
   inativo, `SI_SetBaudRate(460800)`, `SI_SetLineControl(0x0800)`
   8N1, espera 50 ms; sem flush, sem latch, sem SetTimeouts).
   Falha de abertura → erro 20 em `+0x29c`. Buffers de 6000
   amostras/canal, filtros de rede 50/60 Hz de **600 Hz**
   (`TFiltro60Hz600Hz`/`TFiltro50Hz600Hz`, criados em `0x56e214`
   para todos os eletros) — taxa de processamento declarada
   **600 Hz**; fábrica grava total de 6000 amostras (`0x41909f`).
2. Fábrica espera **100 ms**, chama **sincronização** (slot
   `+0x14`, `0x419256`); se erro, aborta.
3. Despachante código **190** (`0x419265`): envia **`l`**
   minúsculo, espera 10 ms. (Não mexe em flag nenhuma.)
4. **Calibração** (slot `+0x10`, `0x419278`): envia `T` (abaixo);
   se erro, aborta. Nenhum `G`/`F`/`S` entre `l` e `T`, nem
   depois da calibração dentro da fábrica.
5. Inicialização da UI (`0x4185a8`, após a fábrica): despachante
   código **70** (`0x418992`) envia **`S`**, espera 100 ms; só se
   a config "Simulador" estiver ligada, código **180**
   (`0x4189b2`) envia **`L`** e liga a flag L (`+0x38`, nasce 0 no
   ctor base `0x56e05e`).
6. **Iniciar aquisição** (UI `0x42229e` → despachante código 10,
   `0x59ebea`): zera contadores/buffers, flush(1,1), se flag B
   (`+0x2c3`, nasce 0 em `0x56df8b`; checkbox via códigos 50=`B`/
   60=`A`) envia `B` + 10 ms, se flag L envia `L` + 10 ms, envia
   **`O`**, espera 50 ms, retoma a thread leitora. Por padrão,
   portanto: **sem `B` e sem `L` antes do `O`** — só
   flush → `O`. Resumo dos comandos na ordem:
   `I…i` (sync) → `V` → `l` → `T` → `S` → [`L` se Simulador] →
   [flush, `B`?, `L`?] → `O`.

### Sincronização e `V` (`0x59e854`)

Se já houver erro (`+0x29c != 0`) retorna sem fazer nada. Flush,
depois laço: envia `I` (0x49), espera 100 ms, lê **1 byte**; se
veio byte, `i` minúsculo (0x69) incrementa o contador, qualquer
outro zera; se não veio byte, contador fica. Sucesso com
**contador > 10**; timeout **1500 ms** do início → erro 40 (mas
sucesso no mesmo ciclo sobrescreve o erro). Sem sucesso, não
envia `V`.

Com sucesso: flush, limpa a string de versão (`comm+0xc`), envia
**`V`** (0x56) e lê em laço até **10 bytes** por leitura, timeout
**1500 ms** do envio. Consome **só a primeira leitura com
bytes**: anexa os bytes à string de versão até o primeiro NUL
(exclusive) ou até acabar o bloco — NUL não é exigido, e blocos
seguintes são ignorados. A versão é só guardada/exibida, sem
parse nem validação. Se nenhuma leitura trouxer byte em 1500 ms
(ou o bloco chegar depois do prazo), erro 40 e a fábrica aborta
— **falha de `V` aborta a abertura**.

### Calibração `T` (`0x59f10c`)

Envia **`T`** (0x54) uma única vez (sem flush antes; o `l` veio
10 ms antes). Zera offsets (13 words em `+0x9e`) e ganhos (13
dwords em `+0x118` = `0x100000`). Lê blocos de até **36 bytes**
com timeout total de **20 s** (`0x4e20`); a resposta completa é
**36 bytes no total** (não 2×36): **18 valores uint16
little-endian sem sinal**, em duas passadas de **9 valores**
(18 bytes cada), índices internos **0, 1, 6, 7, 8, 9, 10, 11, 12**
(salto 2→6; índices 2–5 ficam offset 0/ganho padrão):

- 1ª passada (bytes 0–17): **offsets** gravados em `+0x9e`.
  Nunca validados e **nunca usados** pelo parser Rev 2 (sem
  subtração de offset; busca de acessos a `+0x9e` só acha
  Rev 1/Bluetooth).
- 2ª passada (bytes 18–35): **deltas**; ganho de cada índice =
  **`0x1480000 / delta`** (divisão inteira com sinal, delta
  tratado como positivo 1–65535).

Critérios: **só `delta == 0` reprova** (erro 50, retorno
imediato) e estouro de índice ≥ 13 na 2ª passada (erro 50);
timeout de 20 s → erro 40. Sem faixa de offset/delta, sem
repetir, sem enviar letra alguma ao reprovar (nada de `F`/`G` —
esses códigos do despachante só são chamados pela calibração do
Rev 1). A fábrica aborta com o erro. Bugs do original a não
replicar cegamente: se um bloco de leitura terminar exatamente
com o índice em 12 (antes do último valor de uma passada), o
bloco seguinte é **descartado** (`0x59f1ec`) e a calibração cai
no timeout; bloco com número ímpar de bytes lê 1 byte além do
recebido. Para implementação fiel e robusta: acumular os 36
bytes exatos e só então processar.

Aplicação no parser (`0x59f6a3`): `saida = int16( (int16)bruto *
ganho >> 16 )`, com arredondamento para cima nos negativos
(`+0xffff` antes do `sar 16`), truncado para int16. Ou seja,
`saida ≈ bruto * 328 / delta` (`0x1480000 >> 16 = 0x148 = 328`).
O campo `+0x27c = 384` é a amplitude de 1 mV declarada para
exibição/pulso de calibração inserido (`0x56e6e9` grava 384 como
amostra) e é passado à configuração em `0x418924`; no Rev 1 o
mesmo campo (200) entra na fórmula do ganho (`200 << 20 / delta`,
parser `>> 20`). No Rev 2 há portanto duas escalas: **328
contagens por unidade de delta** na saída calibrada contra
**384 contagens/mV** declaradas — ou o delta do aparelho
corresponde a 328/384 ≈ 0,854 mV, ou o original tem erro de
escala de ~14,6%. **Decidido na captura real de 2026-12-28**
(simulador, versão do aparelho 1.0.1, deltas 325–328): QRS de
DII corrigido de 268–271 contagens acima da base = 0,70–0,71 mV
a 384 contagens/mV, batendo com v5/v6 assentados (~0,71 mV);
a 328 daria 0,82 mV. Escala da saída corrigida: **384
contagens/mV**.

### Quadro, status, saturação (parser `0x59f408`)

Máquina de estados (`+0x184` = 10/20/30/40/50/60) sobre a FIFO:
`55 AA` + **2 bytes de status** (s0, s1; valor
`status16 = s1<<8 | s0` em `+0x2b0`, little-endian) + **9
amostras int16 little-endian com sinal**, índices 0, 1, 6–12 =
**DI, DII, V1–V6** e o índice 12, sem nibble de canal, sem
checksum: **22 bytes/quadro** (corrigido pelo bruto real de
2026-12-28: sincronismos a cada 22 bytes, 8.997 quadros, a 9ª
amostra sempre 0; a leitura inicial do parser como 20 bytes
descartava esses 2 bytes por quadro sem afetar os canais). Ao
fechar (índice 12) calcula DIII/aVR/aVL/aVF de DI/DII
(`0x56e568`).

Bits de `status16` (bit = 1 é problema; indicadores da UI em
`0x58faa8`, painéis BD/BE/PE/V1–V6/PD do formulário):

| Bit | Significado |
|---|---|
| 0 (`s0 0x01`) | flag `+0x2c9`, gravada e não usada em outro lugar |
| 1, 3 | não usados |
| 2 (`0x04`) | eletrodo BD |
| 4 (`0x10`) | BE |
| 5 (`0x20`) | PE |
| 6 (`0x40`) | V1 |
| 7 (`0x80`) | V2 |
| 8 (`s1 0x01`) | V3 |
| 9 (`s1 0x02`) | V4 |
| 10 (`s1 0x04`) | V5 |
| 11 (`s1 0x08`) | V6 |
| 12–14 (`s1 0x10/0x20/0x40`) | **saturação** (3 flags `+0x2c4/5/6`) |
| 15 | não usado |

Reavaliação a cada **301 quadros** (contador `+0x2b8` nasce 300,
decrementa por quadro, reavalia quando o valor antigo é 0 e
recarrega 300), só com flag L desligada (com L ligada, ambas
forçadas a 0 a cada quadro): se `(status16 & 0xff0) == 0xff0`
(BE, PE e V1–V6 todos soltos; mesmo critério do indicador PD)
→ `+0x2c7 = 1`, que **zera todas as amostras**; se
`(s0 & 0x34) != 0` (BD, BE ou PE solto) → `+0x2c8 = 1`, que
**zera só V1–V6** (índices > 5). Com flag B ligada, todas as
amostras são zeradas no parser (`0x59f692`).

Saturação: **não** há critério por valor extremo nem contador
de 5400 amostras como no Rev 1. Os bits 12–14 do status são
travados em `+0x2c4/5/6` pelo parser; a thread de UI
(`0x58fc9b`, polling ~2 s) ao ver qualquer um limpa as flags,
mostra o painel "Saturação" e envia despachante 160 = **`J`**;
quando num polling seguinte nenhuma flag nova apareceu, envia
170 = **`K`** e esconde o painel. Com flag L ligada, a UI limpa
indicadores e não envia `J`/`K`.

### Parar e watchdog/reset

Parar código 120 (`0x59ed33`, caminho normal da UI `0x421df4`):
suspende a thread se preciso, envia **`P`**, espera **1000 ms**,
**depois** flush(1,1), zera `+0x188`. Código 20 (`0x59ed75`,
fechamento): `P`, 1000 ms, flush, termina a thread. Fechar o
dispositivo é separado e posterior (dtor `0x59e718` → comm `+4`
`SI_Close`); não há `P` no dtor nem flush antes do `P`.

Watchdog (`0x59f408`/`0x59f7c1`): a cada chamada do parser pela
thread leitora (`0x56e150`, sleep configurável "TimerEletro",
padrão 20 ms), se a FIFO tiver **menos de 20 bytes** um contador
global (`0x93cef0`) incrementa; com FIFO ≥ 20 ele zera. Ao
passar de 50 (**51ª chamada seguida**, ~1 s no padrão) chama o
despachante código **130** (reset) e zera o contador. O reset
(`0x59edca` → comm `+0x1c` `0x59fad8`): pulso de DTR ativo
20 ms → inativo, espera 200 ms; se o pulso falhar, fecha e
reabre o dispositivo (mesma abertura PID `0006`); se ainda
falhar, marca `+0x298 = 0` e **não** reinicia. Se der certo:
`+0x298 = 1`, avisa ouvintes se a série mudou, envia `B`/`L` se
as flags estiverem ligadas (10 ms cada), flush, limpa a FIFO e
envia **`O`** (sem espera depois), zerando estado/índice do
parser. Nota: o watchdog roda mesmo sem aquisição ativa
enquanto a thread leitora estiver retomada e a FIFO vazia.

Despachante completo (`0x59eb0c`, código → letra/espera):
10 iniciar (`O`, 50 ms), 20 parar+terminar (`P`, 1000 ms),
50 `B`, 60 `A`, 70 `S` (100 ms), 80 `U`, 90 `Z`, 100 `C`,
110 retomar (`O` sem flush/B/L; só usado pelo Rev 1),
120 parar (`P`, 1000 ms), 130 reset, 140 `F`, 150 `G`,
160 `J`, 170 `K`, 180 `L` (alterna flag L), 190 `l`, 200 `d`
(sem chamador encontrado); esperas de 10 ms salvo indicação.

Teste de identificação entregue: `Teste-Identificacao-Aparelho-V11.zip`
(fontes em `teste-identificacao-v11/`), WinUSB direto, 460800 baud,
só `P`/`I`, sucesso com mais de 10 `i` seguidos, leitor assíncrono +
ticker de 50 ms. Não calibra nem adquire; `V` não enviado nesta etapa.
