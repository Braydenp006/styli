#!/usr/bin/env python3
"""Procedural hand-drawn pen illustrations and honey editorial posters for App Store slides.

Uses Styli's official palette from design/tokens.json (honey #F2A20F, on-honey #1E1B17)
and bundled fonts (Marcellus-Regular.ttf, Caveat-SemiBold.ttf, Inter) with the same
wobbly pen-stroke algorithm used by the in-app tour's MeshChart.
"""

from __future__ import annotations

import math
from pathlib import Path
from typing import Callable

from PIL import Image, ImageDraw, ImageFont

Point = tuple[float, float]
RGBA = tuple[int, int, int, int]


def sketch_points(pts: list[Point], seed: int = 0, step: float = 10.0, wobble: float = 1.6) -> list[Point]:
    """Subdivide a polyline into short steps that wander slightly like a real pen."""
    if len(pts) < 2:
        return list(pts)
    out: list[Point] = [pts[0]]
    k = 0
    for i in range(1, len(pts)):
        ax, ay = pts[i - 1]
        bx, by = pts[i]
        dx, dy = bx - ax, by - ay
        length = math.hypot(dx, dy)
        n = max(int(length / step), 1)
        nx = -dy / length if length > 0 else 0.0
        ny = dx / length if length > 0 else 0.0
        for j in range(1, n + 1):
            t = j / n
            if j == n and i == len(pts) - 1:
                w = 0.0
            else:
                w = (math.sin((k + seed) * 1.3) * 0.5 + math.sin((k + seed) * 0.45) * 0.45) * wobble
            out.append((ax + dx * t + nx * w, ay + dy * t + ny * w))
            k += 1
    return out


def draw_stroke(
    draw: ImageDraw.ImageDraw,
    pts: list[Point],
    color: RGBA,
    width: int,
    seed: int = 0,
    wobble: float = 1.6,
    step: float = 10.0,
) -> None:
    """Draw a smooth, round-capped sketchy pen stroke."""
    sp = sketch_points(pts, seed=seed, step=step, wobble=wobble)
    if len(sp) < 2:
        return
    draw.line(sp, fill=color, width=width, joint="curve")
    r = width / 2.0
    for x, y in (sp[0], sp[-1]):
        draw.ellipse([x - r, y - r, x + r, y + r], fill=color)


def _rrect_pts(x: float, y: float, w: float, h: float, r: float) -> list[Point]:
    pts: list[Point] = []
    corners = [
        (x + w - r, y + r, -90.0),
        (x + w - r, y + h - r, 0.0),
        (x + r, y + h - r, 90.0),
        (x + r, y + r, 180.0),
    ]
    for cx, cy, a0 in corners:
        for k in range(7):
            a = math.radians(a0 + k * 15.0)
            pts.append((cx + r * math.cos(a), cy + r * math.sin(a)))
    pts.append(pts[0])
    return pts


def _quad_pts(a: Point, c: Point, b: Point, steps: int = 20) -> list[Point]:
    out: list[Point] = []
    for k in range(steps + 1):
        t = k / steps
        u = 1.0 - t
        out.append((u * u * a[0] + 2 * u * t * c[0] + t * t * b[0],
                    u * u * a[1] + 2 * u * t * c[1] + t * t * b[1]))
    return out


def _circle_pts(cx: float, cy: float, r: float, steps: int = 20) -> list[Point]:
    return [(cx + r * math.cos(2 * math.pi * k / steps),
             cy + r * math.sin(2 * math.pi * k / steps)) for k in range(steps + 1)]


def _wave_pts(x: float, y: float, amp: float, cycles: float, length: float, steps: int = 24) -> list[Point]:
    return [(x + length * (k / steps), y - amp * math.sin(cycles * math.pi * (k / steps)))
            for k in range(steps + 1)]


def _xf(pts: list[Point], cx: float, cy: float, s: float) -> list[Point]:
    return [(cx + px * s, cy + py * s) for px, py in pts]


def draw_sketch_rrect(
    draw: ImageDraw.ImageDraw,
    x: float, y: float, w: float, h: float, r: float,
    color: RGBA, width: int, seed: int = 7, wobble: float = 2.4,
) -> None:
    pts = _rrect_pts(x, y, w, h, r)
    draw_stroke(draw, pts, color, width, seed=seed, wobble=wobble, step=22.0)


def draw_atrium(
    draw: ImageDraw.ImageDraw, cx: float, cy: float, s: float,
    color: RGBA, width: int, seed: int = 10,
) -> None:
    """Hand-drawn Roman atrium temple centered on (cx, cy) in a ~160x140 unit box."""
    parts: list[list[Point]] = [
        # Roof pediment triangle
        [(-64, -18), (0, -64), (64, -18), (-64, -18)],
        # Lintel bar under roof
        [(-56, -8), (56, -8)],
        # 4 pillars
        [(-42, -4), (-42, 42)],
        [(-16, -4), (-16, 42)],
        [(16, -4), (16, 42)],
        [(42, -4), (42, 42)],
        # Two stepped base lines
        [(-62, 46), (62, 46)],
        [(-74, 58), (74, 58)],
    ]
    for i, pts in enumerate(parts):
        draw_stroke(draw, _xf(pts, cx, cy, s), color, width, seed=seed + i * 3, wobble=1.5 * s, step=8 * s)


def draw_cloud(
    draw: ImageDraw.ImageDraw, cx: float, cy: float, s: float,
    color: RGBA, width: int, crossed: bool = True, seed: int = 60,
) -> None:
    """Hand-drawn puffy cloud, optionally with a bold X through it (no cloud)."""
    # Build cloud silhouette from overlapping smooth arcs
    pts: list[Point] = []
    # Bottom flat edge right-to-left -> left lobe -> top-left -> top-right -> right lobe
    pts.extend([(-48, 26), (48, 26)])
    for deg in range(90, -100, -15):
        a = math.radians(deg)
        pts.append((48 + 22 * math.cos(a), 4 + 22 * math.sin(a)))
    for deg in range(-20, -165, -15):
        a = math.radians(deg)
        pts.append((12 + 34 * math.cos(a), -12 + 34 * math.sin(a)))
    for deg in range(-50, -195, -15):
        a = math.radians(deg)
        pts.append((-30 + 24 * math.cos(a), -4 + 24 * math.sin(a)))
    for deg in range(170, 85, -15):
        a = math.radians(deg)
        pts.append((-48 + 20 * math.cos(a), 6 + 20 * math.sin(a)))
    pts.append((-48, 26))
    draw_stroke(draw, _xf(pts, cx, cy, s), color, width, seed=seed, wobble=1.3 * s, step=8 * s)

    if crossed:
        draw_stroke(draw, _xf([(-56, -44), (56, 44)], cx, cy, s), color, int(width * 1.1), seed=seed + 11, wobble=1.5 * s, step=10 * s)
        draw_stroke(draw, _xf([(56, -44), (-56, 44)], cx, cy, s), color, int(width * 1.1), seed=seed + 19, wobble=1.5 * s, step=10 * s)


