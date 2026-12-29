@echo off
chcp 65001 >nul
cd /d "%~dp0"
echo ECG - HTTPS isolado de verificacao (so neste computador)
echo.
echo Vai subir em https://localhost:8443 com certificado
echo autoassinado local. O navegador vai avisar que a conexao
echo nao e privada: confira o endereco, clique em Avancado e
echo depois em Prosseguir/Continuar para localhost.
echo Nao faca isso em site desconhecido.
echo.
echo O login de teste fica em dados-piloto\login-teste-https.txt
echo (arquivo so deste computador; apague depois do teste).
echo Feche esta janela ou aperte Ctrl+C para encerrar.
echo.
ECGPiloto.exe piloto-servidor --https-verificacao --porta 8443 --dados dados-piloto
pause
