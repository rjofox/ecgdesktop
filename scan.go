package main

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Varredura completa: inventaria aparelhos, portas COM, USB (VID/PID),
// drivers, programas instalados, DLLs e pastas de dados do WinCardio/Dynamis.
// Nao coleta nome de arquivo de exame nem dado de paciente; mascara usuario,
// computador e numero de serie. E o primeiro passo para descobrir se da para
// conectar direto no aparelho, sem o programa original no meio.
const scanScript = `
$ErrorActionPreference = 'SilentlyContinue'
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
  if ($id -match '^(USB|FTDIBUS|BTHENUM|ACPI|PCI|HID)\\([^\\]+)') { return "$($Matches[1])\$($Matches[2])" }
  return ($id -split '\\')[0]
}

Add-Linha 'VARREDURA COMPLETA ECG DESKTOP - WinCardio + Dynamis'
Add-Linha ("Data: " + (Get-Date -Format 'dd/MM/yyyy HH:mm'))
Add-Linha 'Sem nomes de arquivo de exame, sem dados de paciente, sem numero de serie.'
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

Add-Linha '=== DISPOSITIVOS (ECG / Micromed / Cardios / serial / USB / HID) ==='
$padrao = 'micromed|wincardio|cardios|dynamis|ecg|cardio|serial|usb.*com|com\d|ftdi|prolific|silicon labs|ch340|ch341|cp210'
$disp = Get-CimInstance Win32_PnPEntity | Where-Object {
  ($_.Name -match $padrao) -or ($_.PNPClass -eq 'Ports') -or
  (($_.PNPClass -eq 'USB') -and ($_.Name -match 'cardio|ecg|dynamis|micromed'))
}
if ($disp) {
  foreach ($d in ($disp | Sort-Object Name)) {
    Add-Linha ("- {0} | classe: {1} | status: {2} | ID: {3}" -f $d.Name, $d.PNPClass, $d.Status, (Mascara-Id $d.DeviceID))
    $drv = Get-CimInstance Win32_PnPSignedDriver | Where-Object { $_.DeviceID -eq $d.DeviceID } | Select-Object -First 1
    if ($drv) { Add-Linha ("    driver: {0} | versao: {1} | fabricante: {2}" -f $drv.DriverName, $drv.DriverVersion, $drv.Manufacturer) }
  }
} else { Add-Linha '- Nenhum dispositivo relacionado. Os aparelhos estavam ligados e conectados?' }
Add-Linha ''

Add-Linha '=== PROGRAMAS INSTALADOS ==='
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
} else { Add-Linha '- Nenhum WinCardio/Dynamis no registro de instalados.' }
Add-Linha ''

Add-Linha '=== PASTAS DOS PROGRAMAS E DE DADOS ==='
$raizes = New-Object System.Collections.Generic.List[string]
foreach ($base in @($env:ProgramFiles, ${env:ProgramFiles(x86)}, $env:ProgramData, $env:PUBLIC, $env:LOCALAPPDATA, $env:APPDATA, 'C:\')) {
  if (-not $base) { continue }
  foreach ($nome in @('Micromed','WinCardio','Cardios','Dynamis','DynamisECG','Dynamis ECG')) {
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
  $bins = Get-ChildItem -LiteralPath $raiz -Recurse -File -Include *.exe, *.dll -ErrorAction SilentlyContinue | Select-Object -First 160
  if ($bins) {
    Add-Linha '  executaveis e DLLs:'
    foreach ($b in $bins) {
      Add-Linha ("  - {0} | {1} KB | versao: {2}" -f (Mascara $b.FullName.Substring($raiz.Length).TrimStart('\')), [math]::Round($b.Length/1KB), $b.VersionInfo.FileVersion)
    }
  }
  $arquivos = Get-ChildItem -LiteralPath $raiz -Recurse -File -ErrorAction SilentlyContinue |
    Where-Object { $_.Extension -notin @('.exe','.dll') }
  if ($arquivos) {
    Add-Linha '  outros formatos (extensao | quantidade | tamanho total | mais novo):'
    $grupos = $arquivos | Group-Object { if ($_.Extension) { $_.Extension.ToLower() } else { '(sem extensao)' } } |
      Sort-Object Count -Descending | Select-Object -First 40
    foreach ($g in $grupos) {
      $totalKB = [math]::Round((($g.Group | Measure-Object Length -Sum).Sum)/1KB)
      $novo = ($g.Group | Sort-Object LastWriteTime -Descending | Select-Object -First 1).LastWriteTime
      Add-Linha ("  - {0} | {1} arquivo(s) | {2} KB | mais novo: {3}" -f $g.Name, $g.Count, $totalKB, $novo.ToString('dd/MM/yyyy HH:mm'))
    }
  }
}
if (-not $achou) { Add-Linha '- Nenhuma pasta padrao do WinCardio/Dynamis encontrada.' }
Add-Linha ''

Add-Linha '=== PROCESSOS E SERVICOS RELACIONADOS (so nomes) ==='
$proc = Get-Process | Where-Object { $_.ProcessName -match 'micromed|wincardio|cardios|dynamis|ecg' }
if ($proc) { foreach ($p in $proc) { Add-Linha ("- processo: " + $p.ProcessName) } }
else { Add-Linha '- Nenhum processo relacionado aberto agora.' }
$serv = Get-CimInstance Win32_Service | Where-Object { ($_.Name -match 'micromed|wincardio|cardios|dynamis|ecg') -or ($_.DisplayName -match 'micromed|wincardio|cardios|dynamis') }
if ($serv) { foreach ($s in $serv) { Add-Linha ("- servico: {0} | {1} | estado: {2}" -f $s.Name, $s.DisplayName, $s.State) } }
else { Add-Linha '- Nenhum servico relacionado.' }
Add-Linha ''
Add-Linha '=== FIM DA VARREDURA ==='
$linhas -join [Environment]::NewLine
`

func handleScan(w http.ResponseWriter, r *http.Request) {
	if runtime.GOOS != "windows" {
		writeJSON(w, 400, map[string]string{"error": "a varredura completa roda no computador Windows da captura"})
		return
	}
	tmp, err := os.CreateTemp("", "ecgdesktop-varredura-*.ps1")
	if err != nil {
		writeJSON(w, 500, map[string]string{"error": "nao consegui preparar a varredura"})
		return
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(scanScript); err != nil {
		writeJSON(w, 500, map[string]string{"error": "nao consegui preparar a varredura"})
		return
	}
	_ = tmp.Close()

	out, err := exec.Command("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", tmp.Name()).Output()
	if err != nil && len(out) == 0 {
		writeJSON(w, 500, map[string]string{"error": "a varredura falhou: " + err.Error()})
		return
	}
	report := strings.TrimSpace(string(out))
	_ = os.MkdirAll(cfg.OutputFolder, 0755)
	name := "varredura-aparelhos-" + time.Now().Format("20060102-150405") + ".txt"
	path := filepath.Join(cfg.OutputFolder, name)
	if err := os.WriteFile(path, []byte(report+"\r\n"), 0600); err != nil {
		writeJSON(w, 500, map[string]string{"error": "varredura feita, mas nao consegui salvar o relatorio"})
		return
	}
	writeJSON(w, 200, map[string]string{
		"ok":     "Varredura completa salva. Envie este txt no chat para eu analisar o caminho da conexao direta.",
		"path":   path,
		"name":   name,
		"report": report,
	})
}
