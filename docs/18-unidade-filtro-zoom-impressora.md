# Unidade no topo, filtro padrão, derivação ampliada e impressora (v0.19.1)

- **Unidade no topo**: onde aparecia "Médico não configurado",
  agora mostra **Unidade: nome da unidade** (configurado em
  Configuração no executável; na web, a unidade logada). Sem
  nome, "Unidade não configurada".
- **Filtro padrão do traçado salvo**: ao abrir a visualização do
  exame registrado, somente o **Filtro 60Hz** vem habilitado; o
  **Filtro Muscular** vem desativado. Marcar/desmarcar continua
  livre na visualização, e desmarcar os dois mostra o bruto.
  Vale no executável (Exame registrado e folha de Salvar exame),
  na web da Unidade e na Gestão.
- **Derivação ampliada ao clicar**: na tela principal, clicar
  numa derivação abre grande com o **traçado ao vivo passando**
  (redesenha sem parar com os dados mais recentes, encostado à
  direita como na tela principal). No traçado salvo (folha de
  Salvar exame, exame registrado, exame enviado na web e traçado
  da Gestão), clicar numa derivação também amplia, com os
  filtros marcados na visualização.
- **Impressora em Configuração**: lista as impressoras deste
  computador (Windows pelo sistema, Linux pelo CUPS), permite
  escolher qual vai imprimir o traçado e **testar** com uma
  página de teste do programa, sem paciente. A escolha fica
  salva e é a usada no Imprimir traçado; vazio abre o PDF no
  visualizador. Na web da Unidade fica em Configuração →
  Opções avançadas, com as impressoras do computador do serviço
  local.
