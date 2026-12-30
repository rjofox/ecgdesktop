# 6. Calibração do Dynamis, comparação com os originais e PC limpo

Roteiros prontos para rodar com o simulador. Nada aqui usa
paciente real. Anote os resultados e envie os relatórios.

## A. Calibrar a escala do Dynamis (contagens/mV)

O que já está pronto: em **Configuração → Diagnóstico →
Calibração do Dynamis**, o botão analisa o último registro
gravado, mede a amplitude em contagens e gera o relatório com
a escala calculada — **sem aplicar**. A escala só entra no
programa depois da conferência abaixo.

1. Simulador forma 2 (triangular), visor **2 075**,
   amplitude 100 (= 1 mV pico a pico). Cabos bem encaixados,
   incluindo a referência/perna direita.
2. No nosso programa, grave um registro de 10 s no Dynamis
   (não precisa salvar o exame).
3. Configuração → Diagnóstico → **Analisar registro para
   calibração do Dynamis**. Guarde o relatório gerado.
4. **Sem mexer no simulador nem nos cabos**, feche o nosso
   programa, abra o programa do fabricante e faça o exame do
   mesmo sinal. Anote a amplitude que ele mostra.
5. Envie o relatório e o exame do fabricante. Se a amplitude
   bater com 1 mV, a escala calculada entra no programa na
   versão seguinte e a folha do Dynamis passa a sair em mV.
6. Volte o simulador para a forma 1, visor **1 060** (60 bpm).

Se o simulador tiver outra amplitude conhecida, anote o valor
em mV: o cálculo usa a amplitude informada.

## B. Comparar com os programas originais (4 aparelhos)

Mesmo sinal, um aparelho por vez, simulador em **1 060**
(ECG normal, 60 bpm), sem mexer nos cabos entre os programas:

| Aparelho | Nosso programa | Programa original | Conferir |
|---|---|---|---|
| Dynamis | registrar 10 s, salvar `.ecgpack` | exame do mesmo sinal | FC, amplitude, derivações, eletrodo solto |
| WinCardio v5 | idem | idem | idem + assentamento |
| Micromed v6 | idem | idem | idem |
| Rev 2 | idem | idem | idem |

Para cada um, anote: FC nos dois, amplitude de DII nos dois,
se alguma derivação sai trocada/invertida, comportamento ao
soltar e reconectar um eletrodo (ex.: V3) e o aviso na tela
("Confira o eletrodo V3"). Envie os `.ecgpack` e os exames
originais do simulador (sem dado de paciente) para a
comparação ser registrada. Diferença encontrada vira correção
antes de qualquer uso real.

## C. Teste em PC limpo (sem WinCardio/Dynamis)

Num computador Windows sem os programas dos fabricantes:

1. Extraia o pacote e rode **Instalar-ECG-Desktop.bat**.
   Ele instala o programa, cria atalhos e, se a pasta de
   drivers coletados estiver junto, instala os drivers
   assinados (administrador uma vez).
2. Sem a pasta de drivers: conecte o Dynamis/v5 com internet
   (FTDI costuma vir pelo Windows Update). Para v6/Rev 2,
   colete os drivers no PC onde já funciona
   (`Coletar-Drivers-ECG.bat`) e rode o instalador de drivers
   no PC limpo. Nunca desligue a proteção do Windows.
3. Abra pelo atalho, confira a detecção automática de cada
   aparelho no simulador (1 060), grave e salve um exame de
   teste, abra o `.ecgpack` com dois cliques e imprima.
4. WinCardio v5: confira a latência de 8 ms em Configuração.
5. Anote: o que o Windows pediu, se algum aparelho ficou com
   erro no Gerenciador de Dispositivos e quanto tempo levou.
   Envie o diagnóstico (Configuração → Diagnóstico) se algo
   falhar.

Linux: rode `./instalar-ecg-desktop.sh`, instale a regra USB
uma vez como ele mostra, reconecte o aparelho e repita o
passo 3.

## Limites honestos

- A escala do Dynamis continua sem calibração até o roteiro A
  fechar com a conferência no programa do fabricante.
- Comparação no simulador não substitui validação clínica
  nem registro do programa.
- Drivers de terceiros redistribuídos para fora podem exigir
  licença do fabricante; dentro da empresa, reaproveitar os
  pacotes assinados já instalados é o caminho previsto.

## D. Web em produção (HTTPS e login de verdade)

Sem domínio nem credencial inventados: quem instala fornece.

```bash
ECG_PILOTO_PRODUCAO=1 \
ECG_PILOTO_USUARIO=<usuario-do-operador> \
ECG_PILOTO_SENHA=<senha-do-operador> \
ECG_PILOTO_TLS_CERT=/caminho/certificado.pem \
ECG_PILOTO_TLS_KEY=/caminho/chave.pem \
ECGPiloto piloto-servidor --porta 8443 --dados dados-piloto
```

- Produção desliga os logins de demonstração e recusa subir
  sem login real definido (senha guardada só com hash).
- HTTPS usa o certificado do domínio da empresa; também dá
  para passar `--tls-cert` e `--tls-key`. Atrás de proxy
  HTTPS, o cookie de sessão já sai seguro.
- Fila offline: exame que falhar o envio fica guardado e é
  reenviado sozinho com espera crescente (1 a 30 min) quando
  a internet/plataforma voltar; botão Reenviar continua.
- Auditoria: a lista mostra quem fez o exame e quando, e o
  detalhe mostra quando foi gravado.
- Tela pequena/PC fraco: layout compacto até 760 px e traçado
  ao vivo mais devagar/pausado com a aba escondida.
- Atualizar o serviço local: Suporte → Conferir atualização
  do serviço; havendo versão nova, baixar o pacote e rodar o
  instalador (não apaga exames).


## E. HTTPS isolado de verificação (sem domínio)

Para conferir HTTPS/login sem domínio da empresa:

```bash
./ECGPiloto piloto-servidor --https-verificacao --porta 8443 --dados dados-piloto
# Windows: Iniciar-HTTPS-Verificacao.bat
# Linux:   ./iniciar-https-verificacao.sh
```

- Escuta só em `127.0.0.1:8443`; nada sai para a rede.
- Certificado autoassinado gerado localmente para
  `localhost`/`127.0.0.1` (chave 0600 na pasta de dados).
- Login de teste real, demo desligada: ambiente do operador
  (`ECG_PILOTO_USUARIO`/`ECG_PILOTO_SENHA`) ou senha gerada
  localmente em `dados-piloto/login-teste-https.txt` (0600).
  Nenhuma credencial fica no código/repositório.
- O navegador avisa "conexão não é privada": conferir
  `https://localhost:8443`, Avançado → Prosseguir/Continuar
  para localhost. Não fazer isso em site desconhecido.
- Produção continua exigindo domínio e certificado da
  empresa (seção D).
