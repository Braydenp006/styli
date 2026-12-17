#!/usr/bin/env python3
"""Builds Google Play Store visual assets from Styli's design tokens and fonts.

- Always generates the mandatory 1024x500 RGB Feature Graphic (feature-graphic.png)
  using Styli's honey Roman colonnade + Marcellus wordmark.
- Frames Phone (1080x1920) and 10" Tablet (1920x1200) Play Store slides with realistic
  Android hardware frames, honey eyebrow pills, sketchy underlines, and the asymmetrical
  Nexus star-chart backdrop.
- Appends honey editorial posters (matching the App Store Connect set) for both Phone
  and 10" Tablet.

Usage:
  python3 android/tools/play_assets.py <out_dir> [raw_screenshots_dir]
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

sys.path.insert(0, str(REPO / "apple" / "tools"))
import appstore_art
import appstore_header

PLAY_SIZES = {
    "phone": (1080, 1920),
    "tablet": (1920, 1200),
}

PLAY_SLIDES = [
    # Phone (1080x1920)
    ("phone", "01-phone-tabularium.png", "phone-light-tabularium.png", "light",
     "TABULARIUM", "Write by hand or type\nin plain Markdown",
     "Notebooks, PDFs and standard Markdown files you always own.", None),
    ("phone", "02-phone-nexus.png", "phone-dark-nexus.png", "dark",
     "NEXUS", "See how your\nideas connect",
     "Explore linked notes and study Paths on a star-chart map.", "constellation"),
    ("phone", "03-phone-audire.png", "phone-light-audire.png", "light",
     "AUDIRE", "Record & transcribe\non your device",
     "On-device Whisper transcription — tap any word to replay.", None),
    ("phone", "04-phone-settings.png", "phone-dark-settings.png", "dark",
     "PRIVATE BY DESIGN", "Your devices, your server,\nzero third-party cloud",
     "Works offline out of the box, or syncs through your own atrium.", None),
    # 10" Tablet landscape (1920x1200)
    ("tablet", "01-tablet-tabularium.png", "tablet-light-tabularium.png", "light",
     "TABULARIUM", "Handwriting & Markdown together",
     "Low-latency stylus notebooks, PDFs and plain Markdown files.", None),
    ("tablet", "02-tablet-nexus.png", "tablet-dark-nexus.png", "dark",
     "NEXUS", "Map every link across your vault",
     "Explore related notes and curated study Paths on a star chart.", "constellation"),
    ("tablet", "03-tablet-audire.png", "tablet-light-audire.png", "light",
     "AUDIRE", "On-device lecture & meeting notes",
     "Private Whisper transcription and speaker labels with zero cloud.", None),
    ("tablet", "04-tablet-settings.png", "tablet-dark-settings.png", "dark",
     "SELF-HOSTED SYNC", "Your devices, zero third-party cloud",
     "Sync over Wi-Fi or VPN through your own atrium — no Play Services.", None),
]

PLAY_POSTERS = [
    ("phone", "05-phone-everything.png", "everything"),
    ("phone", "06-phone-beyond.png", "beyond"),
    ("phone", "07-phone-private-ai.png", "private-ai"),
    ("tablet", "05-tablet-everything.png", "everything-landscape"),
    ("tablet", "06-tablet-pillars.png", "triptych-landscape"),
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
    """1024x500 flattened RGB Feature Graphic: honey Roman colonnade + Marcellus 'Styli'."""
    # Render at 2x (2048x1000) and downsample for silky anti-aliased colonnade lines.
    bg, strokes, texts = appstore_header._build_header_scene(2048, 1000)
    frame = appstore_header.render_frame(bg, strokes, texts, appstore_header.DURATION)
    out.parent.mkdir(parents=True, exist_ok=True)
    frame.resize((1024, 500), Image.Resampling.LANCZOS).convert("RGB").save(out, format="PNG", optimize=True)


def make_play_slide(
    src: Path,
    out: Path,
    device: str,
    theme: str,
    eyebrow: str,
    title: str,
    subtitle: str,
    accent: str | None = None,
) -> None:
    W, H = PLAY_SIZES[device]
    tok = load_tokens(theme)
    is_tablet = device == "tablet"

    canvas = Image.new("RGBA", (W, H), hex_rgba(tok["bg"]))
    band = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    bdraw = ImageDraw.Draw(band)
    sr, sg, sb, _ = hex_rgba(tok["sidebar"])
    hr, hg, hb, _ = hex_rgba(tok["honey"])
    for y in range(int(H * 0.42)):
        bdraw.line([(0, y), (W, y)], fill=(sr, sg, sb, int(110 * (1 - y / (H * 0.42)))))
    bdraw.rectangle([0, 0, W, 12 if not is_tablet else 14], fill=(hr, hg, hb, 235))
    canvas = Image.alpha_composite(canvas, band)

    if accent == "constellation":
        canvas = appstore_art.draw_constellation_bg(canvas, W, H, hex_rgba(tok["honey"]))

    draw = ImageDraw.Draw(canvas)

    pad_x = int(W * 0.07)
    eye_y = int(H * (0.045 if is_tablet else 0.052))
    eye_font = load_font("Inter-SemiBold.ttf", 24 if is_tablet else 28)
    title_font = load_font("Marcellus-Regular.ttf", 66 if is_tablet else 82)
    sub_font = load_font("Inter-Regular.ttf", 30 if is_tablet else 34)

    # Honey-tinted eyebrow pill
    ew = draw.textlength(eyebrow, font=eye_font)
    pill_px = 22 if is_tablet else 24
    pill_py = 8 if is_tablet else 9
    pill_layer = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    ImageDraw.Draw(pill_layer).rounded_rectangle(
        [(W - ew) / 2 - pill_px, eye_y - pill_py, (W + ew) / 2 + pill_px, eye_y + eye_font.size + pill_py + 4],
        radius=int((eye_font.size + 2 * pill_py + 4) / 2),
        fill=(hr, hg, hb, 44 if theme == "light" else 52),
        outline=(hr, hg, hb, 125 if theme == "light" else 145),
        width=2,
    )
    canvas = Image.alpha_composite(canvas, pill_layer)
    draw = ImageDraw.Draw(canvas)
    draw.text(((W - ew) / 2, eye_y), eyebrow, font=eye_font, fill=hex_rgba(tok["honey-text"]))

    y = eye_y + int(eye_font.size * 1.85)
    last_lw = 0.0
    for line in wrap_lines(draw, title, title_font, W - 2 * pad_x):
        lw = draw.textlength(line, font=title_font)
        last_lw = lw
        draw.text(((W - lw) / 2, y), line, font=title_font, fill=hex_rgba(tok["ink"]))
        y += int(title_font.size * 1.15)

    # Hand-drawn honey underline under headline
    if last_lw > 0:
        ul_w = min(last_lw * 0.62, W * 0.42)
        appstore_art.draw_sketch_underline(
            draw, (W - ul_w) / 2, (W + ul_w) / 2, y + 5, hex_rgba(tok["honey"]),
            width=5, seed=len(eyebrow) * 11,
        )

    y += int(title_font.size * 0.26)
    for line in wrap_lines(draw, subtitle, sub_font, W - 2 * pad_x):
        lw = draw.textlength(line, font=sub_font)
        draw.text(((W - lw) / 2, y), line, font=sub_font, fill=hex_rgba(tok["ink-muted"]))
        y += int(sub_font.size * 1.3)

    # Hardware-accurate Android phone (Pixel) / tablet frame
    shot = Image.open(src).convert("RGBA")
    frame_top = y + int(H * 0.028)
    if is_tablet:
        bezel, outer_r, inner_r, rim = 28, 48, 22, 7
        rim_fill, rim_hl, btn_fill = "#9C9892", "#CCC8C0", "#8A867F"
        protrude = 4
    else:
        bezel, outer_r, inner_r, rim = 20, 78, 60, 6
        rim_fill, rim_hl, btn_fill = "#7D7872", "#B5AFA6", "#6C6862"
        protrude = 5

    inset = bezel + rim
    avail_w = W - 2 * int(W * (0.06 if is_tablet else 0.085)) - 2 * inset
    avail_h = H - frame_top - int(H * 0.03) - 2 * inset
    scale = min(avail_w / shot.width, avail_h / shot.height)
    sw, sh = max(1, int(shot.width * scale)), max(1, int(shot.height * scale))
    shot = shot.resize((sw, sh), Image.Resampling.LANCZOS)

    fw, fh = sw + 2 * bezel, sh + 2 * bezel
    fx, fy = (W - fw) // 2, frame_top
    rx0, ry0, rx1, ry1 = fx - rim, fy - rim, fx + fw + rim, fy + fh + rim

    shadow = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    ImageDraw.Draw(shadow).rounded_rectangle(
        [rx0, ry0 + 20, rx1, ry1 + 20], radius=outer_r + rim, fill=(0, 0, 0, 95 if theme == "light" else 160)
    )
    canvas = Image.alpha_composite(canvas, shadow.filter(ImageFilter.GaussianBlur(radius=30)))

    hw = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    hd = ImageDraw.Draw(hw)
    rim_c, hl_c, btn_c = hex_rgba(rim_fill), hex_rgba(rim_hl), hex_rgba(btn_fill)

    buttons: list[list[int]] = []
    if is_tablet:
        # Landscape tablet: Power & Volume buttons on top-right edge
        buttons.append([fx + int(fw * 0.80), ry0 - protrude, fx + int(fw * 0.86), ry0 + 8])
        buttons.append([fx + int(fw * 0.68), ry0 - protrude, fx + int(fw * 0.77), ry0 + 8])
    else:
        # Android phone: Power + Volume rocker on right edge
        buttons.append([rx1 - 8, fy + int(fh * 0.22), rx1 + protrude, fy + int(fh * 0.29)])
        buttons.append([rx1 - 8, fy + int(fh * 0.32), rx1 + protrude, fy + int(fh * 0.44)])

    for bx0, by0, bx1, by1 in buttons:
        hd.rounded_rectangle([bx0, by0, bx1, by1], radius=4, fill=btn_c, outline=hl_c, width=2)

    hd.rounded_rectangle([rx0, ry0, rx1, ry1], radius=outer_r + rim, fill=rim_c, outline=hl_c, width=2)
    hd.rounded_rectangle([fx, fy, fx + fw, fy + fh], radius=outer_r, fill=hex_rgba("#0B0B0D"))

    if is_tablet:
        # Centered landscape webcam dot in top bezel
        lr = max(4, int(bezel * 0.22))
        lx, ly = fx + bezel + sw // 2, fy + bezel // 2
        hd.ellipse([lx - lr, ly - lr, lx + lr, ly + lr], fill=hex_rgba("#182032"), outline=hex_rgba("#38383C"), width=1)
    else:
        # Subtle earpiece slit in top bezel
        slit_w, slit_h = int(sw * 0.14), max(3, int(sw * 0.005))
        sx = fx + bezel + (sw - slit_w) // 2
        sy = fy + (bezel - slit_h) // 2
        hd.rounded_rectangle([sx, sy, sx + slit_w, sy + slit_h], radius=slit_h // 2, fill=hex_rgba("#232326"))

    canvas = Image.alpha_composite(canvas, hw)
    canvas.paste(shot, (fx + bezel, fy + bezel), rounded_mask((sw, sh), inner_r))

    if not is_tablet:
        # Subtle Android punch-hole camera centered near top of the screen
        d = ImageDraw.Draw(canvas)
        pr = max(8, int(sw * 0.022))
        px = fx + bezel + sw // 2
        py = fy + bezel + int(sw * 0.048)
        d.ellipse([px - pr, py - pr, px + pr, py + pr], fill=hex_rgba("#0B0B0D"))
        lr = max(3, pr // 2)
        d.ellipse([px - lr, py - lr, px + lr, py + lr], fill=hex_rgba("#182032"))

    out.parent.mkdir(parents=True, exist_ok=True)
    canvas.convert("RGB").save(out, format="PNG", optimize=True)


def _make_tablet_everything_poster(out: Path) -> None:
    """1920x1200 landscape honey poster: 'Every way you think, kept at home.' + 6 sketchy icons + atrium."""
    W, H = PLAY_SIZES["tablet"]
    tok = load_tokens("light")
    canvas = appstore_art._honey_canvas(W, H, tok, hex_rgba)
    ink = hex_rgba(tok["on-honey"], 255)
    art = Image.new("RGBA", (W * 2, H * 2), (0, 0, 0, 0))
    ad = ImageDraw.Draw(art)
    draw = ImageDraw.Draw(canvas)

    title_font = load_font("Marcellus-Regular.ttf", 118)
    item_font = load_font("Marcellus-Regular.ttf", 64)
    cap_font = load_font("Caveat-SemiBold.ttf", 52)

    lx = int(W * 0.068)
    y = int(H * 0.14)
    lines = ("Every way", "you think,", "kept at home.")
    for line in lines:
        draw.text((lx, y), line, font=title_font, fill=ink)
        y += int(title_font.size * 1.12)

    ul_w = draw.textlength(lines[-1], font=title_font)
    appstore_art.draw_sketch_underline(ad, lx * 2, (lx + ul_w * 0.94) * 2, (y + 18) * 2, ink, width=10, seed=601)

    # Hand-drawn atrium below headline on the left
    appstore_art.draw_atrium(ad, int(W * 0.19) * 2, int(H * 0.78) * 2, 2.2 * 2.0, ink, width=10, seed=650)
    draw.text((lx, int(H * 0.89)), "plain files on your own devices", font=cap_font, fill=ink)

    # 2x3 grid of hand-drawn icons on the right half
    items = [
        (appstore_art.draw_icon_ink, "Ink"),
        (appstore_art.draw_icon_voice, "Voice"),
        (appstore_art.draw_icon_reading, "Reading"),
        (appstore_art.draw_icon_typing, "Typing"),
        (appstore_art.draw_icon_ai, "Local AI"),
        (appstore_art.draw_icon_backups, "Backups"),
    ]
    col_x = [int(W * 0.54), int(W * 0.77)]
    row_y = [int(H * 0.24), int(H * 0.50), int(H * 0.76)]
    for idx, (fn, label) in enumerate(items):
        col, row = idx % 2, idx // 2
        cx, cy = col_x[col], row_y[row]
        fn(ad, cx * 2, cy * 2, 1.35 * 2.0, ink, 9)
        bbox = draw.textbbox((0, 0), label, font=item_font)
        th = bbox[3] - bbox[1]
        draw.text((cx + 95, cy - th / 2 - bbox[1]), label, font=item_font, fill=ink)

    canvas = Image.alpha_composite(canvas, art.resize((W, H), Image.Resampling.LANCZOS))
    out.parent.mkdir(parents=True, exist_ok=True)
    canvas.convert("RGB").save(out, format="PNG", optimize=True)


def _make_tablet_triptych_poster(out: Path) -> None:
    """1920x1200 landscape 3-card honey poster: Beyond one device / Ink, voice & typing / Private local AI."""
    W, H = PLAY_SIZES["tablet"]
    tok = load_tokens("light")
    canvas = appstore_art._honey_canvas(W, H, tok, hex_rgba)
    ink = hex_rgba(tok["on-honey"], 255)
    art = Image.new("RGBA", (W * 2, H * 2), (0, 0, 0, 0))
    ad = ImageDraw.Draw(art)
    draw = ImageDraw.Draw(canvas)

    card_font = load_font("Marcellus-Regular.ttf", 62)
    outer_x = int(W * 0.05)
    gap = int(W * 0.032)
    card_w = (W - 2 * outer_x - 2 * gap) // 3
    card_top = int(H * 0.085)
    card_h = int(H * 0.83)

    cards = [
        ("Beyond\none device", appstore_art.draw_beyond_mesh, 1.02, 800),
        ("Ink, voice\n& typing", appstore_art.draw_stylus_and_wave, 1.24, 840),
        ("Private\nlocal AI", appstore_art.draw_atrium_no_cloud, 1.18, 880),
    ]
    for idx, (title, fn, sc, seed) in enumerate(cards):
        cx0 = outer_x + idx * (card_w + gap)
        appstore_art.draw_sketch_rrect(ad, cx0 * 2, card_top * 2, card_w * 2, card_h * 2,
                                       r=90, color=ink, width=9, seed=seed, wobble=2.6)
        ty = card_top + int(card_h * 0.085)
        for line in title.split("\n"):
            lw = draw.textlength(line, font=card_font)
            draw.text((cx0 + (card_w - lw) / 2, ty), line, font=card_font, fill=ink)
            ty += int(card_font.size * 1.15)
        fn(ad, (cx0 + card_w / 2) * 2, (card_top + card_h * 0.62) * 2, sc * 2.0, ink, width=9, seed=seed + 5)

    canvas = Image.alpha_composite(canvas, art.resize((W, H), Image.Resampling.LANCZOS))
    out.parent.mkdir(parents=True, exist_ok=True)
    canvas.convert("RGB").save(out, format="PNG", optimize=True)


def make_play_poster(out: Path, device: str, kind: str) -> None:
    tok = load_tokens("light")
    if kind == "everything":
        appstore_art.make_everything_poster(out, PLAY_SIZES[device], tok, hex_rgba, load_font)
    elif kind == "everything-landscape":
        _make_tablet_everything_poster(out)
    elif kind == "triptych-landscape":
        _make_tablet_triptych_poster(out)
    else:
        # Render phone honey card at 1320x2868 proportions or directly at 1080x1920
        appstore_art.make_card_poster(out, PLAY_SIZES[device], kind, tok, hex_rgba, load_font)


def main() -> int:
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("out_dir", type=Path, help="Output directory for Play Store assets")
    p.add_argument("shots_dir", nargs="?", type=Path, help="Optional directory of raw Android screenshots (out/android-shots)")
    args = p.parse_args()

    fg = args.out_dir / "feature-graphic.png"
    make_feature_graphic(fg)
    print(f"ok   {fg}")

    devices_built: set[str] = set()
    made = 0
    if args.shots_dir and args.shots_dir.is_dir():
        for device, out_name, src_name, theme, eyebrow, title, subtitle, accent in PLAY_SLIDES:
            src = args.shots_dir / src_name
            if not src.exists():
                continue
            out = args.out_dir / device / out_name
            make_play_slide(src, out, device, theme, eyebrow, title, subtitle, accent=accent)
            print(f"ok   {out}")
            devices_built.add(device)
            made += 1

    for device, out_name, kind in PLAY_POSTERS:
        if devices_built and device not in devices_built:
            continue
        out = args.out_dir / device / out_name
        make_play_poster(out, device, kind)
        print(f"ok   {out}")
        made += 1

    print(f"{made} Play slide(s) built")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
