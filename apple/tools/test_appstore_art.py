#!/usr/bin/env python3
"""Tests for the hand-drawn device frame, constellation bleed, waveform and amber helpers.

Every input is synthetic: flat blocks of colour, so ink and bleed pixels can be
counted by brightness alone.
"""

from __future__ import annotations

import sys
import tempfile
import unittest
from pathlib import Path

from PIL import Image, ImageFont

sys.path.insert(0, str(Path(__file__).resolve().parent))

import appstore_art

TOK = {"honey": "#F2A20F", "on-honey": "#1E1B17"}
BG = (18, 16, 22, 255)
INK = (243, 236, 223, 255)
CANVAS = (900, 1500)


def hex_rgba(value: str, alpha: int = 255):
    v = value.lstrip("#")
    return (int(v[0:2], 16), int(v[2:4], 16), int(v[4:6], 16), alpha)


def load_font(name: str, size: int):
    try:
        return ImageFont.load_default(size=size)
    except TypeError:  # Pillow before 10.1 has no sized default font.
        return ImageFont.load_default()


def count(img: Image.Image, box: tuple[int, int, int, int], matches) -> int:
    """Number of pixels in ``box`` for which ``matches(rgb)`` holds."""
    x0, y0, x1, y1 = box
    px = img.convert("RGB").load()
    return sum(1 for x in range(x0, x1) for y in range(y0, y1) if matches(px[x, y]))


