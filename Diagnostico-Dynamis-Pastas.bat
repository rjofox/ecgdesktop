<# : batch
@echo off
title Diagnostico Dynamis - pastas e formatos
echo Procurando onde o Dynamis guarda os exames e em que formatos...
echo Nenhum nome de arquivo ou dado de paciente e coletado.
echo Nada e enviado para a internet.
powershell -NoProfile -ExecutionPolicy Bypass -Command "$t=Get-Content -LiteralPath '%~f0' -Raw; $m='# POWER'+'SHELL #'; iex $t.Substring($t.IndexOf($m)+$m.Length)"
pause
exit /b
# POWERSHELL # #>

$ErrorActionPreference = 'SilentlyContinue'
$saida = Join-Path ([Environment]::GetFolderPath('Desktop')) 'diagnostico-dynamis-pastas.txt'
$linhas = New-Object System.Collections.Generic.List[string]
function Add-Linha($texto) { $script:linhas.Add([string]$texto) }
function Mascara($texto) {
  if (-not $texto) { return '' }
  $t = [string]$texto
  if ($env:USERNAME) { $t = $t -replace [regex]::Escape($env:USERNAME), '<usuario>' }
  if ($env:COMPUTERNAME) { $t = $t -replace [regex]::Escape($env:COMPUTERNAME), '<computador>' }
  return $t
}

Add-Linha 'DIAGNOSTICO DYNAMIS ECG - pastas, formatos e aparelho'
Add-Linha ("Data: " + (Get-Date -Format 'dd/MM/yyyy HH:mm'))
Add-Linha 'Sem nomes de arquivo, sem dados de paciente, sem numero de serie.'
Add-Linha ''

Add-Linha '=== PROGRAMA INSTALADO ==='
$chaves = @(
  'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*',
  'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*',
  'HKCU:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*'
)
$progs = Get-ItemProperty $chaves | Where-Object { $_.DisplayName -match 'cardios|dynamis' }
if ($progs) {
  foreach ($p in $progs) {
    Add-Linha ("- {0} | versao: {1} | editor: {2} | pasta: {3}" -f $p.DisplayName, $p.DisplayVersion, $p.Publisher, (Mascara $p.InstallLocation))
  }
} else { Add-Linha '- Nenhum Dynamis/Cardios no registro de instalados.' }
Add-Linha ''

Add-Linha '=== APARELHO / USB / PORTAS COM ==='
$portas = Get-CimInstance Win32_SerialPort
if ($portas) {
  foreach ($p in $portas) {
    $id = $p.PNPDeviceID
    if ($id -match '(VID_[0-9A-Fa-f]{4}&PID_[0-9A-Fa-f]{4})') { $id = $Matches[1] }
    Add-Linha ("- COM: {0} | {1} | {2}" -f $p.DeviceID, $p.Name, $id)
  }
} else { Add-Linha '- Nenhuma porta COM.' }
$disp = Get-CimInstance Win32_PnPEntity | Where-Object { $_.Name -match 'cardios|dynamis|ecg|cardio' }
if ($disp) {
  foreach ($d in $disp) {
    $id = $d.DeviceID
    if ($id -match '(VID_[0-9A-Fa-f]{4}&PID_[0-9A-Fa-f]{4})') { $id = $Matches[1] }
    else { $id = ($id -split '\\')[0] }
    Add-Linha ("- aparelho: {0} | classe: {1} | status: {2} | ID: {3}" -f $d.Name, $d.PNPClass, $d.Status, $id)
    $drv = Get-CimInstance Win32_PnPSignedDriver | Where-Object { $_.DeviceID -eq $d.DeviceID } | Select-Object -First 1
    if ($drv) { Add-Linha ("    driver: {0} | versao: {1} | fabricante: {2}" -f $drv.DriverName, $drv.DriverVersion, $drv.Manufacturer) }
  }
} else { Add-Linha '- Nenhum aparelho Cardios/Dynamis encontrado. Estava ligado e conectado no USB?' }
Add-Linha ''

Add-Linha '=== PASTAS DO DYNAMIS/CARDIOS (so extensoes, quantidades e tamanhos) ==='
$raizes = New-Object System.Collections.Generic.List[string]
foreach ($base in @($env:ProgramFiles, ${env:ProgramFiles(x86)}, $env:ProgramData, $env:PUBLIC, $env:LOCALAPPDATA, $env:APPDATA, 'C:\')) {
  if (-not $base) { continue }
  foreach ($nome in @('Cardios','Dynamis','DynamisECG','Dynamis ECG')) {
    $raizes.Add((Join-Path $base $nome))
  }
}
foreach ($p in $progs) { if ($p.InstallLocation) { $raizes.Add($p.InstallLocation) } }

$achou = $false
foreach ($raiz in ($raizes | Select-Object -Unique)) {
  if (-not (Test-Path -LiteralPath $raiz)) { continue }
  $achou = $true
  Add-Linha ''
  Add-Linha ("Pasta: " + (Mascara $raiz))
  $subs = Get-ChildItem -LiteralPath $raiz -Directory -ErrorAction SilentlyContinue | Select-Object -First 40
  if ($subs) {
    Add-Linha '  subpastas (1o nivel):'
    foreach ($s in $subs) { Add-Linha ("  - " + $s.Name) }
  }
  $arquivos = Get-ChildItem -LiteralPath $raiz -Recurse -File -ErrorAction SilentlyContinue
  if ($arquivos) {
    Add-Linha '  formatos encontrados (extensao | quantidade | tamanho total | arquivo mais novo):'
    $grupos = $arquivos | Group-Object { if ($_.Extension) { $_.Extension.ToLower() } else { '(sem extensao)' } } |
      Sort-Object Count -Descending | Select-Object -First 40
    foreach ($g in $grupos) {
      $totalKB = [math]::Round((($g.Group | Measure-Object Length -Sum).Sum)/1KB)
      $novo = ($g.Group | Sort-Object LastWriteTime -Descending | Select-Object -First 1).LastWriteTime
      Add-Linha ("  - {0} | {1} arquivo(s) | {2} KB | mais novo: {3}" -f $g.Name, $g.Count, $totalKB, $novo.ToString('dd/MM/yyyy HH:mm'))
    }
  } else {
    Add-Linha '  nenhum arquivo nesta pasta.'
  }
}
if (-not $achou) { Add-Linha '- Nenhuma pasta padrao do Dynamis/Cardios encontrada.' }
Add-Linha ''
Add-Linha '=== FIM ==='
Add-Linha 'Confira o conteudo e envie este arquivo txt no chat.'

$linhas | Set-Content -LiteralPath $saida -Encoding UTF8
Write-Host ''
Write-Host ("Pronto! Relatorio salvo na Area de Trabalho: " + $saida)
Write-Host 'Confira o conteudo e envie o arquivo txt no chat.'
Start-Process notepad.exe -ArgumentList ('"' + $saida + '"')
