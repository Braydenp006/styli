#!/usr/bin/env python3
"""Generate Apple App Store Connect Header (21:9) and Search Results (3:2) creative assets.

Outputs both static flattened RGB PNGs and looping H.264 MP4 animations (30 fps, 8s)
where hand-drawn Roman colonnades, ruins, ink ribbons, and Styli's feature checklist
draw themselves progressively in Styli's honey (#F2A20F) + ink (#1E1B17) palette
using Marcellus-Regular.ttf.

Specs (App Store Connect — Header and Search Results):
  - Product Page Header:  3840x1646 (21:9), 30 fps, H.264 MP4 (5-30s) + RGB PNG
  - Search Results Card:  1920x1280 (3:2),  30 fps, H.264 MP4 (5-30s) + RGB PNG

Usage:
  python3 apple/tools/appstore_header.py out/appstore
  python3 apple/tools/appstore_header.py out/appstore --static-only
"""

from __future__ import annotations

import argparse
import math
import shutil
import subprocess
import sys
from dataclasses import dataclass
from pathlib import Path

from PIL import Image, ImageDraw, ImageFont

sys.path.insert(0, str(Path(__file__).resolve().parent))
import appstore_art
import appstore_shots

HEADER_SIZE = (3840, 1646)   # 21:9 Product Page Header
SEARCH_SIZE = (1920, 1280)   # 3:2  Search Results Card
_SEARCH_PHONE = (0.625, 0.092, 0.245, 0.815)  # (x, y, w, h) fraction of SEARCH_SIZE (~2.22:1)
FPS = 30
DURATION = 8.0

Point = tuple[float, float]
RGBA = tuple[int, int, int, int]


@dataclass
class TimedStroke:
    pts: list[Point]
    color: RGBA
    width: int
    t0: float
    t1: float


@dataclass
class TimedText:
    pos: Point
    text: str
    font: ImageFont.FreeTypeFont
    color: RGBA
    t0: float
    t1: float
    halo_color: RGBA | None = None
    halo_width: int = 0


def _ease_out(x: float) -> float:
    x = max(0.0, min(1.0, x))
    return 1.0 - (1.0 - x) ** 3


def _partial_polyline(pts: list[Point], frac: float) -> list[Point]:
    """Return the prefix of polyline `pts` corresponding to progress `frac` in [0, 1]."""
    if frac <= 0.0 or len(pts) < 2:
        return []
    if frac >= 1.0:
        return pts
    lengths = [0.0]
    total = 0.0
    for i in range(1, len(pts)):
        total += math.hypot(pts[i][0] - pts[i - 1][0], pts[i][1] - pts[i - 1][1])
        lengths.append(total)
    if total <= 0.0:
        return pts[:2]
    target = total * frac
    out = [pts[0]]
    for i in range(1, len(pts)):
        if lengths[i] < target:
            out.append(pts[i])
        else:
            seg = lengths[i] - lengths[i - 1]
            u = (target - lengths[i - 1]) / seg if seg > 0 else 0.0
            ax, ay = pts[i - 1]
            bx, by = pts[i]
            out.append((ax + (bx - ax) * u, ay + (by - ay) * u))
            break
    return out


def _draw_raw_stroke(draw: ImageDraw.ImageDraw, pts: list[Point], color: RGBA, width: int) -> None:
    if len(pts) < 2:
        return
    draw.line(pts, fill=color, width=width, joint="curve")
    r = width / 2.0
    for x, y in (pts[0], pts[-1]):
        draw.ellipse([x - r, y - r, x + r, y + r], fill=color)


def _sk(pts: list[Point], seed: int, step: float = 12.0, wobble: float = 1.6) -> list[Point]:
    return appstore_art.sketch_points(pts, seed=seed, step=step, wobble=wobble)


def _arc_pts(cx: float, cy: float, rx: float, ry: float, deg0: float, deg1: float, steps: int = 24) -> list[Point]:
    out: list[Point] = []
    for k in range(steps + 1):
        a = math.radians(deg0 + (deg1 - deg0) * (k / steps))
        out.append((cx + rx * math.cos(a), cy - ry * math.sin(a)))
    return out


