@echo off
rem Assina instalador/executaveis com certificado de assinatura de codigo.
rem Guia completo: docs\09-assinatura-e-treinamento.md / GUIA-ASSINATURA.txt
rem Token/nuvem/loja do Windows: set ECG_SIGN_THUMBPRINT=<impressao digital>
rem Arquivo .pfx: set ECG_SIGN_CERT=... e ECG_SIGN_PASS=... (so nesta janela)
rem Nenhum certificado e inventado aqui.
setlocal
if "%~1"=="" (echo Uso: Assinar-Tudo-ECG.bat ECGDesktop.exe [ECGPiloto.exe ...] & exit /b 2)
where signtool >nul 2>nul
if errorlevel 1 (echo signtool nao encontrado. Instale o Windows SDK. & exit /b 3)
if defined ECG_SIGN_THUMBPRINT (
  signtool sign /fd SHA256 /tr http://timestamp.digicert.com /td SHA256 /sha1 "%ECG_SIGN_THUMBPRINT%" %*
) else if defined ECG_SIGN_CERT (
  if not defined ECG_SIGN_PASS (echo Defina ECG_SIGN_PASS nesta janela. & exit /b 4)
  signtool sign /fd SHA256 /tr http://timestamp.digicert.com /td SHA256 /f "%ECG_SIGN_CERT%" /p "%ECG_SIGN_PASS%" %*
) else (
  echo Nenhum certificado configurado. Veja GUIA-ASSINATURA.txt.
  echo Certificado de TESTE nao vale para producao.
  exit /b 5
)
if errorlevel 1 exit /b %errorlevel%
signtool verify /pa /v %*
endlocal
