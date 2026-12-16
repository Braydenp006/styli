#!/usr/bin/env python3
"""Composite raw iOS simulator screenshots into App Store Connect marketing slides.

Reads Styli's official colours from design/tokens.json and bundled fonts from
apple/Styli/Resources/Fonts/. Outputs flattened RGB PNGs (no alpha) at Apple's
required 6.9" iPhone (1320x2868) and 13" iPad (2064x2752) resolutions.

Usage:
  # Batch mode (from CI's apple/Styli/screenshots/ directory):
  python3 apple/tools/appstore_shots.py apple/Styli/screenshots out/appstore

  # Single slide:
  python3 apple/tools/appstore_shots.py --single shot.png --out slide.png \
    --device iphone --theme dark --eyebrow "NEXUS" \
    --title "See how your ideas connect" \
    --subtitle "Explore linked notes on an interactive star-chart map."
"""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path
from PIL import Image, ImageDraw, ImageFilter, ImageFont

REPO = Path(__file__).resolve().parents[2]
TOKENS_PATH = REPO / "design" / "tokens.json"
FONTS_DIR = REPO / "apple" / "Styli" / "Resources" / "Fonts"

SIZES = {
    "iphone": (1320, 2868),         # 6.9" iPhone (App Store Connect)
    "ipad": (2064, 2752),           # 13" iPad portrait
    "ipad-landscape": (2752, 2064), # 13" iPad landscape
}

# Maps CI's shot-*.png filenames to ordered App Store slides.
SLIDES = [
    # iPhone 6.9"
    ("01-iphone-tabularium.png", "shot-tabularium.png", "iphone", "light",
     "TABULARIUM", "Write by hand or type\nin plain Markdown",
     "Notebooks, PDFs and standard Markdown files you always own."),
    ("02-iphone-nexus.png", "shot-nexus.png", "iphone", "dark",
     "NEXUS", "See how your\nideas connect",
     "Explore linked notes and study Paths on a star-chart map."),
    ("03-iphone-audire.png", "shot-audire.png", "iphone", "light",
     "AUDIRE", "Record & transcribe\non your device",
     "Live transcription that stays private — tap any word to replay."),
    ("04-iphone-panel.png", "shot-panel.png", "iphone", "light",
     "ORGANIZED", "Every folder a swipe\naway from any note",
     "Import from Notability, GoodNotes, Samsung Notes, Notion & PDFs."),
    ("05-iphone-settings.png", "shot-settings.png", "iphone", "dark",
     "PRIVATE BY DESIGN", "Your devices, your server,\nzero third-party cloud",
     "Works offline out of the box, or syncs through your own atrium."),
    # iPad 13" portrait
    ("01-ipad-note.png", "shot-ipad-note.png", "ipad", "light",
     "APPLE PENCIL", "Natural handwriting,\ndiagrams and PDFs",
     "Pens, shapes, tables, charts and handwriting-to-Markdown AI."),
    ("02-ipad-nexus.png", "shot-ipad-nexus-portrait.png", "ipad", "dark",
     "NEXUS", "Map every link\nacross your vault",
     "Switch between the constellation map and curated study Paths."),
    ("03-ipad-tabularium.png", "shot-ipad-tabularium-portrait.png", "ipad", "light",
     "TABULARIUM", "All your notebooks and\nMarkdown in one place",
     "Plain files in the Files app, with import from your old apps."),
    ("04-ipad-audire.png", "shot-ipad-audire-portrait.png", "ipad", "light",
     "AUDIRE", "Record lectures and\nmeetings on-device",
     "Live transcription and speaker labels with zero cloud upload."),
    ("05-ipad-note-dark.png", "shot-ipad-note-dark.png", "ipad", "dark",
     "DARK & LIGHT MODE", "Crafted for iPadOS\nand Liquid Glass",
     "Follows system appearance, Reduce Motion and VoiceOver."),
]


def load_tokens(theme: str) -> dict[str, str]:
    data = json.loads(TOKENS_PATH.read_text(encoding="utf-8"))
    return {t["name"]: t["value"][theme] for t in data["color"]["tokens"]}


def hex_rgba(h: str, alpha: int = 255) -> tuple[int, int, int, int]:
    h = h.lstrip("#")
    return (int(h[0:2], 16), int(h[2:4], 16), int(h[4:6], 16), alpha)


def load_font(name: str, size: int) -> ImageFont.FreeTypeFont:
    path = FONTS_DIR / name
    if path.exists():
        return ImageFont.truetype(str(path), size)
    return ImageFont.load_default(size)


def wrap_lines(draw: ImageDraw.ImageDraw, text: str, font: ImageFont.FreeTypeFont, max_w: int) -> list[str]:
    out: list[str] = []
    for para in text.split("\n"):
        words = para.split()
        if not words:
            out.append("")
            continue
        line = words[0]
        for w in words[1:]:
            cand = f"{line} {w}"
            if draw.textlength(cand, font=font) <= max_w:
                line = cand
            else:
                out.append(line)
                line = w
        out.append(line)
    return out


def rounded_mask(size: tuple[int, int], radius: int) -> Image.Image:
    m = Image.new("L", size, 0)
    ImageDraw.Draw(m).rounded_rectangle([0, 0, size[0] - 1, size[1] - 1], radius=radius, fill=255)
    return m


