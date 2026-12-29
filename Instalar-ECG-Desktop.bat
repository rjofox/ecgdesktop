@echo off
chcp 65001 >nul
rem Instalador unico do ECG Desktop (Windows, sem administrador
rem para o programa; drivers pedem administrador uma vez).
rem Instala em %LOCALAPPDATA%\ECGDesktop, cria atalhos na Area
rem de Trabalho e no Menu Iniciar e, se houver a pasta
rem Drivers-ECG (pacotes assinados coletados) ou
rem Drivers-Windows ao lado, oferece instalar os drivers.
setlocal
set "ORIGEM=%~dp0"
set "DESTINO=%LOCALAPPDATA%\ECGDesktop"
echo Instalando o ECG Desktop em %DESTINO% ...
if not exist "%DESTINO%" mkdir "%DESTINO%"
if exist "%ORIGEM%ECGDesktop.exe" copy /y "%ORIGEM%ECGDesktop.exe" "%DESTINO%\" >nul
if exist "%ORIGEM%ECGPiloto.exe" copy /y "%ORIGEM%ECGPiloto.exe" "%DESTINO%\" >nul
if exist "%ORIGEM%LEIAME.txt" copy /y "%ORIGEM%LEIAME.txt" "%DESTINO%\" >nul
if exist "%ORIGEM%LEIAME-PILOTO.txt" copy /y "%ORIGEM%LEIAME-PILOTO.txt" "%DESTINO%\" >nul
if exist "%ORIGEM%APRESENTACAO.txt" copy /y "%ORIGEM%APRESENTACAO.txt" "%DESTINO%\" >nul
if exist "%ORIGEM%Desinstalar-ECG-Desktop.bat" copy /y "%ORIGEM%Desinstalar-ECG-Desktop.bat" "%DESTINO%\" >nul
powershell -NoProfile -Command "$ws=New-Object -ComObject WScript.Shell; foreach($p in @([Environment]::GetFolderPath('Desktop'), (Join-Path $env:APPDATA 'Microsoft\Windows\Start Menu\Programs'))){ $l=$ws.CreateShortcut((Join-Path $p 'ECG Desktop.lnk')); $l.TargetPath=Join-Path $env:LOCALAPPDATA 'ECGDesktop\ECGDesktop.exe'; $l.WorkingDirectory=Join-Path $env:LOCALAPPDATA 'ECGDesktop'; $l.Save() }"
echo Atalhos criados: Area de Trabalho e Menu Iniciar.
if exist "%ORIGEM%Drivers-ECG\Instalar-Drivers-ECG.bat" (
  echo.
  echo Drivers assinados encontrados. Instalando ^(o Windows vai
  echo pedir permissao de administrador uma vez^)...
  call "%ORIGEM%Drivers-ECG\Instalar-Drivers-ECG.bat"
) else if exist "%ORIGEM%Drivers-Windows\Instalar-Drivers-ECG.bat" (
  echo.
  echo Pasta de drivers encontrada. Se ela tiver os pacotes
  echo coletados ^(.inf^), o instalador de drivers vai usa-los;
  echo senao ele explica como coletar no PC onde ja funciona.
  call "%ORIGEM%Drivers-Windows\Instalar-Drivers-ECG.bat"
) else (
  echo.
  echo Sem pasta de drivers neste pacote: o Dynamis/v5 ^(FTDI^)
  echo costuma instalar pelo Windows Update ao conectar. Para
  echo v6/Rev 2, colete os drivers assinados no PC onde ja
  echo funciona ^(Coletar-Drivers-ECG.bat^) e rode o instalador
  echo de drivers aqui. Nao desligue protecao do Windows.
)
echo.
echo Pronto. Abra pelo atalho ECG Desktop.
pause
