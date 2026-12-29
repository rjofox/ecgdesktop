<# : batch
@echo off
title Diagnostico WinCardio e Dynamis ECG
echo Coletando informacoes dos programas e aparelhos de ECG...
echo Nenhum dado de paciente e coletado. Nada e enviado para a internet.
echo Deixe os aparelhos ligados e conectados como no uso normal.
powershell -NoProfile -ExecutionPolicy Bypass -Command "$t=Get-Content -LiteralPath '%~f0' -Raw; $m='# POWER'+'SHELL #'; iex $t.Substring($t.IndexOf($m)+$m.Length)"
pause
exit /b
# POWERSHELL # #>

$ErrorActionPreference = 'SilentlyContinue'
$saida = Join-Path ([Environment]::GetFolderPath('Desktop')) 'diagnostico-wincardio-dynamis.txt'
$linhas = New-Object System.Collections.Generic.List[string]
function Add-Linha($texto) { $script:linhas.Add([string]$texto) }
function Mascara($texto) {
  if (-not $texto) { return '' }
  $t = [string]$texto
  if ($env:USERNAME) { $t = $t -replace [regex]::Escape($env:USERNAME), '<usuario>' }
  if ($env:COMPUTERNAME) { $t = $t -replace [regex]::Escape($env:COMPUTERNAME), '<computador>' }
  return $t
}
function Mascara-Id($id) {
  if (-not $id) { return '' }
  if ($id -match '(VID_[0-9A-Fa-f]{4}&PID_[0-9A-Fa-f]{4})') { return $Matches[1] }
  if ($id -match '^(USB|FTDIBUS|BTHENUM|ACPI|PCI)\\([^\\]+)') { return "$($Matches[1])\$($Matches[2])" }
  return ($id -split '\\')[0]
}

Add-Linha 'DIAGNOSTICO WINCARDIO + DYNAMIS ECG - captura assistida/direta'
Add-Linha ("Data: " + (Get-Date -Format 'dd/MM/yyyy HH:mm'))
Add-Linha 'Sem dados de paciente. Sem nome do computador/usuario. Sem numero de serie.'
Add-Linha ''

Add-Linha '=== PORTAS COM (serial) ==='
$portas = Get-CimInstance Win32_SerialPort
if ($portas) {
  foreach ($p in $portas) {
    Add-Linha ("- {0} | {1} | status: {2} | ID: {3}" -f $p.DeviceID, $p.Name, $p.Status, (Mascara-Id $p.PNPDeviceID))
  }
} else { Add-Linha '- Nenhuma porta COM encontrada pelo Windows.' }
Add-Linha ''

Add-Linha '=== DISPOSITIVOS RELACIONADOS (ECG / Micromed / Cardios / serial USB) ==='
$padrao = 'micromed|wincardio|cardios|dynamis|ecg|cardio|serial|usb.*com|com\d|ftdi|prolific|silicon labs|ch340|ch341|cp210'
$disp = Get-CimInstance Win32_PnPEntity | Where-Object { ($_.Name -match $padrao) -or ($_.PNPClass -eq 'Ports') }
if ($disp) {
  foreach ($d in ($disp | Sort-Object Name)) {
    Add-Linha ("- {0} | classe: {1} | status: {2} | ID: {3}" -f $d.Name, $d.PNPClass, $d.Status, (Mascara-Id $d.DeviceID))
    $drv = Get-CimInstance Win32_PnPSignedDriver | Where-Object { $_.DeviceID -eq $d.DeviceID } | Select-Object -First 1
    if ($drv) { Add-Linha ("    driver: {0} | versao: {1} | fabricante: {2}" -f $drv.DriverName, $drv.DriverVersion, $drv.Manufacturer) }
  }
} else { Add-Linha '- Nenhum dispositivo relacionado encontrado. Os aparelhos estavam ligados e conectados?' }
Add-Linha ''

Add-Linha '=== PROGRAMAS INSTALADOS (registro do Windows) ==='
$chaves = @(
  'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*',
  'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*',
  'HKCU:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*'
)
$progs = Get-ItemProperty $chaves | Where-Object { $_.DisplayName -match 'micromed|wincardio|cardios|dynamis' }
if ($progs) {
  foreach ($p in $progs) {
    Add-Linha ("- {0} | versao: {1} | editor: {2} | pasta: {3}" -f $p.DisplayName, $p.DisplayVersion, $p.Publisher, (Mascara $p.InstallLocation))
  }
} else { Add-Linha '- Nenhum programa WinCardio/Dynamis no registro de instalados.' }
Add-Linha ''

Add-Linha '=== PASTAS DOS PROGRAMAS (so nomes de .exe e .dll) ==='
$raizes = @(
  'C:\Program Files\Micromed', 'C:\Program Files (x86)\Micromed',
  'C:\Micromed', 'C:\WinCardio', 'C:\Program Files\WinCardio', 'C:\Program Files (x86)\WinCardio',
  'C:\Program Files\Cardios', 'C:\Program Files (x86)\Cardios',
  'C:\Cardios', 'C:\Dynamis', 'C:\Program Files\Dynamis', 'C:\Program Files (x86)\Dynamis',
  'C:\Users\Public\Micromed', 'C:\Users\Public\Cardios'
)
foreach ($p in $progs) { if ($p.InstallLocation) { $raizes += $p.InstallLocation } }
$achou = $false
foreach ($raiz in ($raizes | Select-Object -Unique)) {
  if ($raiz -and (Test-Path -LiteralPath $raiz)) {
    $achou = $true
    Add-Linha ("Pasta: " + (Mascara $raiz))
    Get-ChildItem -LiteralPath $raiz -Recurse -File -Include *.exe, *.dll -ErrorAction SilentlyContinue |
      Select-Object -First 160 | ForEach-Object {
        Add-Linha ("- {0} | {1} KB | versao: {2}" -f (Mascara $_.FullName.Substring($raiz.Length).TrimStart('\')), [math]::Round($_.Length/1KB), $_.VersionInfo.FileVersion)
      }
  }
}
if (-not $achou) { Add-Linha '- Nenhuma pasta padrao do WinCardio/Dynamis encontrada neste computador.' }
Add-Linha ''

Add-Linha '=== PROCESSOS E SERVICOS RELACIONADOS (so nomes) ==='
$proc = Get-Process | Where-Object { $_.ProcessName -match 'micromed|wincardio|cardios|dynamis|ecg' }
if ($proc) { foreach ($p in $proc) { Add-Linha ("- processo: " + $p.ProcessName) } }
else { Add-Linha '- Nenhum processo relacionado aberto agora.' }
$serv = Get-CimInstance Win32_Service | Where-Object { ($_.Name -match 'micromed|wincardio|cardios|dynamis|ecg') -or ($_.DisplayName -match 'micromed|wincardio|cardios|dynamis') }
if ($serv) { foreach ($s in $serv) { Add-Linha ("- servico: {0} | {1} | estado: {2}" -f $s.Name, $s.DisplayName, $s.State) } }
else { Add-Linha '- Nenhum servico relacionado.' }
Add-Linha ''
Add-Linha '=== FIM ==='
Add-Linha 'Confira o conteudo e envie este arquivo txt no chat. Ele nao contem exame nem dado de paciente.'

$linhas | Set-Content -LiteralPath $saida -Encoding UTF8
Write-Host ''
Write-Host ("Pronto! Relatorio salvo na Area de Trabalho: " + $saida)
Write-Host 'Confira o conteudo e envie o arquivo txt no chat.'
Start-Process notepad.exe -ArgumentList ('"' + $saida + '"')