def draw_beyond_mesh(
    draw: ImageDraw.ImageDraw, cx: float, cy: float, s: float,
    color: RGBA, width: int, seed: int = 20,
) -> None:
    """Phone + tablet + laptop connected to the central atrium (MeshChart style)."""
    # Center atrium
    draw_atrium(draw, cx, cy - 8 * s, s * 0.72, color, width, seed=seed)

    # Phone (top-left), drawn as the store's device frame (_device_frame) draws one: two wandering passes of its rounder
    # outline, the screen's hairline just inside, and the Dynamic Island filled across the top of the glass with its lens.
    px, py = cx - 108 * s, cy - 135 * s
    pw_, ph_ = 64 * s, 120 * s
    draw_stroke(draw, _rrect_pts(px - pw_ / 2, py - ph_ / 2, pw_, ph_, 15 * s),
                color, width, seed=seed + 20, wobble=1.4 * s, step=9 * s)
    draw_stroke(draw, _rrect_pts(px - pw_ / 2 + 1.6 * s, py - ph_ / 2 + 1.6 * s, pw_ - 3.2 * s, ph_ - 3.2 * s, 13.5 * s),
                color, max(2, int(width * 0.75)), seed=seed + 21, wobble=0.9 * s, step=9 * s)
    draw_stroke(draw, _rrect_pts(px - pw_ / 2 + 5 * s, py - ph_ / 2 + 5 * s, pw_ - 10 * s, ph_ - 10 * s, 10 * s),
                color, max(2, int(width * 0.55)), seed=seed + 23, wobble=0.8 * s, step=12 * s)
    iw, ih = 19 * s, 5.5 * s
    ix, iy = px - iw / 2, py - ph_ / 2 + 8 * s
    draw.rounded_rectangle([ix, iy, ix + iw, iy + ih], radius=ih / 2, fill=color)

    # Tablet (top-right)
    tx, ty = cx + 108 * s, cy - 135 * s
    draw_stroke(draw, _rrect_pts(tx - 52 * s, ty - 68 * s, 104 * s, 136 * s, 12 * s),
                color, width, seed=seed + 30, wobble=1.5 * s, step=10 * s)
    draw_stroke(draw, _wave_pts(tx - 30 * s, ty - 22 * s, 7 * s, 2.5, 58 * s),
                color, max(2, int(width * 0.9)), seed=seed + 32, wobble=0.9 * s, step=6 * s)
    draw_stroke(draw, _wave_pts(tx - 30 * s, ty + 8 * s, 6 * s, 2.0, 44 * s),
                color, max(2, int(width * 0.9)), seed=seed + 34, wobble=0.9 * s, step=6 * s)

    # Laptop (bottom)
    lx, ly = cx, cy + 148 * s
    draw_stroke(draw, _rrect_pts(lx - 64 * s, ly - 38 * s, 128 * s, 78 * s, 8 * s),
                color, width, seed=seed + 40, wobble=1.4 * s, step=10 * s)
    base = [
        (lx - 82 * s, ly + 44 * s), (lx + 82 * s, ly + 44 * s),
        (lx + 72 * s, ly + 58 * s), (lx - 72 * s, ly + 58 * s),
        (lx - 82 * s, ly + 44 * s),
    ]
    draw_stroke(draw, base, color, width, seed=seed + 43, wobble=1.2 * s, step=10 * s)

    # Connecting strokes from devices to atrium
    links = [
        _quad_pts((cx - 66 * s, cy - 82 * s), (cx - 42 * s, cy - 58 * s), (cx - 26 * s, cy - 42 * s)),
        _quad_pts((cx + 62 * s, cy - 78 * s), (cx + 42 * s, cy - 56 * s), (cx + 26 * s, cy - 42 * s)),
        _quad_pts((cx, cy + 48 * s), (cx - 4 * s, cy + 74 * s), (cx, cy + 98 * s)),
    ]
    for i, pts in enumerate(links):
        draw_stroke(draw, pts, color, int(width * 1.15), seed=seed + 50 + i * 5, wobble=1.4 * s, step=8 * s)


def draw_stylus_and_wave(
    draw: ImageDraw.ImageDraw, cx: float, cy: float, s: float,
    color: RGBA, width: int, seed: int = 80,
) -> None:
    """Angled stylus pen drawing a flowing squiggle + audio waveform bars."""
    # Angled pen body (from upper-right to lower-left)
    body = [(-44, 24), (48, -96), (64, -84), (-28, 36), (-44, 24)]
    tip = [(-44, 24), (-58, 52), (-28, 36)]
    cap = [(36, -82), (52, -70)]
    clip = [(46, -80), (62, -62), (48, -42)]
    for i, pts in enumerate((body, tip, cap, clip)):
        draw_stroke(draw, _xf(pts, cx, cy, s), color, width, seed=seed + i * 4, wobble=1.1 * s, step=7 * s)

    # Flowing ink squiggle below pen tip
    squig = (
        _quad_pts((-60, 58), (-102, 82), (-54, 102), 14)
        + _quad_pts((-54, 102), (-4, 122), (-32, 152), 14)[1:]
        + _quad_pts((-32, 152), (-56, 178), (8, 190), 14)[1:]
    )
    draw_stroke(draw, _xf(squig, cx, cy, s), color, width, seed=seed + 20, wobble=1.2 * s, step=7 * s)

    # Voice waveform bars on the right
    heights = [16, 36, 24, 52, 30, 44, 18]
    for i, bh in enumerate(heights):
        bx = 20 + i * 16
        draw_stroke(draw, _xf([(bx, 74 - bh), (bx, 74 + bh)], cx, cy, s),
                    color, width, seed=seed + 30 + i, wobble=0.7 * s, step=6 * s)


def draw_atrium_no_cloud(
    draw: ImageDraw.ImageDraw, cx: float, cy: float, s: float,
    color: RGBA, width: int, seed: int = 120,
) -> None:
    """Atrium temple on lower-left + crossed-out cloud on upper-right."""
    draw_atrium(draw, cx - 42 * s, cy + 44 * s, s * 1.05, color, width, seed=seed)
    draw_cloud(draw, cx + 68 * s, cy - 58 * s, s * 1.05, color, width, crossed=True, seed=seed + 25)


# --- Small checklist icons (for "Everything you need." poster) ---

def draw_icon_ink(draw: ImageDraw.ImageDraw, cx: float, cy: float, s: float, color: RGBA, width: int) -> None:
    body = [(-26, 22), (24, -32), (36, -20), (-14, 34), (-26, 22)]
    tip = [(-26, 22), (-38, 42), (-14, 34)]
    band = [(12, -18), (24, -6)]
    hatch1 = [(-16, 14), (-4, 24)]
    hatch2 = [(-8, 4), (4, 14)]
    for i, pts in enumerate((body, tip, band, hatch1, hatch2)):
        draw_stroke(draw, _xf(pts, cx, cy, s), color, width, seed=201 + i * 3, wobble=0.9 * s, step=6 * s)


def draw_icon_voice(draw: ImageDraw.ImageDraw, cx: float, cy: float, s: float, color: RGBA, width: int) -> None:
    pts: list[Point] = [
        (-44, 0), (-36, -12), (-30, 14), (-22, -32), (-14, 26),
        (-6, -20), (2, 16), (10, -36), (18, 30), (26, -18), (34, 12), (44, 0),
    ]
    draw_stroke(draw, _xf(pts, cx, cy, s), color, width, seed=220, wobble=0.9 * s, step=5 * s)


def draw_icon_reading(draw: ImageDraw.ImageDraw, cx: float, cy: float, s: float, color: RGBA, width: int) -> None:
    spine = [(0, -24), (0, 32)]
    left_pg = [(0, -24), (-18, -32), (-42, -26), (-42, 24), (-18, 22), (0, 32)]
    right_pg = [(0, -24), (18, -32), (42, -26), (42, 24), (18, 22), (0, 32)]
    lines = [
        [(-32, -12), (-12, -14)], [(-32, 0), (-12, -2)], [(-32, 12), (-14, 10)],
        [(12, -14), (32, -12)], [(12, -2), (32, 0)], [(14, 10), (32, 12)],
    ]
    for i, pts in enumerate([spine, left_pg, right_pg, *lines]):
        draw_stroke(draw, _xf(pts, cx, cy, s), color, width if i < 3 else max(2, int(width * 0.72)),
                    seed=240 + i * 3, wobble=0.9 * s, step=6 * s)


def draw_icon_typing(draw: ImageDraw.ImageDraw, cx: float, cy: float, s: float, color: RGBA, width: int) -> None:
    draw_stroke(draw, _rrect_pts(cx - 44 * s, cy - 26 * s, 88 * s, 52 * s, 8 * s),
                color, width, seed=260, wobble=1.0 * s, step=8 * s)
    kw = max(2, int(width * 0.75))
    # 3 rows of sketchy keys
    for row, ry in enumerate((-12, 0, 12)):
        if row < 2:
            for col in range(-3, 4):
                kx = col * 11
                draw_stroke(draw, _xf([(kx - 3, ry), (kx + 3, ry)], cx, cy, s),
                            color, kw, seed=265 + row * 10 + col, wobble=0.4 * s, step=4 * s)
        else:
            # Spacebar + side keys
            draw_stroke(draw, _xf([(-32, ry), (-24, ry)], cx, cy, s), color, kw, seed=290, wobble=0.4 * s, step=4 * s)
            draw_stroke(draw, _xf([(-16, ry), (16, ry)], cx, cy, s), color, kw, seed=291, wobble=0.5 * s, step=5 * s)
            draw_stroke(draw, _xf([(24, ry), (32, ry)], cx, cy, s), color, kw, seed=292, wobble=0.4 * s, step=4 * s)


def draw_icon_ai(draw: ImageDraw.ImageDraw, cx: float, cy: float, s: float, color: RGBA, width: int) -> None:
    # 4-point star
    star = [(0, -40), (10, -10), (38, 0), (10, 10), (0, 40), (-10, 10), (-38, 0), (-10, -10), (0, -40)]
    draw_stroke(draw, _xf(star, cx, cy, s), color, width, seed=300, wobble=1.0 * s, step=6 * s)
    # Companion mini sparkle top-right
    mini = [(28, -36), (32, -26), (42, -22), (32, -18), (28, -8), (24, -18), (14, -22), (24, -26), (28, -36)]
    draw_stroke(draw, _xf(mini, cx, cy, s), color, max(2, int(width * 0.72)), seed=310, wobble=0.6 * s, step=5 * s)
    # Tiny dot lower-left
    draw_stroke(draw, _circle_pts(cx - 28 * s, cy + 26 * s, 3.2 * s, 10),
                color, max(2, int(width * 0.72)), seed=315, wobble=0.4 * s, step=4 * s)


