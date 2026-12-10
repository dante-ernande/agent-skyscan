"""Gera os ícones do agente (bandeja do Windows, painel e .ico) a partir do desenho do app SkyScan:
S chanfrado a 45° + quadrado laranja, em grade 100x100 (ic_launcher_foreground.xml do app), sobre o menta.
Uso: python tools/gen_icons.py   (precisa de Pillow; os PNG gerados vão para o git)."""
import gzip
from pathlib import Path
from PIL import Image, ImageDraw

OUT = Path(__file__).resolve().parent.parent / "internal" / "assets"
MINT, INK, ORANGE = (0xC3, 0xDC, 0xC9, 255), (0x1C, 0x1C, 0x1B, 255), (0xF2, 0x6A, 0x3D, 255)
S_PATH = [(64, 20), (32, 20), (20, 32), (20, 40), (32, 52), (68, 52), (80, 64), (80, 68), (68, 80), (20, 80)]
SS = 16  # supersampling


def render(size: int) -> Image.Image:
    big = size * SS
    img = Image.new("RGBA", (big, big), (0, 0, 0, 0))
    d = ImageDraw.Draw(img)
    radius = max(1, round(big * 0.12))
    d.rounded_rectangle([0, 0, big - 1, big - 1], radius=radius, fill=MINT)
    # grade 100x100 → ícone, com uma margem (o desenho do app ocupa 13..87)
    scale, off = big / 84.0, -8.0
    pt = lambda x, y: ((x + off) * scale, (y + off) * scale)
    # traço mais grosso nos tamanhos da bandeja (16–24 px), senão o S some
    width = round((13 + (4 if size <= 20 else 2 if size <= 32 else 0)) * scale)
    pts = [pt(*p) for p in S_PATH]
    d.line(pts, fill=INK, width=width, joint="curve")
    # pontas retas (butt): corta o que o joint arredondado deixou nas pontas
    d.rectangle([*pt(72, 13.5), *pt(85, 26.5)], fill=ORANGE)
    return img.resize((size, size), Image.LANCZOS)


if __name__ == "__main__":
    OUT.mkdir(parents=True, exist_ok=True)
    for s in (16, 20, 24, 32, 48, 64):
        render(s).save(OUT / f"icon{s}.png")
    render(256).save(OUT / "icon.ico", sizes=[(16, 16), (24, 24), (32, 32), (48, 48), (64, 64), (256, 256)])
    render(180).save(OUT / "icon180.png")
    # fabricantes por prefixo de MAC: a mesma tabela do app (tools/oui_table.py do SkyScan), comprimida
    app_oui = Path(__file__).resolve().parents[2] / "IP_SCAN" / "app" / "src" / "main" / "assets" / "oui.txt"
    if app_oui.exists():
        (OUT / "oui.txt.gz").write_bytes(gzip.compress(app_oui.read_bytes(), 9, mtime=0))
    print("ok", sorted(p.name for p in OUT.iterdir()))
