@echo off
chcp 65001 >nul
echo Instalar drivers dos aparelhos ECG
echo.
echo Rode este arquivo no PC NOVO, de dentro da pasta extraida do ZIP
echo gerado pelo coletor. Ele instala os drivers assinados no Windows
echo sem precisar instalar WinCardio nem Dynamis.
echo.
set ECG_BATDIR=%~dp0
set ECG_SELF=%~f0
net session >nul 2>&1
if errorlevel 1 (
  echo Pedindo permissao de administrador do Windows...
  powershell -NoProfile -Command "Start-Process -FilePath $env:ECG_SELF -Verb RunAs"
  exit /b
)
powershell -NoProfile -ExecutionPolicy Bypass -Command "$ErrorActionPreference='Continue'; $bat=$env:ECG_BATDIR; Write-Host ('Procurando drivers em: '+$bat); $infs=@(Get-ChildItem -Path $bat -Recurse -Filter '*.inf' -ErrorAction SilentlyContinue); if($infs.Count -eq 0){Write-Host 'Nenhum arquivo .inf encontrado aqui.'; Write-Host 'Extraia o ZIP gerado pelo coletor e rode este instalador de dentro da pasta extraida.'} else { foreach($i in $infs){ Write-Host ('Instalando '+$i.Name+' ...'); pnputil /add-driver $i.FullName /install | Out-Host }; Write-Host ''; Write-Host 'Conferindo aparelhos conectados:'; $devs=@(Get-PnpDevice -PresentOnly -ErrorAction SilentlyContinue | Where-Object { $_.InstanceId -match 'VID_0403.PID_6001|VID_14E6.PID_0004|VID_14E6.PID_0006' }); if($devs.Count -eq 0){Write-Host 'Nenhum aparelho ECG conectado agora.'; Write-Host 'Os drivers ficaram guardados no Windows. Conecte o aparelho e ele deve ser reconhecido sem precisar instalar WinCardio nem Dynamis.'} else { foreach($d in $devs){ Write-Host ($d.FriendlyName+' - status: '+$d.Status) } }; Write-Host ''; Write-Host 'Se algum aparelho ficar com erro, desconecte e conecte de novo. Se continuar, reinicie o PC e confira.'; Write-Host 'Lembrete: no WinCardio v5, confira a latencia de 8 ms no botao Configuracao do ECG Desktop.' }"
echo.
pause