def draw_icon_backups(draw: ImageDraw.ImageDraw, cx: float, cy: float, s: float, color: RGBA, width: int) -> None:
    draw_cloud(draw, cx, cy, s * 0.72, color, width, crossed=True, seed=330)


# --- Device-slide handwritten accents ---

def draw_sketch_underline(
    draw: ImageDraw.ImageDraw, x0: float, x1: float, y: float, color: RGBA, width: int, seed: int = 400,
) -> None:
    """Slightly arched hand-drawn honey underline."""
    mid_x = (x0 + x1) / 2.0
    pts = _quad_pts((x0, y + 4), (mid_x, y - 5), (x1, y + 2), 18)
    draw_stroke(draw, pts, color, width, seed=seed, wobble=1.4, step=14.0)


def draw_curved_arrow(
    draw: ImageDraw.ImageDraw, start: Point, ctrl: Point, end: Point,
    color: RGBA, width: int, seed: int = 420,
) -> None:
    """Hand-drawn curved arrow pointing from a margin callout toward the device."""
    pts = _quad_pts(start, ctrl, end, 22)
    draw_stroke(draw, pts, color, width, seed=seed, wobble=1.3, step=10.0)
    # Arrowhead aligned to final tangent
    ax, ay = pts[-3]
    bx, by = pts[-1]
    ang = math.atan2(by - ay, bx - ax)
    head_len = max(14.0, width * 3.2)
    for side in (-1, 1):
        ha = ang + math.pi + side * 0.52
        hx, hy = bx + head_len * math.cos(ha), by + head_len * math.sin(ha)
        draw_stroke(draw, [(bx, by), (hx, hy)], color, width, seed=seed + (5 if side > 0 else 9), wobble=0.8, step=8.0)


def draw_constellation_bg(
    canvas: Image.Image, W: int, H: int, honey: RGBA, seed: int = 500,
) -> Image.Image:
    """Asymmetrical Nexus star-chart clusters matching NexusPalette's Chart dark stops (non-yellow)."""
    from PIL import ImageFilter

    glow_layer = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    gdraw = ImageDraw.Draw(glow_layer)
    layer = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    d = ImageDraw.Draw(layer)

    # Real Nexus "Chart" dark palette stops (non-yellow: teal, sage, dusty rose, terracotta, starlight)
    teal = (140, 192, 187)       # #8CC0BB
    sage = (169, 194, 148)       # #A9C294
    rose = (214, 143, 134)       # #D68F86
    terra = (217, 154, 114)      # #D99A72
    star = (243, 236, 223)       # #F3ECDF

    # Asymmetrical clusters:
    # 1) Upper-left: richer branching constellation (teal + sage) extending lower down the left margin
    left_nodes = [
        (0.055, 0.052, 7.5, teal),   # 0: hub
        (0.118, 0.078, 4.5, teal),   # 1
        (0.032, 0.112, 3.8, sage),   # 2
        (0.095, 0.138, 6.2, sage),   # 3: secondary hub
        (0.162, 0.122, 3.2, teal),   # 4
        (0.050, 0.186, 4.2, sage),   # 5
        (0.128, 0.205, 3.5, sage),   # 6
        (0.072, 0.242, 2.8, teal),   # 7
    ]
    left_edges = [(0, 1), (0, 2), (0, 3), (1, 4), (2, 5), (3, 5), (3, 6), (5, 7)]

    # 2) Upper-right: compact, higher asymmetrical constellation (dusty rose + terracotta)
    right_nodes = [
        (0.915, 0.046, 6.5, rose),   # 0: hub
        (0.848, 0.068, 3.8, rose),   # 1
        (0.958, 0.098, 4.4, terra),  # 2
        (0.885, 0.116, 5.4, terra),  # 3
        (0.935, 0.162, 3.2, rose),   # 4
    ]
    right_edges = [(0, 1), (0, 2), (0, 3), (2, 3), (3, 4)]

    # Scattered distant starlight dust (asymmetrical, unlinked)
    dust = [
        (0.185, 0.044, 2.0, star),
        (0.022, 0.215, 2.2, teal),
        (0.195, 0.182, 1.8, sage),
        (0.805, 0.038, 2.0, star),
        (0.968, 0.145, 2.2, terra),
        (0.832, 0.168, 2.0, rose),
        (0.902, 0.228, 2.4, teal),
    ]

    scale = max(1.0, W / 1320.0)
    edge_w = max(2, int(2 * scale))

    for nodes, edges in ((left_nodes, left_edges), (right_nodes, right_edges)):
        for a, b in edges:
            ax, ay, _, ac = nodes[a]
            bx, by, _, bc = nodes[b]
            mr = (ac[0] + bc[0]) // 2
            mg = (ac[1] + bc[1]) // 2
            mb = (ac[2] + bc[2]) // 2
            d.line([(ax * W, ay * H), (bx * W, by * H)], fill=(mr, mg, mb, 68), width=edge_w)
        for nx, ny, nr, nc in nodes:
            px, py = nx * W, ny * H
            r = nr * scale
            # Soft star halo for larger Nexus nodes
            if nr >= 5.0:
                gr = r * 3.0
                gdraw.ellipse([px - gr, py - gr, px + gr, py + gr], fill=(nc[0], nc[1], nc[2], 78))
            d.ellipse([px - r, py - r, px + r, py + r], fill=(nc[0], nc[1], nc[2], 205))
            # Tiny bright core pinprick
            cr = max(1.5, r * 0.42)
            d.ellipse([px - cr, py - cr, px + cr, py + cr], fill=(star[0], star[1], star[2], 190))

    for nx, ny, nr, nc in dust:
        px, py = nx * W, ny * H
        r = nr * scale
        d.ellipse([px - r, py - r, px + r, py + r], fill=(nc[0], nc[1], nc[2], 125))

    glow_layer = glow_layer.filter(ImageFilter.GaussianBlur(radius=int(14 * scale)))
    out = Image.alpha_composite(canvas, glow_layer)
    return Image.alpha_composite(out, layer)


# --- Honey editorial posters (rendered at 2x and downsampled for crisp pen lines) ---

def _honey_canvas(W: int, H: int, tok: dict[str, str], hex_rgba: Callable[[str, int], RGBA]) -> Image.Image:
    """Warm honey canvas with a subtle top-to-bottom amber tone gradient (matching Styli's wax tile)."""
    base = hex_rgba(tok["honey"], 255)
    canvas = Image.new("RGBA", (W, H), base)
    # Gentle warm amber depth at bottom-right without losing the flat honey character
    shade = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    sd = ImageDraw.Draw(shade)
    for y in range(0, H, 4):
        frac = y / H
        alpha = int(22 * frac)
        if alpha > 0:
            sd.rectangle([0, y, W, min(H, y + 4)], fill=(185, 108, 0, alpha))
    return Image.alpha_composite(canvas, shade)


def make_everything_poster(
    out: Path,
    size: tuple[int, int],
    tok: dict[str, str],
    hex_rgba: Callable[[str, int], RGBA],
    load_font: Callable[[str, int], ImageFont.FreeTypeFont],
) -> None:
    """Full-bleed Styli honey poster: 'Everything you need.' + 6 hand-drawn icons + bottom-right atrium."""
    W, H = size
    is_ipad = W > 1600
    canvas = _honey_canvas(W, H, tok, hex_rgba)
    ink = hex_rgba(tok["on-honey"], 255)

    # Render sketchy artwork on a 2x layer for silky anti-aliased ink lines
    art = Image.new("RGBA", (W * 2, H * 2), (0, 0, 0, 0))
    ad = ImageDraw.Draw(art)

    pad_x = int(W * (0.105 if not is_ipad else 0.115))
    top_y = int(H * (0.068 if not is_ipad else 0.062))

    title_font = load_font("Marcellus-Regular.ttf", 122 if not is_ipad else 142)
    item_font = load_font("Marcellus-Regular.ttf", 90 if not is_ipad else 104)

    draw = ImageDraw.Draw(canvas)
    y = top_y
    lines = ("Every way", "you think,", "kept at home.")
    for line in lines:
        draw.text((pad_x, y), line, font=title_font, fill=ink)
        y += int(title_font.size * 1.10)

    # Hand-drawn subtle underline under "kept at home."
    ul_w = draw.textlength(lines[-1], font=title_font)
    draw_sketch_underline(ad, pad_x * 2, (pad_x + ul_w * 0.94) * 2, (y + 22) * 2,
                          ink, width=10 if not is_ipad else 12, seed=601)

    items = [
        (draw_icon_ink, "Ink"),
        (draw_icon_voice, "Voice"),
        (draw_icon_reading, "Reading"),
        (draw_icon_typing, "Typing"),
        (draw_icon_ai, "Local AI"),
        (draw_icon_backups, "Backups"),
    ]
    row_start = y + int(H * (0.062 if not is_ipad else 0.056))
    row_step = int(H * (0.098 if not is_ipad else 0.098))
    icon_cx = pad_x + int(W * (0.062 if not is_ipad else 0.055))
    label_x = pad_x + int(W * (0.185 if not is_ipad else 0.155))
    icon_s = (1.65 if not is_ipad else 2.05) * 2.0
    stroke_w = 9 if not is_ipad else 11

    for idx, (fn, label) in enumerate(items):
        ry = row_start + idx * row_step
        fn(ad, icon_cx * 2, ry * 2, icon_s, ink, stroke_w)
        bbox = draw.textbbox((0, 0), label, font=item_font)
        th = bbox[3] - bbox[1]
        draw.text((label_x, ry - th / 2 - bbox[1]), label, font=item_font, fill=ink)

    # Hand-drawn Roman atrium in bottom-right corner
    atrium_cx = W - int(W * (0.21 if not is_ipad else 0.19))
    atrium_cy = H - int(H * (0.115 if not is_ipad else 0.13))
    atrium_s = (2.15 if not is_ipad else 2.9) * 2.0
    draw_atrium(ad, atrium_cx * 2, atrium_cy * 2, atrium_s, ink, stroke_w + 2, seed=650)

    art_small = art.resize((W, H), Image.Resampling.LANCZOS)
    canvas = Image.alpha_composite(canvas, art_small)
    out.parent.mkdir(parents=True, exist_ok=True)
    canvas.convert("RGB").save(out, format="PNG", optimize=True)


