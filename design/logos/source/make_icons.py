#!/usr/bin/env python3
"""Makes every app icon and logo file from the three logo pictures in this folder (2048 px, all drawn on the same grid):

  full.jpg     the tile full bleed: lines and stylus on the honey gradient
  lines.jpg    the same without the stylus (Android's background layer)
  stylus.jpg   the stylus alone on flat green (#00FF00), cut out here

Run from the repo root: python3 design/logos/source/make_icons.py  (needs Pillow, numpy and ImageMagick's `magick`).
"""
import base64, io, subprocess
from pathlib import Path
import numpy as np
from PIL import Image, ImageDraw, ImageFilter

SRC = Path(__file__).parent
ROOT = SRC.parents[2]
TILE = (205, 205, 1843, 1843)  # where the tile sat in the first picture: everything is laid out relative to it
SIDE = TILE[2] - TILE[0]


def squircle_mask(size, inset):
    """The tile's shape (straight sides, corners easing in from 30% of the side), antialiased: white inside."""
    big = size * 4
    x0, x1 = inset * big, (1 - inset) * big
    p, c = (x1 - x0) * 0.3, (x1 - x0) * 0.3 * 0.3
    pts = []
    def corner(a, b, d, e):  # a cubic from a to e with controls b and d
        for i in range(25):
            t = i / 24
            pts.append(tuple((1-t)**3*a[k] + 3*(1-t)**2*t*b[k] + 3*(1-t)*t**2*d[k] + t**3*e[k] for k in (0, 1)))
    corner((x1-p, x0), (x1-c, x0), (x1, x0+c), (x1, x0+p))
    corner((x1, x1-p), (x1, x1-c), (x1-c, x1), (x1-p, x1))
    corner((x0+p, x1), (x0+c, x1), (x0, x1-c), (x0, x1-p))
    corner((x0, x0+p), (x0, x0+c), (x0+c, x0), (x0+p, x0))
    m = Image.new("L", (big, big), 0)
    ImageDraw.Draw(m).polygon(pts, fill=255)
    return m.resize((size, size), Image.LANCZOS)


def cut_out_green(path):
    """The stylus as RGBA: alpha from how green each pixel is, and the green taken back out of the edge pixels."""
    a = np.asarray(Image.open(path).convert("RGB")).astype(np.float32)
    r, g, b = a[..., 0], a[..., 1], a[..., 2]
    key = np.clip((g - np.maximum(r, b)) / 255.0, 0, 1)  # 1 on pure green, about 0 on the bone and its outline
    alpha = np.clip((1 - key - 0.06) / 0.88, 0, 1)  # JPEG noise: near-green is clear, near-solid is solid
    safe = np.maximum(alpha, 1e-3)
    out = np.empty(a.shape[:2] + (4,), np.float32)
    out[..., 0] = r / safe
    out[..., 1] = (g - (1 - alpha) * 255) / safe
    out[..., 2] = b / safe
    out[..., :3] = np.clip(out[..., :3], 0, 255)
    out[..., 3] = alpha * 255
    return Image.fromarray(out.astype(np.uint8), "RGBA")


def with_shadow(stylus):
    """A soft shadow below and to the right, as in full.jpg."""
    a = stylus.getchannel("A").filter(ImageFilter.GaussianBlur(12))
    shadow = Image.new("RGBA", stylus.size, (106, 58, 0, 0))
    shadow.putalpha(a.point(lambda v: v * 0.4))
    out = Image.new("RGBA", stylus.size, (0, 0, 0, 0))
    out.alpha_composite(shadow, (12, 18))
    out.alpha_composite(stylus)
    return out


def match_colour(lines, full, stylus_alpha):
    """lines.jpg's gradient drifted from full.jpg's: scale it, smoothly across the picture, to full.jpg's colours,
    measured where both show only the gradient (away from the stylus, its shadow and the lines)."""
    L = np.asarray(lines).astype(np.float32); F = np.asarray(full).astype(np.float32)
    small = stylus_alpha.resize((256, 256), Image.BILINEAR).filter(ImageFilter.MaxFilter(15))  # about 60 px around it, shadow included
    near = np.asarray(small.resize(stylus_alpha.size, Image.NEAREST)) > 4
    ok = ~near & (L.min(axis=2) > 0) & (L.sum(axis=2) > 300) & (F.sum(axis=2) > 300)
    ys, xs = np.nonzero(ok[::8, ::8]); ys, xs = ys * 8, xs * 8
    def terms(x, y):  # a smooth surface: a polynomial of degree 3 in x and y
        x, y = x / 2048.0, y / 2048.0
        return np.stack([np.ones_like(x), x, y, x*x, x*y, y*y, x**3, x*x*y, x*y*y, y**3], axis=-1)
    A = terms(xs.astype(np.float32), ys.astype(np.float32))
    gy, gx = np.mgrid[0:L.shape[0], 0:L.shape[1]].astype(np.float32)
    G = terms(gx, gy)
    smooth = np.empty_like(L)
    for k in range(3):
        f, l = F[ys, xs, k], L[ys, xs, k]
        use = l >= 8  # a channel near nothing (blue, in deep orange) says nothing about the drift
        coef = np.linalg.lstsq(A[use], f[use] / l[use], rcond=None)[0]
        smooth[..., k] = G @ coef
    return Image.fromarray(np.clip(L * smooth, 0, 255).astype(np.uint8), "RGB")


