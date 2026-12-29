# 4. Fluxo do exame, API e piloto

## Fluxo no programa

1. Abrir: detecta o aparelho sozinho, calibra e assenta com
   aviso central e contagem regressiva.
2. **Novo Exame**: cadastra o paciente (nome, CPF opcional,
   nascimento, sexo, nota). Se a leitura estiver parada, ele
   também inicia a leitura.
3. **Gravar registro (10 s)**: pode gravar vários registros.
4. **Salvar exame**: folha estilo WinCardio (grade rosa 3×4,
   25 mm/s, 10 mm/mV); salva **só o registro escolhido** no
   seletor, como `NomeDoPaciente_N_AAAA-MM-DD` no formato
   escolhido em **Configuração → Formato do exame**:
   `.ecgpack` (padrão), `.WXML` ou os dois (mesmo numeral).
5. Imprimir gera PDF de uma folha A4 paisagem.

## Diagnóstico (`diagnostico.go`)

Aba **Diagnóstico** dentro de **Configuração** (executável e web;
fora da tela principal): **Iniciar captura de diagnóstico** →
reproduzir o problema (fechar a Configuração não para a captura) →
**Finalizar gravação e gerar relatório**. Gera txt em
Downloads com resumo, estado no início/fim e linhas de 1 em 1 s +
eventos (etapas da recuperação do Dynamis, flags, saturação,
plausibilidade, tempos, erros), sanitizado: sem paciente, CPF,
senha, chave/token ou serial.

## Formato `.WXML` (`wxml.go`)

Estrutura do exportado WinCardio 1.4: 600 Hz, 200 contagens/mV,
ganho 10, 25 mm/s, 12 canais DI–V6. Converte taxa/escala de
cada aparelho sem truncar os 10 s; Dynamis sem calibração em
mV vai em contagens, com aviso em `Observacoes`. O atributo
`Security` do original não é gerado (algoritmo desconhecido):
abertura no WinCardio original ainda a testar.

## Formato `.ecgpack`

ZIP com extensão própria: `manifest.json` (metadados),
sinal bruto original intacto e traçado decodificado das
12 derivações. Não é só metadados.

## API do site (`api_envio.go`)

Dentro de **Configuração → API do site**: endereço, chave,
testar conexão e enviar automaticamente ao salvar. Sem
endereço configurado, nada é enviado — nenhum endereço é
inventado no código. Falha de rede: exame fica guardado e
reenvia sozinho. A chave nunca aparece inteira nem vai para
log.

## Configuração em abas

No executável e na web, **Configuração** organiza as seções em
abas: **Aparelho**, **API do site**, **Opções avançadas**,
**Diagnóstico** (e, no executável, **Pastas e modo assistido**).
Opções avançadas e Diagnóstico não ficam mais na tela principal.

## Piloto web / serviço local (`piloto*.go`)

Serviço sempre ligado em segundo plano (ícone perto do
relógio, só "Abrir o site" e "Reiniciar conexão", sem função
desligar). O cliente loga no site e a página conversa com o
serviço local em `127.0.0.1` (ponte em `piloto_ponte.go`),
que detecta, calibra e captura do aparelho. Sem aparelho, o
exame fica travado — sem traçado sintético.

Contrato completo da integração: `INTEGRACAO-PLATAFORMA.txt`.
Roteiro de demonstração: `APRESENTACAO.txt`.
