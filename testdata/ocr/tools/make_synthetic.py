"""Makes the synthetic samples of the OCR test set: typed cards, a form, a label and two tables, each
flat (as from a scanner) and some of them photographed (turned, tilted, curled, in poor light), with
exact ground truth: <name>.jpg, <name>.gt.txt, <name>.layout.json and <name>.license.

    uv run --with pillow --with numpy python -I testdata/ocr/tools/make_synthetic.py [OUTDIR]

Uses the Windows fonts (Courier New, Arial, Georgia from C:\\Windows\\Fonts). Seeded: the images
come out the same each time. The text is invented for the test set; a photograph is made by
warping the flat page, so its boxes are the flat page's boxes carried through the same warp.
"""
import json
import math
import os
import random
import sys

import numpy as np
from PIL import Image, ImageDraw, ImageFilter, ImageFont

FONTS = r"C:\Windows\Fonts"
OUT = sys.argv[1] if len(sys.argv) > 1 else os.path.join(os.path.dirname(os.path.abspath(__file__)), "..")


def font(name, size):
    return ImageFont.truetype(os.path.join(FONTS, name), size)


def union(boxes):
    boxes = [b for b in boxes if b]
    x0 = min(b[0] for b in boxes)
    y0 = min(b[1] for b in boxes)
    x1 = max(b[0] + b[2] for b in boxes)
    y1 = max(b[1] + b[3] for b in boxes)
    return [x0, y0, x1 - x0, y1 - y0]


class Sheet:
    """A flat page: draws text and remembers where it went."""

    def __init__(self, w, h, paper, seed):
        self.img = Image.new("RGB", (w, h), paper)
        self.d = ImageDraw.Draw(self.img)
        self.rng = random.Random(seed)
        self.regions, self.sections, self.tables, self.lines = [], [], [], []

    def text(self, xy, s, f, fill=(25, 25, 30)):
        """Plain type; returns the box of the ink [x, y, w, h]."""
        self.d.text(xy, s, font=f, fill=fill)
        l, t, r, b = self.d.textbbox(xy, s, font=f)
        return [l, t, r - l, b - t]

    def typed(self, xy, s, size, ink=(40, 38, 60)):
        """Courier with the unevenness of a typewriter: each letter a little off the line, some fainter."""
        f = font("cour.ttf", size)
        x, y = xy
        step = f.getlength("M")
        boxes = []
        for ch in s:
            dy = self.rng.uniform(-1.2, 1.2)
            fade = self.rng.uniform(0, 70) if self.rng.random() < 0.25 else self.rng.uniform(0, 20)
            colour = tuple(min(255, int(c + fade)) for c in ink)
            pos = (x + self.rng.uniform(-0.6, 0.6), y + dy)
            if ch != " ":
                self.d.text(pos, ch, font=f, fill=colour)
                l, t, r, b = self.d.textbbox(pos, ch, font=f)
                boxes.append([l, t, r - l, b - t])
            x += step
        return [round(v) for v in union(boxes)]

    def region(self, kind, box, order=None, pad=0):
        r = {"kind": kind, "bbox": [round(box[0] - pad), round(box[1] - pad), round(box[2] + 2 * pad), round(box[3] + 2 * pad)]}
        if order is not None:
            r["order"] = order
        self.regions.append(r)

    def section(self, label, value, box):
        s = {"label": label, "value": value, "bbox": [round(v) for v in box]} if label else {"value": value, "bbox": [round(v) for v in box]}
        self.sections.append(s)


# ---------------------------------------------------------------------------------------------
# Warping a flat page into a photograph, with the same warp for its boxes.


def homography(src, dst):
    m = []
    for (x, y), (u, v) in zip(src, dst):
        m.append([x, y, 1, 0, 0, 0, -u * x, -u * y])
        m.append([0, 0, 0, x, y, 1, -v * x, -v * y])
    h = np.linalg.solve(np.array(m, dtype=np.float64), np.array(dst, dtype=np.float64).reshape(8))
    return np.append(h, 1).reshape(3, 3)


