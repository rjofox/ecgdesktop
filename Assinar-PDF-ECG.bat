@echo off
rem PDF assinado preparado: usa a ferramenta e o certificado do operador.
rem Defina ECG_PDF_SIGN_CMD com o comando de assinatura (ex.: ferramenta
rem do certificado A1/A3 da empresa). Sem isso, nenhum PDF e assinado
rem e nenhum certificado e inventado. O PDF exportado ja leva o hash
rem SHA-256 registrado na resposta do programa.
if "%ECG_PDF_SIGN_CMD%"=="" (
  echo Defina ECG_PDF_SIGN_CMD com a ferramenta e o certificado do operador.
  echo Nenhum certificado foi inventado; o PDF continua sem assinatura.
  exit /b 1
)
%ECG_PDF_SIGN_CMD% %*