def _cubic_pts(p0: Point, p1: Point, p2: Point, p3: Point, steps: int = 32) -> list[Point]:
    out: list[Point] = []
    for k in range(steps + 1):
        t = k / steps
        u = 1.0 - t
        x = u**3 * p0[0] + 3 * u**2 * t * p1[0] + 3 * u * t**2 * p2[0] + t**3 * p3[0]
        y = u**3 * p0[1] + 3 * u**2 * t * p1[1] + 3 * u * t**2 * p2[1] + t**3 * p3[1]
        out.append((x, y))
    return out


# ---------------------------------------------------------------------------
# 1. Product Page Header (3840x1646, 21:9): Roman colonnade + "Styli"
# ---------------------------------------------------------------------------

def _build_header_scene(W: int, H: int) -> tuple[Image.Image, list[TimedStroke], list[TimedText]]:
    tok = appstore_shots.load_tokens("light")
    bg = appstore_art._honey_canvas(W, H, tok, appstore_shots.hex_rgba)
    ink = appstore_shots.hex_rgba(tok["on-honey"], 255)
    # Warm etched amber-brown for the background Roman colonnade (honey-text token)
    etch = appstore_shots.hex_rgba(tok["honey-text"], 205)
    etch_light = appstore_shots.hex_rgba(tok["honey-text"], 145)
    honey_halo = appstore_shots.hex_rgba(tok["honey"], 230)

    strokes: list[TimedStroke] = []
    texts: list[TimedText] = []

    # 6 Roman pillars evenly across the 21:9 banner
    n_pillars = 6
    margin_x = W * 0.085
    spacing = (W - 2 * margin_x) / (n_pillars - 1)
    cap_y = H * 0.355
    base_y = H * 0.785
    shaft_w = W * 0.025
    cap_w = shaft_w * 1.95
    base_w = shaft_w * 2.15
    sw_main = max(3, int(W * 0.0020))
    sw_fine = max(2, int(W * 0.0013))

    for i in range(n_pillars):
        cx = margin_x + i * spacing
        t_p = 0.05 + i * 0.38
        sd = 100 + i * 29

        # Stepped base plinth
        base_top = [
            (cx - base_w * 0.42, base_y - H * 0.024),
            (cx + base_w * 0.42, base_y - H * 0.024),
            (cx + base_w * 0.46, base_y - H * 0.004),
            (cx - base_w * 0.46, base_y - H * 0.004),
            (cx - base_w * 0.42, base_y - H * 0.024),
        ]
        base_bot = [
            (cx - base_w * 0.54, base_y - H * 0.004),
            (cx + base_w * 0.54, base_y - H * 0.004),
            (cx + base_w * 0.56, base_y + H * 0.022),
            (cx - base_w * 0.56, base_y + H * 0.022),
            (cx - base_w * 0.54, base_y - H * 0.004),
        ]
        strokes.append(TimedStroke(_sk(base_bot, sd, 16, 2.0), etch, sw_main, t_p, t_p + 0.35))
        strokes.append(TimedStroke(_sk(base_top, sd + 2, 16, 1.8), etch, sw_main, t_p + 0.1, t_p + 0.42))

        # Left and right shaft outlines (drawn upward)
        shaft_bot_y = base_y - H * 0.024
        shaft_top_y = cap_y + H * 0.036
        strokes.append(TimedStroke(_sk([(cx - shaft_w / 2, shaft_bot_y), (cx - shaft_w * 0.46, shaft_top_y)], sd + 5, 18, 2.2),
                                   etch, sw_main, t_p + 0.18, t_p + 0.72))
        strokes.append(TimedStroke(_sk([(cx + shaft_w / 2, shaft_bot_y), (cx + shaft_w * 0.46, shaft_top_y)], sd + 7, 18, 2.2),
                                   etch, sw_main, t_p + 0.22, t_p + 0.76))

        # 3 vertical flutes inside the shaft
        for f_idx, frac in enumerate((-0.24, 0.0, 0.24)):
            fx = cx + shaft_w * frac
            strokes.append(TimedStroke(
                _sk([(fx, shaft_bot_y - H * 0.015), (fx, shaft_top_y + H * 0.015)], sd + 11 + f_idx * 3, 20, 1.6),
                etch_light, sw_fine, t_p + 0.35 + f_idx * 0.08, t_p + 0.85 + f_idx * 0.08,
            ))

        # Capital cornice
        cap_box = [
            (cx - cap_w * 0.52, cap_y),
            (cx + cap_w * 0.52, cap_y),
            (cx + cap_w * 0.46, cap_y + H * 0.022),
            (cx - cap_w * 0.46, cap_y + H * 0.022),
            (cx - cap_w * 0.52, cap_y),
        ]
        neck = [(cx - cap_w * 0.36, cap_y + H * 0.036), (cx + cap_w * 0.36, cap_y + H * 0.036)]
        strokes.append(TimedStroke(_sk(cap_box, sd + 21, 14, 1.8), etch, sw_main, t_p + 0.58, t_p + 0.95))
        strokes.append(TimedStroke(_sk(neck, sd + 23, 14, 1.5), etch, sw_main, t_p + 0.65, t_p + 0.98))

    # Semicircular Roman arches connecting each pair of pillars (+ bleeding left/right half-arches)
    arch_ry = H * 0.175
    arch_centers = [margin_x - spacing * 0.5] + [margin_x + (i + 0.5) * spacing for i in range(n_pillars - 1)] + [margin_x + (n_pillars - 0.5) * spacing]
    for idx, acx in enumerate(arch_centers):
        t_a = 1.35 + idx * 0.32
        outer_rx = spacing * 0.48
        mid_rx = spacing * 0.445
        inner_rx = spacing * 0.41
        for k, (rx, ry, col, w) in enumerate((
            (outer_rx, arch_ry, etch, sw_main),
            (mid_rx, arch_ry * 0.90, etch_light, sw_fine),
            (inner_rx, arch_ry * 0.81, etch, sw_main),
        )):
            arc = _arc_pts(acx, cap_y, rx, ry, 180.0, 0.0, steps=28)
            strokes.append(TimedStroke(_sk(arc, 400 + idx * 17 + k * 5, 18, 2.0), col, w, t_a + k * 0.06, t_a + 0.68 + k * 0.06))

    # Flowing hand-drawn ink ribbon sweeping left & right behind/around "Styli"
    left_ribbon = (
        _cubic_pts((-W * 0.01, H * 0.52), (W * 0.08, H * 0.56), (W * 0.14, H * 0.41), (W * 0.19, H * 0.50), 28)
        + _cubic_pts((W * 0.19, H * 0.50), (W * 0.22, H * 0.59), (W * 0.26, H * 0.58), (W * 0.30, H * 0.51), 24)[1:]
    )
    right_ribbon = (
        _cubic_pts((W * 0.70, H * 0.54), (W * 0.76, H * 0.57), (W * 0.82, H * 0.51), (W * 0.835, H * 0.45), 24)
        + _cubic_pts((W * 0.835, H * 0.45), (W * 0.84, H * 0.40), (W * 0.79, H * 0.42), (W * 0.805, H * 0.49), 20)[1:]
        + _cubic_pts((W * 0.805, H * 0.49), (W * 0.82, H * 0.56), (W * 0.91, H * 0.45), (W * 1.01, H * 0.47), 28)[1:]
    )
    strokes.append(TimedStroke(_sk(left_ribbon, 701, 18, 1.8), etch, sw_main, 2.8, 4.2))
    strokes.append(TimedStroke(_sk(right_ribbon, 709, 18, 1.8), etch, sw_main, 3.2, 4.7))

    # Centered "Styli" wordmark in Marcellus-Regular
    font = appstore_shots.load_font("Marcellus-Regular.ttf", int(H * 0.34))
    tmp_draw = ImageDraw.Draw(bg)
    bbox = tmp_draw.textbbox((0, 0), "Styli", font=font)
    tw, th = bbox[2] - bbox[0], bbox[3] - bbox[1]
    tx = (W - tw) / 2 - bbox[0]
    ty = (H - th) / 2 - bbox[1] - H * 0.015
    texts.append(TimedText(
        (tx, ty), "Styli", font, ink, 0.45, 1.85,
        halo_color=honey_halo, halo_width=max(6, int(H * 0.008)),
    ))

    return bg, strokes, texts


