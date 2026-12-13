"""Scales a downloaded scan for the OCR test set: at most 2000 px on the long side, RGB (or grey
when the scan is grey), JPEG quality 85, no metadata.

    uv run --with pillow python -I testdata/ocr/tools/prep.py SOURCE OUT.jpg [--max 2000] [--crop x,y,w,h] [--rotate 90]

--crop cuts a part of the source first (in source pixels), --rotate turns it counter-clockwise by
90, 180 or 270 degrees (to undo a scan stored on its side; the turned pages of the set are made by
photo.py instead).
"""
import argparse

from PIL import Image, ImageOps

ap = argparse.ArgumentParser()
ap.add_argument("source")
ap.add_argument("out")
ap.add_argument("--max", type=int, default=2000)
ap.add_argument("--crop")
ap.add_argument("--rotate", type=int, default=0)
ap.add_argument("--quality", type=int, default=85)
a = ap.parse_args()

img = Image.open(a.source)
img = ImageOps.exif_transpose(img)
if img.mode not in ("RGB", "L"):
    img = img.convert("RGB")
if a.crop:
    x, y, w, h = (int(v) for v in a.crop.split(","))
    img = img.crop((x, y, x + w, y + h))
if a.rotate:
    img = img.rotate(a.rotate, expand=True)
scale = a.max / max(img.size)
if scale < 1:
    img = img.resize((round(img.width * scale), round(img.height * scale)), Image.LANCZOS)
img.save(a.out, "JPEG", quality=a.quality, optimize=True)
print(f"{a.out}: {img.width}x{img.height}")
