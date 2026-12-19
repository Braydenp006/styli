#!/usr/bin/env python3
"""Composite raw iOS simulator screenshots into App Store Connect marketing cards.

Reads Styli's official colours from design/tokens.json and bundled fonts from
apple/Styli/Resources/Fonts/. Every device gets the same seven-card story in
order 01..07 — canvas, nexus, audire, beyond, tabularium, private AI, closing —
drawn with appstore_art's hand-drawn device frame rather than a glossy hardware
bezel. Outputs flattened RGB PNGs (no alpha) at Apple's required 6.9" iPhone
(1320x2868) and 13" iPad (2064x2752) resolutions.

Usage:
  # Batch mode (from CI's apple/Styli/screenshots/ directory):
  python3 apple/tools/appstore_shots.py apple/Styli/screenshots out/appstore

  # Single card:
  python3 apple/tools/appstore_shots.py --single shot.png --out card.png \
    --device iphone --theme light --layout canvas \
    --eyebrow "INK & MARKDOWN" --title "Write by hand or type\nin plain Markdown" \
    --subtitle "Handwriting becomes clean Markdown."
"""

from __future__ import annotations

import argparse
import json
import shutil
import sys
from dataclasses import dataclass, field
from pathlib import Path
from PIL import Image, ImageDraw, ImageFont

import appstore_art

REPO = Path(__file__).resolve().parents[2]
TOKENS_PATH = REPO / "design" / "tokens.json"
FONTS_DIR = REPO / "apple" / "Styli" / "Resources" / "Fonts"

SIZES = {
    "iphone": (1320, 2868),         # 6.9" iPhone (App Store Connect)
    "ipad": (2064, 2752),           # 13" iPad portrait
    "ipad-landscape": (2752, 2064), # 13" iPad landscape
    "iphone-duo": (2007, 2853),     # 7.6" iPhone Duo unfolded inner display (APP_IPHONE_DUO)
    "iphone-duo-inner": (2007, 2853),
    "iphone-duo-outer": (1398, 2034), # 5.4" iPhone Duo folded cover display (APP_IPHONE_DUO)
}

# Watch screenshots are uploaded raw as captured: no frame, background or text is added.
WATCH_SIZES = ((416, 496), (422, 514))

# Messages screenshots come from the iMessage workflow (.github/workflows/imessage.yml), which drives Messages in the
# simulator; older hand-captured ones are
# committed under apple/StyliMessages/screenshots/{iphone,ipad}/. They are only validated here.
IMESSAGE_SIZES = {
    "iphone": ((1290, 2796), (1320, 2868)),   # 6.7" and 6.9" iPhone
    "ipad": ((2064, 2752), (2048, 2732)),     # 13" iPad portrait
}

WATCH_SHOTS = (
    ("01-watch-ready.png", "shot-watch-ready.png"),
    ("02-watch-recording.png", "shot-watch-recording.png"),
    ("03-watch-synced.png", "shot-watch-synced.png"),
)

# Compositions: how the hand-drawn frame sits on the card.
# ``margin`` is the horizontal slack around the frame (fraction of W), ``shift``
# slides it off centre, ``crop_bottom`` trims tab bars and lets it run to the edge.
LAYOUTS = ("canvas", "constellation", "popout", "waveform", "fold-pair")

GEOMETRY = {
    "canvas":        {"tilt": -2.2, "crop_bottom": 0.06, "shift": 0.00},
    "constellation": {"tilt": 0.0,  "crop_bottom": 0.00, "shift": 0.03},
    "waveform":      {"tilt": 1.4,  "crop_bottom": 0.00, "shift": -0.048},
    "popout":        {"tilt": 0.0,  "crop_bottom": 0.05, "shift": 0.00},
    "fold-pair":     {"tilt": -1.5, "crop_bottom": 0.04, "shift": -0.06},
}

POSTER_LAYOUTS = ("beyond", "everything")


