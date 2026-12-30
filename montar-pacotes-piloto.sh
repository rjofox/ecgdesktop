#!/bin/sh
# Monta os pacotes do piloto:
#   ECG-Piloto-Windows-com-Drivers.zip  (programa + Drivers-Windows)
#   ECG-Piloto-Linux-com-Drivers.tar.gz (programa + regra/instrucao)
#   ECG-Piloto-Simplificado.zip         (so programa Windows)
#   ECG-Piloto-Linux.tar.gz             (so programa Linux)
#
# O executavel final de cada sistema leva dentro dele uma copia do
# programa do outro sistema (pasta pacote-completo/, so durante a
# montagem), para o botao Suporte baixar o pacote completo dos
# dois sistemas a partir de qualquer um deles. As copias sao
# apagadas ao terminar e nunca sobem para o repositorio.
set -eu
cd "$(dirname "$0")"
GO="${GO:-$HOME/workspace/tools/go/bin/go}"
TMP="$(mktemp -d)"
cleanup() {
  rm -f pacote-completo/ECGPiloto.exe pacote-completo/ECGPiloto-linux \
    pacote-completo/ECGPiloto.exe.gz pacote-completo/ECGPiloto-linux.gz
  rm -rf "$TMP"
}
trap cleanup EXIT

echo "== programa base (sem copia embutida) =="
GOOS=windows GOARCH=amd64 "$GO" build -mod=vendor -trimpath \
  -ldflags "-s -w -H=windowsgui" -o "$TMP/ECGPiloto.exe" .
GOOS=linux GOARCH=amd64 "$GO" build -mod=vendor -trimpath \
  -ldflags "-s -w" -o "$TMP/ECGPiloto-linux" .

echo "== programa final (com o outro sistema embutido p/ Suporte) =="
gzip -9 -c "$TMP/ECGPiloto.exe" > pacote-completo/ECGPiloto.exe.gz
gzip -9 -c "$TMP/ECGPiloto-linux" > pacote-completo/ECGPiloto-linux.gz
GOOS=windows GOARCH=amd64 "$GO" build -mod=vendor -trimpath \
  -ldflags "-s -w -H=windowsgui" -o ECGPiloto.exe .
GOOS=linux GOARCH=amd64 "$GO" build -mod=vendor -trimpath \
  -ldflags "-s -w" -o ECGPiloto-linux .
rm -f pacote-completo/ECGPiloto.exe.gz pacote-completo/ECGPiloto-linux.gz

echo "== pacotes =="
rm -rf "$TMP/win" "$TMP/lin" "$TMP/win-simples" "$TMP/lin-simples"
mkdir -p "$TMP/win/Drivers-Windows" "$TMP/lin/ECG-Piloto-Linux-com-Drivers/Drivers-Linux" \
  "$TMP/win-simples" "$TMP/lin-simples/ECG-Piloto-Linux"

cp ECGPiloto.exe Assinar-ECG-Desktop.bat Assinar-Tudo-ECG.bat Verificar-Assinatura-ECG.bat Gerar-Certificado-TESTE-ECG.bat GUIA-ASSINATURA.txt Assinar-PDF-ECG.bat manual-enfermeiro.html Iniciar-HTTPS-Verificacao.bat Instalar-ECG-Desktop.bat Desinstalar-ECG-Desktop.bat Atualizar-Servico-ECG.bat LEIAME-PILOTO.txt APRESENTACAO.txt INTEGRACAO-PLATAFORMA.txt "$TMP/win/"
cp Abrir-site-ECG.url "$TMP/win/Abrir site ECG.url"
cp "Abrir ECG Unidade.url" "Abrir ECG Gestao.url" "$TMP/win/"
cp Coletar-Drivers-ECG.bat Instalar-Drivers-ECG.bat LEIAME-DRIVERS.txt \
  "$TMP/win/Drivers-Windows/"
cp "$TMP/ECGPiloto.exe" Assinar-ECG-Desktop.bat Assinar-Tudo-ECG.bat Verificar-Assinatura-ECG.bat Gerar-Certificado-TESTE-ECG.bat GUIA-ASSINATURA.txt Assinar-PDF-ECG.bat manual-enfermeiro.html Iniciar-HTTPS-Verificacao.bat Instalar-ECG-Desktop.bat Desinstalar-ECG-Desktop.bat Atualizar-Servico-ECG.bat LEIAME-PILOTO.txt APRESENTACAO.txt INTEGRACAO-PLATAFORMA.txt "$TMP/win-simples/"
cp Abrir-site-ECG.url "$TMP/win-simples/Abrir site ECG.url"
cp "Abrir ECG Unidade.url" "Abrir ECG Gestao.url" "$TMP/win-simples/"

