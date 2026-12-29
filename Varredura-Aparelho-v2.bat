@echo off
title Varredura do aparelho ECG v2
echo Coletando portas COM e dispositivos USB...
echo Deixe conectado SO o aparelho desta varredura.
powershell -NoProfile -ExecutionPolicy Bypass -Command "$s=Join-Path ([Environment]::GetFolderPath('Desktop')) ('varredura-aparelho-'+(Get-Date -Format 'yyyyMMdd-HHmmss')+'.txt'); $l=@('VARREDURA ECG v2',('Data: '+(Get-Date -Format 'dd/MM/yyyy HH:mm:ss')),'','=== PORTAS COM ==='); $l+= [System.IO.Ports.SerialPort]::GetPortNames(); $l+=''; $l+='=== DISPOSITIVOS ==='; $d=Get-CimInstance Win32_PnPEntity | Where-Object { $_.PNPClass -in @('Ports','USB','HIDClass') -or $_.Name -match 'micromed|cardios|dynamis|ecg|serial|ftdi' } | Sort-Object Name; foreach($x in $d){ $id=$x.DeviceID; if($id -match '(VID_[0-9A-Fa-f]{4}.PID_[0-9A-Fa-f]{4})'){$id=$Matches[1]}; $l+= ('- '+$x.Name+' | classe: '+$x.PNPClass+' | status: '+$x.Status+' | ID: '+$id+' | driver: '+$x.Service) }; $l+=''; $l+='=== FIM ==='; $l | Out-File -LiteralPath $s -Encoding utf8; Write-Host ''; Write-Host ('Pronto: '+$s)"
echo.
echo Se apareceu algum erro acima, tira print e manda no chat.
pause
