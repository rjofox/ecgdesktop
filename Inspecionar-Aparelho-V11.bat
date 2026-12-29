@echo off
title Inspecionar Aparelho V11 (somente leitura)
echo ============================================================
echo Inspecao do aparelho versao 11 - SOMENTE LEITURA
echo Nenhum byte sera enviado a aparelho nenhum.
echo Conecte somente o aparelho versao 11 no USB, com o
echo simulador ligado e sem paciente. Desconecte os outros
echo aparelhos de ECG se puder e feche o WinCardio.
echo ============================================================
echo.
set "FNAME=inspecao-aparelho-v11.txt"
set "OUTFILE="
set "DESKTOP="
for /f "usebackq delims=" %%D in (`powershell -NoProfile -ExecutionPolicy Bypass -Command "[Environment]::GetFolderPath('Desktop')"`) do set "DESKTOP=%%D"
echo Area de Trabalho detectada: %DESKTOP%
call :trywrite "%DESKTOP%"
call :trywrite "%USERPROFILE%\Desktop"
call :trywrite "%USERPROFILE%\OneDrive\Desktop"
call :trywrite "%~dp0"
call :trywrite "%USERPROFILE%"
call :trywrite "%TEMP%"
if not defined OUTFILE (
echo.
echo ERRO: nao consegui criar o arquivo de saida em nenhuma pasta.
echo Verifique permissoes da Area de Trabalho e tente de novo.
echo.
pause
exit /b 1
)
echo.
echo Gravando em: %OUTFILE%
echo.
> "%OUTFILE%" echo Inspecao do aparelho versao 11 - SOMENTE LEITURA, nenhum byte enviado a aparelho nenhum
>> "%OUTFILE%" echo Data/Hora: %DATE% %TIME%
>> "%OUTFILE%" echo Arquivo: %FNAME%
>> "%OUTFILE%" echo.
echo [1/4] Coletando dispositivos USB presentes...
>> "%OUTFILE%" echo ===== 1. Dispositivos USB presentes (VID/PID, nome, classe, servico/driver e versao) =====
powershell -NoProfile -ExecutionPolicy Bypass -Command "$out=@(); function M($s){$t=''+$s; if($env:USERNAME){$t=$t.Replace($env:USERNAME,'USUARIO')}; if($env:COMPUTERNAME){$t=$t.Replace($env:COMPUTERNAME,'COMPUTADOR')}; $t=$t -replace '(?i)(VID_[0-9A-F]{4}&PID_[0-9A-F]{4}[^#\\]*#)[^#\\]+','$1*'; $t=$t -replace '(?i)(VID_[0-9A-F]{4}&PID_[0-9A-F]{4}[^\\]*\\)[^\\]+','$1*'; $t=$t -replace '(?i)(VID_[0-9A-F]{4}\+PID_[0-9A-F]{4}\+)[^+\\]+','$1*'; return $t}; try{$devs=@(Get-PnpDevice -PresentOnly -ErrorAction Stop | Where-Object{$_.InstanceId -match '^USB\\VID_[0-9A-F]{4}&PID_[0-9A-F]{4}'} | Sort-Object FriendlyName,InstanceId); if($devs.Count -eq 0){$out+='Nenhum dispositivo USB presente encontrado.'}; foreach($d in $devs){$vid='?'; $pid2='?'; if($d.InstanceId -match 'VID_([0-9A-F]{4})&PID_([0-9A-F]{4})'){$vid=$Matches[1]; $pid2=$Matches[2]}; $out+=('--- '+(M $d.FriendlyName)+'  VID_'+$vid+' PID_'+$pid2); $out+=('Instancia: '+(M $d.InstanceId)); $out+=('Classe: '+$d.Class+'  Status: '+$d.Status); try{$props=Get-PnpDeviceProperty -InstanceId $d.InstanceId -KeyName @('DEVPKEY_Device_Service','DEVPKEY_Device_Manufacturer','DEVPKEY_Device_BusReportedDeviceDesc','DEVPKEY_Device_DriverVersion','DEVPKEY_Device_DriverDate','DEVPKEY_Device_DriverInfPath','DEVPKEY_Device_HardwareIds') -ErrorAction Stop; foreach($p in $props){if($null -ne $p.Data -and (''+$p.Data) -ne ''){$out+=($p.KeyName+' = '+(M ($p.Data -join ' | ')))}}}catch{$m='Propriedades ERRO: '+$_.Exception.Message; $out+=$m; Write-Host $m}}}catch{$m='Secao 1 ERRO: '+$_.Exception.Message; $out+=$m; Write-Host $m}; try{$out | Out-File -FilePath $env:OUTFILE -Append -Encoding utf8 -ErrorAction Stop}catch{Write-Host ('ERRO ao gravar secao 1: '+$_.Exception.Message)}"
echo [1/4] ok.
>> "%OUTFILE%" echo.
echo [2/4] Coletando portas COM presentes e latencia FTDI...
>> "%OUTFILE%" echo ===== 2. Portas COM presentes e latencia FTDI =====
powershell -NoProfile -ExecutionPolicy Bypass -Command "$out=@(); function M($s){$t=''+$s; if($env:USERNAME){$t=$t.Replace($env:USERNAME,'USUARIO')}; if($env:COMPUTERNAME){$t=$t.Replace($env:COMPUTERNAME,'COMPUTADOR')}; $t=$t -replace '(?i)(VID_[0-9A-F]{4}&PID_[0-9A-F]{4}[^#\\]*#)[^#\\]+','$1*'; $t=$t -replace '(?i)(VID_[0-9A-F]{4}&PID_[0-9A-F]{4}[^\\]*\\)[^\\]+','$1*'; $t=$t -replace '(?i)(VID_[0-9A-F]{4}\+PID_[0-9A-F]{4}\+)[^+\\]+','$1*'; return $t}; try{$lat=@{}; $fb='HKLM:\SYSTEM\CurrentControlSet\Enum\FTDIBUS'; if(Test-Path $fb){Get-ChildItem $fb -Recurse -ErrorAction SilentlyContinue | Where-Object{$_.PSChildName -eq 'Device Parameters'} | ForEach-Object{$v=Get-ItemProperty $_.PSPath -ErrorAction SilentlyContinue; if($v.PortName){$lt='nao definida'; if($null -ne $v.LatencyTimer){$lt=''+$v.LatencyTimer+' ms'}; $lat[$v.PortName]=$lt+'  (registro '+(M $_.Name)+')'}}}; try{$names=@([System.IO.Ports.SerialPort]::GetPortNames() | Sort-Object); $out+=('Portas COM presentes (sistema): '+($names -join ', '))}catch{$out+=('GetPortNames ERRO: '+$_.Exception.Message)}; $ports=@(Get-PnpDevice -PresentOnly -ErrorAction SilentlyContinue | Where-Object{$_.Class -eq 'Ports' -or $_.FriendlyName -match '\(COM[0-9]+\)'} | Sort-Object FriendlyName); if($ports.Count -eq 0){$out+='Nenhuma porta COM presente no PnP.'}; foreach($d in $ports){$com='?'; if($d.FriendlyName -match '\((COM[0-9]+)\)'){$com=$Matches[1]}; $out+=('--- '+(M $d.FriendlyName)+'  Classe: '+$d.Class+'  Status: '+$d.Status); $out+=('Instancia: '+(M $d.InstanceId)); if($lat.ContainsKey($com)){$out+=('Latencia FTDI da '+$com+': '+$lat[$com])}else{$out+=('Latencia FTDI da '+$com+': nao encontrada no registro FTDIBUS')}}; if($lat.Count -gt 0){$out+='Registros FTDIBUS com porta (podem incluir historico):'; foreach($k in ($lat.Keys | Sort-Object)){$out+=('  '+$k+': '+$lat[$k])}}}catch{$m='Secao 2 ERRO: '+$_.Exception.Message; $out+=$m; Write-Host $m}; try{$out | Out-File -FilePath $env:OUTFILE -Append -Encoding utf8 -ErrorAction Stop}catch{Write-Host ('ERRO ao gravar secao 2: '+$_.Exception.Message)}"
echo [2/4] ok.
>> "%OUTFILE%" echo.
echo [3/4] Coletando interfaces USBXpress/WinUSB...
>> "%OUTFILE%" echo ===== 3. Interfaces USBXpress/WinUSB enumeradas =====
powershell -NoProfile -ExecutionPolicy Bypass -Command "$out=@(); function M($s){$t=''+$s; if($env:USERNAME){$t=$t.Replace($env:USERNAME,'USUARIO')}; if($env:COMPUTERNAME){$t=$t.Replace($env:COMPUTERNAME,'COMPUTADOR')}; $t=$t -replace '(?i)(VID_[0-9A-F]{4}&PID_[0-9A-F]{4}[^#\\]*#)[^#\\]+','$1*'; $t=$t -replace '(?i)(VID_[0-9A-F]{4}&PID_[0-9A-F]{4}[^\\]*\\)[^\\]+','$1*'; $t=$t -replace '(?i)(VID_[0-9A-F]{4}\+PID_[0-9A-F]{4}\+)[^+\\]+','$1*'; return $t}; try{$known=@{'3c5e1462-5695-4e18-876b-f3f3d08aaf18'='USBXpress'; 'dee824ef-729b-4a0e-9c14-b7117d33a817'='WinUSB'; 'a5dcbf10-6530-11d2-901f-00c04fb951ed'='USB device'}; $dc='HKLM:\SYSTEM\CurrentControlSet\Control\DeviceClasses'; $seen=@{}; $found=0; Get-ChildItem $dc -ErrorAction SilentlyContinue | ForEach-Object{$guid=$_.PSChildName.Trim('{}').ToLower(); $gpath=$_.PSPath; Get-ChildItem $gpath -ErrorAction SilentlyContinue | Where-Object{$_.PSChildName -match '(?i)VID_[0-9A-F]{4}' -and ($known.ContainsKey($guid) -or $_.PSChildName -match '(?i)VID_14E6')} | ForEach-Object{$key=$guid+'|'+$_.PSChildName; if(-not $seen.ContainsKey($key)){$seen[$key]=1; $found++; $tipo='outra interface (VID_14E6)'; if($known.ContainsKey($guid)){$tipo=$known[$guid]}; $ativa='sem Control (pode ser historico/desconectado)'; if(Test-Path (Join-Path $_.PSPath 'Control')){$ativa='ativa (com Control)'}; $out+=('--- '+$tipo+'  GUID {'+$guid+'}  '+$ativa); $out+=('Caminho: '+(M $_.PSChildName)); $v=Get-ItemProperty $_.PSPath -ErrorAction SilentlyContinue; if($v.DeviceInstance){$out+=('DeviceInstance: '+(M $v.DeviceInstance))}}}}; if($found -eq 0){$out+='Nenhuma interface USBXpress/WinUSB enumerada encontrada.'}}catch{$m='Secao 3 ERRO: '+$_.Exception.Message; $out+=$m; Write-Host $m}; try{$out | Out-File -FilePath $env:OUTFILE -Append -Encoding utf8 -ErrorAction Stop}catch{Write-Host ('ERRO ao gravar secao 3: '+$_.Exception.Message)}"
echo [3/4] ok.
>> "%OUTFILE%" echo.
echo [4/4] Coletando instalacoes WinCardio/Micromed...
>> "%OUTFILE%" echo ===== 4. Instalacoes WinCardio/Micromed e versao do exe =====
powershell -NoProfile -ExecutionPolicy Bypass -Command "$out=@(); function M($s){$t=''+$s; if($env:USERNAME){$t=$t.Replace($env:USERNAME,'USUARIO')}; if($env:COMPUTERNAME){$t=$t.Replace($env:COMPUTERNAME,'COMPUTADOR')}; $t=$t -replace '(?i)(VID_[0-9A-F]{4}&PID_[0-9A-F]{4}[^#\\]*#)[^#\\]+','$1*'; $t=$t -replace '(?i)(VID_[0-9A-F]{4}&PID_[0-9A-F]{4}[^\\]*\\)[^\\]+','$1*'; $t=$t -replace '(?i)(VID_[0-9A-F]{4}\+PID_[0-9A-F]{4}\+)[^+\\]+','$1*'; return $t}; try{$roots=@('C:\Program Files\Micromed','C:\Program Files (x86)\Micromed','C:\Micromed'); $keys=@('HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*','HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*'); foreach($k in $keys){Get-ItemProperty $k -ErrorAction SilentlyContinue | Where-Object{$_.DisplayName -match 'WinCardio|Micromed'} | ForEach-Object{$out+=('Instalado: '+(M $_.DisplayName)+'  versao '+$_.DisplayVersion+'  editora '+(M $_.Publisher)+'  pasta '+(M $_.InstallLocation)); if($_.InstallLocation -and (Test-Path $_.InstallLocation)){$roots+=$_.InstallLocation}}}; $exes=@{}; foreach($r in ($roots | Select-Object -Unique)){if(Test-Path $r){Get-ChildItem $r -Recurse -Filter '*.exe' -ErrorAction SilentlyContinue | Where-Object{$_.Name -match '^(WinCardio|ConfigEletro|ConfigWin|Micromed)'} | ForEach-Object{$exes[$_.FullName]=$_}}}; if($exes.Count -eq 0){$out+='Nenhum exe WinCardio/Micromed encontrado nas pastas procuradas.'}; foreach($f in ($exes.Values | Sort-Object FullName)){$vi=$f.VersionInfo; $out+=('Exe: '+(M $f.FullName)+'  versao arquivo '+$vi.FileVersion+'  versao produto '+$vi.ProductVersion+'  empresa '+(M $vi.CompanyName)+'  tamanho '+$f.Length+'  modificado '+$f.LastWriteTime.ToString('yyyy-MM-dd HH:mm'))}; $proc=Get-Process -Name 'WinCardio*' -ErrorAction SilentlyContinue; if($proc){$out+='WinCardio esta ABERTO agora (feche antes dos testes de comunicacao).'}else{$out+='WinCardio fechado.'}}catch{$m='Secao 4 ERRO: '+$_.Exception.Message; $out+=$m; Write-Host $m}; try{$out | Out-File -FilePath $env:OUTFILE -Append -Encoding utf8 -ErrorAction Stop}catch{Write-Host ('ERRO ao gravar secao 4: '+$_.Exception.Message)}"
echo [4/4] ok.
>> "%OUTFILE%" echo.
>> "%OUTFILE%" echo Fim da inspecao.
echo.
echo ============================================================
echo Fim da inspecao. Envie o arquivo abaixo:
echo Arquivo gerado em: %OUTFILE%
echo ============================================================
echo.
pause
exit /b 0

:trywrite
if defined OUTFILE goto :eof
set "DIRTRY=%~1"
if "%DIRTRY%"=="" goto :eof
if not exist "%DIRTRY%\" (
echo Pasta nao existe: %DIRTRY%
goto :eof
)
set "TESTFILE=%DIRTRY%\inspecao-v11-teste-%RANDOM%%RANDOM%.tmp"
> "%TESTFILE%" echo teste 2>nul
if not exist "%TESTFILE%" (
echo Sem permissao para gravar em: %DIRTRY%
goto :eof
)
del "%TESTFILE%" >nul 2>nul
set "OUTFILE=%DIRTRY%\%FNAME%"
goto :eof