def apply_h(h, x, y):
    d = h[2, 0] * x + h[2, 1] * y + h[2, 2]
    return (h[0, 0] * x + h[0, 1] * y + h[0, 2]) / d, (h[1, 0] * x + h[1, 1] * y + h[1, 2]) / d


class Photo:
    """sheet → laid on a table (pad) → tilted and seen at an angle (homography) → curled (a sine
    bend across the width) → turned by a multiple of 90° → scaled to the camera's size."""

    def __init__(self, size, *, table=(92, 84, 74), angle=0.0, persp=(0, 0), curl=0.0, turn=0, out_long=1800,
                 light=0.3, noise=6.0, blur=0.8, seed=1):
        self.w, self.h = size
        self.table, self.curl, self.turn = table, curl, turn
        self.light, self.noise, self.blur = light, noise, blur
        self.nrng = np.random.default_rng(seed)
        self.pad = int(max(self.w, self.h) * 0.10)
        cw, ch = self.w + 2 * self.pad, self.h + 2 * self.pad
        self.cw, self.ch = cw, ch
        # tilt about the centre, then a perspective as if the camera stood off to one side
        a = math.radians(angle)
        cx, cy = cw / 2, ch / 2

        def rot(x, y):
            return cx + (x - cx) * math.cos(a) - (y - cy) * math.sin(a), cy + (x - cx) * math.sin(a) + (y - cy) * math.cos(a)

        dx, dy = persp
        corners = [(0, 0), (cw, 0), (cw, ch), (0, ch)]
        target = [rot(*c) for c in corners]
        target = [(target[0][0] + dx, target[0][1] + dy), (target[1][0] - dx * 0.4, target[1][1]),
                  (target[2][0], target[2][1] - dy * 0.3), (target[3][0] + dx * 0.2, target[3][1])]
        self.H = homography(corners, target)
        self.Hi = np.linalg.inv(self.H)
        # size after turning and scaling
        tw, th = (cw, ch) if turn in (0, 180) else (ch, cw)
        self.scale = out_long / max(tw, th)
        self.ow, self.oh = round(tw * self.scale), round(th * self.scale)

    # forward: sheet pixel → output pixel
    def forward(self, x, y):
        x, y = x + self.pad, y + self.pad
        x, y = apply_h(self.H, x, y)
        y = y + self.bend(x)
        x, y = self.turn_fwd(x, y)
        return x * self.scale, y * self.scale

    def bend(self, x):
        return self.curl * self.ch * math.sin(math.pi * x / self.cw) if self.curl else 0.0

    def turn_fwd(self, x, y):
        cw, ch = self.cw, self.ch
        if self.turn == 90:  # clockwise
            return ch - y, x
        if self.turn == 180:
            return cw - x, ch - y
        if self.turn == 270:
            return y, cw - x
        return x, y

    def turn_back(self, u, v):
        cw, ch = self.cw, self.ch
        if self.turn == 90:
            return v, ch - u
        if self.turn == 180:
            return cw - u, ch - v
        if self.turn == 270:
            return cw - v, u
        return u, v

    def box(self, b):
        """Carries a box of the sheet into the photograph: the bounding box of its warped outline."""
        x, y, w, h = b
        pts = []
        for i in range(9):
            t = i / 8
            pts += [(x + w * t, y), (x + w * t, y + h), (x, y + h * t), (x + w, y + h * t)]
        fw = [self.forward(px, py) for px, py in pts]
        x0 = max(0, min(p[0] for p in fw))
        y0 = max(0, min(p[1] for p in fw))
        x1 = min(self.ow, max(p[0] for p in fw))
        y1 = min(self.oh, max(p[1] for p in fw))
        return [round(x0), round(y0), round(x1 - x0), round(y1 - y0)]

    def render(self, sheet_img):
        # the table with the sheet and its shadow
        canvas = np.full((self.ch, self.cw, 3), self.table, dtype=np.float32)
        canvas += self.nrng.normal(0, 6, (self.ch, self.cw, 1))
        shadow = Image.new("L", (self.cw, self.ch), 0)
        ImageDraw.Draw(shadow).rectangle([self.pad + 8, self.pad + 10, self.pad + self.w + 8, self.pad + self.h + 10], fill=90)
        shadow = np.asarray(shadow.filter(ImageFilter.GaussianBlur(10)), dtype=np.float32) / 255
        canvas *= (1 - shadow)[..., None]
        canvas[self.pad:self.pad + self.h, self.pad:self.pad + self.w] = np.asarray(sheet_img, dtype=np.float32)
        # inverse map of every output pixel
        v, u = np.mgrid[0:self.oh, 0:self.ow].astype(np.float64)
        u, v = (u + 0.5) / self.scale - 0.5, (v + 0.5) / self.scale - 0.5
        x, y = self.turn_back(u, v)
        if self.curl:
            y = y - self.curl * self.ch * np.sin(np.pi * x / self.cw)
        sx, sy = apply_h(self.Hi, x, y)
        out = bilinear(canvas, sx, sy, self.table)
        # light: a gradient across the picture, darker in the curl's slope
        gx = np.linspace(0, 1, self.ow)[None, :]
        gy = np.linspace(0, 1, self.oh)[:, None]
        shade = 1 - self.light * (gx * 0.6 + gy * 0.4)
        if self.curl:
            slope = np.abs(np.cos(np.pi * x / self.cw))
            shade = shade * (1 - 0.18 * slope)
        out = out * shade[..., None] + self.nrng.normal(0, self.noise, out.shape)
        img = Image.fromarray(np.clip(out, 0, 255).astype(np.uint8))
        return img.filter(ImageFilter.GaussianBlur(self.blur)) if self.blur else img


