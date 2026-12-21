#!/usr/bin/env python3
"""Builds Google Play Store visual assets from Styli's design tokens and fonts.

- Always generates the mandatory 1024x500 RGB Feature Graphic (feature-graphic.png)
  using Styli's honey Roman colonnade + Marcellus wordmark.
- Frames the seven hand-drawn Play Store cards for Phone (1080x1920), 7" Tablet and
  10" Tablet (both 1920x1200 landscape) with appstore_art's sketchy device outline,
  honey eyebrow pills, sketchy underlines and the canvas / constellation / waveform /
  popout compositions used by the App Store set.
- Every device gets the same sequence: 01-canvas, 02-nexus, 03-audire, 04-beyond,
  05-tabularium, 06-private-ai, 07-everything.
- Copies the Wear OS shots raw and square (384x384 or larger, no alpha) into wear/,
  never into the framed phone and tablet folders.

Usage:
  python3 android/tools/play_assets.py <out_dir> [raw_screenshots_dir]
"""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path
from PIL import Image, ImageDraw, ImageFont

REPO = Path(__file__).resolve().parents[2]
TOKENS_PATH = REPO / "design" / "tokens.json"
FONTS_DIR = REPO / "apple" / "Styli" / "Resources" / "Fonts"

sys.path.insert(0, str(REPO / "apple" / "tools"))
import appstore_art
import appstore_header

PLAY_SIZES = {
    "phone": (1080, 1920),
    "tablet7": (1920, 1200),
    "tablet": (1920, 1200),
}

PLAY_DEVICES = ("phone", "tablet7", "tablet")

# The watch set is Play's square Wear OS slot: raw screens, no frame, no bezel, no alpha.
# (output name, raw shot name inside the screenshots directory)
WEAR_MIN_SIZE = 384
WEAR_BG = (12, 11, 10)
WEAR_SHOTS = (
    ("01-wear-ready.png", "wear-ready.png"),
    ("02-wear-recording.png", "wear-recording.png"),
    ("03-wear-synced.png", "wear-synced.png"),
)

# (index, slug) — the exact card sequence every Play device gets.
PLAY_CARDS = (
    ("01", "canvas"),
    ("02", "nexus"),
    ("03", "audire"),
    ("04", "beyond"),
    ("05", "tabularium"),
    ("06", "private-ai"),
    ("07", "everything"),
)

CARD_THEME = {"canvas": "light", "nexus": "dark", "audire": "light", "tabularium": "light"}

CARD_COMPOSITION = {
    "canvas": "canvas",
    "nexus": "constellation",
    "audire": "waveform",
    "tabularium": "popout",
}

# Raw screenshot candidates per card: (theme, name stem) in preference order, looked up
# for the device's own prefix first and then for the other one.
CARD_SOURCES = {
    "canvas": (("light", "light-canvas"), ("light", "light-tabularium")),
    "nexus": (("dark", "dark-nexus"),),
    "audire": (("light", "light-audire-open"), ("light", "light-audire")),
    "tabularium": (("light", "light-tabularium"),),
    "private-ai": (("light", "light-local-ai"), ("dark", "dark-settings")),
}

POPOUT_SOURCES = (("light", "light-panel"),)

