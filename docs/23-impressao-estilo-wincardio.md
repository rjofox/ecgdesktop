# Impressão estilo WinCardio (v0.19.13)

Pedido a partir das fotos da impressão nossa e da do WinCardio:
melhorar a leitura do traçado impresso — escala, espessura,
grade e contraste — para ficar parecida com a do WinCardio.

## O que estava errado

Cada célula da folha levava os **10 s inteiros** da derivação
espremidos em ~85 mm e a imagem era encaixada no espaço que
sobrava da página. No papel, isso dava bem menos que
25 mm/s e bem menos que 10 mm/mV: traçado apertado, pequeno e
difícil de ler, com caixa azul/preta atrás do rótulo e grade
rosa contínua pesando na impressora preto e branco.

## O que mudou

- **Escala física fixa no papel:** a folha é desenhada no PDF
  A4 paisagem sempre com **258 mm de largura** (célula de
  ~86 mm), e o desenho usa `pxPerMm = largura/258`. Assim
  **25 mm/s e 10 mm/mV valem na impressão** (aparelho
  calibrado; Dynamis continua em contagens, sem inventar mV).
- **Um terço sequencial por coluna** (~3,33 s num registro de
  10 s), como na folha do WinCardio: a primeira coluna mostra
  o começo, a segunda o meio e a terceira o fim do registro.
- **Grade pontilhada leve de 1 mm** e linhas de 5 mm um pouco
  mais fortes, fundo branco: contraste melhor do traçado e
  leitura melhor em impressora preto e branco.
- **Rótulo simples preto** no canto da célula, como no
  WinCardio ("V1  10"), sem caixa azul/preta atrás.
- **Traçado preto fino** (0,2 mm no papel) com junções
  arredondadas, em folha de alta resolução (3000x2080).
- Vale na janela de Salvar exame/imprimir do executável e na
  folha do exame na web. Cabeçalho do PDF mais compacto para a
  folha caber sempre no mesmo tamanho.
- Exame continua só em `.ecgpack`; o arquivo salvo não muda.

Snapshot da v0.19.12 antes:
`ECG-Snapshot-v0.19.12-antes-impressao-wincardio.zip`.

Conferir no computador/impressora da unidade: imprimir o mesmo
exame nos dois programas e medir com régua (1 s = 25 mm entre
batimentos a 60 bpm; 1 mV = 10 mm de altura).

## v0.19.14: folha do registro preenchendo a célula

Na visualização do registro antes de enviar/imprimir, o
traçado saía pequeno, ocupando só ~1/4 da largura da célula.
Causa: o servidor reduz as amostras exibidas para ~300 Hz
(`view_rate_hz`), mas a folha calculava a posição com a taxa
bruta (`sampling_rate_hz`, 1200 Hz no Dynamis). Corrigido para
usar a taxa exibida na folha, na derivação ampliada salva e no
filtro do exame registrado; o terço do registro agora preenche
a célula a 25 mm/s. A web já usava a taxa certa.

Snapshot da v0.19.13 antes:
`ECG-Snapshot-v0.19.13-antes-folha-registro.zip`.
