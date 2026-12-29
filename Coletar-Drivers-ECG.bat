@echo off
chcp 65001 >nul
echo Coletar drivers dos aparelhos ECG
echo.
echo Rode este arquivo no PC onde os aparelhos JA funcionam.
echo Ele exporta os drivers assinados ja instalados (FTDI do Dynamis/v5
echo e Micromed/Silicon Labs do v6/Rev 2) para uma pasta e um ZIP
echo na Area de Trabalho. Nao coleta dado pessoal nem exame.
echo.
set ECG_BATDIR=%~dp0
set ECG_SELF=%~f0
net session >nul 2>&1
if errorlevel 1 (
  echo Pedindo permissao de administrador do Windows...
  powershell -NoProfile -Command "Start-Process -FilePath $env:ECG_SELF -Verb RunAs"
  exit /b
)
powershell -NoProfile -ExecutionPolicy Bypass -Command "$ErrorActionPreference='Continue'; $bat=$env:ECG_BATDIR; $desk=[Environment]::GetFolderPath('Desktop'); if(-not $desk -or -not (Test-Path $desk)){$desk=Join-Path $env:USERPROFILE 'Desktop'}; if(-not (Test-Path $desk)){$desk=$bat}; $stamp=Get-Date -Format 'yyyyMMdd-HHmmss'; $dest=Join-Path $desk 'Drivers-ECG'; if(Test-Path $dest){$dest=Join-Path $desk ('Drivers-ECG-'+$stamp)}; New-Item -ItemType Directory -Path $dest -Force | Out-Null; Write-Host ('Gravando em: '+$dest); $log=Join-Path $dest 'drivers-coletados.txt'; ('Drivers ECG coletados em '+$stamp) | Out-File $log -Encoding UTF8; $pkgs=@(); try{$pkgs=@(Get-WindowsDriver -Online -All | Where-Object { $_.ProviderName -match 'FTDI|Micromed|Silicon' -or $_.OriginalFileName -match 'ftdi|siusbxp' })}catch{Write-Host ('Erro ao listar drivers: '+$_.Exception.Message)}; if($pkgs.Count -eq 0){Write-Host 'Nenhum pacote FTDI/Micromed encontrado neste PC. Rode num PC onde os aparelhos ja funcionam.'; 'Nenhum pacote encontrado.' | Out-File $log -Append -Encoding UTF8} else { $n=0; foreach($p in $pkgs){ $n++; $sub=Join-Path $dest ('pacote-'+$n); New-Item -ItemType Directory -Path $sub -Force | Out-Null; Write-Host ('Exportando '+$p.Driver+' - '+$p.ProviderName+' - '+$p.OriginalFileName); ($p.Driver+' | '+$p.ProviderName+' | '+$p.OriginalFileName+' | versao '+$p.Version) | Out-File $log -Append -Encoding UTF8; pnputil /export-driver $p.Driver $sub | Out-Host } }; $inst=Join-Path $bat 'Instalar-Drivers-ECG.bat'; if(Test-Path $inst){Copy-Item $inst $dest -Force; Write-Host 'Instalador copiado para dentro da pasta.'} else {Write-Host 'Aviso: Instalar-Drivers-ECG.bat nao estava ao lado do coletor. Copie ele para dentro da pasta gerada.'}; $lei=Join-Path $bat 'LEIAME-DRIVERS.txt'; if(Test-Path $lei){Copy-Item $lei $dest -Force}; $zip=$dest+'.zip'; try{Compress-Archive -Path $dest -DestinationPath $zip -Force; Write-Host ('ZIP pronto: '+$zip)}catch{Write-Host ('Nao consegui zipar. Use a pasta: '+$dest)}; Write-Host ''; Write-Host 'Pronto. Leve o ZIP para o PC novo, extraia tudo e rode Instalar-Drivers-ECG.bat.'"
echo.
pause