# ---------------------------------------------------------------------------
# 2. Search Results Card (1920x1280, 3:2): "Everything you need, at home."
# ---------------------------------------------------------------------------

def _collect_icon_strokes(icon_fn, cx: float, cy: float, s: float, color: RGBA, width: int, t0: float, t1: float) -> list[TimedStroke]:
    """Capture strokes emitted by an appstore_art icon function as TimedStrokes."""
    captured: list[tuple[list[Point], RGBA, int]] = []

    class _Recorder:
        def line(self, pts, fill=None, width=1, joint=None):
            captured.append((list(pts), fill, width))

        def ellipse(self, *args, **kwargs):
            pass

    icon_fn(_Recorder(), cx, cy, s, color, width)
    if not captured:
        return []
    span = max(0.05, t1 - t0)
    step = span / len(captured)
    return [
        TimedStroke(pts, col, w, t0 + i * step * 0.65, min(t1, t0 + (i + 1.35) * step))
        for i, (pts, col, w) in enumerate(captured)
    ]


def _build_search_scene(W: int, H: int) -> tuple[Image.Image, list[TimedStroke], list[TimedText]]:
    tok = appstore_shots.load_tokens("light")
    bg = appstore_art._honey_canvas(W, H, tok, appstore_shots.hex_rgba)
    ink = appstore_shots.hex_rgba(tok["on-honey"], 255)
    sw = max(3, int(W * 0.0024))
    sw_fine = max(2, int(W * 0.0016))

    strokes: list[TimedStroke] = []
    texts: list[TimedText] = []

    # --- Left headline: "Every way / you think, / kept at home." in Marcellus ---
    head_font = appstore_shots.load_font("Marcellus-Regular.ttf", int(H * 0.108))
    hx = W * 0.062
    hy = H * 0.125
    for idx, line in enumerate(("Every way", "you think,", "kept at home.")):
        texts.append(TimedText((hx, hy + idx * head_font.size * 1.10), line, head_font, ink, 0.25 + idx * 0.32, 0.95 + idx * 0.32))

    # --- Bottom-left Roman temple + attached arch ---
    tx0, ty_top, ty_bot = W * 0.025, H * 0.67, H * 0.915
    # Entablature top + bottom bars
    strokes.append(TimedStroke(_sk([(tx0 - 10, ty_top), (tx0 + W * 0.145, ty_top - 6)], 10, 14, 1.5), ink, sw, 0.15, 0.65))
    strokes.append(TimedStroke(_sk([(tx0 - 6, ty_top + 22), (tx0 + W * 0.140, ty_top + 18)], 12, 14, 1.4), ink, sw, 0.22, 0.72))
    strokes.append(TimedStroke(_sk([(tx0, ty_top + 40), (tx0 + W * 0.132, ty_top + 37)], 14, 14, 1.3), ink, sw_fine, 0.28, 0.75))
    # 2 fluted columns
    for ci, cx in enumerate((tx0 + W * 0.042, tx0 + W * 0.105)):
        cw = W * 0.024
        t_c = 0.35 + ci * 0.22
        strokes.append(TimedStroke(_sk([(cx - cw / 2, ty_top + 42), (cx - cw / 2, ty_bot - 18)], 20 + ci * 9, 14, 1.5), ink, sw, t_c, t_c + 0.55))
        strokes.append(TimedStroke(_sk([(cx + cw / 2, ty_top + 42), (cx + cw / 2, ty_bot - 18)], 22 + ci * 9, 14, 1.5), ink, sw, t_c + 0.05, t_c + 0.60))
        strokes.append(TimedStroke(_sk([(cx, ty_top + 52), (cx, ty_bot - 26)], 24 + ci * 9, 14, 1.1), ink, sw_fine, t_c + 0.15, t_c + 0.62))
    # Stepped base
    strokes.append(TimedStroke(_sk([(tx0 - 10, ty_bot - 14), (tx0 + W * 0.152, ty_bot - 16)], 40, 14, 1.5), ink, sw, 0.65, 1.05))
    strokes.append(TimedStroke(_sk([(tx0 - 14, ty_bot + 4), (tx0 + W * 0.160, ty_bot + 2)], 42, 14, 1.5), ink, sw, 0.72, 1.15))

    # Small side arch next to left temple
    ax0, ay0 = tx0 + W * 0.140, H * 0.755
    strokes.append(TimedStroke(_sk([(ax0, ay0), (ax0 + W * 0.095, ay0), (ax0 + W * 0.095, ty_bot)], 50, 14, 1.5), ink, sw, 0.85, 1.35))
    strokes.append(TimedStroke(_sk(_arc_pts(ax0 + W * 0.046, ty_bot - 8, W * 0.032, H * 0.095, 180, 0, 20), 53, 10, 1.3), ink, sw, 1.05, 1.50))

    # --- Center-right Roman aqueduct / triple arch ruin ---
    qx0, qy_top, qy_bot = W * 0.410, H * 0.685, H * 0.875
    strokes.append(TimedStroke(_sk([(qx0, qy_top), (qx0 + W * 0.210, qy_top + 6)], 60, 14, 1.6), ink, sw, 1.10, 1.65))
    strokes.append(TimedStroke(_sk([(qx0 + 6, qy_top + 24), (qx0 + W * 0.210, qy_top + 28)], 62, 14, 1.4), ink, sw, 1.18, 1.72))
    # Left pillar + 2.5 arches
    strokes.append(TimedStroke(_sk([(qx0 + W * 0.014, qy_top + 26), (qx0 + W * 0.014, qy_bot)], 65, 14, 1.4), ink, sw, 1.28, 1.78))
    strokes.append(TimedStroke(_sk([(qx0 + W * 0.038, qy_top + 26), (qx0 + W * 0.038, qy_bot)], 67, 14, 1.4), ink, sw, 1.32, 1.82))
    for ai in range(3):
        acx = qx0 + W * (0.072 + ai * 0.056)
        strokes.append(TimedStroke(_sk(_arc_pts(acx, qy_bot - 4, W * 0.022, H * 0.115, 180, 0, 20), 70 + ai * 7, 10, 1.4),
                                   ink, sw, 1.45 + ai * 0.16, 1.95 + ai * 0.16))

    # --- Rolling hills + looping ink ribbon ---
    hill1 = _cubic_pts((W * 0.22, H * 0.94), (W * 0.37, H * 0.85), (W * 0.49, H * 0.82), (W * 0.624, H * 0.88), 32)
    hill2 = _cubic_pts((W * 0.02, H * 0.955), (W * 0.12, H * 0.935), (W * 0.20, H * 0.96), (W * 0.34, H * 0.95), 24)
    hill3 = _cubic_pts((W * 0.870, H * 0.86), (W * 0.915, H * 0.87), (W * 0.955, H * 0.89), (W * 0.99, H * 0.895), 16)
    strokes.append(TimedStroke(_sk(hill1, 90, 16, 1.6), ink, sw, 0.95, 1.85))
    strokes.append(TimedStroke(_sk(hill2, 92, 16, 1.5), ink, sw_fine, 1.10, 1.75))
    strokes.append(TimedStroke(_sk(hill3, 94, 14, 1.4), ink, sw, 1.65, 2.05))

    # Looping ink ribbon between left temple and aqueduct, and trailing off on the far right
    loop_mid = (
        _cubic_pts((ax0 + W * 0.088, H * 0.805), (W * 0.30, H * 0.82), (W * 0.355, H * 0.77), (W * 0.355, H * 0.715), 22)
        + _cubic_pts((W * 0.355, H * 0.715), (W * 0.355, H * 0.665), (W * 0.305, H * 0.675), (W * 0.315, H * 0.74), 18)[1:]
        + _cubic_pts((W * 0.315, H * 0.74), (W * 0.325, H * 0.80), (W * 0.385, H * 0.80), (qx0 + W * 0.012, H * 0.775), 18)[1:]
    )
    loop_right = (
        _cubic_pts((W * 0.870, H * 0.79), (W * 0.910, H * 0.80), (W * 0.930, H * 0.74), (W * 0.918, H * 0.715), 18)
        + _cubic_pts((W * 0.918, H * 0.715), (W * 0.904, H * 0.695), (W * 0.892, H * 0.74), (W * 0.920, H * 0.775), 16)[1:]
        + _cubic_pts((W * 0.920, H * 0.775), (W * 0.945, H * 0.80), (W * 0.972, H * 0.77), (W * 0.995, H * 0.765), 14)[1:]
    )
    strokes.append(TimedStroke(_sk(loop_mid, 110, 12, 1.4), ink, sw, 1.25, 2.25))
    strokes.append(TimedStroke(_sk(loop_right, 114, 12, 1.4), ink, sw, 2.05, 2.65))

    # --- Right side: Hand-drawn sketchy iPhone frame + checklist ---
    px, py, pw, ph = W * _SEARCH_PHONE[0], H * _SEARCH_PHONE[1], W * _SEARCH_PHONE[2], H * _SEARCH_PHONE[3]
    outer_r = pw * 0.145
    inner_m = pw * 0.032
    strokes.append(TimedStroke(_sk(appstore_art._rrect_pts(px, py, pw, ph, outer_r), 200, 18, 2.0), ink, sw + 2, 1.15, 2.15))
    strokes.append(TimedStroke(_sk(appstore_art._rrect_pts(px + inner_m, py + inner_m, pw - 2 * inner_m, ph - 2 * inner_m, outer_r * 0.82), 205, 18, 1.6),
                               ink, sw_fine, 1.35, 2.25))

    # Phone title + 6 checklist items drawing in sequentially
    phone_head_font = appstore_shots.load_font("Marcellus-Regular.ttf", int(pw * 0.095))
    phone_item_font = appstore_shots.load_font("Marcellus-Regular.ttf", int(pw * 0.088))
    tmp_draw = ImageDraw.Draw(bg)
    ph_title = "Every way you think."
    ptw = tmp_draw.textlength(ph_title, font=phone_head_font)
    texts.append(TimedText((px + (pw - ptw) / 2, py + ph * 0.125), ph_title, phone_head_font, ink, 1.95, 2.45))

    checklist = [
        (appstore_art.draw_icon_ink, "Ink"),
        (appstore_art.draw_icon_voice, "Voice"),
        (appstore_art.draw_icon_reading, "Reading"),
        (appstore_art.draw_icon_typing, "Typing"),
        (appstore_art.draw_icon_ai, "Local AI"),
        (appstore_art.draw_icon_backups, "Backups"),
    ]
    row0 = py + ph * 0.255
    row_step = ph * 0.096
    icon_x = px + pw * 0.23
    label_x = px + pw * 0.36
    icon_scale = pw / 680.0

    for idx, (fn, label) in enumerate(checklist):
        ry = row0 + idx * row_step
        t_item = 2.35 + idx * 0.42
        strokes.extend(_collect_icon_strokes(fn, icon_x, ry, icon_scale, ink, max(2, sw - 1), t_item, t_item + 0.42))
        bbox = tmp_draw.textbbox((0, 0), label, font=phone_item_font)
        th = bbox[3] - bbox[1]
        texts.append(TimedText((label_x, ry - th / 2 - bbox[1]), label, phone_item_font, ink, t_item + 0.12, t_item + 0.48))

    # Tiny hand-drawn atrium at bottom of the phone
    strokes.extend(_collect_icon_strokes(
        lambda d, cx, cy, s, c, w: appstore_art.draw_atrium(d, cx, cy, s, c, w, seed=910),
        px + pw / 2, py + ph * 0.885, icon_scale * 0.62, ink, max(2, sw - 1), 4.85, 5.40,
    ))

    return bg, strokes, texts


