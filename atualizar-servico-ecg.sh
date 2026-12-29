#!/bin/sh
# Atualiza o servico de conexao ECG: encerra somente o servico
# antigo nosso (ECGPiloto) e sobe o novo em segundo plano.
set -eu
cd "$(dirname "$0")"
echo "Atualizando o servico de conexao ECG..."
for pid in $(pgrep -x ECGPiloto 2>/dev/null || true) \
           $(pgrep -x ECGPiloto-linux 2>/dev/null || true); do
  [ "$pid" != "$$" ] && kill "$pid" 2>/dev/null || true
done
sleep 2
chmod +x ./ECGPiloto 2>/dev/null || true
nohup ./ECGPiloto piloto --segundo-plano >/dev/null 2>&1 &
sleep 2
echo "Pronto. O servico novo esta rodando em segundo plano."
echo "Abra o site pelo icone perto do relogio ou pelo atalho 'Abrir site ECG'."
