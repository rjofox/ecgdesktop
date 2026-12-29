<# : batch
@echo off
title Inspecionar 2 Dynamis - registro e logs
echo Le o registro da Cardio Sistemas e procura linhas de Baud/Porta nos logs.
echo Sem exame, sem paciente. Senhas sao ocultadas.
powershell -NoProfile -ExecutionPolicy Bypass -Command "$t=Get-Content -LiteralPath '%~f0' -Raw; $m='# POWER'+'SHELL #'; iex $t.Substring($t.IndexOf($m)+$m.Length)"
pause
exit /b
# POWERSHELL # #>

$ErrorActionPreference = 'SilentlyContinue'
$saida = Join-Path ([Environment]::GetFolderPath('Desktop')) ('inspecao2-dynamis-' + (Get-Date -Format 'yyyyMMdd-HHmmss') + '.txt')
$linhas = New-Object System.Collections.Generic.List[string]
function Add-Linha($texto) { $script:linhas.Add([string]$texto); Write-Host $texto }
function Mascara($texto) {
  if (-not $texto) { return '' }
  $t = [string]$texto
  if ($env:USERNAME) { $t = $t -replace [regex]::Escape($env:USERNAME), '<usuario>' }
  if ($env:COMPUTERNAME) { $t = $t -replace [regex]::Escape($env:COMPUTERNAME), '<computador>' }
  $t = $t -replace '(?i)(password|senha|pwd)\s*[=:]\s*[^;\s]+', '$1=<oculto>'
  return $t
}

Add-Linha 'INSPECAO 2 DYNAMIS - registro Cardio Sistemas e logs de hardware'
Add-Linha ("Data: " + (Get-Date -Format 'dd/MM/yyyy HH:mm:ss'))
Add-Linha ''

Add-Linha '=== REGISTRO Cardio Sistemas ==='
foreach ($chave in @('HKCU:\Software\Cardio Sistemas','HKLM:\SOFTWARE\Cardio Sistemas','HKLM:\SOFTWARE\WOW6432Node\Cardio Sistemas','HKCU:\Software\Cardios','HKLM:\SOFTWARE\WOW6432Node\Cardios')) {
  if (Test-Path $chave) {
    Add-Linha ("Chave: " + $chave)
    $itens = @((Get-Item -Path $chave)) + @(Get-ChildItem -Path $chave -Recurse)
    foreach ($item in $itens) {
      Add-Linha ("  " + $item.Name)
      $props = Get-ItemProperty -Path $item.PSPath
      foreach ($p in $props.PSObject.Properties) {
        if ($p.Name -notmatch '^PS') { Add-Linha ("    {0} = {1}" -f $p.Name, (Mascara $p.Value)) }
      }
    }
  }
}
Add-Linha ''

Add-Linha '=== LOGS HW_Cardios e linhas Baud/Porta ==='
$bases = @($env:ProgramData, $env:APPDATA, $env:LOCALAPPDATA, $env:PUBLIC, 'C:\Program Files (x86)\Dynamis')
$logs = @()
foreach ($base in $bases) {
  if (-not $base -or -not (Test-Path -LiteralPath $base)) { continue }
  $logs += Get-ChildItem -LiteralPath $base -Recurse -File -Filter 'HW_Cardios_*' -ErrorAction SilentlyContinue
  $logs += Get-ChildItem -LiteralPath (Join-Path $base 'Cardios') -Recurse -File -Include *.log,*.txt -ErrorAction SilentlyContinue
}
$logs = $logs | Sort-Object FullName -Unique | Select-Object -First 40
if ($logs) {
  foreach ($log in $logs) {
    Add-Linha ("Arquivo: {0} | {1} KB | modificado: {2}" -f (Mascara $log.FullName), [math]::Round($log.Length/1KB), $log.LastWriteTime.ToString('dd/MM/yyyy HH:mm'))
    $trechos = Select-String -LiteralPath $log.FullName -Pattern 'Baud|Port=|Porta|LigaPIC|LocateAndTest|Hardware|COM\d|FTDI|Amostragem|TipoCom' -ErrorAction SilentlyContinue |
      Select-Object -Last 60
    foreach ($t in $trechos) { Add-Linha ("  " + (Mascara $t.Line.Trim())) }
  }
} else { Add-Linha '- Nenhum log HW_Cardios encontrado.' }
Add-Linha ''
Add-Linha '=== FIM ==='
$linhas | Out-File -LiteralPath $saida -Encoding UTF8
Write-Host ''
Write-Host ("Pronto. Arquivo salvo na Area de Trabalho: " + (Split-Path $saida -Leaf))
Write-Host 'Envie esse txt no chat do ECG.'