@dataclass(frozen=True)
class Card:
    """One card of the sequence. ``sources`` are preferred-first capture names."""

    slug: str
    layout: str
    theme: str
    eyebrow: str
    title: str
    subtitle: str
    sources: tuple[str, ...] = field(default_factory=tuple)
    popout_sources: tuple[str, ...] = field(default_factory=tuple)
    frame_device: str | None = None  # optional override (e.g. iphone-duo-inner / iphone-duo-outer)

    @property
    def has_ui(self) -> bool:
        """False for the two illustrated cards that carry no screenshot."""
        return self.layout not in POSTER_LAYOUTS


# One story per device, always seven cards in order 01..07.
SEQUENCE: dict[str, tuple[Card, ...]] = {
    "iphone": (
        Card("canvas", "canvas", "light", "INK & MARKDOWN",
             "Write by hand or type\nin plain Markdown",
             "Pens, shapes and PDFs; the AI turns ink into Markdown.",
             ("shot-note.png", "shot-tabularium.png")),
        Card("nexus", "constellation", "dark", "NEXUS",
             "See how your\nideas connect",
             "Explore linked notes and study Paths on a star-chart map.",
             ("shot-nexus.png",)),
        Card("audire", "waveform", "light", "AUDIRE",
             "Record & transcribe\non your device",
             "Live transcription that stays private — tap any word to replay.",
             ("shot-audire-open.png", "shot-audire.png")),
        Card("beyond", "beyond", "light", "BEYOND ONE DEVICE",
             "Handwrite here,\nread it everywhere",
             "Tablet, phone, laptop and your own atrium, kept in step."),
        Card("tabularium", "popout", "light", "TABULARIUM",
             "Every folder one swipe\naway from any note",
             "Notebooks, PDFs and Markdown files you always own.",
             ("shot-tabularium.png",), ("shot-panel.png",)),
        Card("private-ai", "private-ai", "light", "PRIVATE BY DESIGN",
             "Your AI and your\natrium, both at home",
             "On-device AI, your own atrium.",
             ("shot-local-ai.png", "shot-settings.png")),
        Card("everything", "everything", "light", "STYLI",
             "Every way you think,\nkept at home",
             "Every way you think, kept at home."),
    ),
    "ipad": (
        Card("canvas", "canvas", "light", "INK & MARKDOWN",
             "Write by hand or type\nin plain Markdown",
             "Pens, shapes, tables and PDFs; the AI turns ink into Markdown.",
             ("shot-ipad-note.png", "shot-ipad-tabularium-portrait.png")),
        Card("nexus", "constellation", "dark", "NEXUS",
             "Map every link\nacross your vault",
             "Switch between the constellation map and curated study Paths.",
             ("shot-ipad-nexus-portrait.png",)),
        Card("audire", "waveform", "light", "AUDIRE",
             "Record lectures\non-device",
             "Live transcription and speaker labels with zero cloud upload.",
             ("shot-ipad-audire-open.png", "shot-ipad-audire-portrait.png")),
        Card("beyond", "beyond", "light", "BEYOND ONE DEVICE",
             "Handwrite here,\nread it everywhere",
             "Tablet, phone, laptop and your own atrium, kept in step."),
        Card("tabularium", "popout", "light", "TABULARIUM",
             "All your notebooks\nin one place",
             "Plain files in the Files app, with import from your old apps.",
             ("shot-ipad-tabularium-portrait.png",),
             ("shot-ipad-panel-portrait.png",)),
        Card("private-ai", "private-ai", "light", "PRIVATE BY DESIGN",
             "Private local AI\nand atrium sync",
             "On-device AI, your own atrium.",
             ("shot-ipad-local-ai-portrait.png", "shot-ipad-settings-portrait.png")),
        Card("everything", "everything", "light", "STYLI",
             "Every way you think,\nkept at home",
             "Every way you think, kept at home."),
    ),
    "iphone-duo": (
        Card("canvas", "canvas", "light", "INK & MARKDOWN",
             "Unfold to write,\nfold to carry",
             "A roomy canvas unfolded; quick Markdown on the cover screen.",
             ("shot-duo-inner-note.png", "shot-ipad-note-landscape.png", "shot-ipad-note.png", "shot-note.png"),
             frame_device="iphone-duo-inner"),
        Card("nexus", "constellation", "dark", "NEXUS",
             "See how your\nideas connect",
             "Explore linked notes and study Paths across the full inner screen.",
             ("shot-duo-inner-nexus.png", "shot-ipad-nexus-landscape.png", "shot-ipad-nexus-portrait.png", "shot-nexus.png"),
             frame_device="iphone-duo-inner"),
        Card("audire", "waveform", "light", "AUDIRE",
             "Record & transcribe\nfrom the cover screen",
             "Private on-device transcription right in one hand.",
             ("shot-duo-outer-audire-open.png", "shot-audire-open.png", "shot-audire.png"),
             frame_device="iphone-duo-outer"),
        Card("beyond", "beyond", "light", "BEYOND ONE DEVICE",
             "Handwrite here,\nread it everywhere",
             "Tablet, phone, laptop and your own atrium, kept in step.",
             frame_device="iphone-duo-inner"),
        Card("tabularium", "fold-pair", "light", "TABULARIUM",
             "Every folder open wide,\nor one tap when folded",
             "Seamless reflow between the inner display and cover screen.",
             ("shot-duo-inner-tabularium.png", "shot-ipad-panel-landscape.png", "shot-ipad-tabularium-landscape.png", "shot-ipad-panel-portrait.png", "shot-ipad-tabularium-portrait.png"),
             ("shot-duo-outer-tabularium.png", "shot-tabularium.png"),
             frame_device="iphone-duo-inner"),
        Card("private-ai", "private-ai", "light", "PRIVATE BY DESIGN",
             "Your AI and your\natrium, both at home",
             "On-device AI, your own atrium.",
             ("shot-duo-outer-local-ai.png", "shot-local-ai.png", "shot-settings.png"),
             frame_device="iphone-duo-outer"),
        Card("everything", "everything", "light", "STYLI",
             "Every way you think,\nkept at home",
             "Every way you think, kept at home.",
             frame_device="iphone-duo-inner"),
    ),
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


def line_height(draw: ImageDraw.ImageDraw, font: ImageFont.ImageFont) -> int:
    """Cap-to-descender height, so labels never rely on ``font.size``."""
    _left, top, _right, bottom = draw.textbbox((0, 0), "Ag", font=font)
    return max(1, bottom - top)


def make_slide(
    src: Path,
    out: Path,
    device: str,
    theme: str,
    eyebrow: str,
    title: str,
    subtitle: str,
    layout: str = "canvas",
    popout_src: Path | None = None,
) -> None:
    if layout not in LAYOUTS:
        raise ValueError(f"unknown layout {layout!r}")
    W, H = SIZES[device]
    tok = load_tokens(theme)
    geom = GEOMETRY[layout]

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

    if layout == "constellation":
        canvas = appstore_art.draw_constellation_bg(canvas, W, H, hex_rgba(tok["honey"]))

    draw = ImageDraw.Draw(canvas)

    is_ipad = device.startswith("ipad")
    is_wide = is_ipad or device in ("iphone-duo", "iphone-duo-inner")
    pad_x = int(W * (0.07 if is_wide else 0.08))
    top_y = int(H * (0.048 if is_wide else 0.055))

    eye_font = load_font("Inter-SemiBold.ttf", 38 if is_wide else 34)
    title_font = load_font("Marcellus-Regular.ttf", 112 if is_wide else 104)
    sub_font = load_font("Inter-Regular.ttf", 46 if is_wide else 44)

    # Eyebrow pill in honey-tint with honey-text token
    eye_y = top_y
    eye_w = draw.textlength(eyebrow, font=eye_font)
    pill_px = 34 if is_wide else 28
    pill_py = 12 if is_wide else 10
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

    # Hand-drawn device frame fitted under the copy, always on its own layer so
    # layout art (bleed, bridge, popout card) can sit behind or in front of it.
    shot = Image.open(src).convert("RGBA")
    frame_top = y + int(H * 0.03)
    margin_x = int(W * (0.06 if is_wide else 0.075))
    shift = int(W * geom["shift"])
    if layout == "popout" and is_ipad and popout_src is not None:
        # Two staggered iPads: primary iPad upper-left, second iPad (with folders open) overlapping lower-right.
        box = (
            int(W * 0.04),
            frame_top,
            int(W * 0.78),
            H - int(H * 0.09),
        )
        primary_tilt = -2.0
        primary_crop = 0.0
    elif layout == "fold-pair" and popout_src is not None:
        # Unfolded iPhone Duo on the left — a passport spread, so twice a leaf wide and one leaf tall — with the folded
        # cover screen, one leaf, overlapping on the lower right at the same height.
        spread_w = int(W * 0.96)
        spread_h = int(round(spread_w / 1.41))
        box = (
            int(W * 0.02),
            frame_top + int(H * 0.02),
            int(W * 0.02) + spread_w,
            frame_top + int(H * 0.02) + spread_h,
        )
        leaf_h = int(round(spread_h * 0.92))
        primary_tilt = -1.6
        primary_crop = 0.0
    elif device == "iphone-duo-inner":
        # The unfolded Duo is a landscape spread on a portrait card, so it runs past both edges low in the frame instead
        # of parking a small device in the upper middle with the rest of the card empty.
        spread_w = int(W * 0.98)
        spread_h = int(round(spread_w / 1.41))
        top = int(H * 0.905) - spread_h
        box = (
            int(W * 0.01),
            top,
            int(W * 0.01) + spread_w,
            top + spread_h,
        )
        primary_tilt = geom["tilt"] * 0.5
        primary_crop = 0.0
    else:
        box = (
            margin_x + shift,
            frame_top,
            W - margin_x + shift,
            H if geom["crop_bottom"] > 0 else H - int(H * 0.03),
        )
        primary_tilt = geom["tilt"]
        primary_crop = geom["crop_bottom"]

    layer = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    layer, rect = appstore_art.draw_handdrawn_device_frame(
        layer, shot, box, device=device, theme=theme, tilt=primary_tilt,
        crop_bottom=primary_crop, seed=100,
    )

    if layout == "constellation":
        canvas = appstore_art.draw_constellation_bleed(canvas, W, H, rect, seed=500)
    canvas = Image.alpha_composite(canvas, layer)
    draw = ImageDraw.Draw(canvas)

    if layout == "waveform":
        canvas = appstore_art.draw_waveform_bridge(
            canvas, rect, hex_rgba(tok["ink"]), side="right", seed=610,
        )
        draw = ImageDraw.Draw(canvas)

    if layout == "popout" and popout_src is not None:
        if is_ipad:
            # Render the second screen as a genuine hand-drawn iPad (not a phone-shaped crop).
            second_shot = Image.open(popout_src).convert("RGBA")
            second_box = (
                int(W * 0.34),
                frame_top + int((H - frame_top) * 0.24),
                int(W * 0.96),
                H - int(H * 0.025),
            )
            canvas, _ = appstore_art.draw_handdrawn_device_frame(
                canvas, second_shot, second_box, device="ipad", theme=theme,
                tilt=2.2, crop_bottom=0.0, seed=640,
            )
            draw = ImageDraw.Draw(canvas)
        else:
            raw_card = Image.open(popout_src).convert("RGBA")
            cw, ch = raw_card.size
            # Crop to the folder drawer strip so the pop-out card zooms in on Folders rather than a tiny full screen.
            crop_w = int(cw * 0.72)
            card = raw_card.crop((0, int(ch * 0.06), max(1, crop_w), int(ch * 0.78)))
            canvas = appstore_art.draw_popout_card(
                canvas, card, rect, theme=theme,
                border_color=hex_rgba(tok["ink"], 238), seed=640,
            )
            draw = ImageDraw.Draw(canvas)

    if layout == "fold-pair" and popout_src is not None:
        outer_shot = Image.open(popout_src).convert("RGBA")
        outer_y0 = frame_top + int(H * 0.02) + int(spread_h * 0.40)
        outer_box = (
            W - int(W * 0.03) - int(round(leaf_h * 0.712)),
            outer_y0,
            W - int(W * 0.03),
            outer_y0 + leaf_h,
        )
        canvas, _ = appstore_art.draw_handdrawn_device_frame(
            canvas, outer_shot, outer_box, device="iphone-duo-outer", theme=theme,
            tilt=2.4, crop_bottom=0.0, seed=660,
        )
        draw = ImageDraw.Draw(canvas)

    if layout == "canvas":
        # Caveat callout in the upper-right margin, arrow curving onto the canvas.
        label = "ink -> Markdown"
        label_font = load_font("Caveat-SemiBold.ttf", 58 if not is_ipad else 66)
        label_w = draw.textlength(label, font=label_font)
        label_y = frame_top - line_height(draw, label_font) - int(H * 0.008)
        callout = Image.new("RGBA", (W * 2, H * 2), (0, 0, 0, 0))
        cdraw = ImageDraw.Draw(callout)
        appstore_art.draw_curved_arrow(
            cdraw,
            (W * 0.945 * 2, (frame_top + int(H * 0.015)) * 2),
            (W * 0.985 * 2, (frame_top + int(H * 0.075)) * 2),
            (W * 0.845 * 2, (frame_top + int(H * 0.085)) * 2),
            accent_color, 10 if not is_ipad else 12, seed=430,
        )
        canvas = Image.alpha_composite(canvas, callout.resize((W, H), Image.Resampling.LANCZOS))
        draw = ImageDraw.Draw(canvas)
        draw.text(
            (W - int(W * 0.045) - label_w, label_y), label,
            font=label_font, fill=hex_rgba(tok["honey-text"]),
        )

    out.parent.mkdir(parents=True, exist_ok=True)
    # App Store Connect requires flattened RGB (no alpha channel).
    canvas.convert("RGB").save(out, format="PNG", optimize=True)


def make_poster(out: Path, device: str, kind: str) -> None:
    """Build a honey editorial card that needs no simulator screenshot."""
    size = SIZES[device]
    tok = load_tokens("light")
    out.parent.mkdir(parents=True, exist_ok=True)
    if kind == "everything":
        appstore_art.make_everything_poster(out, size, tok, hex_rgba, load_font)
    else:
        appstore_art.make_card_poster(out, size, kind, tok, hex_rgba, load_font)


def make_private_ai(src: Path, out: Path, device: str, card: Card) -> None:
    """Amber card: the framed capture flanked by an atrium drawing and a crossed-out cloud."""
    appstore_art.make_ai_atrium_amber_slide(
        src, out, SIZES[device], load_tokens("light"), hex_rgba, load_font,
        device=device, eyebrow=card.eyebrow, title=card.title, subtitle=card.subtitle,
    )


def card_filename(device: str, index: int, card: Card) -> str:
    return f"{index:02d}-{device}-{card.slug}.png"


def pick_source(shots_dir: Path, names: tuple[str, ...]) -> Path | None:
    """First existing capture among ``names`` (preferred first, fallbacks after)."""
    for name in names:
        path = shots_dir / name
        if path.exists():
            return path
    return None


def has_sources(device: str, shots_dir: Path) -> bool:
    return any((shots_dir / name).exists() for card in SEQUENCE[device] for name in card.sources)


def build_device(device: str, shots_dir: Path, out_dir: Path) -> list[Path]:
    """Write the seven cards for ``device``, skipping ones whose capture is absent."""
    written: list[Path] = []
    for index, card in enumerate(SEQUENCE[device], start=1):
        out = out_dir / device / card_filename(device, index, card)
        target_device = card.frame_device or device
        if card.layout in POSTER_LAYOUTS:
            make_poster(out, target_device, card.layout)
        else:
            src = pick_source(shots_dir, card.sources)
            if src is None:
                continue
            if card.layout == "private-ai":
                make_private_ai(src, out, target_device, card)
            else:
                popout = pick_source(shots_dir, card.popout_sources) if card.popout_sources else None
                make_slide(
                    src, out, target_device, card.theme, card.eyebrow, card.title, card.subtitle,
                    layout=card.layout, popout_src=popout,
                )
        written.append(out)
    return written


def main() -> int:
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("shots_dir", nargs="?", type=Path, help="Directory containing CI shot-*.png captures")
    p.add_argument("out_dir", nargs="?", type=Path, help="Output directory for framed App Store PNGs")
    p.add_argument("--single", type=Path, help="Frame a single input image")
    p.add_argument("--imessage-dir", type=Path, help="Directory holding committed imessage/{iphone,ipad} PNGs")
    p.add_argument("--out", type=Path, help="Output PNG path for --single")
    p.add_argument("--device", choices=sorted(SIZES), default="iphone")
    p.add_argument("--theme", choices=["light", "dark"], default="light")
    p.add_argument("--layout", choices=list(LAYOUTS), default="canvas")
    p.add_argument("--popout", type=Path, help="Detail crop for the popout layout")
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
            layout=args.layout,
            popout_src=args.popout,
        )
        print(f"ok   {args.out}")
        return 0

    if not args.shots_dir or not args.out_dir:
        p.print_help()
        return 2

    made = 0
    for device in ("iphone", "ipad", "iphone-duo"):
        if not has_sources(device, args.shots_dir):
            print(f"skip {device}: no captures in {args.shots_dir}")
            continue
        for out in build_device(device, args.shots_dir, args.out_dir):
            print(f"ok   {out}")
            made += 1

    made += export_watch_shots(args.shots_dir, args.out_dir)

    if args.imessage_dir and args.imessage_dir.is_dir():
        made += validate_and_copy_imessage_shots(args.imessage_dir, args.out_dir)

    print(f"{made} slide(s) built")
    return 0 if made > 0 else 1


