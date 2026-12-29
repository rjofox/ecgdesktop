@echo off
chcp 65001 >nul
rem Remove o programa e os atalhos. NAO apaga exames salvos
rem (Documentos\ECGDesktop\exames) nem drivers do Windows.
set "DESTINO=%LOCALAPPDATA%\ECGDesktop"
del /q "%USERPROFILE%\Desktop\ECG Desktop.lnk" 2>nul
del /q "%APPDATA%\Microsoft\Windows\Start Menu\Programs\ECG Desktop.lnk" 2>nul
if exist "%DESTINO%" rmdir /s /q "%DESTINO%"
echo ECG Desktop removido. Exames salvos foram mantidos.
pause
