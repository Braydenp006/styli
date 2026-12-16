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

import appstore_art

REPO = Path(__file__).resolve().parents[2]
TOKENS_PATH = REPO / "design" / "tokens.json"
FONTS_DIR = REPO / "apple" / "Styli" / "Resources" / "Fonts"

SIZES = {
    "iphone": (1320, 2868),         # 6.9" iPhone (App Store Connect)
    "ipad": (2064, 2752),           # 13" iPad portrait
    "ipad-landscape": (2752, 2064), # 13" iPad landscape
}

# Maps CI's shot-*.png filenames to ordered App Store slides.
# Optional 8th item: (accent_kind, handwritten_callout) for sketchy honey flair.
SLIDES = [
    # iPhone 6.9"
    ("01-iphone-tabularium.png", "shot-tabularium.png", "iphone", "light",
     "TABULARIUM", "Write by hand or type\nin plain Markdown",
     "Notebooks, PDFs and standard Markdown files you always own.",
     ("underline", "handwritten or typed")),
    ("02-iphone-nexus.png", "shot-nexus.png", "iphone", "dark",
     "NEXUS", "See how your\nideas connect",
     "Explore linked notes and study Paths on a star-chart map.",
     ("constellation", "1,300+ linked notes")),
    ("03-iphone-audire.png", "shot-audire.png", "iphone", "light",
     "AUDIRE", "Record & transcribe\non your device",
     "Live transcription that stays private — tap any word to replay.",
     ("voice", "stays on your device")),
    ("04-iphone-panel.png", "shot-panel.png", "iphone", "light",
     "ORGANIZED", "Every folder a swipe\naway from any note",
     "Import from Notability, GoodNotes, Samsung Notes, Notion & PDFs.",
     ("underline", "all your notebooks")),
    ("05-iphone-settings.png", "shot-settings.png", "iphone", "dark",
     "PRIVATE BY DESIGN", "Your devices, your server,\nzero third-party cloud",
     "Works offline out of the box, or syncs through your own atrium.",
     ("nocloud", "zero cloud")),
    # iPad 13" portrait
    ("01-ipad-note.png", "shot-ipad-note.png", "ipad", "light",
     "APPLE PENCIL", "Natural handwriting,\ndiagrams and PDFs",
     "Pens, shapes, tables, charts and handwriting-to-Markdown AI.",
     ("underline", "real ink + local AI")),
    ("02-ipad-nexus.png", "shot-ipad-nexus-portrait.png", "ipad", "dark",
     "NEXUS", "Map every link\nacross your vault",
     "Switch between the constellation map and curated study Paths.",
     ("constellation", "star-chart map")),
    ("03-ipad-tabularium.png", "shot-ipad-tabularium-portrait.png", "ipad", "light",
     "TABULARIUM", "All your notebooks and\nMarkdown in one place",
     "Plain files in the Files app, with import from your old apps.",
     ("underline", "plain files you own")),
    ("04-ipad-audire.png", "shot-ipad-audire-portrait.png", "ipad", "light",
     "AUDIRE", "Record lectures and\nmeetings on-device",
     "Live transcription and speaker labels with zero cloud upload.",
     ("voice", "private transcripts")),
    ("05-ipad-note-dark.png", "shot-ipad-note-dark.png", "ipad", "dark",
     "DARK & LIGHT MODE", "Crafted for iPadOS\nand Liquid Glass",
     "Follows system appearance, Reduce Motion and VoiceOver.",
     ("underline", "light & dark paper")),
]

