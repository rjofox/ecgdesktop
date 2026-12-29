#!/bin/sh
# TESTE - NAO VALIDO PARA PRODUCAO.
# Certificado autoassinado local so para verificar o fluxo de assinatura.
set -eu
OUT="${1:-certificado-TESTE-ecg.pfx}"
TMP="$(mktemp -d)"; trap 'rm -rf "$TMP"' EXIT
openssl req -x509 -newkey rsa:2048 -nodes -days 30 \
  -subj "/CN=ECG TESTE - NAO VALIDO PARA PRODUCAO" \
  -addext "extendedKeyUsage=codeSigning" \
  -keyout "$TMP/key.pem" -out "$TMP/cert.pem" >/dev/null 2>&1
openssl pkcs12 -export -inkey "$TMP/key.pem" -in "$TMP/cert.pem" \
  -out "$OUT" -passout pass:teste-ecg-local
echo "Certificado de TESTE gerado: $OUT (senha local de teste: teste-ecg-local)"
echo "TESTE - NAO VALIDO PARA PRODUCAO. Apague depois de verificar."