def adaptive_view(img, edge):
    """Android's 108dp layer: the tile's side becomes the 66dp safe zone, centred. Beyond the picture, `edge` repeats
    its edge pixels (the background) or leaves it clear (the stylus)."""
    span = round(SIDE * 108 / 66)
    off = round((TILE[0] + TILE[2]) / 2 - span / 2)
    buf = io.BytesIO(); img.save(buf, "PNG")
    cmd = ["magick", "png:-", "-virtual-pixel", edge, "-set", "option:distort:viewport", f"{span}x{span}{off:+d}{off:+d}",
           "-distort", "SRT", "0", "+repage", "png:-"]
    return Image.open(io.BytesIO(subprocess.run(cmd, input=buf.getvalue(), capture_output=True, check=True).stdout))


def main():
    full = Image.open(SRC / "full.jpg").convert("RGB")
    lines = Image.open(SRC / "lines.jpg").convert("RGB")
    bare = cut_out_green(SRC / "stylus.jpg")
    stylus = with_shadow(bare)
    lines = match_colour(lines, full, bare.getchannel("A"))
    tile = full.crop(TILE)

    # iOS: the tile full bleed (iOS rounds the corners), no transparency.
    tile.resize((1024, 1024), Image.LANCZOS).save(ROOT / "apple/Styli/Resources/Assets.xcassets/AppIcon.appiconset/AppIcon.png")

    # The mark: the tile with its corners rounded, on a clear background, filling 4% to 96%.
    mark = Image.new("RGBA", (1024, 1024), (0, 0, 0, 0))
    inner = round(1024 * 0.92)
    mark.paste(tile.resize((inner, inner), Image.LANCZOS), (round(1024 * 0.04),) * 2)
    mark.putalpha(squircle_mask(1024, 0.04))
    mark.resize((256, 256), Image.LANCZOS).save(ROOT / "core/desktop/icon.png")
    # The web's logo and favicon stay .svg files (everything refers to them by name): a picture inside an SVG.
    buf = io.BytesIO(); mark.resize((192, 192), Image.LANCZOS).save(buf, "PNG", optimize=True)
    svg = ('<svg xmlns="http://www.w3.org/2000/svg" width="400" height="400" viewBox="0 0 100 100">'
           f'<image width="100" height="100" href="data:image/png;base64,{base64.b64encode(buf.getvalue()).decode()}"/></svg>\n')
    for d in ("design/logos", "core/internal/web/ui/static/img"):
        for n in ("light", "dark"):
            (ROOT / d / f"styli-mark-{n}-bg.svg").write_text(svg)

    # Android's adaptive icon: the background with the lines, the stylus in front, and a black stylus for themed icons.
    bg = adaptive_view(lines, "mirror").convert("RGB")  # mirrored, the gradient runs on past the picture's edges
    fg = adaptive_view(stylus, "transparent").convert("RGBA")
    mono = Image.new("RGBA", fg.size, (0, 0, 0, 0))
    mono.putalpha(adaptive_view(bare, "transparent").convert("RGBA").getchannel("A"))
    for name, px in (("mdpi", 108), ("hdpi", 162), ("xhdpi", 216), ("xxhdpi", 324), ("xxxhdpi", 432)):
        d = ROOT / f"android/app/src/main/res/mipmap-{name}"
        bg.resize((px, px), Image.LANCZOS).save(d / "ic_launcher_background.png")
        fg.resize((px, px), Image.LANCZOS).save(d / "ic_launcher_foreground.png")
        mono.resize((px, px), Image.LANCZOS).save(d / "ic_launcher_monochrome.png")


if __name__ == "__main__":
    main()
