@echo off
chcp 65001 >nul
cd /d %~dp0
echo Subindo o servidor do piloto...
echo Deixe esta janela aberta durante a apresentacao.
ECGPiloto.exe piloto-servidor --porta 8090 --dados dados-piloto
pause
