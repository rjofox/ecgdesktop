# 11. Layout exatamente como a imagem (v0.16.0)

Desktop e web usam a mesma tela (`layout_exato.js`, servido em
`/layout-exato.js`): título "ECG Manager — Eletrocardiograma de
12 Derivações", menus Arquivo/Editar/Exame/Dispositivo/
Relatórios/Ajuda funcionais, botões grandes Novo Exame, Registrar,
Salvar, Imprimir, Configuração e Manual, aparelho/médico/
relógio no topo, barra paciente/exame/status, grade azul
4×3 (DI, DII, DIII, aVR, aVL, aVF, V1–V6) com traçado branco,
faixa D2 Ritmo, painel lateral e rodapé de medidas/filtros.

## Painel lateral

- **Qualidade do Sinal**: só aparece se habilitado em
  Configuração → Opções avançadas (desktop) ou Configuração
  (web); a escolha fica salva. Escore, eletrodos RA/LA/LL/RL/
  V1–V6, ruído de rede, artefatos e contato vêm do sinal.
- **FC**: frequência real, regularidade calculada dos RR e
  mini traçado D2 real. Ritmo não é classificado (não afirma
  "sinusal" sem validação).
- **Dispositivo**: bateria "indisponível" (os aparelhos atuais
  não informam), conexão USB real, memória = espaço livre real
  do disco, calibração conforme o ganho e a escala em mV
  (Dynamis segue sem calibração em mV).
- **Parâmetros**: Velocidade (12,5/25/50 mm/s), Ganho
  (5/10/20 mm/mV) e Formato (3x4 + D2 Ritmo, 6x2 + D2 Ritmo,
  12 derivações) mudam o desenho na hora e ficam salvos.

## Rodapé

FC, PR, QRS, QT, QTc, Eixo QRS e Eixo T são **calculados do
sinal ao vivo** (batimento mediano alinhado no R em DII; eixos
pelas áreas em DI e aVF; QTc por Bazett). Sem sinal válido,
mostra `--`: nenhum número clínico é inventado, e os valores
da imagem de referência (paciente, médico, medidas) não são
copiados. Filtro (rede) 50/60 Hz, Muscular 35/150 Hz, Filtro
automático, Baseline 0,05/0,5 Hz e Notch ativado/desativado
afetam só a exibição; a gravação continua com o sinal bruto.
Busca, zoom e grade funcionam; "Pronto para registrar" só com o
aparelho pronto.

## Paciente/exame

Cadastro ganhou ID do paciente, Médico solicitante e
Indicação; idade é calculada da data de nascimento; número do
exame e data/hora são gerados no cadastro. Médico responsável
e CRM do topo vêm de Configuração (vazio = "Médico não
configurado", sem nome inventado).

Snapshot da v0.15.0 antes:
`ECG-Snapshot-v0.15.0-antes-layout-exato.zip`.