def bilinear(a, x, y, fill):
    h, w = a.shape[:2]
    inside = (x >= 0) & (y >= 0) & (x <= w - 1) & (y <= h - 1)
    x = np.clip(x, 0, w - 1.001)
    y = np.clip(y, 0, h - 1.001)
    x0, y0 = np.floor(x).astype(int), np.floor(y).astype(int)
    fx, fy = (x - x0)[..., None], (y - y0)[..., None]
    out = (a[y0, x0] * (1 - fx) * (1 - fy) + a[y0, x0 + 1] * fx * (1 - fy)
           + a[y0 + 1, x0] * (1 - fx) * fy + a[y0 + 1, x0 + 1] * fx * fy)
    out[~inside] = fill
    return out


# ---------------------------------------------------------------------------------------------
# Writing a sample.

LICENSE = """{name}.jpg, {name}.gt.txt and {name}.layout.json are synthetic: {what}, made by
tools/make_synthetic.py of this repository with invented text in the Windows fonts {fonts}.
They are covered by the Mozilla Public License 2.0 of this repository.

SPDX-License-Identifier: MPL-2.0
"""


def write(name, img, lines, layout, what, fonts, quality=82):
    img.save(os.path.join(OUT, name + ".jpg"), "JPEG", quality=quality, optimize=True)
    with open(os.path.join(OUT, name + ".gt.txt"), "w", encoding="utf-8", newline="\n") as f:
        f.write("\n".join(lines) + "\n")
    layout = {"$schema": "./layout.schema.json", **layout}
    with open(os.path.join(OUT, name + ".layout.json"), "w", encoding="utf-8", newline="\n") as f:
        f.write(dumps(layout) + "\n")
    with open(os.path.join(OUT, name + ".license"), "w", encoding="utf-8", newline="\n") as f:
        f.write(LICENSE.format(name=name, what=what, fonts=fonts))
    print(f"{name}: {img.width}x{img.height}")


def dumps(o, indent=0):
    """JSON with one region, section or cell per line, so diffs stay readable."""
    pad = "  " * indent
    if isinstance(o, dict):
        if all(not isinstance(v, (dict, list)) or (isinstance(v, list) and all(isinstance(x, (int, float)) for x in v)) for v in o.values()):
            return json.dumps(o, ensure_ascii=False)
        items = [f'{pad}  {json.dumps(k)}: {dumps(v, indent + 1)}' for k, v in o.items()]
        return "{\n" + ",\n".join(items) + "\n" + pad + "}"
    if isinstance(o, list) and o and isinstance(o[0], (dict, list)):
        items = [pad + "  " + dumps(v, indent + 1) for v in o]
        return "[\n" + ",\n".join(items) + "\n" + pad + "]"
    return json.dumps(o, ensure_ascii=False)


