# Teste de cabo (v0.19.4)

- **Opção em Configuração → Opções avançadas**, junto ao modo
  básico, no executável e na web da Unidade: **Habilitar o Teste
  de cabo**. Desligado por padrão; a escolha fica salva.
- **Desabilitado, o layout principal fica preservado** exatamente
  como antes. Habilitado, muda só a exibição:
  - lateral só com **Qualidade do Sinal** expandida: alerta
    **Cabo danificado** com a derivação suspeita, lista
    **Contato de eletrodos** (RA, LA, LL, RL, V1–V6, Bom/Regular/
    Ruim), mapa de posição dos eletrodos, qualidade geral e
    recomendação de verificar cabo e contato;
  - **FC lateral fora** (a FC continua no rodapé);
  - **Dispositivo e Parâmetros descem para o rodapé**;
  - as **derivações ficam como estavam** (mesma grade 4×3 + D2
    Ritmo, mesmos formatos).
- Se o modo básico também estiver ligado, o Teste de cabo tem
  prioridade visual enquanto habilitado; desabilitar volta ao
  layout que estava (principal ou básico).
- **Como identifica:** suspeita, não confirmação. Poucas
  derivações saturadas, planas ou com ruído muito maior que as
  demais, com as outras boas, indicam possível cabo danificado
  ou mau contato na derivação indicada. Sem sinal suficiente,
  mostra "Sem sinal" e não inventa defeito.
- Só exibição: registrar, salvar, imprimir e enviar iguais;
  exame continua só em `.ecgpack`.
- Snapshot da v0.19.3 antes:
  `ECG-Snapshot-v0.19.3-antes-teste-cabo.zip`.

## v0.19.7: sem o boneco

Retirado o boneco com as marcações de posição do corpo do painel
lateral do Teste de cabo. Snapshot da v0.19.6 antes:
`ECG-Snapshot-v0.19.6-antes-sem-boneco.zip`.

## v0.19.11: ajuste fino da barra inferior

Só a barra inferior marcada: grupos mais estreitos na horizontal
e centrados na vertical, mesma altura do modo padrão, sem FC
duplicada no rodapé e aviso de registro sem sobrepor a barra.
Parâmetros/Velocidade corretos e estado só "Pronto". Snapshot
da v0.19.10 antes:
`ECG-Snapshot-v0.19.10-antes-ajuste-barra.zip`.

## v0.19.10: barra inferior na horizontal

A barra inferior do Teste de cabo fica com a mesma dimensão
(altura) da barra do modo normal: Dispositivo e Parâmetros
deitados na horizontal no rodapé, sem empilhar na vertical.
A luz verde fica alinhada com o texto e o estado é só
"Pronto". Snapshot da v0.19.9 antes:
`ECG-Snapshot-v0.19.9-antes-barra-teste-cabo.zip`.