def shot(width: int = 600, height: int = 1300, light: bool = False) -> Image.Image:
    """Synthetic screenshot: one flat base plus a contrasting middle band."""
    base = (246, 244, 238) if light else (74, 68, 60)
    band = (206, 198, 182) if light else (150, 140, 120)
    img = Image.new("RGB", (width, height), base)
    img.paste(band, (0, height // 3, width, height * 2 // 3))
    return img


class AppstoreArtTest(unittest.TestCase):
    def setUp(self) -> None:
        self._tmpdir = tempfile.TemporaryDirectory()
        self.tmp = Path(self._tmpdir.name)

    def tearDown(self) -> None:
        self._tmpdir.cleanup()

    @staticmethod
    def canvas() -> Image.Image:
        return Image.new("RGBA", CANVAS, BG)

    def test_handdrawn_device_frame_fits_box_and_draws_ink(self) -> None:
        box = (60, 120, 840, 1400)
        out, rect = appstore_art.draw_handdrawn_device_frame(
            self.canvas(), shot(), box, device="iphone", theme="dark"
        )
        self.assertEqual(out.size, CANVAS)
        self.assertEqual(out.mode, "RGBA")
        self.assertGreaterEqual(rect[0], box[0])
        self.assertEqual(rect[1], box[1])
        self.assertLessEqual(rect[2], box[2])
        self.assertLessEqual(rect[3], box[3])
        # The screen keeps the shot's aspect ratio inside the box.
        self.assertAlmostEqual(
            (rect[2] - rect[0]) / (rect[3] - rect[1]), 600 / 1300, delta=0.01
        )
        # Screen content survives the rounded mask.
        self.assertGreater(
            count(out, (rect[0] + 80, rect[1] + 240, rect[0] + 200, rect[1] + 340),
                  lambda p: sum(p) < 400),
            1000,
        )
        # The sketchy outline sits on the left edge.
        self.assertGreater(
            count(out, (rect[0] + 1, rect[1] + 200, rect[0] + 14, rect[1] + 600),
                  lambda p: sum(p) > 400),
            100,
        )

    def test_dynamic_island_and_tablet_bezel(self) -> None:
        box = (60, 120, 840, 1400)
        phone, prect = appstore_art.draw_handdrawn_device_frame(
            self.canvas(), shot(), box, device="iphone", theme="dark"
        )
        tablet, trect = appstore_art.draw_handdrawn_device_frame(
            self.canvas(), shot(), box, device="ipad", theme="dark"
        )

        # A deep dark pill sits centred near the top of the phone screen.
        px = phone.convert("RGB").load()
        pill = [
            (x, y)
            for y in range(prect[1] + 2, prect[1] + 48)
            for x in range(prect[0] + 40, prect[2] - 40)
            if sum(px[x, y]) < 120
        ]
        self.assertGreater(len(pill), 300)
        pill_cx = (min(x for x, _ in pill) + max(x for x, _ in pill)) / 2
        self.assertAlmostEqual(pill_cx, (prect[0] + prect[2]) / 2, delta=6)
        self.assertLess(min(y for _, y in pill) - prect[1], 48)

        # The tablet bezel is a warm dark band, and it is visibly thicker than the phone's.
        self.assertGreater(
            count(tablet, (trect[0] + 8, trect[1] + 200, trect[0] + 20, trect[1] + 900),
                  lambda p: abs(p[0] - 34) < 10 and abs(p[1] - 30) < 10 and abs(p[2] - 26) < 10),
            100,
        )

        def screen_span(img: Image.Image, rect: tuple[int, int, int, int]) -> int:
            y = (rect[1] + rect[3]) // 2
            sp = img.convert("RGB").load()
            xs = [
                x for x in range(rect[0], rect[2])
                if abs(sp[x, y][0] - 150) < 12
                and abs(sp[x, y][1] - 140) < 12
                and abs(sp[x, y][2] - 120) < 12
            ]
            return max(xs) - min(xs)

        self.assertGreater(screen_span(phone, prect) - screen_span(tablet, trect), 16)

    def test_handdrawn_device_frame_tilt_and_crop(self) -> None:
        box = (60, 120, 840, 1400)
        _, flat = appstore_art.draw_handdrawn_device_frame(
            self.canvas(), shot(), box, device="iphone", theme="dark"
        )
        tilted_out, tilted = appstore_art.draw_handdrawn_device_frame(
            self.canvas(), shot(), box, device="iphone", theme="dark", tilt=7.0
        )
        self.assertEqual(tilted_out.size, CANVAS)
        self.assertLess(tilted[0], flat[0])
        self.assertLess(tilted[1], flat[1])
        self.assertGreater(tilted[2], flat[2])
        self.assertGreater(tilted[3], flat[3])

        # Trimming the shot's bottom lets the frame reach the canvas bottom edge.
        crop_box = (20, 120, 880, 1500)
        _, cropped = appstore_art.draw_handdrawn_device_frame(
            self.canvas(), shot(), crop_box, device="iphone", theme="light", crop_bottom=0.25
        )
        self.assertEqual(cropped[3], CANVAS[1])
        self.assertGreater(
            (cropped[2] - cropped[0]) / (cropped[3] - cropped[1]),
            (flat[2] - flat[0]) / (flat[3] - flat[1]),
        )

    def test_constellation_bleed_rays_reach_the_margins(self) -> None:
        out = appstore_art.draw_constellation_bleed(
            self.canvas(), CANVAS[0], CANVAS[1], (150, 300, 750, 1200)
        )
        self.assertEqual(out.size, CANVAS)
        self.assertEqual(out.mode, "RGBA")
        self.assertGreater(count(out, (40, 500, 145, 1050), lambda p: sum(p) > 200), 50)
        self.assertGreater(count(out, (755, 480, 890, 1050), lambda p: sum(p) > 200), 50)
        self.assertGreater(count(out, (200, 60, 700, 295), lambda p: sum(p) > 200), 20)

    def test_waveform_bridge_straddles_the_chosen_edge(self) -> None:
        frame = (200, 400, 700, 1200)
        right = appstore_art.draw_waveform_bridge(self.canvas(), frame, INK, side="right")
        self.assertEqual(right.size, CANVAS)
        self.assertEqual(right.mode, "RGBA")
        self.assertGreater(count(right, (705, 700, 850, 1030), lambda p: sum(p) > 400), 100)

        left = appstore_art.draw_waveform_bridge(self.canvas(), frame, INK, side="left")
        self.assertGreater(count(left, (115, 700, 195, 1030), lambda p: sum(p) > 400), 100)
        self.assertEqual(count(left, (705, 700, 850, 1030), lambda p: sum(p) > 400), 0)

    def test_popout_card_hangs_off_a_lower_corner(self) -> None:
        card = Image.new("RGB", (300, 420), (240, 238, 232))
        anchor = (150, 300, 750, 1200)
        right = appstore_art.draw_popout_card(
            self.canvas(), card, anchor, theme="dark", border_color=INK, seed=640
        )
        self.assertEqual(right.size, CANVAS)
        self.assertEqual(right.mode, "RGBA")
        self.assertGreater(count(right, (520, 830, 800, 1250), lambda p: sum(p) > 600), 1000)

        left = appstore_art.draw_popout_card(
            self.canvas(), card, anchor, theme="light", border_color=INK, seed=641
        )
        self.assertGreater(count(left, (90, 830, 380, 1250), lambda p: sum(p) > 600), 1000)
        self.assertEqual(count(left, (520, 830, 800, 1250), lambda p: sum(p) > 600), 0)

    def test_ai_atrium_amber_slide(self) -> None:
        src = self.tmp / "src.png"
        shot(light=True).save(src)
        out = self.tmp / "ai-atrium.png"
        size = (1320, 2868)
        appstore_art.make_ai_atrium_amber_slide(
            src, out, size, TOK, hex_rgba, load_font,
            device="iphone", eyebrow="LOCAL AI",
            title="Your notes\nstay home", subtitle="on your own atrium",
        )
        self.assertTrue(out.exists())
        img = Image.open(out)
        img.load()
        self.assertEqual(img.size, size)
        self.assertEqual(img.mode, "RGB")
        r, g, b = img.getpixel((12, 12))
        self.assertTrue(r > 210 and 120 < g < 190 and b < 45, f"expected honey background, got {(r, g, b)}")
        # The framed screenshot sits in the middle of the honey card.
        self.assertGreater(count(img, (600, 1100, 720, 1400), lambda p: sum(p) > 500), 10000)
        # The atrium pen ink sits in the left margin beside it.
        self.assertGreater(count(img, (30, 1500, 240, 1900), lambda p: sum(p) < 220), 20)

    def test_beyond_landscape_poster(self) -> None:
        out = self.tmp / "beyond-landscape.png"
        size = (1600, 1000)
        appstore_art.make_beyond_landscape_poster(out, size, TOK, hex_rgba, load_font)
        self.assertTrue(out.exists())
        img = Image.open(out)
        img.load()
        self.assertEqual(img.size, size)
        self.assertEqual(img.mode, "RGB")
        r, g, b = img.getpixel((12, 12))
        self.assertTrue(r > 210 and 120 < g < 190 and b < 45, f"expected honey background, got {(r, g, b)}")
        # Title ink on the left half, device mesh ink on the right half.
        self.assertGreater(count(img, (120, 260, 700, 520), lambda p: sum(p) < 260), 20)
        self.assertGreater(count(img, (1100, 300, 1500, 760), lambda p: sum(p) < 260), 200)


if __name__ == "__main__":
    unittest.main()