def export_watch_shots(shots_dir: Path, out_dir: Path) -> int:
    """Copy the Watch screenshots untouched: exact size when Apple's, flattened to RGB on black."""
    made = 0
    for out_name, src_name in WATCH_SHOTS:
        src = shots_dir / src_name
        if not src.exists():
            continue
        with Image.open(src) as raw:
            shot = raw.convert("RGBA")
        if shot.size not in WATCH_SIZES:
            shot = shot.resize(WATCH_SIZES[0], Image.Resampling.LANCZOS)
        flat = Image.new("RGB", shot.size, (0, 0, 0))
        flat.paste(shot, mask=shot.getchannel("A"))
        out = out_dir / "watch" / out_name
        out.parent.mkdir(parents=True, exist_ok=True)
        flat.save(out, format="PNG", optimize=True)
        print(f"ok   {out}")
        made += 1
    return made


def validate_and_copy_imessage_shots(imessage_dir: Path, out_dir: Path) -> int:
    """Validate the hand-captured Messages screenshots and copy them to ``out_dir/imessage``.

    Each ``imessage_dir/{iphone,ipad}/*.png`` must decode, be exactly one of IMESSAGE_SIZES and
    carry no transparency. Accepted PNGs land under ``out_dir/imessage/{device}``, kept apart from
    the framed ``iphone/``, ``ipad/`` and raw ``watch/`` folders App Store Connect already knows.
    """
    made = 0
    for dev in ("iphone", "ipad"):
        for src in sorted((imessage_dir / dev).glob("*.png")):
            try:
                with Image.open(src) as raw:
                    raw.load()
                    shot = raw.copy()
            except (OSError, ValueError) as exc:
                raise ValueError(f"{src}: not a readable PNG ({exc})") from exc

            if shot.size not in IMESSAGE_SIZES[dev]:
                accepted = " or ".join(f"{w}x{h}" for w, h in IMESSAGE_SIZES[dev])
                raise ValueError(
                    f"{src}: {shot.size[0]}x{shot.size[1]} is not an accepted {dev} size ({accepted})"
                )

            flat = shot
            if shot.mode != "RGB":
                rgba = shot.convert("RGBA")
                if rgba.getchannel("A").getextrema()[0] < 255:
                    raise ValueError(f"{src}: screenshots must be opaque (RGB, no alpha)")
                flat = rgba.convert("RGB")

            out = out_dir / "imessage" / dev / src.name
            out.parent.mkdir(parents=True, exist_ok=True)
            if flat is shot:
                shutil.copyfile(src, out)
            else:
                flat.save(out, format="PNG", optimize=True)
            print(f"ok   {out}")
            made += 1
    return made


if __name__ == "__main__":
    raise SystemExit(main())
