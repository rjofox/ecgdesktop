@echo off
title Teste de identificacao Dynamis COM9
echo Enviando comando de identificacao para o Dynamis na COM9...
echo Programa do Dynamis precisa estar FECHADO, sem eletrodos em paciente.
powershell -NoProfile -ExecutionPolicy Bypass -Command "$s=Join-Path ([Environment]::GetFolderPath('Desktop')) ('teste-identificacao-dynamis-'+(Get-Date -Format 'yyyyMMdd-HHmmss')+'.txt'); $l=@('TESTE IDENTIFICACAO DYNAMIS COM9 460800',('Data: '+(Get-Date -Format 'dd/MM/yyyy HH:mm:ss'))); $p=New-Object System.IO.Ports.SerialPort('COM9',460800,'None',8,'One'); $p.ReadTimeout=300; try{$p.Open()}catch{$l+=('ERRO ao abrir COM9: '+$_.Exception.Message); $l|Out-File $s -Encoding utf8; Write-Host 'Nao abriu a COM9 (Dynamis conectado e programa dele fechado?)'; exit}; $p.DiscardInBuffer(); $cmd=[byte[]](1,2,163,0,0); for($t=1;$t-le 3;$t++){$p.Write($cmd,0,5); $l+=('Tentativa '+$t+': enviado 01 02 A3 00 00'); $r=New-Object System.Collections.Generic.List[byte]; $fim=(Get-Date).AddSeconds(2); while((Get-Date)-lt $fim){try{$b=$p.ReadByte(); if($b-ge 0){$r.Add([byte]$b)}}catch{}}; if($r.Count-gt 0){$l+=('Resposta ('+$r.Count+' bytes): '+(($r|ForEach-Object{$_.ToString('X2')})-join ' ')); break}else{$l+='Sem resposta nesta tentativa.'}}; $p.Close(); $l+='=== FIM ==='; $l|Out-File $s -Encoding utf8; Write-Host ''; Write-Host ('Pronto: '+$s)"
echo.
echo Se apareceu erro acima, tira print e manda no chat.
pause
