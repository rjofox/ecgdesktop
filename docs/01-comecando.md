# 1. Começando

## O que é

Programa de computador (Go) que captura ECG direto de quatro
aparelhos, sem o programa do fabricante:

- Dynamis ECG (Cardios)
- Micromed/WinCardio v5
- Micromed v6 (Rev 1)
- Micromed Rev 2 (aparelho "versão 11")

Ele mostra as 12 derivações ao vivo, registra traçados de 10 s,
salva o exame no formato próprio `.ecgpack`, imprime em PDF de
uma folha e pode enviar o exame para uma API configurada.

Também existe um **piloto web**: um serviço local sempre ligado
que faz a ponte entre um site e o aparelho (capítulo 4).

## Compilar e testar

Pré-requisito: Go instalado. Na raiz do projeto:

```bash
go test ./...          # suíte completa (demora ~2 min)
go vet ./...           # checagem estática
go build -o ECGDesktop .   # executável da sua plataforma
```

Windows (janela própria, sem console):

```bash
GOOS=windows GOARCH=amd64 go build -mod=vendor -ldflags "-H=windowsgui" -o ECGDesktop.exe .
```

A pasta `vendor/` guarda a biblioteca da janela (WebView2) para
compilar sem baixar nada. Não apague.

## Por onde começar a ler o código

1. `main.go` — entrada do programa e rotas da tela.
2. `ui.html` — a tela inteira (HTML/CSS/JS num arquivo só).
3. `autodetect.go` — como o aparelho conectado é identificado.
4. `session.go` — a sessão de captura ao vivo.
5. Um aparelho por vez: `dynamis.go`, `wincardio.go` (v5),
   `v6.go`, `rev2.go`.

Os testes ficam ao lado do código (`*_test.go`). Quando mudar
algo, rode o teste do arquivo que você mexeu primeiro, e a
suíte completa antes de entregar.
