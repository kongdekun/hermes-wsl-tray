#!/usr/bin/env python3
"""Generate tray icons (green/amber/gray) as multi-size .ico files."""
from PIL import Image, ImageDraw

COLORS = {
    "green": (34, 197, 94),
    "amber": (245, 158, 11),
    "gray": (156, 163, 175),
}
SIZES = [(16, 16), (24, 24), (32, 32), (48, 48)]


def draw_icon(color):
    base = Image.new("RGBA", (256, 256), (0, 0, 0, 0))
    d = ImageDraw.Draw(base)
    # filled circle with a slightly darker ring
    d.ellipse((12, 12, 244, 244), fill=color + (255,))
    ring = tuple(max(0, c - 45) for c in color)
    d.ellipse((12, 12, 244, 244), outline=ring + (255,), width=14)
    return base


for name, color in COLORS.items():
    img = draw_icon(color)
    img.save(f"icons/{name}.ico", format="ICO", sizes=SIZES)
    print(f"icons/{name}.ico")
