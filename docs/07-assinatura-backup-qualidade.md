# Assinatura, backup, qualidade, manual e vídeo (v0.12.0)

## Snapshot antes das melhorias

A v0.11.1 ficou guardada à parte antes destas mudanças:
zip `ECG-Snapshot-v0.11.1-antes-melhorias.zip` (fonte +
pacotes + `LEIAME-RESTAURAR.txt` + hashes) e branch
`snapshot-v0.11.1-antes-melhorias` no GitHub público
`rjofox/ecgdesktop`, apontando para o commit da v0.11.1.

## Assinatura digital (preparada)

Sem certificado de assinatura de código, o Windows mostra
"editor desconhecido" — o programa funciona igual. Quando
houver certificado de uma autoridade:

```bat
set ECG_SIGN_CERT=C:\caminho\certificado.pfx
set ECG_SIGN_PASS=<senha, so nesta janela>
Assinar-ECG-Desktop.bat ECGDesktop.exe ECGPiloto.exe
```

Ou, com o certificado instalado na loja do Windows:
`set ECG_SIGN_THUMBPRINT=<impressão digital>`.
O script usa `signtool` (Windows SDK), SHA-256 e carimbo de
tempo, e confere a assinatura no fim. Nenhum certificado é
gerado pelo programa e nenhuma senha fica no repositório:
certificado autoassinado não tira o aviso do Windows.

## Backup automático

Ao salvar, uma cópia do `.ecgpack` vai para a pasta de
backup (subpasta ano-mês). No executável: Configuração →
Pastas e modo assistido → Backup automático (ligado por
padrão; pasta vazia = `Documentos/ECGDesktop/backup`).
Na web/servidor: pasta de `ECG_BACKUP_DIR` ou a mesma
padrão; `ECG_BACKUP_OFF=1` desliga. Falha de backup avisa,
mas não desfaz o exame salvo.

## Qualidade do sinal antes de registrar

Painel no rodapé da tela ao vivo (executável e web), com
indicador por derivação: verde bom, amarelo atenção
(contato/ruído/linha reta), vermelho solto/saturado com o
nome do eletrodo a conferir. Avalia os últimos ~3 s
(saturação, amplitude, ruído). Não interpreta o ECG.

## Atalhos de teclado

- `Ctrl+N` novo exame
- `Ctrl+R` registrar traçado (web: gravar e enviar)
- `Ctrl+S` salvar exame (executável)
- `Ctrl+P` imprimir a folha (executável, janela de salvar)
- `Ctrl+M` manual do enfermeiro

## Modo apresentação

Botão na tela principal: oculta dados do paciente para
mostrar o programa (diretoria/treinamento) sem expor exame.
Não altera captura nem arquivos.

## Manual e vídeo de treinamento

- Manual do enfermeiro em 1 página: botão **Manual**
  (`/manual`), imprimível, com desenho dos eletrodos.
- Vídeo curto (32 s): botão **Vídeo de treinamento**
  (`/treinamento.mp4`), dentro do programa, sem dado de
  paciente. Arquivos: `manual-enfermeiro.html` e
  `treinamento.mp4`, embutidos no executável e na web.
