@echo off
chcp 65001 >nul
title Atualizar servico ECG
echo Atualizando o servico de conexao ECG...
echo Encerrando somente o servico antigo (ECGPiloto.exe)...
taskkill /IM ECGPiloto.exe /F >nul 2>&1
timeout /t 2 /nobreak >nul
echo Subindo o servico novo em segundo plano...
start "" "%~dp0ECGPiloto.exe" piloto --segundo-plano
timeout /t 2 /nobreak >nul
echo Pronto. O servico novo esta rodando perto do relogio.
echo Abra o site pelo icone perto do relogio ou pelo atalho "Abrir site ECG".
pause