CARD_COPY = {
    "phone": {
        "canvas": ("CANVAS", "Write by hand or type\nin plain Markdown",
                   "Ink strokes become plain Markdown files you always own."),
        "nexus": ("NEXUS", "See how your\nideas connect",
                  "Explore linked notes and study Paths on a star-chart map."),
        "audire": ("AUDIRE", "Record & transcribe\non your device",
                   "On-device Whisper transcription — tap any word to replay."),
        "tabularium": ("TABULARIUM", "Every note\nin your vault",
                       "Notebooks, PDFs and Markdown files side by side."),
        "private-ai": ("PRIVATE AI", "Your notes stay\non your devices",
                       "the model runs at home"),
    },
    "tablet": {
        "canvas": ("CANVAS", "Handwriting & Markdown together",
                   "Low-latency stylus notebooks, PDFs and plain Markdown files."),
        "nexus": ("NEXUS", "Map every link across your vault",
                  "Explore related notes and curated study Paths on a star chart."),
        "audire": ("AUDIRE", "On-device lecture & meeting notes",
                   "Private Whisper transcription and speaker labels with zero cloud."),
        "tabularium": ("TABULARIUM", "Notebooks, PDFs and Markdown",
                       "Every note in one hand-drawn library."),
        "private-ai": ("PRIVATE AI", "Your notes stay on your devices",
                       "the model runs at home"),
    },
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


def _is_landscape(device: str) -> bool:
    W, H = PLAY_SIZES[device]
    return W > H


def _frame_device(device: str) -> str:
    """draw_handdrawn_device_frame keys off the Apple names for corner radius and camera."""
    return "iphone" if device == "phone" else "ipad"


def _shot_prefixes(device: str) -> tuple[str, ...]:
    """Tablets use tablet-* shots and degrade to the phone-* set when one is missing."""
    return ("tablet", "phone") if device in ("tablet7", "tablet") else ("phone",)


def _resolve_shot(
    shots_dir: Path | None, device: str, candidates: tuple[tuple[str, str], ...],
) -> tuple[Path, str] | None:
    if shots_dir is None:
        return None
    for prefix in _shot_prefixes(device):
        for theme, stem in candidates:
            path = shots_dir / f"{prefix}-{stem}.png"
            if path.is_file():
                return path, theme
    return None


def _card_copy(device: str, slug: str) -> tuple[str, str, str]:
    return CARD_COPY["tablet" if _is_landscape(device) else "phone"][slug]


def make_feature_graphic(out: Path) -> None:
    """1024x500 flattened RGB Feature Graphic: honey Roman colonnade + Marcellus 'Styli'."""
    # Render at 2x (2048x1000) and downsample for silky anti-aliased colonnade lines.
    bg, strokes, texts = appstore_header._build_header_scene(2048, 1000)
    frame = appstore_header.render_frame(bg, strokes, texts, appstore_header.DURATION)
    out.parent.mkdir(parents=True, exist_ok=True)
    frame.resize((1024, 500), Image.Resampling.LANCZOS).convert("RGB").save(out, format="PNG", optimize=True)


def _draw_ink_to_markdown_callout(
    canvas: Image.Image,
    rect: tuple[int, int, int, int],
    tok: dict[str, str],
    landscape: bool,
) -> Image.Image:
    """Honey curved arrow pointing into the page plus a Caveat 'ink -> Markdown' note."""
    W, H = canvas.size
    x0, y0 = rect[0], rect[1]
    honey = hex_rgba(tok["honey"], 230)

    art = Image.new("RGBA", (W * 2, H * 2), (0, 0, 0, 0))
    appstore_art.draw_curved_arrow(
        ImageDraw.Draw(art),
        ((x0 - W * 0.105) * 2, (y0 + H * 0.20) * 2),
        ((x0 - W * 0.010) * 2, (y0 + H * 0.225) * 2),
        ((x0 + W * 0.075) * 2, (y0 + H * 0.045) * 2),
        honey, width=10 if landscape else 8, seed=721,
    )
    canvas = Image.alpha_composite(canvas, art.resize((W, H), Image.Resampling.LANCZOS))

    draw = ImageDraw.Draw(canvas)
    cap_font = load_font("Caveat-SemiBold.ttf", max(28, int(H * 0.045)) if landscape else max(26, int(H * 0.030)))
    ty = y0 + H * 0.055
    for line in ("ink ->", "Markdown"):
        lw = draw.textlength(line, font=cap_font)
        draw.text((x0 - W * 0.105 + (W * 0.075 - lw) / 2.0, ty), line, font=cap_font, fill=hex_rgba(tok["ink"]))
        ty += int(cap_font.size * 1.05)
    return canvas


def make_play_slide(
    src: Path,
    out: Path,
    device: str,
    theme: str,
    eyebrow: str,
    title: str,
    subtitle: str,
    composition: str = "canvas",
    popout_src: Path | None = None,
) -> None:
    """Header copy over one hand-drawn card: the screenshot framed with a composition flourish."""
    W, H = PLAY_SIZES[device]
    landscape = W > H
    tok = load_tokens(theme)
    frame_w = hex_rgba(tok["ink"], 238)

    canvas = Image.new("RGBA", (W, H), hex_rgba(tok["bg"]))
    band = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    bdraw = ImageDraw.Draw(band)
    sr, sg, sb, _ = hex_rgba(tok["sidebar"])
    hr, hg, hb, _ = hex_rgba(tok["honey"])
    for y in range(int(H * 0.42)):
        bdraw.line([(0, y), (W, y)], fill=(sr, sg, sb, int(110 * (1 - y / (H * 0.42)))))
    bdraw.rectangle([0, 0, W, 14 if landscape else 12], fill=(hr, hg, hb, 235))
    canvas = Image.alpha_composite(canvas, band)

    draw = ImageDraw.Draw(canvas)

    pad_x = int(W * 0.07)
    eye_y = int(H * (0.045 if landscape else 0.052))
    eye_font = load_font("Inter-SemiBold.ttf", 24 if landscape else 28)
    title_font = load_font("Marcellus-Regular.ttf", 66 if landscape else 82)
    sub_font = load_font("Inter-Regular.ttf", 30 if landscape else 34)

    # Honey-tinted eyebrow pill
    ew = draw.textlength(eyebrow, font=eye_font)
    pill_px = 22 if landscape else 24
    pill_py = 8 if landscape else 9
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

    # Hand-drawn device outline, fitted into the box left and right of the composition's margin.
    frame_top = y + int(H * (0.030 if landscape else 0.028))
    if landscape:
        box = [int(W * 0.205), frame_top, int(W * 0.795), H - int(H * 0.025)]
    else:
        box = [int(W * 0.165), frame_top, int(W * 0.835), H - int(H * 0.025)]
    if composition == "constellation":
        shift = int(W * 0.03)
        box = [box[0] + shift, box[1], box[2] + shift, box[3]]

    shot = Image.open(src)
    shot.load()
    canvas, rect = appstore_art.draw_handdrawn_device_frame(
        canvas, shot, (box[0], box[1], box[2], box[3]),
        device=_frame_device(device), theme=theme,
        tilt=-2.2 if composition == "canvas" else (1.8 if composition == "waveform" else 0.0),
        crop_bottom=0.06 if composition == "canvas" else (0.05 if composition == "popout" else 0.0),
        seed=len(eyebrow) * 13, border_color=frame_w,
    )

    if composition == "canvas":
        canvas = _draw_ink_to_markdown_callout(canvas, rect, tok, landscape)
    elif composition == "constellation":
        canvas = appstore_art.draw_constellation_bleed(canvas, W, H, rect, seed=500)
    elif composition == "waveform":
        canvas = appstore_art.draw_waveform_bridge(canvas, rect, hex_rgba(tok["honey"], 235), seed=610)
    elif composition == "popout" and popout_src is not None:
        raw_card = Image.open(popout_src)
        raw_card.load()
        cw, ch = raw_card.size
        # Crop to the folder drawer strip so the pop-out card zooms in on Folders rather than a tiny full screen.
        crop_w = int(cw * (0.42 if cw > ch else 0.72))
        card = raw_card.crop((0, int(ch * 0.06), max(1, crop_w), int(ch * 0.78)))
        canvas = appstore_art.draw_popout_card(canvas, card, rect, theme=theme, border_color=frame_w, seed=640)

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


def write_card(out_dir: Path, shots_dir: Path | None, device: str, index: str, slug: str) -> Path | None:
    """Write one card (`<index>-<device>-<slug>.png`); None when its screenshot is missing."""
    out = out_dir / device / f"{index}-{device}-{slug}.png"
    tok = load_tokens("light")
    size = PLAY_SIZES[device]
    landscape = _is_landscape(device)

    if slug == "beyond":
        if landscape:
            appstore_art.make_beyond_landscape_poster(out, size, tok, hex_rgba, load_font)
        else:
            # The App Store's iPhone card, as it is: drawn at the iPhone's size, then set full height in the middle of
            # Play's wider honey card (its tone runs top to bottom only, so the sides meet it without a seam).
            apple = out.with_name(out.stem + "-apple.png")
            appstore_art.make_card_poster(apple, (1320, 2868), "beyond", tok, hex_rgba, load_font)
            W, H = size
            card = Image.open(apple).convert("RGBA")
            card = card.resize((round(card.width * H / card.height), H), Image.Resampling.LANCZOS)
            canvas = appstore_art._honey_canvas(W, H, tok, hex_rgba)
            canvas.alpha_composite(card, ((W - card.width) // 2, 0))
            canvas.convert("RGB").save(out, format="PNG", optimize=True)
            apple.unlink(missing_ok=True)
        return out

    if slug == "everything":
        if landscape:
            _make_tablet_everything_poster(out)
        else:
            appstore_art.make_everything_poster(out, size, tok, hex_rgba, load_font)
        return out

    found = _resolve_shot(shots_dir, device, CARD_SOURCES[slug])
    if found is None:
        return None
    src, _theme = found
    eyebrow, title, subtitle = _card_copy(device, slug)

    if slug == "private-ai":
        appstore_art.make_ai_atrium_amber_slide(
            src, out, size, tok, hex_rgba, load_font,
            device=_frame_device(device), eyebrow=eyebrow, title=title, subtitle=subtitle,
        )
        return out

    popout = _resolve_shot(shots_dir, device, POPOUT_SOURCES) if slug == "tabularium" else None
    make_play_slide(
        src, out, device, CARD_THEME[slug], eyebrow, title, subtitle,
        composition=CARD_COMPOSITION[slug],
        popout_src=popout[0] if popout else None,
    )
    return out


def export_wear_shots(shots_dir: Path, out_dir: Path) -> int:
    """Write the watch shots raw and square into `out_dir/wear`: 1:1, opaque RGB, full bleed."""
    shots_dir = Path(shots_dir)
    target = Path(out_dir) / "wear"
    written = 0
    for out_name, shot_name in WEAR_SHOTS:
        src = shots_dir / shot_name
        if not src.is_file():
            continue
        with Image.open(src) as shot:
            img = shot.convert("RGBA")
        side = min(img.size)
        left = (img.width - side) // 2
        top = (img.height - side) // 2
        img = img.crop((left, top, left + side, top + side))
        if side < WEAR_MIN_SIZE:
            img = img.resize((WEAR_MIN_SIZE, WEAR_MIN_SIZE), Image.Resampling.LANCZOS)
        # Play rejects alpha; the screen's own black shows through and the pixels stay full bleed.
        flat = Image.new("RGB", img.size, WEAR_BG)
        flat.paste(img, (0, 0), img)
        target.mkdir(parents=True, exist_ok=True)
        flat.save(target / out_name, format="PNG", optimize=True)
        written += 1
    return written


def build_play_assets(out_dir: Path, shots_dir: Path | None = None) -> list[Path]:
    """Write the Feature Graphic plus the seven cards for phone, tablet7 and tablet."""
    out_dir = Path(out_dir)
    fg = out_dir / "feature-graphic.png"
    make_feature_graphic(fg)
    written = [fg]
    for device in PLAY_DEVICES:
        for index, slug in PLAY_CARDS:
            out = write_card(out_dir, shots_dir, device, index, slug)
            if out is not None:
                written.append(out)
    return written


def main() -> int:
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("out_dir", type=Path, help="Output directory for Play Store assets")
    p.add_argument("shots_dir", nargs="?", type=Path, help="Optional directory of raw Android screenshots (out/android-shots)")
    args = p.parse_args()

    written = build_play_assets(args.out_dir, args.shots_dir)
    for path in written:
        print(f"ok   {path}")
    print(f"{len(written)} Play asset(s) built")

    # The watch pictures stay raw and square in their own folder, away from the framed phone and tablet cards.
    if args.shots_dir is not None and args.shots_dir.is_dir():
        wear = export_wear_shots(args.shots_dir, args.out_dir)
        print(f"{wear} Wear OS screenshot(s) built in {args.out_dir / 'wear'}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