def _draw_phone_island_overlay(img: Image.Image, t: float) -> None:
    """Draw the solid Dynamic Island pill inside the sketchy search-results phone once t >= 1.6s."""
    if t < 1.55:
        return
    W, H = img.size
    px, py, pw, ph = W * _SEARCH_PHONE[0], H * _SEARCH_PHONE[1], W * _SEARCH_PHONE[2], H * _SEARCH_PHONE[3]
    alpha = int(255 * _ease_out((t - 1.55) / 0.45))
    di_w, di_h = pw * 0.29, pw * 0.084
    di_x = px + (pw - di_w) / 2
    di_y = py + pw * 0.072
    layer = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    d = ImageDraw.Draw(layer)
    d.rounded_rectangle([di_x, di_y, di_x + di_w, di_y + di_h], radius=di_h / 2, fill=(30, 27, 23, alpha))
    img.alpha_composite(layer)


def render_frame(
    bg: Image.Image,
    strokes: list[TimedStroke],
    texts: list[TimedText],
    t: float,
    post_fn=None,
) -> Image.Image:
    """Render a single RGBA frame at timestamp `t` (seconds)."""
    frame = bg.copy()
    d = ImageDraw.Draw(frame)
    for st in strokes:
        if t <= st.t0:
            continue
        frac = _ease_out((t - st.t0) / max(0.001, st.t1 - st.t0))
        pts = _partial_polyline(st.pts, frac)
        _draw_raw_stroke(d, pts, st.color, st.width)

    if post_fn is not None:
        post_fn(frame, t)

    for tx in texts:
        if t <= tx.t0:
            continue
        alpha = _ease_out((t - tx.t0) / max(0.001, tx.t1 - tx.t0))
        if alpha >= 0.999 and tx.halo_color is None:
            d.text(tx.pos, tx.text, font=tx.font, fill=tx.color)
            continue
        layer = Image.new("RGBA", frame.size, (0, 0, 0, 0))
        ld = ImageDraw.Draw(layer)
        r, g, b, a = tx.color
        col = (r, g, b, int(a * alpha))
        if tx.halo_color is not None and tx.halo_width > 0:
            hr, hg, hb, ha = tx.halo_color
            hcol = (hr, hg, hb, int(ha * alpha))
            ld.text(tx.pos, tx.text, font=tx.font, fill=col, stroke_width=tx.halo_width, stroke_fill=hcol)
        else:
            ld.text(tx.pos, tx.text, font=tx.font, fill=col)
        frame = Image.alpha_composite(frame, layer)
        d = ImageDraw.Draw(frame)

    return frame