def layout_of(sheet, warp=None, orientation=0, scale=1.0):
    """The sheet's layout, carried through a photograph's warp (or a scale) when there is one."""
    m = (lambda b: warp.box(b)) if warp else (lambda b: [round(v * scale) for v in b])
    out = {"orientation": orientation, "regions": []}
    for r in sheet.regions:
        out["regions"].append({**r, "bbox": m(r["bbox"])})
    if sheet.sections:
        out["sections"] = [{**s, "bbox": m(s["bbox"])} for s in sheet.sections]
    if sheet.tables:
        out["tables"] = []
        for t in sheet.tables:
            out["tables"].append({**t, "bbox": m(t["bbox"]), "cells": [{**c, "bbox": m(c["bbox"])} for c in t["cells"]]})
    return out


# ---------------------------------------------------------------------------------------------
# The pages.


def typed_card():
    """An index card typed all through, labels too, on a lined card."""
    s = Sheet(1800, 1100, (240, 232, 205), 31)
    d = s.d
    for y in range(250, 1050, 72):
        d.line([(40, y), (1760, y)], fill=(170, 190, 215), width=2)
    d.line([(40, 180), (1760, 180)], fill=(205, 90, 90), width=3)
    title = s.typed((80, 110), "INVENTARKARTE         Städtisches Museum", 44)
    rows = [("Inv.-Nr.", "1988/031"), ("Gegenstand", "Altarleuchter, ein Paar"), ("Herkunft", "Salzburg, 1742"),
            ("Material", "Messing, gegossen"), ("Maße", "H. 46,5 cm; Fuß Dm. 15,0 cm"),
            ("Erwerb", "Ankauf Kunsthandel Seidl, 04.05.1988"), ("Standort", "Depot II, Regal 15, Fach 1")]
    lines = ["INVENTARKARTE Städtisches Museum"]
    y = 202
    boxes = []
    for label, value in rows:
        b = s.typed((80, y), f"{label}:", 40)
        v = s.typed((520, y), value, 40)
        s.section(label, value, union([b, v]))
        boxes += [b, v]
        lines.append(f"{label}: {value}")
        y += 72
    y += 72
    note = ["Bemerkungen: Jahreszahl 1742 am Fuß graviert,", "Dorne ersetzt, Wachsreste entfernt."]
    nb = [s.typed((80, y), note[0], 40), s.typed((80, y + 72), note[1], 40)]
    s.section("Bemerkungen", "Jahreszahl 1742 am Fuß graviert, Dorne ersetzt, Wachsreste entfernt.", union(nb))
    lines += note
    s.region("title", title, 1)
    s.region("text", union(boxes), 2)
    s.region("text", union(nb), 3)
    s.sections.insert(0, {"value": "INVENTARKARTE Städtisches Museum", "bbox": title})
    return s, lines