def make_card_poster(
    out: Path,
    size: tuple[int, int],
    kind: str,
    tok: dict[str, str],
    hex_rgba: Callable[[str, int], RGBA],
    load_font: Callable[[str, int], ImageFont.FreeTypeFont],
) -> None:
    """Single full-bleed Styli honey card poster with sketchy rounded border (iPhone)."""
    W, H = size
    canvas = _honey_canvas(W, H, tok, hex_rgba)
    ink = hex_rgba(tok["on-honey"], 255)
    art = Image.new("RGBA", (W * 2, H * 2), (0, 0, 0, 0))
    ad = ImageDraw.Draw(art)

    margin_x = int(W * 0.085)
    margin_y = int(H * 0.065)
    draw_sketch_rrect(
        ad,
        margin_x * 2, margin_y * 2,
        (W - 2 * margin_x) * 2, (H - 2 * margin_y) * 2,
        r=140, color=ink, width=12, seed=700 if kind == "beyond" else 740, wobble=3.4,
    )

    if kind == "beyond":
        title = "Beyond\none device"
        caption = "synced through your own atrium at home"
        art_fn = draw_beyond_mesh
        art_s = 2.65 * 2.0
    elif kind == "ink-voice":
        title = "Ink, voice\n& typing"
        caption = "handwrite, record & search in plain Markdown"
        art_fn = draw_stylus_and_wave
        art_s = 3.1 * 2.0
    else:
        title = "Private\nlocal AI"
        caption = "your notes never leave your devices"
        art_fn = draw_atrium_no_cloud
        art_s = 2.85 * 2.0

    eyebrow_font = load_font("Inter-SemiBold.ttf", 34)
    title_font = load_font("Marcellus-Regular.ttf", 136)
    cap_font = load_font("Caveat-SemiBold.ttf", 66)

    draw = ImageDraw.Draw(canvas)
    eye = "STYLI"
    ew = draw.textlength(eye, font=eyebrow_font)
    draw.text(((W - ew) / 2, margin_y + int(H * 0.045)), eye, font=eyebrow_font, fill=ink)

    ty = margin_y + int(H * 0.095)
    for line in title.split("\n"):
        lw = draw.textlength(line, font=title_font)
        draw.text(((W - lw) / 2, ty), line, font=title_font, fill=ink)
        ty += int(title_font.size * 1.15)

    # Center the hand-drawn illustration in the middle of the card
    art_cy = int(H * 0.565)
    art_fn(ad, W, art_cy * 2, art_s, ink, width=12, seed=710)

    # Handwritten Caveat caption at the bottom of the card
    cw = draw.textlength(caption, font=cap_font)
    draw.text(((W - cw) / 2, H - margin_y - int(H * 0.085)), caption, font=cap_font, fill=ink)

    art_small = art.resize((W, H), Image.Resampling.LANCZOS)
    canvas = Image.alpha_composite(canvas, art_small)
    out.parent.mkdir(parents=True, exist_ok=True)
    canvas.convert("RGB").save(out, format="PNG", optimize=True)


def make_triptych_poster(
    out: Path,
    size: tuple[int, int],
    tok: dict[str, str],
    hex_rgba: Callable[[str, int], RGBA],
    load_font: Callable[[str, int], ImageFont.FreeTypeFont],
) -> None:
    """Three side-by-side sketchy honey cards for iPad: Beyond one device / Ink, voice & typing / Private local AI."""
    W, H = size
    canvas = _honey_canvas(W, H, tok, hex_rgba)
    ink = hex_rgba(tok["on-honey"], 255)
    art = Image.new("RGBA", (W * 2, H * 2), (0, 0, 0, 0))
    ad = ImageDraw.Draw(art)
    draw = ImageDraw.Draw(canvas)

    eye_font = load_font("Inter-SemiBold.ttf", 40)
    head_font = load_font("Marcellus-Regular.ttf", 124)
    card_font = load_font("Marcellus-Regular.ttf", 78)
    cap_font = load_font("Caveat-SemiBold.ttf", 64)

    eye = "STYLI"
    ew = draw.textlength(eye, font=eye_font)
    draw.text(((W - ew) / 2, int(H * 0.055)), eye, font=eye_font, fill=ink)

    head = "Built for how you think"
    hw = draw.textlength(head, font=head_font)
    draw.text(((W - hw) / 2, int(H * 0.095)), head, font=head_font, fill=ink)

    outer_x = int(W * 0.055)
    gap = int(W * 0.032)
    card_w = (W - 2 * outer_x - 2 * gap) // 3
    card_top = int(H * 0.21)
    card_h = int(H * 0.66)

    cards = [
        ("Beyond\none device", draw_beyond_mesh, 1.32, 800),
        ("Ink, voice\n& typing", draw_stylus_and_wave, 1.58, 840),
        ("Private\nlocal AI", draw_atrium_no_cloud, 1.48, 880),
    ]

    for idx, (title, fn, sc, seed) in enumerate(cards):
        cx0 = outer_x + idx * (card_w + gap)
        draw_sketch_rrect(
            ad, cx0 * 2, card_top * 2, card_w * 2, card_h * 2,
            r=110, color=ink, width=11, seed=seed, wobble=3.0,
        )
        ty = card_top + int(card_h * 0.085)
        for line in title.split("\n"):
            lw = draw.textlength(line, font=card_font)
            draw.text((cx0 + (card_w - lw) / 2, ty), line, font=card_font, fill=ink)
            ty += int(card_font.size * 1.15)
        fn(ad, (cx0 + card_w / 2) * 2, (card_top + card_h * 0.62) * 2, sc * 2.0, ink, width=11, seed=seed + 5)

    foot = "No cloud required — your notes stay plain files on your own devices."
    fw = draw.textlength(foot, font=cap_font)
    draw.text(((W - fw) / 2, H - int(H * 0.085)), foot, font=cap_font, fill=ink)

    art_small = art.resize((W, H), Image.Resampling.LANCZOS)
    canvas = Image.alpha_composite(canvas, art_small)
    out.parent.mkdir(parents=True, exist_ok=True)
    canvas.convert("RGB").save(out, format="PNG", optimize=True)


# --- Hand-drawn device frames, constellation bleed, waveform and popout accents ---

# Nexus "Chart" dark palette stops, shared by the bleed rays and the popout matte.
_TEAL = (140, 192, 187)
_SAGE = (169, 194, 148)
_ROSE = (214, 143, 134)
_TERRA = (217, 154, 114)
_STARLIGHT = (243, 236, 223)
_INK = (26, 23, 19)


def _blit(dst: Image.Image, src: Image.Image, xy: tuple[int, int]) -> None:
    """Paste ``src`` onto ``dst`` at ``xy`` through its own alpha, clipped to the canvas."""
    x, y = xy
    x0, y0 = max(0, -x), max(0, -y)
    x1, y1 = min(src.width, dst.width - x), min(src.height, dst.height - y)
    if x1 <= x0 or y1 <= y0:
        return
    part = src.crop((x0, y0, x1, y1))
    dst.paste(part, (max(0, x), max(0, y)), part.getchannel("A"))


