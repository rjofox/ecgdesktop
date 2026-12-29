<# : batch
@echo off
title Inspecionar configuracao do Dynamis
echo Le o arquivo de configuracao (.ini), o registro do Windows e textos
echo de comunicacao dentro do programa/DLL do Dynamis. Sem exame, sem paciente.
powershell -NoProfile -ExecutionPolicy Bypass -Command "$t=Get-Content -LiteralPath '%~f0' -Raw; $m='# POWER'+'SHELL #'; iex $t.Substring($t.IndexOf($m)+$m.Length)"
pause
exit /b
# POWERSHELL # #>

$ErrorActionPreference = 'SilentlyContinue'
$saida = Join-Path ([Environment]::GetFolderPath('Desktop')) ('inspecao-dynamis-' + (Get-Date -Format 'yyyyMMdd-HHmmss') + '.txt')
$linhas = New-Object System.Collections.Generic.List[string]
function Add-Linha($texto) { $script:linhas.Add([string]$texto); Write-Host $texto }
function Mascara($texto) {
  if (-not $texto) { return '' }
  $t = [string]$texto
  if ($env:USERNAME) { $t = $t -replace [regex]::Escape($env:USERNAME), '<usuario>' }
  if ($env:COMPUTERNAME) { $t = $t -replace [regex]::Escape($env:COMPUTERNAME), '<computador>' }
  $t = $t -replace '(?i)(password|senha|pwd)\s*=\s*[^;\s]+', '$1=<oculto>'
  return $t
}

Add-Linha 'INSPECAO DYNAMIS - configuracao e textos de comunicacao'
Add-Linha ("Data: " + (Get-Date -Format 'dd/MM/yyyy HH:mm:ss'))
Add-Linha ''

Add-Linha '=== ARQUIVO .INI ==='
$ini = 'C:\ProgramData\Cardios\Dynamis\Dynamis_ECG.ini'
if (Test-Path -LiteralPath $ini) {
  foreach ($l in (Get-Content -LiteralPath $ini)) { Add-Linha (Mascara $l) }
} else { Add-Linha '- ini nao encontrado no caminho esperado.' }
Add-Linha ''

Add-Linha '=== REGISTRO (Cardios / Dynamis) ==='
foreach ($chave in @('HKLM:\SOFTWARE\Cardios','HKLM:\SOFTWARE\WOW6432Node\Cardios','HKCU:\SOFTWARE\Cardios','HKLM:\SOFTWARE\Dynamis','HKLM:\SOFTWARE\WOW6432Node\Dynamis','HKCU:\SOFTWARE\Dynamis')) {
  if (Test-Path $chave) {
    Add-Linha ("Chave: " + $chave)
    Get-ChildItem -Path $chave -Recurse | ForEach-Object {
      Add-Linha ("  " + $_.Name)
      $props = Get-ItemProperty -Path $_.PSPath
      foreach ($p in $props.PSObject.Properties) {
        if ($p.Name -notmatch '^PS') { Add-Linha ("    {0} = {1}" -f $p.Name, (Mascara $p.Value)) }
      }
    }
  }
}
Add-Linha ''

Add-Linha '=== TEXTOS DE COMUNICACAO NO EXE/DLL ==='
$padrao = '(?i)(baud|serial|ftdi|com\d{1,2}\b|9600|19200|38400|57600|115200|230400|460800|921600|usb|porta|device|iniciar|start|stop|captur|amostr|sample|ecg|dynamis|cardios)'
foreach ($arq in @('C:\Program Files (x86)\Dynamis\Dynamis_ECG.exe','C:\Program Files (x86)\Dynamis\sk4d.dll')) {
  if (-not (Test-Path -LiteralPath $arq)) { continue }
  Add-Linha ''
  Add-Linha ("Arquivo: " + (Split-Path $arq -Leaf))
  $bytes = [IO.File]::ReadAllBytes($arq)
  $ascii = [Text.Encoding]::ASCII.GetString($bytes)
  $achados = [regex]::Matches($ascii, '[ -~]{5,}') | ForEach-Object { $_.Value } |
    Where-Object { $_ -match $padrao } | Select-Object -Unique -First 250
  foreach ($a in $achados) { Add-Linha ("  [ascii] " + (Mascara $a.Trim())) }
  $uni = [Text.Encoding]::Unicode.GetString($bytes)
  $achadosU = [regex]::Matches($uni, '[ -~]{5,}') | ForEach-Object { $_.Value } |
    Where-Object { $_ -match $padrao } | Select-Object -Unique -First 250
  foreach ($a in $achadosU) { Add-Linha ("  [unicode] " + (Mascara $a.Trim())) }
}
Add-Linha ''
Add-Linha '=== FIM ==='
$linhas | Out-File -LiteralPath $saida -Encoding UTF8
Write-Host ''
Write-Host ("Pronto. Arquivo salvo na Area de Trabalho: " + (Split-Path $saida -Leaf))
Write-Host 'Envie esse txt no chat do ECG.'