def form():
    """A loan agreement: printed form in Arial, typed entries, two columns of fields, a clause, signatures."""
    s = Sheet(1650, 2200, (250, 249, 245), 47)
    d = s.d
    title = s.text((110, 110), "Leihvertrag", font("arialbd.ttf", 64))
    sub = s.text((110, 200), "Nr. 1989/17 · Städtisches Museum, Abteilung Sammlungen", font("arial.ttf", 30))
    d.line([(110, 260), (1540, 260)], fill=(60, 60, 60), width=3)
    lf = font("arial.ttf", 28)
    left = [("Leihgeber", "Familie Käßmann"), ("Anschrift", "Lindenstraße 12"), ("Ort", "90402 Nürnberg"),
            ("Telefon", "0911 / 24 31 08")]
    right = [("Leihnehmer", "Stadtmuseum Fürth"), ("Ausstellung", "Zinn und Messing"), ("Laufzeit", "01.04. – 30.09.1989"),
             ("Versicherung", "Nagel an Nagel")]
    lines = ["Leihvertrag", "Nr. 1989/17 · Städtisches Museum, Abteilung Sammlungen"]
    cols = []
    for x0, rows in ((110, left), (860, right)):
        y = 320
        boxes = []
        for label, value in rows:
            lb = s.text((x0, y + 8), f"{label}:", lf, fill=(70, 70, 70))
            d.line([(x0 + 230, y + 50), (x0 + 660, y + 50)], fill=(150, 150, 150), width=2)
            vb = s.typed((x0 + 240, y), value, 36)
            s.section(label, value, union([lb, vb]))
            boxes += [lb, vb]
            lines.append(f"{label}: {value}")
            y += 90
        cols.append(union(boxes))
    clause = ["Der Leihgeber überlässt dem Leihnehmer die in der beiliegenden Leihliste",
              "genannten Gegenstände für die Dauer der Ausstellung. Der Leihnehmer",
              "versichert die Gegenstände von Nagel zu Nagel zu den in der Liste",
              "genannten Werten und trägt die Kosten für Verpackung und Transport.",
              "Änderungen dieses Vertrages bedürfen der Schriftform."]
    cf = font("arial.ttf", 32)
    y = 760
    cb = []
    for line in clause:
        cb.append(s.text((110, y), line, cf))
        y += 52
    lines += clause
    y += 140
    sig = []
    for x0, who, place in ((110, "Leihgeber", "Nürnberg, 12.03.1989"), (860, "Leihnehmer", "Fürth, 14.03.1989")):
        pb = s.typed((x0, y), place, 34)
        d.line([(x0, y + 120), (x0 + 600, y + 120)], fill=(60, 60, 60), width=2)
        wb = s.text((x0, y + 135), f"Unterschrift {who}", font("arial.ttf", 26), fill=(70, 70, 70))
        sig.append((pb, wb))
    lines += ["Nürnberg, 12.03.1989", "Unterschrift Leihgeber", "Fürth, 14.03.1989", "Unterschrift Leihnehmer"]
    foot = s.text((110, 2080), "Seite 1 von 1", font("arial.ttf", 24), fill=(90, 90, 90))
    lines.append("Seite 1 von 1")
    s.region("title", union([title, sub]), 1)
    s.region("text", cols[0], 2)
    s.region("text", cols[1], 3)
    s.region("text", union(cb), 4)
    s.region("text", union(list(sig[0])), 5)
    s.region("text", union(list(sig[1])), 6)
    s.region("footer", foot)
    s.sections.insert(0, {"value": "Leihvertrag Nr. 1989/17 · Städtisches Museum, Abteilung Sammlungen", "bbox": union([title, sub])})
    s.section("", " ".join(clause), union(cb))
    s.section("", "Nürnberg, 12.03.1989 Unterschrift Leihgeber", union(list(sig[0])))
    s.section("", "Fürth, 14.03.1989 Unterschrift Leihnehmer", union(list(sig[1])))
    return s, lines


def label():
    """A museum label: German left, English right, each fact on a line of its own."""
    s = Sheet(1500, 700, (247, 246, 241), 5)
    de = [("georgiab.ttf", 54, "Altarleuchter"), ("arial.ttf", 30, "Salzburg, 1742"), ("arial.ttf", 30, "Messing, gegossen"),
          ("arial.ttf", 24, "Ankauf 1988"), ("arial.ttf", 24, "Inv.-Nr. 1988/031")]
    en = [("georgiab.ttf", 54, "Altar candlestick"), ("arial.ttf", 30, "Salzburg, 1742"), ("arial.ttf", 30, "Cast brass"),
          ("arial.ttf", 24, "Purchased 1988")]
    lines = []
    for x0, block, order in ((80, de, 1), (800, en, 2)):
        y = 90
        boxes = []
        for name, size, text in block:
            b = s.text((x0, y), text, font(name, size), fill=(30, 30, 30))
            s.section("", text, b)
            boxes.append(b)
            lines.append(text)
            y += int(size * 1.7)
        s.region("text", union(boxes), order)
    s.d.line([(750, 80), (750, 520)], fill=(180, 180, 180), width=2)
    return s, lines