def _shape_pts(w: float, h: float, radii: tuple[float, float, float, float], steps: int = 12) -> list[Point]:
    """The outline of a rounded rectangle with a radius per corner: top-left, top-right, bottom-right, bottom-left.

    Apple's iPhone Duo is not symmetric — its hinge side is all but square and the other end is fully rounded — so the
    device is drawn from its own four radii rather than from one."""
    tl, tr, br, bl = (max(0.0, r) for r in radii)
    pts: list[Point] = []

    def arc(cx: float, cy: float, r: float, a0: float, a1: float) -> None:
        if r <= 0.5:
            pts.append((cx, cy))
            return
        for k in range(steps + 1):
            a = a0 + (a1 - a0) * k / steps
            pts.append((cx + r * math.cos(a), cy + r * math.sin(a)))

    pts.append((tl, 0.0))
    pts.append((w - tr, 0.0))
    arc(w - tr, tr, tr, -math.pi / 2, 0.0)
    pts.append((w, h - br))
    arc(w - br, h - br, br, 0.0, math.pi / 2)
    pts.append((bl, h))
    arc(bl, h - bl, bl, math.pi / 2, math.pi)
    pts.append((0.0, tl))
    arc(tl, tl, tl, math.pi, 1.5 * math.pi)
    return pts


def _fill(img: Image.Image, w: int, h: int, top: float = 0.0) -> Image.Image:
    """``img`` scaled to cover ``w`` by ``h`` and cropped, so nothing in it is stretched: kept from ``top`` down its height
    (0.0 keeps the capture's header and toolbar, 0.5 its middle)."""
    scale = max(w / max(1, img.width), h / max(1, img.height))
    big = img.resize((max(w, int(round(img.width * scale))), max(h, int(round(img.height * scale)))),
                     Image.Resampling.LANCZOS)
    x = (big.width - w) // 2
    y = int(round((big.height - h) * min(max(top, 0.0), 1.0)))
    return big.crop((x, y, x + w, y + h))


# The iPhone Duo's shape, from Apple's own dimensions (September 2026): closed it is 117.8 by 84.1 mm and 11.3 mm deep,
# with the titanium hinge adding 1.8 mm of its width; its corners are pointy on the hinge side and round on the other,
# and its cover screen's camera is a round punch in the top right corner. Unfolded it is twice that width less the hinge,
# 166.4 mm, the same height, and its inner display has no camera hole at all (it is under the display).
DUO_CLOSED = 84.1 / 117.8     # width to height, folded
DUO_OPEN = (2 * 84.1 - 1.8) / 117.8
DUO_SPINE = 1.8 / 84.1        # the hinge's own width, of the closed width
DUO_END_R = 13.5 / 117.8      # the rounded end's corner radius, of the height
DUO_SPINE_R = 2.4 / 84.1      # the flat side's corner radius, of the closed width


def _text_height(draw: ImageDraw.ImageDraw, font: ImageFont.ImageFont) -> int:
    """Cap-to-descender height of a font, so line spacing never needs ``font.size``."""
    _left, top, _right, bottom = draw.textbbox((0, 0), "Ag", font=font)
    return max(1, bottom - top)


# Every device's own shape, from Apple's published sizes. A frame is drawn as a rounded rectangle whose four corners can
# differ, because none of them are symmetric the same way: the iPhone and iPad are (corners from their real radii), and the
# Duo is not at all.
IPHONE_R = 13.5 / 163.0      # the 6.9" phone's corner radius, of its height
IPAD_R = 18.0 / 281.6        # the 13" tablet's corner radius, of its height
DUO_CLOSED = 84.1 / 117.8    # the foldable, folded
DUO_OPEN = (2 * 84.1 - 1.8) / 117.8
DUO_SPINE = 1.8 / 84.1       # the hinge's own width, of the closed width
DUO_END_R = 13.5 / 117.8     # the rounded end's corner radius, of the height
DUO_SPINE_R = 2.4 / 84.1     # the flat side's corner radius, of the closed width


def _lens(dd: ImageDraw.ImageDraw, cx: float, cy: float, r: float) -> None:
    """A camera lens: its housing, its glass, and the one specular dot that makes it read at any size."""
    dd.ellipse([cx - r, cy - r, cx + r, cy + r], fill=(15, 13, 12, 252))
    glass = r * 0.74
    dd.ellipse([cx - glass, cy - glass, cx + glass, cy + glass], fill=(46, 58, 74, 255))
    dd.ellipse([cx - glass * 0.52, cy - glass * 0.52, cx + glass * 0.52, cy + glass * 0.52], fill=(24, 30, 40, 255))
    spec = max(1.0, r * 0.30)
    dd.ellipse([cx - glass * 0.42 - spec, cy - glass * 0.46 - spec,
                cx - glass * 0.42 + spec, cy - glass * 0.46 + spec], fill=(214, 226, 238, 190))


