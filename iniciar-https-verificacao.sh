#!/bin/sh
# ECG - HTTPS isolado de verificacao (so neste computador)
set -eu
cd "$(dirname "$0")"
echo "Vai subir em https://localhost:8443 com certificado"
echo "autoassinado local. O navegador vai avisar que a conexao"
echo "nao e privada: confira o endereco, clique em Avancado e"
echo "depois em Prosseguir/Continuar para localhost."
echo "Nao faca isso em site desconhecido."
echo "Login de teste em dados-piloto/login-teste-https.txt"
echo "(arquivo so deste computador; apague depois). Ctrl+C encerra."
exec ./ECGPiloto piloto-servidor --https-verificacao --porta 8443 --dados dados-piloto