def make_slide(
    src: Path,
    out: Path,
    device: str,
    theme: str,
    eyebrow: str,
    title: str,
    subtitle: str,
) -> None:
    W, H = SIZES[device]
    tok = load_tokens(theme)

    canvas = Image.new("RGBA", (W, H), hex_rgba(tok["bg"]))
    draw = ImageDraw.Draw(canvas)

    # Subtle top-to-bottom warm tone band using Styli's sidebar token.
    band = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    bdraw = ImageDraw.Draw(band)
    sr, sg, sb, _ = hex_rgba(tok["sidebar"])
    for y in range(int(H * 0.45)):
        a = int(110 * (1 - y / (H * 0.45)))
        bdraw.line([(0, y), (W, y)], fill=(sr, sg, sb, a))
    canvas = Image.alpha_composite(canvas, band)
    draw = ImageDraw.Draw(canvas)

    is_ipad = device.startswith("ipad")
    pad_x = int(W * (0.08 if not is_ipad else 0.07))
    top_y = int(H * (0.055 if not is_ipad else 0.048))

    eye_font = load_font("Inter-SemiBold.ttf", 34 if not is_ipad else 38)
    title_font = load_font("Marcellus-Regular.ttf", 104 if not is_ipad else 112)
    sub_font = load_font("Inter-Regular.ttf", 44 if not is_ipad else 46)

    # Eyebrow in honey-text token
    eye_y = top_y
    eye_w = draw.textlength(eyebrow, font=eye_font)
    draw.text(((W - eye_w) / 2, eye_y), eyebrow, font=eye_font, fill=hex_rgba(tok["honey-text"]))

    # Headline in Marcellus
    y = eye_y + int(eye_font.size * 1.7)
    for line in wrap_lines(draw, title, title_font, W - 2 * pad_x):
        lw = draw.textlength(line, font=title_font)
        draw.text(((W - lw) / 2, y), line, font=title_font, fill=hex_rgba(tok["ink"]))
        y += int(title_font.size * 1.15)

    # Subtitle in Inter muted
    y += int(title_font.size * 0.25)
    for line in wrap_lines(draw, subtitle, sub_font, W - 2 * pad_x):
        lw = draw.textlength(line, font=sub_font)
        draw.text(((W - lw) / 2, y), line, font=sub_font, fill=hex_rgba(tok["ink-muted"]))
        y += int(sub_font.size * 1.32)

    # Device screenshot frame
    shot = Image.open(src).convert("RGBA")
    frame_top = y + int(H * 0.03)
    frame_margin_x = int(W * (0.085 if not is_ipad else 0.065))
    bezel = 22 if not is_ipad else 26
    outer_r = 96 if not is_ipad else 64
    inner_r = max(16, outer_r - bezel)

    avail_w = W - 2 * frame_margin_x - 2 * bezel
    avail_h = H - frame_top - int(H * 0.03) - 2 * bezel
    scale = min(avail_w / shot.width, avail_h / shot.height)
    sw, sh = max(1, int(shot.width * scale)), max(1, int(shot.height * scale))
    shot = shot.resize((sw, sh), Image.Resampling.LANCZOS)

    fw, fh = sw + 2 * bezel, sh + 2 * bezel
    fx = (W - fw) // 2
    fy = frame_top

    # Soft shadow behind device frame
    shadow = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    sdraw = ImageDraw.Draw(shadow)
    sdraw.rounded_rectangle(
        [fx, fy + 24, fx + fw, fy + fh + 24],
        radius=outer_r,
        fill=(0, 0, 0, 95 if theme == "light" else 160),
    )
    shadow = shadow.filter(ImageFilter.GaussianBlur(radius=36))
    canvas = Image.alpha_composite(canvas, shadow)

    # Bezel body + subtle border
    bezel_layer = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    bz = ImageDraw.Draw(bezel_layer)
    bezel_fill = hex_rgba(tok["ink"]) if theme == "light" else hex_rgba(tok["surface"])
    bz.rounded_rectangle([fx, fy, fx + fw, fy + fh], radius=outer_r, fill=bezel_fill,
                         outline=hex_rgba(tok["border-strong"]), width=3)
    canvas = Image.alpha_composite(canvas, bezel_layer)

    # Paste rounded screenshot inside bezel
    mask = rounded_mask((sw, sh), inner_r)
    canvas.paste(shot, (fx + bezel, fy + bezel), mask)

    out.parent.mkdir(parents=True, exist_ok=True)
    # App Store Connect requires flattened RGB (no alpha channel).
    canvas.convert("RGB").save(out, format="PNG", optimize=True)


def main() -> int:
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("shots_dir", nargs="?", type=Path, help="Directory containing CI shot-*.png files")
    p.add_argument("out_dir", nargs="?", type=Path, help="Output directory for framed App Store PNGs")
    p.add_argument("--single", type=Path, help="Frame a single input image")
    p.add_argument("--out", type=Path, help="Output PNG path for --single")
    p.add_argument("--device", choices=sorted(SIZES), default="iphone")
    p.add_argument("--theme", choices=["light", "dark"], default="light")
    p.add_argument("--eyebrow", default="STYLI")
    p.add_argument("--title", default="Private notes you own")
    p.add_argument("--subtitle", default="Handwriting, Markdown and on-device AI.")
    args = p.parse_args()

    if args.single:
        if not args.out:
            sys.exit("--single requires --out")
        make_slide(
            args.single,
            args.out,
            args.device,
            args.theme,
            args.eyebrow,
            args.title.replace("\\n", "\n"),
            args.subtitle.replace("\\n", "\n"),
        )
        print(f"ok   {args.out}")
        return 0

    if not args.shots_dir or not args.out_dir:
        p.print_help()
        return 2

    made = 0
    for out_name, src_name, device, theme, eyebrow, title, subtitle in SLIDES:
        src = args.shots_dir / src_name
        if not src.exists():
            continue
        out = args.out_dir / device / out_name
        make_slide(src, out, device, theme, eyebrow, title, subtitle)
        print(f"ok   {out}")
        made += 1

    print(f"{made} slide(s) built")
    return 0 if made > 0 else 1


if __name__ == "__main__":
    raise SystemExit(main())
