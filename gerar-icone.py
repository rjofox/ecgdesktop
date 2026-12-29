#!/usr/bin/env python3
"""Recria o icone do ECG Desktop: quadrado preto com pulso de
ECG branco (modelo enviado pelo usuario em 2026-12-28, sem a
setinha de atalho e sem fundo), limpo em alta resolucao.

Gera icone.png (512) e icone.ico (16..256). Para embutir no exe:
  llvm-windres-23 icone.rc -O coff -o resource_windows_amd64.syso
e compilar para Windows normalmente (o Go inclui o .syso).
"""
from PIL import Image, ImageDraw

S = 1024  # supersampling; reduz depois com LANCZOS
RED = (0, 0, 0, 255)  # fundo preto (correcao do usuario)
WHITE = (255, 255, 255, 255)

im = Image.new("RGBA", (S, S), (0, 0, 0, 0))
d = ImageDraw.Draw(im)
# quadrado preto de cantos levemente arredondados, ocupando tudo
d.rounded_rectangle([0, 0, S - 1, S - 1], radius=int(S * 0.09), fill=RED)

# pulso: linha de base, ondinha, pico alto, vale abaixo, base
base = 0.575
pts_rel = [
    (0.07, base),
    (0.295, base),
    (0.355, 0.475),   # ondinha (P)
    (0.42, base),
    (0.50, 0.165),    # pico (R)
    (0.575, 0.80),    # vale (S)
    (0.64, base),
    (0.93, base),
]
pts = [(x * S, y * S) for x, y in pts_rel]
w = int(S * 0.058)
d.line(pts, fill=WHITE, width=w, joint="curve")
r = w / 2
for x, y in pts:  # pontas e juntas redondas
    d.ellipse([x - r, y - r, x + r, y + r], fill=WHITE)

im512 = im.resize((512, 512), Image.LANCZOS)
im512.save("icone.png")
sizes = [(16, 16), (24, 24), (32, 32), (48, 48), (64, 64), (128, 128), (256, 256)]
im.save("icone.ico", format="ICO", sizes=sizes)
print("icone.png 512 + icone.ico", [s[0] for s in sizes])
