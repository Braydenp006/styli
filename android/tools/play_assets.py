#!/usr/bin/env python3
"""Builds Google Play Store visual assets from Styli's design tokens and fonts.

- Always generates the mandatory 1024x500 RGB Feature Graphic (feature-graphic.png).
- Optionally frames Android phone (1080x1920) and 10" tablet (1920x1200) screenshots
  when a source screenshots directory is provided.

Usage:
  python3 android/tools/play_assets.py <out_dir> [raw_screenshots_dir]
"""

from __future__ import annotations

import argparse
import json
import math
from pathlib import Path
from PIL import Image, ImageDraw, ImageFilter, ImageFont

REPO = Path(__file__).resolve().parents[2]
TOKENS_PATH = REPO / "design" / "tokens.json"
FONTS_DIR = REPO / "apple" / "Styli" / "Resources" / "Fonts"

PLAY_SIZES = {
    "phone": (1080, 1920),
    "tablet": (1920, 1200),
}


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


def make_feature_graphic(out: Path) -> None:
    """1024x500 flattened RGB Feature Graphic using Styli's dark ink palette and constellation motif."""
    W, H = 1024, 500
    tok = load_tokens("dark")

    canvas = Image.new("RGBA", (W, H), hex_rgba(tok["bg"]))
    draw = ImageDraw.Draw(canvas)

    # Subtle radial-style warm glow on the right side behind the constellation motif
    glow = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    gdraw = ImageDraw.Draw(glow)
    hr, hg, hb, _ = hex_rgba(tok["honey"])
    for r in range(260, 0, -8):
        alpha = int(28 * (1 - r / 260))
        gdraw.ellipse([760 - r, 250 - r, 760 + r, 250 + r], fill=(hr, hg, hb, alpha))
    canvas = Image.alpha_composite(canvas, glow)
    draw = ImageDraw.Draw(canvas)

    # Subtle Nexus constellation motif on the right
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
    # Honey highlight path across three nodes
    draw.line([(nodes[0][0], nodes[0][1]), (nodes[4][0], nodes[4][1]), (nodes[8][0], nodes[8][1])],
              fill=hex_rgba(tok["honey"], 210), width=3)
    for x, y, r, col in nodes:
        draw.ellipse([x - r, y - r, x + r, y + r], fill=hex_rgba(col))

    # Left-side typography
    eyebrow_font = load_font("Inter-SemiBold.ttf", 20)
    title_font = load_font("Marcellus-Regular.ttf", 92)
    sub_font = load_font("Inter-Regular.ttf", 26)

    x0 = 72
    draw.text((x0, 118), "PRIVATE INK, MARKDOWN & AUDIO", font=eyebrow_font, fill=hex_rgba(tok["honey"]))
    draw.text((x0, 152), "Styli", font=title_font, fill=hex_rgba(tok["ink"]))
    draw.text((x0, 272), "Handwrite on tablet, type in plain Markdown,", font=sub_font, fill=hex_rgba(tok["ink-muted"]))
    draw.text((x0, 308), "and transcribe on-device — with zero cloud.", font=sub_font, fill=hex_rgba(tok["ink-muted"]))

    # Subtle bottom hairline
    draw.rectangle([x0, 372, x0 + 96, 376], fill=hex_rgba(tok["honey"]))

    out.parent.mkdir(parents=True, exist_ok=True)
    canvas.convert("RGB").save(out, format="PNG", optimize=True)


def main() -> int:
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("out_dir", type=Path, help="Output directory for Play Store assets")
    p.add_argument("shots_dir", nargs="?", type=Path, help="Optional directory of raw Android screenshots")
    args = p.parse_args()

    fg = args.out_dir / "feature-graphic.png"
    make_feature_graphic(fg)
    print(f"ok   {fg}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
