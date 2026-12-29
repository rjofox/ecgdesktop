@echo off
chcp 65001 >nul
cd /d %~dp0
echo Agente local do piloto: aparelho de verdade (feche o programa do fabricante).
set /p TOKEN=Cole o token mostrado na janela do servidor e aperte Enter: 
set /p SERVIDOR=Endereco do servidor [Enter = http://localhost:8090]: 
if "%SERVIDOR%"=="" set SERVIDOR=http://localhost:8090
ECGPiloto.exe piloto-agente --servidor %SERVIDOR% --token %TOKEN%
pause
