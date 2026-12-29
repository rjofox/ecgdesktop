@echo off
rem TESTE - NAO VALIDO PARA PRODUCAO.
rem Gera certificado autoassinado local so para verificar o fluxo.
rem Nao tira o aviso do Windows, nao prova identidade, nao enviar a unidade.
setlocal
set OUT=%~dp0certificado-TESTE-ecg.pfx
echo Gerando certificado de TESTE - NAO VALIDO PARA PRODUCAO...
powershell -NoProfile -Command "$c=New-SelfSignedCertificate -Type CodeSigningCert -Subject 'CN=ECG TESTE - NAO VALIDO PARA PRODUCAO' -CertStoreLocation Cert:\CurrentUser\My -HashAlgorithm SHA256 -NotAfter (Get-Date).AddDays(30); $p=Read-Host 'Senha do arquivo de teste' -AsSecureString; Export-PfxCertificate -Cert $c -FilePath '%OUT%' -Password $p | Out-Null; Write-Host ('Thumbprint de TESTE: '+$c.Thumbprint)"
echo Arquivo de TESTE: %OUT%
echo Apague depois de verificar. Nunca use em producao.
endlocal