def ruled_table():
    """A loan list as a ruled table, header row in bold."""
    s = Sheet(1700, 1250, (251, 250, 246), 11)
    d = s.d
    title = s.text((90, 70), "Leihliste zum Vertrag Nr. 1989/17", font("arialbd.ttf", 44))
    head = ["Nr.", "Inv.-Nr.", "Gegenstand", "Maße (cm)", "Wert (DM)"]
    rows = [["1", "1987/214", "Zinnteller mit Gravur", "Dm. 24,5", "3.200"],
            ["2", "1987/215", "Schraubflasche", "H. 31,0", "2.800"],
            ["3", "1987/219", "Zunftkanne mit Deckel", "H. 38,2", "6.500"],
            ["4", "1988/031", "Altarleuchter, ein Paar", "H. 46,5", "9.000"],
            ["5", "1988/044", "Taufschale", "Dm. 41,0", "4.100"],
            ["6", "1988/052", "Mörser mit Pistill", "H. 12,4", "1.750"],
            ["7", "1989/003", "Wärmflasche", "B. 27,0", "900"],
            ["8", "1989/006", "Leuchterpaar, klein", "H. 21,3", "2.400"]]
    xs = [90, 200, 420, 980, 1260, 1610]
    top, rowh = 170, 100
    hf, bf = font("arialbd.ttf", 32), font("arial.ttf", 32)
    cells = []
    lines = ["Leihliste zum Vertrag Nr. 1989/17"]
    for r, row in enumerate([head] + rows):
        y = top + r * rowh
        f = hf if r == 0 else bf
        texts = []
        for c, text in enumerate(row):
            if c == 4:  # values right-aligned
                tw = d.textlength(text, font=f)
                b = s.text((xs[c + 1] - 25 - tw, y + 30), text, f)
            else:
                b = s.text((xs[c] + 20, y + 30), text, f)
            cells.append({"row": r, "col": c, "bbox": b, "text": text})
            texts.append(text)
        lines.append("\t".join(texts))
    bottom = top + (len(rows) + 1) * rowh
    for r in range(len(rows) + 2):
        y = top + r * rowh
        d.line([(xs[0], y), (xs[-1], y)], fill=(40, 40, 40), width=4 if r in (0, 1, len(rows) + 1) else 2)
    for x in xs:
        d.line([(x, top), (x, bottom)], fill=(40, 40, 40), width=2)
    foot = s.text((90, bottom + 50), "Stand: 14.03.1989", font("arial.ttf", 28), fill=(80, 80, 80))
    lines.append("Stand: 14.03.1989")
    tbox = [xs[0], top, xs[-1] - xs[0], bottom - top]
    s.region("title", title, 1)
    s.region("table", tbox, 2)
    s.region("text", foot, 3)
    s.tables.append({"bbox": tbox, "rows": len(rows) + 1, "cols": 5, "header_rows": 1, "cells": cells})
    s.sections = [{"value": lines[0], "bbox": title}, {"label": "Stand", "value": "14.03.1989", "bbox": foot}]
    return s, lines


