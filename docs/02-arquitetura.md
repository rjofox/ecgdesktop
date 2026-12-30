# 2. Arquitetura

Tudo é um programa Go só, em um pacote (`main`), na raiz do
repositório. Não há subpacotes: os arquivos são agrupados por
prefixo no nome. Isso é proposital por enquanto — mover para
pastas quebraria imports e scripts sem ganho imediato.

## Mapa dos arquivos

| Parte | Arquivos | O que faz |
|---|---|---|
| Entrada e tela | `main.go`, `ui.html`, `window*.go`, `lifecycle.go` | Janela própria (WebView2), servidor local em 127.0.0.1, instância única, abrir/fechar |
| Detecção | `autodetect.go`, `ports_*.go`, `scan.go` | Acha o aparelho conectado pela assinatura exata, sem chutar |
| Aparelhos | `dynamis.go`, `wincardio.go`, `v6.go`, `rev2.go`, `serial_*.go`, `usb_linux.go` | Protocolo de cada aparelho (capítulo 3) |
| Captura ao vivo | `session.go`, `live_filter.go` | Buffer, filtros 60 Hz/muscular da tela, FC, derivação solta |
| Registros e exame | `records.go`, `ecgpack_view.go`, `openfile.go`, `assoc_*.go` | Registrar 10 s, salvar `.ecgpack`, abrir exame, associação de arquivo |
| Impressão | `print_pdf.go`, `pdf_embed.go` | PDF A4 paisagem de uma folha, grade rosa 3×4 |
| API do site | `api_envio.go`, `api_secret_*.go` | Envio automático ao salvar, chave protegida |
| Piloto/serviço | `piloto*.go`, `piloto.html` | Serviço local sempre ligado, ponte site↔aparelho, bandeja, autostart, suporte |
| Demo | `demo*.go` | Versão de demonstração com vencimento (build separada) |

Arquivos com sufixo `_windows`, `_linux`, `_other` são a parte
que muda por sistema operacional. O Go escolhe sozinho.

## Pastas

- `analise-*/` — conclusões da engenharia reversa de cada
  aparelho. Leia antes de mexer num protocolo.
- `captura-v6/`, `captura-v11/`, `teste-identificacao-*/` —
  programinhas de teste usados para provar cada aparelho.
- `vendor/` — biblioteca da janela, vendorizada.
- `docs/` — este guia.

## Ideia central

```text
aparelho USB ──> protocolo (dynamis/wincardio/v6/rev2)
             ──> sessão ao vivo (buffer + filtros de tela)
             ──> tela (ui.html) / registro de 10 s
             ──> .ecgpack (metadados + sinal bruto + decodificado)
             ──> API do site (se configurada) / PDF / leitor web
```

O sinal bruto do aparelho é guardado sem alteração dentro do
`.ecgpack`. Filtro é só da tela, nunca da gravação.