# Honey illustrated editorial posters generated without needing a simulator shot.
POSTERS = [
    ("06-iphone-everything.png", "iphone", "everything"),
    ("07-iphone-beyond.png", "iphone", "beyond"),
    ("08-iphone-private-ai.png", "iphone", "private-ai"),
    ("06-ipad-everything.png", "ipad", "everything"),
    ("07-ipad-pillars.png", "ipad", "triptych"),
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
    accent: tuple[str, str] | None = None,
) -> None:
    W, H = SIZES[device]
    tok = load_tokens(theme)

    canvas = Image.new("RGBA", (W, H), hex_rgba(tok["bg"]))
    draw = ImageDraw.Draw(canvas)

    # Subtle top-to-bottom warm tone band using Styli's sidebar token + faint honey glow.
    band = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    bdraw = ImageDraw.Draw(band)
    sr, sg, sb, _ = hex_rgba(tok["sidebar"])
    hr, hg, hb, _ = hex_rgba(tok["honey"])
    for y in range(int(H * 0.45)):
        a = int(110 * (1 - y / (H * 0.45)))
        bdraw.line([(0, y), (W, y)], fill=(sr, sg, sb, a))
    # Subtle warm honey accent bar at the very top edge
    bdraw.rectangle([0, 0, W, 14 if not device.startswith("ipad") else 18], fill=(hr, hg, hb, 235))
    canvas = Image.alpha_composite(canvas, band)

    if accent and accent[0] == "constellation":
        canvas = appstore_art.draw_constellation_bg(canvas, W, H, hex_rgba(tok["honey"]))

    draw = ImageDraw.Draw(canvas)

    is_ipad = device.startswith("ipad")
    pad_x = int(W * (0.08 if not is_ipad else 0.07))
    top_y = int(H * (0.055 if not is_ipad else 0.048))

    eye_font = load_font("Inter-SemiBold.ttf", 34 if not is_ipad else 38)
    title_font = load_font("Marcellus-Regular.ttf", 104 if not is_ipad else 112)
    sub_font = load_font("Inter-Regular.ttf", 44 if not is_ipad else 46)
    hand_font = load_font("Caveat-SemiBold.ttf", 56 if not is_ipad else 62)

    # Eyebrow pill in honey-tint with honey-text token
    eye_y = top_y
    eye_w = draw.textlength(eyebrow, font=eye_font)
    pill_px = 28 if not is_ipad else 34
    pill_py = 10 if not is_ipad else 12
    pill_x0 = (W - eye_w) / 2 - pill_px
    pill_x1 = (W + eye_w) / 2 + pill_px
    pill_y0 = eye_y - pill_py
    pill_y1 = eye_y + eye_font.size + pill_py + 4
    pill_layer = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    pdraw = ImageDraw.Draw(pill_layer)
    pdraw.rounded_rectangle(
        [pill_x0, pill_y0, pill_x1, pill_y1],
        radius=int((pill_y1 - pill_y0) / 2),
        fill=(hr, hg, hb, 44 if theme == "light" else 52),
        outline=(hr, hg, hb, 125 if theme == "light" else 145),
        width=2,
    )
    canvas = Image.alpha_composite(canvas, pill_layer)
    draw = ImageDraw.Draw(canvas)
    draw.text(((W - eye_w) / 2, eye_y), eyebrow, font=eye_font, fill=hex_rgba(tok["honey-text"]))

    # Headline in Marcellus
    y = eye_y + int(eye_font.size * 1.9)
    last_lw = 0.0
    for line in wrap_lines(draw, title, title_font, W - 2 * pad_x):
        lw = draw.textlength(line, font=title_font)
        last_lw = lw
        draw.text(((W - lw) / 2, y), line, font=title_font, fill=hex_rgba(tok["ink"]))
        y += int(title_font.size * 1.15)

    # Hand-drawn honey underline under the final headline line
    accent_color = hex_rgba(tok["honey"])
    accent_text = hex_rgba(tok["honey-text"])
    if last_lw > 0:
        ul_w = min(last_lw * 0.65, W * 0.44)
        appstore_art.draw_sketch_underline(
            draw, (W - ul_w) / 2, (W + ul_w) / 2, y + 6, accent_color,
            width=6 if not is_ipad else 7, seed=len(eyebrow) * 13,
        )

    # Subtitle in Inter muted
    y += int(title_font.size * 0.28)
    for line in wrap_lines(draw, subtitle, sub_font, W - 2 * pad_x):
        lw = draw.textlength(line, font=sub_font)
        draw.text(((W - lw) / 2, y), line, font=sub_font, fill=hex_rgba(tok["ink-muted"]))
        y += int(sub_font.size * 1.32)

    # Optional handwritten Caveat callout + sketchy honey arrow/doodle above the device
    if accent:
        akind, callout = accent
        y += int(H * 0.01)
        cw = draw.textlength(callout, font=hand_font)
        cx = (W - cw) / 2
        draw.text((cx, y), callout, font=hand_font, fill=accent_text)
        # Small sketchy doodle on the left + curved arrow on the right pointing down to the device
        if akind == "voice":
            appstore_art.draw_icon_voice(draw, cx - 54, y + hand_font.size * 0.62, 0.72, accent_color, 4)
        elif akind == "nocloud":
            appstore_art.draw_cloud(draw, cx - 56, y + hand_font.size * 0.60, 0.56, accent_color, 4, crossed=True, seed=91)
        arr_x = cx + cw + 22
        arr_y = y + hand_font.size * 0.58
        appstore_art.draw_curved_arrow(
            draw,
            (arr_x, arr_y),
            (arr_x + 42, arr_y + 18),
            (arr_x + 14, arr_y + 64),
            accent_color,
            width=5 if not is_ipad else 6,
            seed=len(callout) * 7,
        )
        y += int(hand_font.size * 1.15)

    # Device screenshot frame: hardware rim, deep black bezel, screenshot.
    shot = Image.open(src).convert("RGBA")
    frame_top = y + int(H * 0.03)
    frame_margin_x = int(W * (0.085 if not is_ipad else 0.065))

    if is_ipad:
        # iPad Pro: brushed aluminium rim, uniform black bezel.
        bezel, outer_r, inner_r, rim = 42, 76, 38, 9
        rim_fill, rim_hl, btn_fill = "#9C9892", "#CCC8C0", "#8A867F"
        protrude = 5
    else:
        # iPhone 16 Pro: titanium rim, titanium side buttons.
        bezel, outer_r, inner_r, rim = 26, 108, 84, 8
        rim_fill, rim_hl, btn_fill = "#7D7872", "#B5AFA6", "#6C6862"
        protrude = 6

    inset = bezel + rim
    avail_w = W - 2 * frame_margin_x - 2 * inset
    avail_h = H - frame_top - int(H * 0.03) - 2 * inset
    scale = min(avail_w / shot.width, avail_h / shot.height)
    sw, sh = max(1, int(shot.width * scale)), max(1, int(shot.height * scale))
    shot = shot.resize((sw, sh), Image.Resampling.LANCZOS)

    fw, fh = sw + 2 * bezel, sh + 2 * bezel
    fx = (W - fw) // 2
    fy = frame_top
    rx0, ry0, rx1, ry1 = fx - rim, fy - rim, fx + fw + rim, fy + fh + rim

    # Soft shadow behind the hardware frame
    shadow = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    sdraw = ImageDraw.Draw(shadow)
    sdraw.rounded_rectangle(
        [rx0, ry0 + 24, rx1, ry1 + 24],
        radius=outer_r + rim,
        fill=(0, 0, 0, 95 if theme == "light" else 160),
    )
    shadow = shadow.filter(ImageFilter.GaussianBlur(radius=36))
    canvas = Image.alpha_composite(canvas, shadow)

    # Hardware layer: protruding buttons, rim, bezel, bezel details.
    hw = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    h = ImageDraw.Draw(hw)
    rim_c, hl_c, btn_c = hex_rgba(rim_fill), hex_rgba(rim_hl), hex_rgba(btn_fill)

    buttons: list[list[int]] = []
    if is_ipad:
        # Power on the top-right edge, volume rocker on the right edge near the top.
        pw = int(fw * 0.075)
        buttons.append([fx + int(fw * 0.78), ry0 - protrude,
                        fx + int(fw * 0.78) + pw, ry0 + 10])
        vol_h = int(fh * 0.05)
        for off in (int(fh * 0.035), int(fh * 0.10)):
            buttons.append([rx1 - 10, fy + off, rx1 + protrude, fy + off + vol_h])
    else:
        # Left: Action, Volume Up, Volume Down. Right: Power.
        act_h = int(fh * 0.045)
        buttons.append([rx0 - protrude, fy + int(fh * 0.145), rx0 + 10,
                        fy + int(fh * 0.145) + act_h])
        for off in (int(fh * 0.215), int(fh * 0.305)):
            bh = int(fh * 0.072)
            buttons.append([rx0 - protrude, fy + off, rx0 + 10, fy + off + bh])
        buttons.append([rx1 - 10, fy + int(fh * 0.235), rx1 + protrude,
                        fy + int(fh * 0.235) + int(fh * 0.085)])

    for bx0, by0, bx1, by1 in buttons:
        h.rounded_rectangle([bx0, by0, bx1, by1], radius=min(8, (protrude + 10) // 2),
                            fill=btn_c, outline=hl_c, width=2)

    # Outer rim with highlight, then the deep black inner bezel.
    h.rounded_rectangle([rx0, ry0, rx1, ry1], radius=outer_r + rim, fill=rim_c,
                        outline=hl_c, width=3)
    h.rounded_rectangle([fx, fy, fx + fw, fy + fh], radius=outer_r,
                        fill=hex_rgba("#0B0B0D"), outline=(0, 0, 0, 90), width=2)

    if is_ipad:
        # Front camera lens dot centred in the top bezel.
        lr = max(4, int(sw * 0.006))
        lx, ly = fx + bezel + sw // 2, fy + bezel // 2
        h.ellipse([lx - lr, ly - lr, lx + lr, ly + lr], fill=hex_rgba("#101012"),
                  outline=hex_rgba("#2C2C30"), width=2)
    else:
        # Subtle top earpiece slit.
        slit_w, slit_h = int(sw * 0.14), max(4, int(sw * 0.006))
        sx = fx + bezel + (sw - slit_w) // 2
        sy = fy + (bezel - slit_h) // 2
        h.rounded_rectangle([sx, sy, sx + slit_w, sy + slit_h], radius=slit_h // 2,
                            fill=hex_rgba("#232326"))

    canvas = Image.alpha_composite(canvas, hw)

    # Paste rounded screenshot inside the bezel
    mask = rounded_mask((sw, sh), inner_r)
    canvas.paste(shot, (fx + bezel, fy + bezel), mask)
    draw = ImageDraw.Draw(canvas)

    if not is_ipad:
        # Dynamic Island pill with front camera lens and glint.
        di_w = int(sw * 0.285)
        di_h = int(sw * 0.082)
        di_x = fx + bezel + (sw - di_w) // 2
        di_y = fy + bezel + int(sw * 0.026)
        draw.rounded_rectangle([di_x, di_y, di_x + di_w, di_y + di_h],
                               radius=di_h // 2, fill=hex_rgba("#08080A"))
        lens_r = max(3, int(di_h * 0.28))
        lens_cx = di_x + int(di_w * 0.70)
        lens_cy = di_y + di_h // 2
        draw.ellipse([lens_cx - lens_r, lens_cy - lens_r,
                      lens_cx + lens_r, lens_cy + lens_r], fill=hex_rgba("#182032"))
        glint_r = max(1, lens_r // 3)
        gx = lens_cx - max(1, lens_r // 2)
        gy = lens_cy - max(1, lens_r // 2)
        draw.ellipse([gx - glint_r, gy - glint_r, gx + glint_r, gy + glint_r],
                     fill=hex_rgba("#4B6D9B"))

    out.parent.mkdir(parents=True, exist_ok=True)
    # App Store Connect requires flattened RGB (no alpha channel).
    canvas.convert("RGB").save(out, format="PNG", optimize=True)


def make_poster(out: Path, device: str, kind: str) -> None:
    """Build a honey editorial poster slide (no simulator screenshot required)."""
    size = SIZES[device]
    tok = load_tokens("light")
    if kind == "everything":
        appstore_art.make_everything_poster(out, size, tok, hex_rgba, load_font)
    elif kind == "triptych":
        appstore_art.make_triptych_poster(out, size, tok, hex_rgba, load_font)
    else:
        appstore_art.make_card_poster(out, size, kind, tok, hex_rgba, load_font)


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
    devices_built: set[str] = set()
    for out_name, src_name, device, theme, eyebrow, title, subtitle, accent in SLIDES:
        src = args.shots_dir / src_name
        if not src.exists():
            continue
        out = args.out_dir / device / out_name
        make_slide(src, out, device, theme, eyebrow, title, subtitle, accent=accent)
        print(f"ok   {out}")
        devices_built.add(device)
        made += 1

    for out_name, device, kind in POSTERS:
        if devices_built and device not in devices_built:
            continue
        out = args.out_dir / device / out_name
        make_poster(out, device, kind)
        print(f"ok   {out}")
        made += 1

    print(f"{made} slide(s) built")
    return 0 if made > 0 else 1


if __name__ == "__main__":
    raise SystemExit(main())