def render_asset(
    out_png: Path,
    out_mp4: Path | None,
    bg: Image.Image,
    strokes: list[TimedStroke],
    texts: list[TimedText],
    post_fn=None,
    fps: int = FPS,
    duration: float = DURATION,
) -> None:
    """Save the final static RGB PNG, and optionally encode a looping H.264 MP4 via ffmpeg."""
    out_png.parent.mkdir(parents=True, exist_ok=True)
    final_frame = render_frame(bg, strokes, texts, duration, post_fn=post_fn).convert("RGB")
    final_frame.save(out_png, format="PNG", optimize=True)

    if out_mp4 is None:
        return
    ffmpeg = shutil.which("ffmpeg")
    if not ffmpeg:
        print(f"::warning::ffmpeg not found; skipped {out_mp4}", file=sys.stderr)
        return

    W, H = bg.size
    out_mp4.parent.mkdir(parents=True, exist_ok=True)
    cmd = [
        ffmpeg, "-y", "-loglevel", "error",
        "-f", "rawvideo", "-vcodec", "rawvideo",
        "-pix_fmt", "rgb24", "-s", f"{W}x{H}", "-r", str(fps), "-i", "-",
        "-c:v", "libx264", "-profile:v", "high", "-pix_fmt", "yuv420p",
        "-crf", "20", "-movflags", "+faststart",
        str(out_mp4),
    ]
    total_frames = int(round(duration * fps))
    max_t = max([s.t1 for s in strokes] + [tx.t1 for tx in texts] + [2.0])
    hold_bytes: bytes | None = None

    # Cache already-completed strokes on a running canvas so 4K 240-frame renders finish in seconds
    completed_canvas = bg.copy()
    completed_draw = ImageDraw.Draw(completed_canvas)
    done_flags = [False] * len(strokes)

    proc = subprocess.Popen(cmd, stdin=subprocess.PIPE)
    assert proc.stdin is not None
    try:
        for fi in range(total_frames):
            t = fi / fps
            if t >= max_t + 0.05:
                if hold_bytes is None:
                    hold_bytes = final_frame.tobytes()
                proc.stdin.write(hold_bytes)
                continue

            # Promote any newly finished strokes onto completed_canvas once
            for idx, st in enumerate(strokes):
                if not done_flags[idx] and t >= st.t1:
                    _draw_raw_stroke(completed_draw, st.pts, st.color, st.width)
                    done_flags[idx] = True

            frame = completed_canvas.copy()
            fd = ImageDraw.Draw(frame)
            for idx, st in enumerate(strokes):
                if done_flags[idx] or t <= st.t0:
                    continue
                frac = _ease_out((t - st.t0) / max(0.001, st.t1 - st.t0))
                _draw_raw_stroke(fd, _partial_polyline(st.pts, frac), st.color, st.width)

            if post_fn is not None:
                post_fn(frame, t)

            for tx in texts:
                if t <= tx.t0:
                    continue
                alpha = _ease_out((t - tx.t0) / max(0.001, tx.t1 - tx.t0))
                layer = Image.new("RGBA", (W, H), (0, 0, 0, 0))
                ld = ImageDraw.Draw(layer)
                r, g, b, a = tx.color
                col = (r, g, b, int(a * alpha))
                if tx.halo_color is not None and tx.halo_width > 0:
                    hr, hg, hb, ha = tx.halo_color
                    hcol = (hr, hg, hb, int(ha * alpha))
                    ld.text(tx.pos, tx.text, font=tx.font, fill=col, stroke_width=tx.halo_width, stroke_fill=hcol)
                else:
                    ld.text(tx.pos, tx.text, font=tx.font, fill=col)
                frame = Image.alpha_composite(frame, layer)

            proc.stdin.write(frame.convert("RGB").tobytes())
    finally:
        proc.stdin.close()
        rc = proc.wait()
    if rc != 0:
        raise RuntimeError(f"ffmpeg exited with {rc} while encoding {out_mp4}")


