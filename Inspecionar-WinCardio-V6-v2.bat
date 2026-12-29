@echo off
title Inspecionar WinCardio V6 v2 (somente leitura)
echo ============================================================
echo Inspecao WinCardio V6 - SOMENTE LEITURA
echo Nenhum byte sera enviado ao aparelho.
echo Conecte o Micromed v6 no USB (simulador ligado, sem paciente)
echo e feche o WinCardio antes de continuar.
echo ============================================================
echo.
set "FNAME=inspecao-wincardio-v6.txt"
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
> "%OUTFILE%" echo Inspecao WinCardio V6 - SOMENTE LEITURA, nenhum byte enviado ao aparelho
>> "%OUTFILE%" echo Data/Hora: %DATE% %TIME%
>> "%OUTFILE%" echo Arquivo: %OUTFILE%
>> "%OUTFILE%" echo.
echo [1/5] Coletando dispositivo VID_14E6 PID_0004 e propriedades...
>> "%OUTFILE%" echo ===== 1. Dispositivo VID_14E6 PID_0004 e propriedades =====
powershell -NoProfile -ExecutionPolicy Bypass -Command "$out=@(); try{$devs=@(); try{$devs=@(Get-PnpDevice -ErrorAction Stop | Where-Object{$_.InstanceId -match 'VID_14E6' -and $_.InstanceId -match 'PID_0004'})}catch{$m='Get-PnpDevice ERRO: '+$_.Exception.Message; $out+=$m; Write-Host $m}; if($devs.Count -eq 0){$out+='Nenhum dispositivo VID_14E6 PID_0004 encontrado (conecte o v6 e rode de novo).'}; foreach($d in $devs){$id=$d.InstanceId -replace '^(.*\\)[^\\]+$','$1*'; $out+=('--- Dispositivo: '+$id); $out+=('FriendlyName: '+$d.FriendlyName); $out+=('Class: '+$d.Class+'  Status: '+$d.Status+'  Problem: '+$d.Problem); try{$props=Get-PnpDeviceProperty -InstanceId $d.InstanceId -ErrorAction Stop; foreach($p in $props){if($p.KeyName -match 'Service|Driver|Interface|GUID|Manufacturer|Location|HardwareIds|CompatibleIds|BusReported|Parent|Children|ContainerId|ClassGuid|Enumerator|PDO|DevNode|Install|FirstInstall|LastArrival|Removal'){$v=''+$p.Data; $v=$v -replace [regex]::Escape($env:USERNAME),'USUARIO'; $out+=($p.KeyName+' = '+$v)}}}catch{$m='Propriedades ERRO: '+$_.Exception.Message; $out+=$m; Write-Host $m}}}catch{$m='Secao 1 ERRO: '+$_.Exception.Message; $out+=$m; Write-Host $m}; try{$out | Out-File -FilePath $env:OUTFILE -Append -Encoding utf8 -ErrorAction Stop}catch{Write-Host ('ERRO ao gravar secao 1: '+$_.Exception.Message)}"
echo [1/5] ok.
>> "%OUTFILE%" echo.
echo [2/5] Coletando registro, GUID de interface e caminho...
>> "%OUTFILE%" echo ===== 2. Registro: instancia, servico, GUID de interface e caminho do dispositivo =====
powershell -NoProfile -ExecutionPolicy Bypass -Command "$out=@(); try{$base='HKLM:\SYSTEM\CurrentControlSet\Enum\USB\VID_14E6&PID_0004'; if(Test-Path $base){Get-ChildItem $base -ErrorAction SilentlyContinue | ForEach-Object{$out+=('--- Instancia registro: '+$_.PSChildName.Substring(0,[Math]::Min(4,$_.PSChildName.Length))+'*'); $v=Get-ItemProperty $_.PSPath -ErrorAction SilentlyContinue; foreach($n in 'DeviceDesc','Service','Driver','Mfg','LocationInformation','HardwareID','CompatibleIDs','ClassGUID','DeviceInterfaceGUIDs','ContainerID','Capabilities','ConfigFlags'){$val=$v.$n; if($null -ne $val){$out+=($n+' = '+($val -join ' | '))}}; $dp=Join-Path $_.PSPath 'Device Parameters'; if(Test-Path $dp){$dv=Get-ItemProperty $dp -ErrorAction SilentlyContinue; $dv.PSObject.Properties | Where-Object{$_.Name -notmatch '^PS'} | ForEach-Object{$out+=('Device Parameters\'+$_.Name+' = '+($_.Value -join ' | '))}}}}else{$out+='Registro Enum USB VID_14E6 PID_0004 nao existe.'}; $dc='HKLM:\SYSTEM\CurrentControlSet\Control\DeviceClasses'; Get-ChildItem $dc -ErrorAction SilentlyContinue | ForEach-Object{$guid=$_.PSChildName; Get-ChildItem $_.PSPath -ErrorAction SilentlyContinue | Where-Object{$_.PSChildName -match 'VID_14E6' -and $_.PSChildName -match 'PID_0004'} | ForEach-Object{$link=$_.PSChildName -replace '#[^#]+#','#[serial]#'; $out+=('Interface GUID '+$guid+'  caminho: '+$link); $cp=Join-Path $_.PSPath 'Control'; if(Test-Path $cp){$out+='  (interface ativa no registro)'}}}}catch{$m='Secao 2 ERRO: '+$_.Exception.Message; $out+=$m; Write-Host $m}; try{$out | Out-File -FilePath $env:OUTFILE -Append -Encoding utf8 -ErrorAction Stop}catch{Write-Host ('ERRO ao gravar secao 2: '+$_.Exception.Message)}"
echo [2/5] ok.
>> "%OUTFILE%" echo.
echo [3/5] Coletando pacotes de driver e INF...
>> "%OUTFILE%" echo ===== 3. Pacotes de driver e INF (Micromed/USBXpress/WinUSB) =====
powershell -NoProfile -ExecutionPolicy Bypass -Command "$out=@(); try{try{$txt=& pnputil.exe /enum-drivers 2>&1 | Out-String; $blocks=$txt -split '(\r?\n){2,}'; $hits=@($blocks | Where-Object{$_ -match 'Micromed|Silicon|USBXpress|WinUSB|14E6'}); if($hits.Count -eq 0){$out+='pnputil: nenhum pacote Micromed/Silicon/USBXpress/WinUSB.'}; foreach($h in $hits){$out+='--- pacote ---'; $out+=$h.Trim()}}catch{$m='pnputil ERRO: '+$_.Exception.Message; $out+=$m; Write-Host $m}; $repo='C:\Windows\System32\DriverStore\FileRepository'; try{$infs=Get-ChildItem $repo -Recurse -Filter '*.inf' -ErrorAction SilentlyContinue | Where-Object{$_.Name -match 'micromed|siusbxp|silab|winusb'}; foreach($f in $infs){$out+=('--- INF: '+$f.FullName); Get-Content $f.FullName -ErrorAction SilentlyContinue | Where-Object{$_ -match '14E6|0004|DeviceInterfaceGUID|GUID|AddService|ServiceBinary|DriverVer|Provider|WinUSB|USBXpress'} | Select-Object -First 40 | ForEach-Object{$out+=$_.Trim()}}}catch{$m='DriverStore ERRO: '+$_.Exception.Message; $out+=$m; Write-Host $m}}catch{$m='Secao 3 ERRO: '+$_.Exception.Message; $out+=$m; Write-Host $m}; try{$out | Out-File -FilePath $env:OUTFILE -Append -Encoding utf8 -ErrorAction Stop}catch{Write-Host ('ERRO ao gravar secao 3: '+$_.Exception.Message)}"
echo [3/5] ok.
>> "%OUTFILE%" echo.
echo [4/5] Procurando SIUSBXP.DLL e WinCardio.exe...
>> "%OUTFILE%" echo ===== 4. SIUSBXP.DLL e WinCardio.exe encontrados =====
powershell -NoProfile -ExecutionPolicy Bypass -Command "$out=@(); try{$cands=@('C:\Windows\System32\SIUSBXP.DLL','C:\Windows\SysWOW64\SIUSBXP.DLL','C:\Windows\System32\SiUSBXp.dll','C:\Windows\SysWOW64\SiUSBXp.dll'); $roots=@('C:\Program Files','C:\Program Files (x86)','C:\Micromed'); foreach($r in $roots){if(Test-Path $r){Get-ChildItem $r -Recurse -Filter 'SIUSBXP.DLL' -ErrorAction SilentlyContinue | ForEach-Object{$cands+=$_.FullName}; Get-ChildItem $r -Recurse -Filter 'WinCardio.exe' -ErrorAction SilentlyContinue | ForEach-Object{$vi=$_.VersionInfo; $out+=('WinCardio.exe: '+($_.FullName -replace [regex]::Escape($env:USERNAME),'USUARIO')+'  versao '+$vi.FileVersion+'  tamanho '+$_.Length)}}}; $cands=@($cands | Select-Object -Unique); $found=0; foreach($c in $cands){if(Test-Path $c){$found++; try{$f=Get-Item $c -ErrorAction Stop; $vi=$f.VersionInfo; $h=(Get-FileHash $c -Algorithm SHA256 -ErrorAction Stop).Hash; $out+=('SIUSBXP.DLL: '+$c+'  versao '+$vi.FileVersion+'  produto '+$vi.ProductVersion+'  empresa '+$vi.CompanyName+'  tamanho '+$f.Length+'  SHA256 '+$h)}catch{$m='SIUSBXP.DLL ERRO em '+$c+': '+$_.Exception.Message; $out+=$m; Write-Host $m}}}; if($found -eq 0){$out+='SIUSBXP.DLL nao encontrada nos caminhos procurados.'}}catch{$m='Secao 4 ERRO: '+$_.Exception.Message; $out+=$m; Write-Host $m}; try{$out | Out-File -FilePath $env:OUTFILE -Append -Encoding utf8 -ErrorAction Stop}catch{Write-Host ('ERRO ao gravar secao 4: '+$_.Exception.Message)}"
echo [4/5] ok.
>> "%OUTFILE%" echo.
echo [5/5] Coletando programas instalados, INI e processo...
>> "%OUTFILE%" echo ===== 5. Programas instalados, Wincardio.ini e processo =====
powershell -NoProfile -ExecutionPolicy Bypass -Command "$out=@(); try{$keys=@('HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*','HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*'); foreach($k in $keys){Get-ItemProperty $k -ErrorAction SilentlyContinue | Where-Object{$_.DisplayName -match 'WinCardio|Micromed|USBXpress|Silicon'} | ForEach-Object{$out+=('Instalado: '+$_.DisplayName+'  versao '+$_.DisplayVersion+'  pasta '+$_.InstallLocation)}}; $inis=@('C:\Micromed\Wincardio\Wincardio.ini','C:\Program Files\Micromed\Wincardio\Wincardio.ini','C:\Program Files (x86)\Micromed\Wincardio\Wincardio.ini'); foreach($i in $inis){if(Test-Path $i){$out+=('--- '+$i); Get-Content $i -ErrorAction SilentlyContinue | Where-Object{$_ -match '^\[|Versao|Eletro|Porta|Filtro|Timer|Registro|Velocidade'} | ForEach-Object{$out+=$_}}}; $proc=Get-Process -Name 'WinCardio*' -ErrorAction SilentlyContinue; if($proc){$out+='WinCardio esta ABERTO agora (feche antes dos testes de comunicacao).'}else{$out+='WinCardio fechado.'}}catch{$m='Secao 5 ERRO: '+$_.Exception.Message; $out+=$m; Write-Host $m}; try{$out | Out-File -FilePath $env:OUTFILE -Append -Encoding utf8 -ErrorAction Stop}catch{Write-Host ('ERRO ao gravar secao 5: '+$_.Exception.Message)}"
echo [5/5] ok.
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
set "TESTFILE=%DIRTRY%\inspecao-v6-teste-%RANDOM%%RANDOM%.tmp"
> "%TESTFILE%" echo teste 2>nul
if not exist "%TESTFILE%" (
echo Sem permissao para gravar em: %DIRTRY%
goto :eof
)
del "%TESTFILE%" >nul 2>nul
set "OUTFILE=%DIRTRY%\%FNAME%"
goto :eof
