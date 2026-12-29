<# : batch
@echo off
title Varredura rapida do aparelho ECG
echo Coletando portas COM e dispositivos USB do aparelho conectado...
echo Nenhum dado de paciente e coletado. Nada e enviado para a internet.
echo Deixe conectado SO o aparelho desta varredura, ligado como no uso normal.
powershell -NoProfile -ExecutionPolicy Bypass -Command "$t=Get-Content -LiteralPath '%~f0' -Raw; $m='# POWER'+'SHELL #'; iex $t.Substring($t.IndexOf($m)+$m.Length)"
pause
exit /b
# POWERSHELL # #>

$ErrorActionPreference = 'SilentlyContinue'
$saida = Join-Path ([Environment]::GetFolderPath('Desktop')) ('varredura-aparelho-' + (Get-Date -Format 'yyyyMMdd-HHmmss') + '.txt')
$linhas = New-Object System.Collections.Generic.List[string]
function Add-Linha($texto) { $script:linhas.Add([string]$texto) }
function Mascara-Id($id) {
  if (-not $id) { return '' }
  if ($id -match '(VID_[0-9A-Fa-f]{4}&PID_[0-9A-Fa-f]{4})') { return $Matches[1] }
  if ($id -match '^(USB|FTDIBUS|BTHENUM|ACPI|PCI|HID)\\([^\\]+)') { return "$($Matches[1])\$($Matches[2])" }
  return ($id -split '\\')[0]
}

Add-Linha 'VARREDURA RAPIDA ECG - um aparelho por vez'
Add-Linha ("Data: " + (Get-Date -Format 'dd/MM/yyyy HH:mm:ss'))
Add-Linha 'Sem dados de paciente, sem nome de usuario/computador, sem numero de serie.'
$os = Get-CimInstance Win32_OperatingSystem
Add-Linha ("Windows: {0} | versao {1} | 64 bits: {2}" -f $os.Caption, $os.Version, [Environment]::Is64BitOperatingSystem)
Add-Linha ''

Add-Linha '=== PORTAS COM (serial) ==='
$portas = Get-CimInstance Win32_SerialPort
if ($portas) {
  foreach ($p in $portas) {
    Add-Linha ("- {0} | {1} | status: {2} | ID: {3}" -f $p.DeviceID, $p.Name, $p.Status, (Mascara-Id $p.PNPDeviceID))
  }
} else { Add-Linha '- Nenhuma porta COM encontrada pelo Windows.' }
Add-Linha ''

Add-Linha '=== DISPOSITIVOS (ECG / Micromed / Cardios / serial / USB / HID / Ports) ==='
$padrao = 'micromed|wincardio|cardios|dynamis|ecg|cardio|serial|ftdi|prolific|silicon labs|ch340|ch341|cp210'
$disp = Get-CimInstance Win32_PnPEntity | Where-Object {
  ($_.Name -match $padrao) -or ($_.PNPClass -in @('Ports','HIDClass')) -or
  (($_.PNPClass -eq 'USB') -and ($_.Name -match 'cardio|ecg|dynamis|micromed|serial|com'))
}
if ($disp) {
  foreach ($d in ($disp | Sort-Object Name)) {
    Add-Linha ("- {0} | classe: {1} | status: {2} | ID: {3}" -f $d.Name, $d.PNPClass, $d.Status, (Mascara-Id $d.DeviceID))
    if ($d.Service) { Add-Linha ("    servico/driver: {0}" -f $d.Service) }
  }
} else { Add-Linha '- Nenhum dispositivo relacionado. O aparelho estava ligado e conectado?' }
Add-Linha ''

Add-Linha '=== PROGRAMAS INSTALADOS (Micromed / Cardios) ==='
$chaves = @(
  'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*',
  'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*',
  'HKCU:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*'
)
$progs = Get-ItemProperty $chaves | Where-Object { $_.DisplayName -match 'micromed|wincardio|cardios|dynamis' }
if ($progs) {
  foreach ($p in $progs) {
    Add-Linha ("- {0} | versao: {1} | editor: {2}" -f $p.DisplayName, $p.DisplayVersion, $p.Publisher)
  }
} else { Add-Linha '- Nenhum WinCardio/Dynamis no registro de instalados.' }
Add-Linha ''
Add-Linha '=== FIM ==='

$linhas | Out-File -LiteralPath $saida -Encoding UTF8
Write-Host ''
Write-Host ("Pronto. Arquivo salvo na Area de Trabalho: " + (Split-Path $saida -Leaf))
Write-Host 'Envie esse txt no chat do ECG.'
