#!/usr/bin/env python3
"""Draw the PNG icons of jad from web/public/favicon.svg.

The logo is pixel art on a grid of 16 by 16: each "M x y h w v 1 H x z"
of its path is one row of red cells. Run it from the repository root
after a change of the logo. It needs Pillow.
"""
import re
from PIL import Image, ImageDraw

SVG = "web/public/favicon.svg"
BG = (0x16, 0x16, 0x16, 255)  # background_color of the manifest


def cells():
    svg = open(SVG, encoding="utf-8").read()
    fill = re.search(r'fill="#([0-9A-Fa-f]{6})"', svg).group(1)
    color = tuple(int(fill[i:i + 2], 16) for i in (0, 2, 4)) + (255,)
    d = re.search(r' d="([^"]+)"', svg).group(1)
    rects = [(int(x), int(y), int(w)) for x, y, w in re.findall(r"M(\d+) (\d+)h(\d+)v1H\d+z", d)]
    return color, rects


def logo(size):
    """The logo on a transparent square of size pixels."""
    color, rects = cells()
    big = Image.new("RGBA", (16, 16), (0, 0, 0, 0))
    draw = ImageDraw.Draw(big)
    for x, y, w in rects:
        draw.rectangle([x, y, x + w - 1, y], fill=color)
    return big.resize((size, size), Image.NEAREST)


def on_background(size, logo_size, radius=0, inset=0):
    """The logo, centered on a background square with rounded corners."""
    im = Image.new("RGBA", (size, size), (0, 0, 0, 0))
    ImageDraw.Draw(im).rounded_rectangle([inset, inset, size - 1 - inset, size - 1 - inset], radius=radius, fill=BG)
    off = (size - logo_size) // 2
    im.alpha_composite(logo(logo_size), (off, off))
    return im


logo(192).save("web/public/icon-192.png", optimize=True)
logo(512).save("web/public/icon-512.png", optimize=True)
# A maskable icon keeps its content in the center circle of 80 percent.
on_background(512, 288).save("web/public/icon-maskable-512.png", optimize=True)
# The grid of a macOS app icon: a square of 824 in 1024, corner radius 185.
on_background(1024, 576, radius=185, inset=100).save("desktop/icon.png", optimize=True)