cp ECGPiloto-linux "$TMP/lin/ECG-Piloto-Linux-com-Drivers/ECGPiloto"
cp atualizar-servico-ecg.sh iniciar-https-verificacao.sh instalar-ecg-desktop.sh "$TMP/lin/ECG-Piloto-Linux-com-Drivers/"
cp manual-enfermeiro.html GUIA-ASSINATURA.txt gerar-certificado-teste-ecg.sh LEIAME-LINUX.txt APRESENTACAO.txt INTEGRACAO-PLATAFORMA.txt 99-ecg-piloto.rules icone.png \
  "$TMP/lin/ECG-Piloto-Linux-com-Drivers/"
cp Abrir-site-ECG.desktop "$TMP/lin/ECG-Piloto-Linux-com-Drivers/Abrir site ECG.desktop"
cp "Abrir ECG Unidade.desktop" "Abrir ECG Gestao.desktop" "$TMP/lin/ECG-Piloto-Linux-com-Drivers/"
cp 99-ecg-piloto.rules LEIAME-DRIVERS-LINUX.txt \
  "$TMP/lin/ECG-Piloto-Linux-com-Drivers/Drivers-Linux/"
cp "$TMP/ECGPiloto-linux" "$TMP/lin-simples/ECG-Piloto-Linux/ECGPiloto"
cp atualizar-servico-ecg.sh iniciar-https-verificacao.sh instalar-ecg-desktop.sh "$TMP/lin-simples/ECG-Piloto-Linux/"
cp manual-enfermeiro.html GUIA-ASSINATURA.txt gerar-certificado-teste-ecg.sh LEIAME-LINUX.txt APRESENTACAO.txt INTEGRACAO-PLATAFORMA.txt 99-ecg-piloto.rules icone.png \
  "$TMP/lin-simples/ECG-Piloto-Linux/"
cp Abrir-site-ECG.desktop "$TMP/lin-simples/ECG-Piloto-Linux/Abrir site ECG.desktop"
cp "Abrir ECG Unidade.desktop" "Abrir ECG Gestao.desktop" "$TMP/lin-simples/ECG-Piloto-Linux/"
chmod +x "$TMP/lin/ECG-Piloto-Linux-com-Drivers/iniciar-https-verificacao.sh" "$TMP/lin-simples/ECG-Piloto-Linux/iniciar-https-verificacao.sh" "$TMP/lin/ECG-Piloto-Linux-com-Drivers/instalar-ecg-desktop.sh" "$TMP/lin-simples/ECG-Piloto-Linux/instalar-ecg-desktop.sh" "$TMP/lin/ECG-Piloto-Linux-com-Drivers/ECGPiloto" \
  "$TMP/lin/ECG-Piloto-Linux-com-Drivers/atualizar-servico-ecg.sh" \
  "$TMP/lin-simples/ECG-Piloto-Linux/ECGPiloto" \
  "$TMP/lin-simples/ECG-Piloto-Linux/atualizar-servico-ecg.sh"

rm -f ECG-Piloto-Windows-com-Drivers.zip ECG-Piloto-Linux-com-Drivers.tar.gz \
  ECG-Piloto-Simplificado.zip ECG-Piloto-Linux.tar.gz
(cd "$TMP/win" && zip -qr "$OLDPWD/ECG-Piloto-Windows-com-Drivers.zip" .)
(cd "$TMP/win-simples" && zip -qr "$OLDPWD/ECG-Piloto-Simplificado.zip" .)
tar -czf ECG-Piloto-Linux-com-Drivers.tar.gz -C "$TMP/lin" ECG-Piloto-Linux-com-Drivers
tar -czf ECG-Piloto-Linux.tar.gz -C "$TMP/lin-simples" ECG-Piloto-Linux

echo "== resultado =="
ls -l ECG-Piloto-Windows-com-Drivers.zip ECG-Piloto-Linux-com-Drivers.tar.gz \
  ECG-Piloto-Simplificado.zip ECG-Piloto-Linux.tar.gz
unzip -l ECG-Piloto-Windows-com-Drivers.zip
tar tzf ECG-Piloto-Linux-com-Drivers.tar.gz