def unruled_table():
    """A store list typed on a typewriter: columns only by alignment."""
    s = Sheet(1650, 1350, (243, 240, 228), 23)
    title = s.typed((100, 90), "Standortverzeichnis Depot II", 46)
    sub = s.typed((100, 160), "Stand 1. Juli 1989", 36)
    head = ["Regal", "Fach", "Inv.-Nr.", "Gegenstand"]
    rows = [["14", "3", "1987/214", "Zinnteller mit Gravur"], ["14", "4", "1987/215", "Schraubflasche"],
            ["14", "4", "1987/219", "Zunftkanne"], ["15", "1", "1988/031", "Altarleuchter"],
            ["15", "1", "1988/044", "Taufschale"], ["15", "2", "1988/052", "Mörser mit Pistill"],
            ["15", "3", "1989/003", "Wärmflasche"], ["16", "1", "1989/006", "Leuchterpaar"],
            ["16", "2", "1989/011", "Zinnbecher, sechs Stück"], ["16", "2", "1989/012", "Salzfass"]]
    xs = [100, 330, 520, 860]
    y0, rowh = 290, 78
    cells, lines = [], ["Standortverzeichnis Depot II", "Stand 1. Juli 1989"]
    for r, row in enumerate([head] + rows):
        y = y0 + r * rowh + (20 if r > 0 else 0)
        texts = []
        for c, text in enumerate(row):
            b = s.typed((xs[c], y), text, 38)
            cells.append({"row": r, "col": c, "bbox": b, "text": text})
            texts.append(text)
        lines.append("\t".join(texts))
    s.d.line([(100, y0 + 62), (1500, y0 + 62)], fill=(60, 58, 70), width=2)  # typed underline of the head
    tbox = union([c["bbox"] for c in cells])
    s.region("title", union([title, sub]), 1)
    s.region("table", tbox, 2)
    s.tables.append({"bbox": tbox, "rows": len(rows) + 1, "cols": 4, "header_rows": 1, "cells": cells})
    s.sections = [{"value": "Standortverzeichnis Depot II Stand 1. Juli 1989", "bbox": union([title, sub])}]
    return s, lines


FLAT = "scanned flat"
PHOTOS = [
    # name, page, what, Photo options, orientation
    ("photo-card-turned", "typed-card", "the typed index card photographed on a table, turned by 90° clockwise",
     dict(angle=2.0, persp=(25, 15), turn=90, light=0.3, noise=6, blur=0.8, seed=101), 90),
    ("photo-form-upside-down", "form-loan", "the loan form photographed upside down (turned by 180°)",
     dict(angle=-1.5, persp=(40, 20), turn=180, light=0.25, noise=5, blur=0.7, seed=102), 180),
    ("photo-form-tilted", "form-loan", "the loan form photographed at an angle, tilted by 9° with strong perspective",
     dict(angle=9.0, persp=(140, 70), light=0.35, noise=7, blur=0.9, seed=103), 0),
    ("photo-card-curled", "typed-card", "the typed index card photographed curled (bent across its width)",
     dict(angle=-1.0, persp=(20, 10), curl=0.035, light=0.35, noise=6, blur=0.8, seed=104), 0),
    ("photo-table-curled", "table-ruled", "the ruled loan list photographed curled, in uneven light",
     dict(angle=1.5, persp=(30, 20), curl=0.03, light=0.5, noise=7, blur=0.9, seed=105), 0),
    ("photo-label-dim", "label-bilingual", "the bilingual label photographed in dim light, turned by 270° clockwise",
     dict(angle=-5.0, persp=(60, 30), turn=270, light=0.55, noise=11, blur=1.3, seed=106, table=(58, 62, 66), out_long=1300), 270),
]

if __name__ == "__main__":
    pages = {
        "typed-card": (typed_card, "a typed index card (Courier, labels typed too, lined card)", "Courier New"),
        "form-loan": (form, "a loan agreement, printed form with typed entries in two columns", "Arial and Courier New"),
        "label-bilingual": (label, "a museum label in German and English", "Georgia and Arial"),
        "table-ruled": (ruled_table, "a ruled table (loan list) with a bold header row", "Arial"),
        "table-unruled": (unruled_table, "a typed table whose columns stand only by alignment", "Courier New"),
    }
    made = {}
    for name, (fn, what, fonts) in pages.items():
        sheet, lines = fn()
        made[name] = (sheet, lines, fonts)
        # a scanner's image is at most 2000 px on its long side, as every image of the set
        scale = min(1.0, 2000 / max(sheet.img.size))
        img = sheet.img if scale == 1 else sheet.img.resize((round(sheet.img.width * scale), round(sheet.img.height * scale)), Image.LANCZOS)
        write(name, img, lines, layout_of(sheet, scale=scale), f"{what}, {FLAT}", fonts, quality=85)
    for name, page, what, opts, orientation in PHOTOS:
        sheet, lines, fonts = made[page]
        p = Photo(sheet.img.size, **opts)
        write(name, p.render(sheet.img), lines, layout_of(sheet, p, orientation), what, fonts, quality=80)