def build_all(out_dir: Path, static_only: bool = False, fps: int = FPS, duration: float = DURATION) -> None:
    h_bg, h_strokes, h_texts = _build_header_scene(*HEADER_SIZE)
    render_asset(
        out_dir / "header" / "header.png",
        None if static_only else out_dir / "header" / "header.mp4",
        h_bg, h_strokes, h_texts, fps=fps, duration=duration,
    )
    print(f"ok   {out_dir / 'header' / ('header.png' if static_only else 'header.mp4')}")

    s_bg, s_strokes, s_texts = _build_search_scene(*SEARCH_SIZE)
    render_asset(
        out_dir / "search-results" / "search-results.png",
        None if static_only else out_dir / "search-results" / "search-results.mp4",
        s_bg, s_strokes, s_texts, post_fn=_draw_phone_island_overlay, fps=fps, duration=duration,
    )
    print(f"ok   {out_dir / 'search-results' / ('search-results.png' if static_only else 'search-results.mp4')}")


def main() -> int:
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("out_dir", type=Path, help="Output directory (creates header/ and search-results/ subdirs)")
    p.add_argument("--static-only", action="store_true", help="Only render static RGB PNGs (skip MP4 encoding)")
    p.add_argument("--fps", type=int, default=FPS)
    p.add_argument("--duration", type=float, default=DURATION)
    args = p.parse_args()
    build_all(args.out_dir, static_only=args.static_only, fps=args.fps, duration=args.duration)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
