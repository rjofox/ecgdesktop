# 3. Aparelhos e protocolos

Regra de ouro: **só enviamos comandos que o programa original
envia**, descobertos por análise e provados no simulador de
paciente, sem paciente. Nunca invente comando novo para o
aparelho.

| Aparelho | Ligação | Taxa | Escala | Arquivo |
|---|---|---|---|---|
| Dynamis | Serial FTDI, 460800 baud | 1200 Hz | **sem calibração em mV ainda** | `dynamis.go` |
| WinCardio v5 | Serial FTDI, 57600 baud | 300 Hz | 200 contagens/mV (calibra ao abrir) | `wincardio.go` |
| Micromed v6 (Rev 1) | USB direto (WinUSB/usbfs) | 600 Hz | 200 contagens/mV (calibra ao abrir) | `v6.go` |
| Micromed Rev 2 | USB direto (WinUSB/usbfs) | 600 Hz | 384 contagens/mV (calibra ao abrir) | `rev2.go` |

## Pontos que você precisa saber

- **Detecção automática** (`autodetect.go`): identifica pela
  assinatura exata da resposta do aparelho. Resposta incompleta
  não identifica nada; calibração só depois de confirmar.
- **Calibração e assentamento**: v5/v6/Rev 2 calibram ao abrir
  e esperam ~35 s assentando antes de liberar registrar. A tela
  mostra a contagem regressiva.
- **Dynamis sem escala em mV**: forma e frequência estão
  certas, mas a altura em milímetros ainda não foi calibrada
  contra amplitude conhecida. Não invente um valor.
- **Derivação solta**: no WinCardio, volta ao reconectar. No
  Dynamis, o canal satura e não volta sozinho; a recuperação
  provada no simulador é parar, esperar 500 ms e iniciar sem
  fechar a porta, com fechar/reabrir só como reserva.
- **Handshake com leitura bloqueante** nunca em laço síncrono:
  sempre leitor assíncrono + ticker no ritmo do original.
  (Um bug real já nasceu disso no v6.)

Detalhe de cada protocolo: `analise-dynamis/conclusoes.md`,
`analise-wincardio-v5/conclusoes.md`,
`analise-wincardio/conclusoes.md` e
`analise-wincardio-v11/conclusoes.md`.
