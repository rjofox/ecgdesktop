@echo off
rem Confere a assinatura de instalador/executavel.
if "%~1"=="" (echo Uso: Verificar-Assinatura-ECG.bat arquivo.exe & exit /b 2)
where signtool >nul 2>nul
if errorlevel 1 (echo signtool nao encontrado. Instale o Windows SDK. & exit /b 3)
signtool verify /pa /v %*
powershell -NoProfile -Command "Get-AuthenticodeSignature '%~1' | Format-List Status,StatusMessage,SignerCertificate"
