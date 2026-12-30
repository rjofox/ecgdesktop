# Filtro no exame registrado (v0.19.0)

Visualizar o traçado salvo também com filtro: dentro da
visualização do exame registrado há as opções **Filtro 60Hz**
e **Filtro Muscular**, abrindo com os mesmos filtros da
leitura ao vivo. Desmarcando os dois, vê o **traçado bruto**,
como foi registrado.

Vale no executável (Exame registrado e folha de Salvar
exame), na web da Unidade (Ver exame) e na Gestão (traçado
do Médico). O filtro é o mesmo do ao vivo — notch de 60 Hz,
passa-baixa muscular de 35 Hz e linha de base — aplicado só
na tela, na taxa de amostragem do registro. O arquivo
`.ecgpack` nunca é alterado: a gravação continua bruta.
