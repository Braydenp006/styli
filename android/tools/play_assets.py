#!/usr/bin/env python3
"""Builds Google Play Store visual assets from Styli's design tokens and fonts.

- Always generates the mandatory 1024x500 RGB Feature Graphic (feature-graphic.png).
- When raw_screenshots_dir (from .github/workflows/screenshots.yml's out/android-shots)
  is provided, also frames Phone (1080x1920) and 10" Tablet (1920x1200) Play Store slides.

Usage:
  python3 android/tools/play_assets.py <out_dir> [raw_screenshots_dir]
"""

from __future__ import annotations

import argparse
import json
from pathlib import Path
from PIL import Image, ImageDraw, ImageFilter, ImageFont

REPO = Path(__file__).resolve().parents[2]
TOKENS_PATH = REPO / "design" / "tokens.json"
FONTS_DIR = REPO / "apple" / "Styli" / "Resources" / "Fonts"

PLAY_SIZES = {
    "phone": (1080, 1920),
    "tablet": (1920, 1200),
}

PLAY_SLIDES = [
    # Phone (1080x1920)
    ("phone", "01-phone-tabularium.png", "phone-light-tabularium.png", "light",
     "TABULARIUM", "Write by hand or type\nin plain Markdown",
     "Notebooks, PDFs and standard Markdown files you always own."),
    ("phone", "02-phone-nexus.png", "phone-dark-nexus.png", "dark",
     "NEXUS", "See how your\nideas connect",
     "Explore linked notes and study Paths on a star-chart map."),
    ("phone", "03-phone-audire.png", "phone-light-audire.png", "light",
     "AUDIRE", "Record & transcribe\non your device",
     "On-device Whisper transcription — tap any word to replay."),
    ("phone", "04-phone-settings.png", "phone-dark-settings.png", "dark",
     "PRIVATE BY DESIGN", "Your devices, your server,\nzero third-party cloud",
     "Works offline out of the box, or syncs through your own atrium."),
    # 10" Tablet landscape (1920x1200)
    ("tablet", "01-tablet-tabularium.png", "tablet-light-tabularium.png", "light",
     "TABULARIUM", "Handwriting & Markdown together",
     "Low-latency stylus notebooks, PDFs and plain Markdown files."),
    ("tablet", "02-tablet-nexus.png", "tablet-dark-nexus.png", "dark",
     "NEXUS", "Map every link across your vault",
     "Explore related notes and curated study Paths on a star chart."),
    ("tablet", "03-tablet-audire.png", "tablet-light-audire.png", "light",
     "AUDIRE", "On-device lecture & meeting notes",
     "Private Whisper transcription and speaker labels with zero cloud."),
    ("tablet", "04-tablet-settings.png", "tablet-dark-settings.png", "dark",
     "SELF-HOSTED SYNC", "Your devices, zero third-party cloud",
     "Sync over Wi-Fi or VPN through your own atrium — no Play Services."),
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


def make_feature_graphic(out: Path) -> None:
    """1024x500 flattened RGB Feature Graphic using Styli's dark ink palette and constellation motif."""
    W, H = 1024, 500
    tok = load_tokens("dark")

    canvas = Image.new("RGBA", (W, H), hex_rgba(tok["bg"]))

    glow = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    gdraw = ImageDraw.Draw(glow)
    hr, hg, hb, _ = hex_rgba(tok["honey"])
    for r in range(260, 0, -8):
        alpha = int(28 * (1 - r / 260))
        gdraw.ellipse([760 - r, 250 - r, 760 + r, 250 + r], fill=(hr, hg, hb, alpha))
    canvas = Image.alpha_composite(canvas, glow)
    draw = ImageDraw.Draw(canvas)

    nodes = [
        (650, 130, 8, tok["nexus-chart-1"]),
        (745, 95, 6, tok["nexus-chart-4"]),
        (840, 145, 9, tok["nexus-chart-2"]),
        (930, 110, 6, tok["nexus-chart-5"]),
        (690, 245, 11, tok["honey"]),
        (795, 235, 8, tok["nexus-chart-3"]),
        (905, 260, 7, tok["nexus-chart-1"]),
        (640, 360, 7, tok["nexus-chart-5"]),
        (760, 355, 9, tok["nexus-chart-2"]),
        (875, 385, 6, tok["nexus-chart-4"]),
    ]
    edges = [(0, 1), (1, 2), (2, 3), (0, 4), (1, 4), (2, 5), (4, 5), (5, 6), (2, 6), (4, 7), (4, 8), (5, 8), (8, 9), (6, 9)]
    edge_col = hex_rgba(tok["border-strong"], 120)
    for a, b in edges:
        draw.line([(nodes[a][0], nodes[a][1]), (nodes[b][0], nodes[b][1])], fill=edge_col, width=2)
    draw.line([(nodes[0][0], nodes[0][1]), (nodes[4][0], nodes[4][1]), (nodes[8][0], nodes[8][1])],
              fill=hex_rgba(tok["honey"], 210), width=3)
    for x, y, r, col in nodes:
        draw.ellipse([x - r, y - r, x + r, y + r], fill=hex_rgba(col))

    eyebrow_font = load_font("Inter-SemiBold.ttf", 20)
    title_font = load_font("Marcellus-Regular.ttf", 92)
    sub_font = load_font("Inter-Regular.ttf", 26)

    x0 = 72
    draw.text((x0, 118), "PRIVATE INK, MARKDOWN & AUDIO", font=eyebrow_font, fill=hex_rgba(tok["honey"]))
    draw.text((x0, 152), "Styli", font=title_font, fill=hex_rgba(tok["ink"]))
    draw.text((x0, 272), "Handwrite on tablet, type in plain Markdown,", font=sub_font, fill=hex_rgba(tok["ink-muted"]))
    draw.text((x0, 308), "and transcribe on-device — with zero cloud.", font=sub_font, fill=hex_rgba(tok["ink-muted"]))
    draw.rectangle([x0, 372, x0 + 96, 376], fill=hex_rgba(tok["honey"]))

    out.parent.mkdir(parents=True, exist_ok=True)
    canvas.convert("RGB").save(out, format="PNG", optimize=True)


def make_play_slide(src: Path, out: Path, device: str, theme: str, eyebrow: str, title: str, subtitle: str) -> None:
    W, H = PLAY_SIZES[device]
    tok = load_tokens(theme)
    is_tablet = device == "tablet"

    canvas = Image.new("RGBA", (W, H), hex_rgba(tok["bg"]))
    band = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    bdraw = ImageDraw.Draw(band)
    sr, sg, sb, _ = hex_rgba(tok["sidebar"])
    for y in range(int(H * 0.42)):
        bdraw.line([(0, y), (W, y)], fill=(sr, sg, sb, int(110 * (1 - y / (H * 0.42)))))
    canvas = Image.alpha_composite(canvas, band)
    draw = ImageDraw.Draw(canvas)

    pad_x = int(W * 0.07)
    y = int(H * (0.045 if is_tablet else 0.055))
    eye_font = load_font("Inter-SemiBold.ttf", 24 if is_tablet else 28)
    title_font = load_font("Marcellus-Regular.ttf", 68 if is_tablet else 82)
    sub_font = load_font("Inter-Regular.ttf", 30 if is_tablet else 34)

    ew = draw.textlength(eyebrow, font=eye_font)
    draw.text(((W - ew) / 2, y), eyebrow, font=eye_font, fill=hex_rgba(tok["honey-text"]))
    y += int(eye_font.size * 1.6)

    for line in wrap_lines(draw, title, title_font, W - 2 * pad_x):
        lw = draw.textlength(line, font=title_font)
        draw.text(((W - lw) / 2, y), line, font=title_font, fill=hex_rgba(tok["ink"]))
        y += int(title_font.size * 1.15)

    y += int(title_font.size * 0.2)
    for line in wrap_lines(draw, subtitle, sub_font, W - 2 * pad_x):
        lw = draw.textlength(line, font=sub_font)
        draw.text(((W - lw) / 2, y), line, font=sub_font, fill=hex_rgba(tok["ink-muted"]))
        y += int(sub_font.size * 1.3)

    shot = Image.open(src).convert("RGBA")
    frame_top = y + int(H * 0.028)
    bezel = 18 if is_tablet else 18
    outer_r = 44 if is_tablet else 72
    inner_r = max(12, outer_r - bezel)

    avail_w = W - 2 * int(W * (0.06 if is_tablet else 0.085)) - 2 * bezel
    avail_h = H - frame_top - int(H * 0.03) - 2 * bezel
    scale = min(avail_w / shot.width, avail_h / shot.height)
    sw, sh = max(1, int(shot.width * scale)), max(1, int(shot.height * scale))
    shot = shot.resize((sw, sh), Image.Resampling.LANCZOS)

    fw, fh = sw + 2 * bezel, sh + 2 * bezel
    fx, fy = (W - fw) // 2, frame_top

    shadow = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    ImageDraw.Draw(shadow).rounded_rectangle(
        [fx, fy + 20, fx + fw, fy + fh + 20], radius=outer_r, fill=(0, 0, 0, 95 if theme == "light" else 160)
    )
    canvas = Image.alpha_composite(canvas, shadow.filter(ImageFilter.GaussianBlur(radius=30)))

    bezel_layer = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    bezel_fill = hex_rgba(tok["ink"]) if theme == "light" else hex_rgba(tok["surface"])
    ImageDraw.Draw(bezel_layer).rounded_rectangle(
        [fx, fy, fx + fw, fy + fh], radius=outer_r, fill=bezel_fill, outline=hex_rgba(tok["border-strong"]), width=3
    )
    canvas = Image.alpha_composite(canvas, bezel_layer)
    canvas.paste(shot, (fx + bezel, fy + bezel), rounded_mask((sw, sh), inner_r))

    out.parent.mkdir(parents=True, exist_ok=True)
    canvas.convert("RGB").save(out, format="PNG", optimize=True)


def main() -> int:
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("out_dir", type=Path, help="Output directory for Play Store assets")
    p.add_argument("shots_dir", nargs="?", type=Path, help="Optional directory of raw Android screenshots (out/android-shots)")
    args = p.parse_args()

    fg = args.out_dir / "feature-graphic.png"
    make_feature_graphic(fg)
    print(f"ok   {fg}")

    if args.shots_dir and args.shots_dir.is_dir():
        made = 0
        for device, out_name, src_name, theme, eyebrow, title, subtitle in PLAY_SLIDES:
            src = args.shots_dir / src_name
            if not src.exists():
                continue
            out = args.out_dir / device / out_name
            make_play_slide(src, out, device, theme, eyebrow, title, subtitle)
            print(f"ok   {out}")
            made += 1
        print(f"{made} Play slide(s) built")

    return 0


if __name__ == "__main__":
    raise SystemExit(main())
