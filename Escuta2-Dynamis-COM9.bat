<# : batch
@echo off
title Escuta 2 Dynamis COM9 + inventario da pasta
echo Parte 1: escuta a COM9 com DTR/RTS ligados, SOMENTE LEITURA, nenhum byte enviado.
echo Parte 2: lista arquivos da pasta do Dynamis (so nomes e tamanhos, sem exame).
echo Feche o programa Dynamis antes. Nao conecte eletrodos em paciente.
powershell -NoProfile -ExecutionPolicy Bypass -Command "$t=Get-Content -LiteralPath '%~f0' -Raw; $m='# POWER'+'SHELL #'; iex $t.Substring($t.IndexOf($m)+$m.Length)"
pause
exit /b
# POWERSHELL # #>

$ErrorActionPreference = 'SilentlyContinue'
$saida = Join-Path ([Environment]::GetFolderPath('Desktop')) ('escuta2-dynamis-com9-' + (Get-Date -Format 'yyyyMMdd-HHmmss') + '.txt')
$linhas = New-Object System.Collections.Generic.List[string]
function Add-Linha($texto) { $script:linhas.Add([string]$texto); Write-Host $texto }
function Mascara($texto) {
  if (-not $texto) { return '' }
  $t = [string]$texto
  if ($env:USERNAME) { $t = $t -replace [regex]::Escape($env:USERNAME), '<usuario>' }
  if ($env:COMPUTERNAME) { $t = $t -replace [regex]::Escape($env:COMPUTERNAME), '<computador>' }
  return $t
}

Add-Linha 'ESCUTA 2 DYNAMIS COM9 - DTR/RTS ligados, somente leitura'
Add-Linha ("Data: " + (Get-Date -Format 'dd/MM/yyyy HH:mm:ss'))
Add-Linha ''

foreach ($baud in @(9600, 57600, 115200, 230400, 460800, 921600)) {
  $sp = New-Object System.IO.Ports.SerialPort('COM9', $baud, 'None', 8, 'One')
  $sp.ReadTimeout = 200
  $sp.DtrEnable = $true
  $sp.RtsEnable = $true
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
    Add-Linha ("baud {0} DTR/RTS: ERRO - {1}" -f $baud, $_.Exception.Message)
    continue
  }
  $hex = ($amostra | ForEach-Object { $_.ToString('X2') }) -join ' '
  Add-Linha ("baud {0} DTR/RTS ligados: {1} bytes em 3 s" -f $baud, $total)
  if ($total -gt 0) { Add-Linha ("  primeiros bytes (hex): " + $hex) }
  Start-Sleep -Milliseconds 300
}
Add-Linha ''

Add-Linha '=== PASTA DO DYNAMIS (nomes e tamanhos, sem exame) ==='
$chaves = @(
  'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*',
  'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall\*',
  'HKCU:\SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\*'
)
$prog = Get-ItemProperty $chaves | Where-Object { $_.DisplayName -match 'dynamis' } | Select-Object -First 1
$raizes = New-Object System.Collections.Generic.List[string]
if ($prog -and $prog.InstallLocation) { $raizes.Add($prog.InstallLocation) }
foreach ($base in @($env:ProgramFiles, ${env:ProgramFiles(x86)}, $env:ProgramData, 'C:\')) {
  if (-not $base) { continue }
  foreach ($nome in @('Cardios','Dynamis','DynamisECG','Dynamis ECG','Cardio Sistemas')) {
    $raizes.Add((Join-Path $base $nome))
  }
}
$achou = $false
foreach ($raiz in ($raizes | Select-Object -Unique)) {
  if (-not (Test-Path -LiteralPath $raiz)) { continue }
  $achou = $true
  Add-Linha ''
  Add-Linha ("Pasta: " + (Mascara $raiz))
  $arquivos = Get-ChildItem -LiteralPath $raiz -Recurse -File -ErrorAction SilentlyContinue |
    Where-Object { $_.Extension -in @('.exe','.dll','.ini','.cfg','.config','.xml','.json','.sys','.inf') } |
    Select-Object -First 200
  foreach ($a in $arquivos) {
    Add-Linha ("  - {0} | {1} KB | versao: {2}" -f (Mascara $a.FullName.Substring($raiz.Length).TrimStart('\')), [math]::Round($a.Length/1KB), $a.VersionInfo.FileVersion)
  }
  $outros = Get-ChildItem -LiteralPath $raiz -Recurse -File -ErrorAction SilentlyContinue |
    Where-Object { $_.Extension -notin @('.exe','.dll','.ini','.cfg','.config','.xml','.json','.sys','.inf') }
  if ($outros) {
    Add-Linha '  outros formatos (extensao | quantidade):'
    foreach ($g in ($outros | Group-Object { if ($_.Extension) { $_.Extension.ToLower() } else { '(sem extensao)' } } | Sort-Object Count -Descending | Select-Object -First 30)) {
      Add-Linha ("  - {0} | {1}" -f $g.Name, $g.Count)
    }
  }
}
if (-not $achou) { Add-Linha '- Pasta do Dynamis nao encontrada nos caminhos padrao.' }
Add-Linha ''
Add-Linha '=== FIM ==='
$linhas | Out-File -LiteralPath $saida -Encoding UTF8
Write-Host ''
Write-Host ("Pronto. Arquivo salvo na Area de Trabalho: " + (Split-Path $saida -Leaf))
Write-Host 'Envie esse txt no chat do ECG.'
