@echo off
rem Assinatura digital do ECG Desktop (preparado na v0.12.0).
rem Sem certificado de assinatura de codigo, o Windows mostra
rem "editor desconhecido". Este script assina quando houver
rem certificado: defina ECG_SIGN_CERT com o caminho do .pfx e
rem ECG_SIGN_PASS com a senha (so nesta janela, nunca no repo),
rem ou instale o certificado na loja do Windows e defina
rem ECG_SIGN_THUMBPRINT com a impressao digital dele.
rem Uso: Assinar-ECG-Desktop.bat ECGDesktop.exe [ECGPiloto.exe ...]
setlocal
if "%~1"=="" (
  echo Uso: Assinar-ECG-Desktop.bat arquivo.exe [outro.exe ...]
  exit /b 2
)
where signtool >nul 2>nul
if errorlevel 1 (
  echo signtool nao encontrado. Instale o Windows SDK ou o Visual Studio.
  echo Sem assinatura o programa funciona igual; o Windows so avisa editor desconhecido.
  exit /b 3
)
if defined ECG_SIGN_CERT (
  if not defined ECG_SIGN_PASS (
    echo Defina ECG_SIGN_PASS nesta janela antes de assinar.
    exit /b 4
  )
  signtool sign /fd SHA256 /tr http://timestamp.digicert.com /td SHA256 /f "%ECG_SIGN_CERT%" /p "%ECG_SIGN_PASS%" %*
) else if defined ECG_SIGN_THUMBPRINT (
  signtool sign /fd SHA256 /tr http://timestamp.digicert.com /td SHA256 /sha1 "%ECG_SIGN_THUMBPRINT%" %*
) else (
  echo Nenhum certificado configurado.
  echo Defina ECG_SIGN_CERT + ECG_SIGN_PASS, ou ECG_SIGN_THUMBPRINT.
  echo Nenhum certificado e gerado aqui: assinatura valida exige
  echo certificado de assinatura de codigo de uma autoridade.
  exit /b 5
)
if errorlevel 1 exit /b %errorlevel%
signtool verify /pa %*
endlocal
