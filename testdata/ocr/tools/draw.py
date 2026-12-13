"""Draws a sample's layout ground truth over its image, to check it by eye (not part of the set).

    uv run --with pillow python -I testdata/ocr/tools/draw.py testdata/ocr/NAME OUT.png [--max 1400]

Regions in blue with their kind and reading order, sections in green, table cells in red.
"""
import argparse
import json

from PIL import Image, ImageDraw, ImageFont

ap = argparse.ArgumentParser()
ap.add_argument("sample")
ap.add_argument("out")
ap.add_argument("--max", type=int, default=1400)
a = ap.parse_args()

img = Image.open(a.sample + ".jpg").convert("RGB")
layout = json.load(open(a.sample + ".layout.json", encoding="utf-8"))
d = ImageDraw.Draw(img)
f = ImageFont.truetype(r"C:\Windows\Fonts\arialbd.ttf", max(14, img.width // 70))


def rect(b, colour, width):
    x, y, w, h = b
    d.rectangle([x, y, x + w, y + h], outline=colour, width=width)


for t in layout.get("tables", []):
    if "bbox" in t:
        rect(t["bbox"], (200, 0, 0), 4)
    for c in t["cells"]:
        if "bbox" in c:
            rect(c["bbox"], (230, 60, 60), 2)
for s in layout.get("sections", []):
    if "bbox" in s:
        rect(s["bbox"], (0, 150, 0), 2)
for r in layout.get("regions", []):
    rect(r["bbox"], (0, 60, 220), 4)
    d.text((r["bbox"][0] + 4, r["bbox"][1] + 2), f'{r["kind"]} {r.get("order", "-")}', font=f, fill=(0, 60, 220))
d.text((10, 10), f'orientation {layout.get("orientation", 0)}', font=f, fill=(220, 0, 160))
scale = a.max / max(img.size)
if scale < 1:
    img = img.resize((round(img.width * scale), round(img.height * scale)), Image.LANCZOS)
img.save(a.out)
