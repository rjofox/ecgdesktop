#!/bin/sh
# Instalador unico do ECG Desktop (Linux, usuario comum).
# Instala em ~/.local/share/ecg-desktop, cria atalho no menu e,
# se houver a regra 99-ecg-piloto.rules ao lado, mostra como
# instalar a permissao USB uma vez (pede sudo so para a regra).
set -eu
ORIGEM="$(cd "$(dirname "$0")" && pwd)"
DESTINO="$HOME/.local/share/ecg-desktop"
mkdir -p "$DESTINO" "$HOME/.local/share/applications"
for f in ECGPiloto ECGPiloto-linux LEIAME-LINUX.txt APRESENTACAO.txt icone.png; do
  [ -f "$ORIGEM/$f" ] && cp "$ORIGEM/$f" "$DESTINO/"
done
[ -f "$DESTINO/ECGPiloto" ] && chmod +x "$DESTINO/ECGPiloto"
[ -f "$DESTINO/ECGPiloto-linux" ] && chmod +x "$DESTINO/ECGPiloto-linux"
cat > "$HOME/.local/share/applications/ecg-desktop.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=ECG Desktop
Exec=$DESTINO/ECGPiloto
Icon=$DESTINO/icone.png
Categories=Office;
Terminal=false
EOF
echo "Instalado em $DESTINO (atalho no menu de aplicativos)."
if [ -f "$ORIGEM/99-ecg-piloto.rules" ]; then
  echo "Permissao USB (uma vez, com sudo):"
  echo "  sudo cp \"$ORIGEM/99-ecg-piloto.rules\" /etc/udev/rules.d/"
  echo "  sudo udevadm control --reload-rules && sudo udevadm trigger"
  echo "Depois desconecte e conecte o aparelho de novo."
fi
