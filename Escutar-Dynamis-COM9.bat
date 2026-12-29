<# : batch
@echo off
title Escutar Dynamis na COM9 (somente leitura)
echo Escutando a COM9 do Dynamis em varias velocidades, SOMENTE LEITURA.
echo Nenhum comando e enviado ao aparelho. Feche o programa Dynamis antes.
echo Nao conecte eletrodos em paciente para este teste.
powershell -NoProfile -ExecutionPolicy Bypass -Command "$t=Get-Content -LiteralPath '%~f0' -Raw; $m='# POWER'+'SHELL #'; iex $t.Substring($t.IndexOf($m)+$m.Length)"
pause
exit /b
# POWERSHELL # #>

$ErrorActionPreference = 'Continue'
$porta = 'COM9'
$saida = Join-Path ([Environment]::GetFolderPath('Desktop')) ('escuta-dynamis-com9-' + (Get-Date -Format 'yyyyMMdd-HHmmss') + '.txt')
$linhas = New-Object System.Collections.Generic.List[string]
function Add-Linha($texto) { $script:linhas.Add([string]$texto); Write-Host $texto }

Add-Linha 'ESCUTA PASSIVA DYNAMIS COM9 - somente leitura, nenhum byte enviado'
Add-Linha ("Data: " + (Get-Date -Format 'dd/MM/yyyy HH:mm:ss'))
Add-Linha ''

foreach ($baud in @(9600, 57600, 115200, 230400, 460800, 921600)) {
  $sp = New-Object System.IO.Ports.SerialPort($porta, $baud, 'None', 8, 'One')
  $sp.ReadTimeout = 200
  $sp.DtrEnable = $false
  $sp.RtsEnable = $false
  $total = 0
  $amostra = New-Object System.Collections.Generic.List[byte]
  try {
    $sp.Open()
    $fim = (Get-Date).AddSeconds(3)
    $buf = New-Object byte[] 8192
    while ((Get-Date) -lt $fim) {
      try {
        $n = $sp.Read($buf, 0, $buf.Length)
        if ($n -gt 0) {
          $total += $n
          for ($i = 0; $i -lt $n -and $amostra.Count -lt 256; $i++) { $amostra.Add($buf[$i]) }
        }
      } catch [System.TimeoutException] { }
    }
    $sp.Close()
  } catch {
    Add-Linha ("baud {0}: ERRO ao abrir/ler - {1}" -f $baud, $_.Exception.Message)
    continue
  }
  $hex = ($amostra | ForEach-Object { $_.ToString('X2') }) -join ' '
  Add-Linha ("baud {0}: {1} bytes em 3 s" -f $baud, $total)
  if ($total -gt 0) { Add-Linha ("  primeiros bytes (hex): " + $hex) }
  Start-Sleep -Milliseconds 300
}

Add-Linha ''
Add-Linha '=== FIM ==='
$linhas | Out-File -LiteralPath $saida -Encoding UTF8
Write-Host ''
Write-Host ("Pronto. Arquivo salvo na Area de Trabalho: " + (Split-Path $saida -Leaf))
Write-Host 'Envie esse txt no chat do ECG.'