def _device_frame(
    canvas: Image.Image,
    shot: Image.Image,
    box: tuple[int, int, int, int],
    *,
    device: str,
    theme: str,
    tilt: float = 0.0,
    crop_bottom: float = 0.0,
    seed: int = 100,
    border_color: RGBA | None = None,
) -> tuple[Image.Image, tuple[int, int, int, int]]:
    """One device, in its own shape: the phone, the tablet, or the foldable folded and unfolded."""
    from PIL import ImageFilter

    W, H = canvas.size
    canvas = canvas.convert("RGBA")
    screen = shot.convert("RGBA")
    x0, y0, x1, y1 = box

    is_ipad = device.startswith("ipad")
    is_duo_inner = device == "iphone-duo-inner"
    is_duo_outer = device == "iphone-duo-outer"
    is_duo = is_duo_inner or is_duo_outer

    # A foldable always has its own shape; the phone and the tablet take the capture's (its screens are the store's).
    aspect = DUO_CLOSED if is_duo_outer else DUO_OPEN if is_duo_inner else screen.width / max(1, screen.height)
    bw, bh = max(1, x1 - x0), max(1, y1 - y0)
    cropped = crop_bottom > 0.0 and not is_duo
    if cropped:
        # Scale the full screenshot slightly taller so the bottom bleeds naturally past H
        # instead of slicing off the shot and drawing an amputated bottom border.
        target_h = int(round((H - y0) / max(0.5, 1.0 - min(0.25, crop_bottom))))
        pw = max(1, int(round(target_h * aspect)))
        if pw > bw:
            pw = bw
            ph = max(1, int(round(pw / aspect)))
        else:
            ph = target_h
        # Keep gentle tilt on bottom-cropped frames so neither bottom corner dangles above H.
        if abs(tilt) > 1.5 and (y0 + ph) > H:
            tilt = math.copysign(1.5, tilt)
    else:
        ph = bh
        pw = max(1, int(round(ph * aspect)))
        if pw > bw:
            pw = bw
            ph = max(1, int(round(pw / aspect)))
    px0 = x0 + (bw - pw) // 2
    py0 = y0
    px1, py1 = px0 + pw, py0 + ph

    # The ink: light on the phone and the folded Duo, heavier on the two big panels (the tablet and the unfolded Duo),
    # where a wider, looser line keeps the drawn look at that size instead of turning into a clean printed border.
    broad = is_ipad or is_duo_inner
    ink_w = max(2, int(round(min(pw, ph) * (0.0049 if broad else 0.004))))
    ins = max(3, ink_w)
    ink_wobble = 4.0 if broad else 3.0
    ink_step = 15.0 if broad else 20.0

    # Each device's corners and bezel, in its own proportions: the phone's rounder frame with near edge-to-edge glass, the
    # tablet's tighter corners and visibly thicker warm bezel, the foldable's flat hinge side and rounded end.
    if is_duo_outer:
        spine = max(4, int(round(pw * DUO_SPINE)))
        radii = (pw * DUO_SPINE_R, pw * DUO_END_R, pw * DUO_END_R, pw * DUO_SPINE_R)
        pad_in = ins + ink_w + max(5, int(round(min(pw, ph) * 0.006)))
        left_in = pad_in + spine
    elif is_duo_inner:
        spine = 0
        r = ph * DUO_END_R
        radii = (r, r, r, r)
        pad_in = ins + ink_w + max(5, int(round(min(pw, ph) * 0.006)))
        left_in = pad_in
    elif is_ipad:
        spine = 0
        r = ph * IPAD_R
        radii = (r, r, r, r)
        pad_in = ins + ink_w + max(10, int(round(pw * 0.023)))
        left_in = pad_in
    else:
        spine = 0
        r = ph * IPHONE_R
        radii = (r, r, r, r)
        pad_in = ins + ink_w + max(4, int(round(pw * 0.013)))
        left_in = pad_in
    inner_w = max(1, pw - left_in - pad_in)
    inner_h = max(1, ph - 2 * pad_in)
    inner_radii = tuple(max(0.0, rad - pad_in) for rad in radii)

    if border_color is None:
        border_color = (_STARLIGHT[0], _STARLIGHT[1], _STARLIGHT[2], 238) if theme == "dark" else (_INK[0], _INK[1], _INK[2], 238)
    # Tablets and the foldable fill the band with a warm dark bezel; a phone keeps the lighter backing.
    backing = (34, 30, 26, 255) if theme == "dark" else (44, 39, 34, 255)
    if not (is_ipad or is_duo):
        backing = (28, 25, 22, 255) if theme == "dark" else (246, 241, 232, 255)

    device_layer = Image.new("RGBA", (pw, ph), (0, 0, 0, 0))
    ImageDraw.Draw(device_layer).polygon(_shape_pts(pw, ph, radii), fill=backing)

    mask = Image.new("L", (inner_w, inner_h), 0)
    ImageDraw.Draw(mask).polygon(_shape_pts(inner_w, inner_h, inner_radii), fill=255)
    device_layer.paste(_fill(screen, inner_w, inner_h), (left_in, pad_in), mask)
    dd = ImageDraw.Draw(device_layer)

    island: tuple[float, float, float, float] | None = None
    punch: tuple[float, float, float] | None = None
    if is_duo_outer:
        # The cover screen's camera: a round punch in the top right corner, away from the hinge.
        punch_r = max(3.5, inner_w * 0.022)
        punch = (left_in + inner_w * 0.880, pad_in + inner_h * 0.085, punch_r)
        # The hinge, in its own width: lit titanium beyond the cover's edge.
        spine_layer = Image.new("RGBA", (pw, ph), (0, 0, 0, 0))
        sd = ImageDraw.Draw(spine_layer)
        sd.rectangle([ins, ins, ins + spine, ph - ins],
                     fill=(208, 200, 186, 132) if theme == "light" else (128, 120, 108, 132))
        sd.line([(ins + spine, ins + max(radii[0], 4)), (ins + spine, ph - ins - max(radii[3], 4))],
                fill=(255, 255, 255, 90), width=max(1, ink_w // 2))
        device_layer = Image.alpha_composite(device_layer, spine_layer)
        dd = ImageDraw.Draw(device_layer)
        # The pages inside the far edges, so the cover reads as a book rather than a slab.
        page_hair = max(1, int(round(ink_w * 0.9)))
        for i in range(3):
            edge = ink_w * 0.4 + page_hair * (i + 1)
            dd.line([(pw - ins - edge, pad_in), (pw - ins - edge, ph - pad_in)], fill=(238, 229, 211, 140), width=page_hair)
            dd.line([(left_in, ph - ins - edge), (pw - pad_in, ph - ins - edge)], fill=(238, 229, 211, 120), width=page_hair)
            dd.line([(left_in + spine, ins + edge), (pw - pad_in, ins + edge)], fill=(238, 229, 211, 100), width=page_hair)
    elif is_duo_inner:
        # The fold: a soft crease down the middle, lit along its left side, and no camera hole at all (it is under the
        # display on the unfolded Duo).
        fold = Image.new("RGBA", (pw, ph), (0, 0, 0, 0))
        fd = ImageDraw.Draw(fold)
        cx_mid = left_in + inner_w / 2.0
        crease_w = max(3, int(round(pw * 0.0045)))
        for dx in range(-crease_w, crease_w + 1):
            a = int(46 * (1.0 - abs(dx) / (crease_w + 1)))
            fd.line([(cx_mid + dx, pad_in), (cx_mid + dx, ph - pad_in)], fill=(18, 16, 14, a), width=1)
        fd.line([(cx_mid - crease_w - 1, pad_in), (cx_mid - crease_w - 1, ph - pad_in)],
                fill=(255, 252, 246, 40), width=max(1, int(round(pw * 0.0012))))
        device_layer = Image.alpha_composite(device_layer, fold)
        dd = ImageDraw.Draw(device_layer)
    elif is_ipad:
        # The tablet's front camera, in the middle of the top bezel's band.
        cam_cy = pad_in / 2.0 + ins
        cam_r = max(3.0, min(pw * 0.010, pad_in * 0.34))
        punch = (left_in + inner_w / 2.0, cam_cy, cam_r)
    else:
        # The phone's Dynamic Island: a pill across the top of the glass, with its lens.
        island_w = max(44.0, inner_w * 0.29)
        island_h = max(14.0, inner_w * 0.048)
        island = (left_in + (inner_w - island_w) / 2.0, pad_in + max(6.0, inner_w * 0.02), island_w, island_h)

    if island is not None:
        ix, iy, iw, ih = island
        dd.rounded_rectangle([ix, iy, ix + iw, iy + ih], radius=ih / 2.0, fill=(18, 16, 14, 248))
        lens_r = max(2.0, ih * 0.28)
        lens_cx = ix + iw - ih * 0.62
        lens_cy = iy + ih / 2.0
        dd.ellipse([lens_cx - lens_r, lens_cy - lens_r, lens_cx + lens_r, lens_cy + lens_r],
                   fill=(58, 54, 50, 255), outline=(104, 98, 90, 255), width=max(1, int(round(lens_r * 0.4))))
    if punch is not None:
        _lens(dd, punch[0], punch[1], punch[2])

    # The ink: two wandering passes of the device's own shape, its screen's hairline, and the sketchy island or camera ring.
    ink_layer = Image.new("RGBA", (pw * 2, ph * 2), (0, 0, 0, 0))
    idr = ImageDraw.Draw(ink_layer)
    second = ins + (4 if broad else 1)  # a second wandering line, held a little further in on the big panels
    draw_stroke(idr, [(x * 2, y * 2) for x, y in _shape_pts(pw, ph, radii)],
                border_color, ink_w * 2, seed=seed, wobble=ink_wobble, step=ink_step)
    draw_stroke(idr, [((second + x) * 2, (second + y) * 2) for x, y in
                      _shape_pts(pw - 2 * second, ph - 2 * second,
                                 tuple(max(0.0, r - second) for r in radii))],
                border_color, max(2, int(round(ink_w * (1.35 if broad else 1.7)))), seed=seed + 17,
                wobble=ink_wobble * 0.62, step=ink_step)
    draw_stroke(idr, [((left_in + x) * 2, (pad_in + y) * 2) for x, y in _shape_pts(inner_w, inner_h, inner_radii)],
                border_color, max(2, int(round(ink_w * (1.15 if broad else 1.0)))), seed=seed + 23,
                wobble=1.8 if broad else 1.5, step=18.0)
    if is_duo_outer:
        spine_x = (ins + spine) * 2
        draw_stroke(idr, [(spine_x, (ins + radii[0] + 2) * 2), (spine_x, (ph - ins - radii[3] - 2) * 2)],
                    border_color, max(2, int(round(ink_w * 1.8))), seed=seed + 29, wobble=1.2, step=14.0)
    if is_duo_inner:
        for hy in (ins * 2, (ph - ins) * 2):
            draw_stroke(idr, [(pw - max(10.0, pw * 0.010), hy), (pw + max(10.0, pw * 0.010), hy)],
                        border_color, max(4, ink_w * 2 + 5), seed=seed + 41, wobble=0.7, step=8.0)
    if island is not None:
        ix, iy, iw, ih = island
        draw_stroke(idr, _rrect_pts(ix * 2, iy * 2, iw * 2, ih * 2, (ih / 2.0) * 2),
                    border_color, max(2, ink_w * 2 + 1), seed=seed + 31, wobble=1.4, step=14.0)
    if punch is not None:
        px_c, py_c, pr = punch
        ring = (206, 198, 184, 210) if is_ipad else border_color
        draw_stroke(idr, _circle_pts(px_c * 2, py_c * 2, pr * 2, 16), ring,
                    max(2, ink_w * 2), seed=seed + 31, wobble=0.6, step=5.0)

    # Subtle hand-drawn side buttons along the outer ink outline. A foldable carries its buttons on its right half only.
    edge_l, edge_r = ins * 2, (pw - ins) * 2
    buttons = ((edge_r, 0.21, 0.29),) if is_duo else (
        (edge_r, 0.21, 0.29),   # power button on the right edge
        (edge_l, 0.26, 0.33),   # volume up on the left edge
        (edge_l, 0.35, 0.42),   # volume down on the left edge
    )
    for i, (edge_x, a, b) in enumerate(buttons):
        draw_stroke(idr, [(edge_x, ph * 2 * a), (edge_x, ph * 2 * b)], border_color,
                    max(2, ink_w * 2 + 2), seed=seed + 53 + i, wobble=1.0, step=9.0)

    device_layer = Image.alpha_composite(device_layer, ink_layer.resize((pw, ph), Image.Resampling.LANCZOS))

    # Soft warm drop shadow sitting under the device.
    pad = max(6, int(round(min(pw, ph) * 0.04)))
    shadow = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    ImageDraw.Draw(shadow).rounded_rectangle(
        [int(px0 + pad * 0.3), int(py0 + pad * 0.6), int(px1 + pad * 0.5), int(py1 + pad * 0.6)],
        radius=max(radii), fill=(74, 52, 24, 96 if theme == "dark" else 72),
    )
    canvas = Image.alpha_composite(canvas, shadow.filter(ImageFilter.GaussianBlur(radius=pad * 0.9)))

    if abs(tilt) > 0.01:
        device_layer = device_layer.rotate(tilt, resample=Image.Resampling.BICUBIC, expand=True)
    dest = (
        int(round((px0 + px1 - device_layer.width) / 2.0)),
        int(round((py0 + py1 - device_layer.height) / 2.0)),
    )
    placed = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    _blit(placed, device_layer, dest)
    rect = placed.getbbox() or (px0, py0, px1, py1)
    return Image.alpha_composite(canvas, placed), rect


def draw_handdrawn_device_frame(
    canvas: Image.Image,
    shot: Image.Image,
    box: tuple[int, int, int, int],
    *,
    device: str,
    theme: str,
    tilt: float = 0.0,
    crop_bottom: float = 0.0,
    seed: int = 100,
    border_color: RGBA | None = None,
) -> tuple[Image.Image, tuple[int, int, int, int]]:
    """Fit ``shot`` into a hand-drawn device of the real device's shape and composite it.

    ``box`` is the (x0, y0, x1, y1) area the device is fitted into, top aligned and centred horizontally.
    ``crop_bottom`` trims that fraction off the shot's bottom (tab bars, home indicators) and lets the frame run down to
    the canvas bottom; a foldable keeps its own shape whatever the capture is. The outline is a double-pass sketchy ink
    line, the corners are each device's own, and the camera is where that device's camera is: the phone's Dynamic Island,
    the tablet's dot in its top bezel, the Duo's punch in the cover's top corner and none at all on its inner display.
    ``tilt`` rotates the whole device layer. Returns the canvas and the rect the device covers on it.
    """
    return _device_frame(canvas, shot, box, device=device, theme=theme, tilt=tilt, crop_bottom=crop_bottom,
                         seed=seed, border_color=border_color)


def draw_constellation_bleed(
    canvas: Image.Image,
    W: int,
    H: int,
    frame_rect: tuple[int, int, int, int],
    seed: int = 500,
) -> Image.Image:
    """Star-chart background whose coloured rays and glowing nodes bleed off the device."""
    from PIL import ImageFilter

    canvas = draw_constellation_bg(canvas.convert("RGBA"), W, H, _STARLIGHT, seed=seed)
    fx0, fy0, fx1, fy1 = frame_rect
    palette = (_TEAL, _SAGE, _ROSE, _TERRA, _STARLIGHT)
    scale = max(1.0, W / 1320.0)
    stroke = max(2, int(round(1.8 * scale))) * 2

    rays = Image.new("RGBA", (W * 2, H * 2), (0, 0, 0, 0))
    rd = ImageDraw.Draw(rays)
    glow = Image.new("RGBA", (W * 2, H * 2), (0, 0, 0, 0))
    gd = ImageDraw.Draw(glow)

    # (anchor x, anchor y, outward x, outward y, reach) around left, right and top edges.
    anchors: list[tuple[float, float, float, float, float]] = []
    for frac, reach in ((0.26, 0.66), (0.52, 0.82), (0.76, 0.55)):
        anchors.append((fx0, fy0 + (fy1 - fy0) * frac, -1.0, 0.0, fx0 * reach))
    for frac, reach in ((0.20, 0.62), (0.48, 0.84), (0.72, 0.58)):
        anchors.append((fx1, fy0 + (fy1 - fy0) * frac, 1.0, 0.0, (W - fx1) * reach))
    for frac, reach in ((0.30, 0.70), (0.62, 0.52)):
        anchors.append((fx0 + (fx1 - fx0) * frac, fy0, 0.0, -1.0, fy0 * reach))

    for i, (ax, ay, ux, uy, reach) in enumerate(anchors):
        reach = max(24.0, reach)
        swing = math.sin((seed + i * 3) * 1.7) * 0.26
        dx = ux * math.cos(swing) - uy * math.sin(swing)
        dy = ux * math.sin(swing) + uy * math.cos(swing)
        ex, ey = ax + dx * reach, ay + dy * reach
        mx = (ax + ex) / 2.0 - dy * reach * 0.22
        my = (ay + ey) / 2.0 + dx * reach * 0.22
        tint = palette[(seed + i) % len(palette)]
        draw_stroke(
            rd, _quad_pts((ax * 2, ay * 2), (mx * 2, my * 2), (ex * 2, ey * 2), 20),
            (tint[0], tint[1], tint[2], 118), stroke, seed=seed + i * 7, wobble=2.6, step=16.0,
        )
        nr = (4.6 + (i % 3) * 1.4) * scale * 2.0
        gd.ellipse(
            [ex * 2 - nr * 3, ey * 2 - nr * 3, ex * 2 + nr * 3, ey * 2 + nr * 3],
            fill=(tint[0], tint[1], tint[2], 70),
        )
        rd.ellipse(
            [ex * 2 - nr, ey * 2 - nr, ex * 2 + nr, ey * 2 + nr],
            fill=(tint[0], tint[1], tint[2], 215),
        )
        core = max(1.6, nr * 0.42)
        rd.ellipse(
            [ex * 2 - core, ey * 2 - core, ex * 2 + core, ey * 2 + core],
            fill=(_STARLIGHT[0], _STARLIGHT[1], _STARLIGHT[2], 220),
        )
        draw_stroke(
            rd, _circle_pts(ex * 2, ey * 2, nr * 2.1, 20),
            (tint[0], tint[1], tint[2], 150), stroke, seed=seed + 40 + i, wobble=1.2, step=8.0,
        )
        sx, sy = ax + dx * reach * 0.45, ay + dy * reach * 0.45
        rd.ellipse(
            [sx * 2 - nr * 0.55, sy * 2 - nr * 0.55, sx * 2 + nr * 0.55, sy * 2 + nr * 0.55],
            fill=(tint[0], tint[1], tint[2], 170),
        )

    blur = max(6, int(round(12 * scale)))
    canvas = Image.alpha_composite(
        canvas, glow.filter(ImageFilter.GaussianBlur(radius=blur)).resize((W, H), Image.Resampling.LANCZOS)
    )
    return Image.alpha_composite(canvas, rays.resize((W, H), Image.Resampling.LANCZOS))


def draw_waveform_bridge(
    canvas: Image.Image,
    frame_rect: tuple[int, int, int, int],
    color: RGBA,
    side: str = "right",
    seed: int = 610,
) -> Image.Image:
    """Hand-drawn ink audio waveform radiating cleanly outside one vertical edge of the device frame (never covering screen text)."""
    canvas = canvas.convert("RGBA")
    W, H = canvas.size
    fx0, fy0, fx1, fy1 = frame_rect
    avail = (W - fx1 - 12) if side == "right" else (fx0 - 12)
    span = max(84.0, min(avail, (fx1 - fx0) * 0.22))
    mid_y = fy0 + (fy1 - fy0) * 0.56
    amp = max(22.0, (fy1 - fy0) * 0.068)

    art = Image.new("RGBA", (W * 2, H * 2), (0, 0, 0, 0))
    ad = ImageDraw.Draw(art)
    bar_w = max(3, int(round(span * 0.032))) * 2
    heights = (0.36, 0.74, 0.48, 0.92, 0.58, 0.78, 0.40, 0.62)
    start_x = (fx1 + 10.0) if side == "right" else (fx0 - 10.0 - span)
    for i, hf in enumerate(heights):
        x = start_x + span * (i + 0.5) / len(heights)
        bar_h = amp * max(0.18, hf + 0.12 * math.sin((seed + i) * 1.9))
        draw_stroke(
            ad, [(x * 2, (mid_y - bar_h) * 2), (x * 2, (mid_y + bar_h) * 2)],
            color, bar_w, seed=seed + i * 5, wobble=1.6, step=10.0,
        )
    baseline = _wave_pts(start_x - 6.0, mid_y, amp * 0.18, 1.6, span + 18.0, 24)
    draw_stroke(
        ad, _xf(baseline, 0.0, 0.0, 2.0), color,
        max(3, int(round(span * 0.022))) * 2, seed=seed + 61, wobble=1.2, step=12.0,
    )
    return Image.alpha_composite(canvas, art.resize((W, H), Image.Resampling.LANCZOS))


def draw_popout_card(
    canvas: Image.Image,
    card_img: Image.Image,
    anchor_rect: tuple[int, int, int, int],
    *,
    theme: str,
    border_color: RGBA,
    seed: int = 640,
) -> Image.Image:
    """Zoomed-in detail card hanging off a lower corner of ``anchor_rect`` with a wobbly border."""
    from PIL import ImageFilter

    canvas = canvas.convert("RGBA")
    W, H = canvas.size
    ax0, ay0, ax1, ay1 = anchor_rect
    aw, ah = max(1, ax1 - ax0), max(1, ay1 - ay0)
    card = card_img.convert("RGBA")

    cw = max(80, int(round(aw * 0.56)))
    ch = max(60, int(round(cw * card.height / card.width)))
    if ch > int(ah * 0.72):
        ch = max(60, int(ah * 0.72))
        cw = max(80, int(round(ch * card.width / card.height)))

    margin = max(10, int(round(min(W, H) * 0.03)))
    if seed % 2 == 0:  # lower-right corner
        bx1 = min(W - margin, ax1 + int(cw * 0.26))
        bx0 = bx1 - cw
    else:  # lower-left corner
        bx0 = max(margin, ax0 - int(cw * 0.26))
        bx1 = bx0 + cw
    by1 = min(H - margin, ay1 + int(ch * 0.16))
    by0 = by1 - ch
    if by0 < margin:
        by0 = margin
        by1 = by0 + ch

    r = max(10, int(round(min(cw, ch) * 0.08)))
    ink_w = max(4, int(round(min(cw, ch) * 0.016)))
    ins = max(3, ink_w)
    pad_in = ins + ink_w + 2
    iw, ih = max(1, cw - 2 * pad_in), max(1, ch - 2 * pad_in)
    layer = Image.new("RGBA", (cw, ch), (0, 0, 0, 0))
    backing = (28, 25, 22, 255) if theme == "dark" else (246, 241, 232, 255)
    ImageDraw.Draw(layer).rounded_rectangle(
        [ins + 1, ins + 1, cw - 2 - ins, ch - 2 - ins], radius=max(4, r - 1), fill=backing
    )
    mask = Image.new("L", (iw, ih), 0)
    ImageDraw.Draw(mask).rounded_rectangle([0, 0, iw - 1, ih - 1], radius=max(4, r - pad_in), fill=255)
    layer.paste(card.resize((iw, ih), Image.Resampling.LANCZOS), (pad_in, pad_in), mask)

    ink = Image.new("RGBA", (cw * 2, ch * 2), (0, 0, 0, 0))
    draw_sketch_rrect(
        ImageDraw.Draw(ink), ins * 2, ins * 2, (cw - 2 * ins) * 2, (ch - 2 * ins) * 2, r=r * 2,
        color=border_color, width=ink_w * 2,
        seed=seed, wobble=3.0,
    )
    layer = Image.alpha_composite(layer, ink.resize((cw, ch), Image.Resampling.LANCZOS))

    pad = max(6, int(round(min(cw, ch) * 0.06)))
    shadow = Image.new("RGBA", (W, H), (0, 0, 0, 0))
    ImageDraw.Draw(shadow).rounded_rectangle(
        [bx0, by0 + pad // 2, bx1, by1 + pad // 2], radius=r,
        fill=(64, 46, 22, 104 if theme == "light" else 84),
    )
    canvas = Image.alpha_composite(canvas, shadow.filter(ImageFilter.GaussianBlur(radius=pad)))
    _blit(canvas, layer, (bx0, by0))
    return canvas


def make_ai_atrium_amber_slide(
    src: Path,
    out: Path,
    size: tuple[int, int],
    tok: dict[str, str],
    hex_rgba: Callable[[str, int], RGBA],
    load_font: Callable[[str, int], ImageFont.FreeTypeFont],
    *,
    device: str,
    eyebrow: str,
    title: str,
    subtitle: str,
) -> None:
    """Amber card: the framed screenshot flanked by a hand-drawn atrium and a crossed-out cloud."""
    W, H = size
    is_landscape = W > H
    is_ipad = W > 1600 and not is_landscape
    canvas = _honey_canvas(W, H, tok, hex_rgba)
    ink = hex_rgba(tok["on-honey"], 255)
    draw = ImageDraw.Draw(canvas)

    if is_landscape:
        eye_font = load_font("Inter-SemiBold.ttf", 26)
        title_font = load_font("Marcellus-Regular.ttf", 68)
        sub_font = load_font("Caveat-SemiBold.ttf", 44)
    else:
        eye_font = load_font("Inter-SemiBold.ttf", 34 if not is_ipad else 44)
        title_font = load_font("Marcellus-Regular.ttf", 116 if not is_ipad else 146)
        sub_font = load_font("Caveat-SemiBold.ttf", 62 if not is_ipad else 76)

    eye_w = draw.textlength(eyebrow, font=eye_font)
    draw.text(((W - eye_w) / 2, int(H * (0.042 if is_landscape else 0.052))), eyebrow, font=eye_font, fill=ink)

    title_y = int(H * (0.082 if is_landscape else 0.092))
    line_h = _text_height(draw, title_font)
    for line in title.split("\n"):
        line_w = draw.textlength(line, font=title_font)
        draw.text(((W - line_w) / 2, title_y), line, font=title_font, fill=ink)
        title_y += int(line_h * (1.20 if is_landscape else 1.30))

    # Flanking pen illustrations stay behind the device frame.
    art = Image.new("RGBA", (W * 2, H * 2), (0, 0, 0, 0))
    ad = ImageDraw.Draw(art)
    stroke_w = 9 if not is_ipad else 11
    flank = (1.55 if is_landscape else (1.45 if not is_ipad else 1.85)) * 2.0
    draw_atrium(ad, W * 0.112 * 2, H * 0.60 * 2, flank, ink, stroke_w, seed=910)
    draw_cloud(ad, W * 0.888 * 2, H * 0.46 * 2, flank * 0.92, ink, stroke_w, crossed=True, seed=940)
    canvas = Image.alpha_composite(canvas, art.resize((W, H), Image.Resampling.LANCZOS))

    shot = Image.open(src)
    shot.load()
    box = (int(W * 0.24), int(H * 0.255), int(W * 0.76), int(H * 0.875)) if is_landscape else (int(W * 0.20), int(H * 0.295), int(W * 0.80), int(H * 0.885))
    canvas, _ = draw_handdrawn_device_frame(
        canvas, shot, box, device=device, theme="light", seed=960, border_color=ink,
    )

    draw = ImageDraw.Draw(canvas)
    sub_w = draw.textlength(subtitle, font=sub_font)
    draw.text(
        ((W - sub_w) / 2, H - _text_height(draw, sub_font) - int(H * 0.045)),
        subtitle, font=sub_font, fill=ink,
    )

    out.parent.mkdir(parents=True, exist_ok=True)
    canvas.convert("RGB").save(out, format="PNG", optimize=True)


def make_beyond_landscape_poster(
    out: Path,
    size: tuple[int, int],
    tok: dict[str, str],
    hex_rgba: Callable[[str, int], RGBA],
    load_font: Callable[[str, int], ImageFont.FreeTypeFont],
) -> None:
    """Landscape honey poster: 'Beyond one device' on the left, the device mesh on the right."""
    W, H = size
    canvas = _honey_canvas(W, H, tok, hex_rgba)
    ink = hex_rgba(tok["on-honey"], 255)

    art = Image.new("RGBA", (W * 2, H * 2), (0, 0, 0, 0))
    ad = ImageDraw.Draw(art)
    margin_x = int(W * 0.042)
    margin_y = int(H * 0.072)
    border_w = max(8, int(round(min(W, H) * 0.014)))
    draw_sketch_rrect(
        ad, margin_x * 2, margin_y * 2, (W - 2 * margin_x) * 2, (H - 2 * margin_y) * 2,
        r=max(60, int(min(W, H) * 0.12)), color=ink, width=border_w, seed=810, wobble=3.4,
    )

    mesh_s = min((W * 0.44) / 300.0, (H * 0.62) / 420.0) * 2.0
    draw_beyond_mesh(ad, W * 0.70 * 2, H * 0.52 * 2, max(0.6, mesh_s), ink, width=border_w, seed=820)

    canvas = Image.alpha_composite(canvas, art.resize((W, H), Image.Resampling.LANCZOS))
    draw = ImageDraw.Draw(canvas)

    title_font = load_font("Marcellus-Regular.ttf", max(28, int(H * 0.145)))
    cap_font = load_font("Caveat-SemiBold.ttf", max(18, int(H * 0.072)))
    text_x = int(W * 0.088)
    ty = int(H * 0.305)
    line_h = _text_height(draw, title_font)
    for line in ("Beyond", "one device"):
        draw.text((text_x, ty), line, font=title_font, fill=ink)
        ty += int(line_h * 1.22)
    draw.text((text_x, ty + int(H * 0.055)), "your own atrium at home", font=cap_font, fill=ink)

    out.parent.mkdir(parents=True, exist_ok=True)
    canvas.convert("RGB").save(out, format="PNG", optimize=True)
