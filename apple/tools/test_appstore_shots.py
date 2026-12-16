#!/usr/bin/env python3
"""Tests for the hardware frames rendered by appstore_shots.make_slide.

The source screenshots are pure white, which never occurs in the slide
background, so the screen area is located by exact-white runs in the
centre column.
"""

from __future__ import annotations

import sys
import tempfile
import unittest
from pathlib import Path

from PIL import Image

sys.path.insert(0, str(Path(__file__).resolve().parent))

import appstore_shots

WHITE = (255, 255, 255)


class HardwareFrameTest(unittest.TestCase):
    def setUp(self) -> None:
        self._tmpdir = tempfile.TemporaryDirectory()
        self.tmp = Path(self._tmpdir.name)
        self.src = self.tmp / "shot.png"
        Image.new("RGB", (1200, 2600), WHITE).save(self.src)

    def tearDown(self) -> None:
        self._tmpdir.cleanup()

    def render(self, device: str, theme: str) -> Image.Image:
        out = self.tmp / f"{device}-{theme}.png"
        appstore_shots.make_slide(
            self.src, out, device, theme, "TEST", "Frame\ntest", "Verifying hardware frames."
        )
        self.assertTrue(out.exists())
        img = Image.open(out)
        img.load()
        return img

    @staticmethod
    def white_run(img: Image.Image, x: int) -> tuple[int, int]:
        """Longest contiguous run of pure white pixels in column ``x``."""
        px = img.load()
        best = None
        start = None
        for y in range(img.height):
            if px[x, y] == WHITE:
                if start is None:
                    start = y
            elif start is not None:
                if best is None or (y - 1 - start) > (best[1] - best[0]):
                    best = (start, y - 1)
                start = None
        if start is not None:
            if best is None or (img.height - 1 - start) > (best[1] - best[0]):
                best = (start, img.height - 1)
        if best is None:
            raise AssertionError(f"no white screen pixels in column {x}")
        return best

    def test_sizes_and_mode(self) -> None:
        for device in ("iphone", "ipad"):
            for theme in ("light", "dark"):
                with self.subTest(device=device, theme=theme):
                    img = self.render(device, theme)
                    self.assertEqual(img.size, appstore_shots.SIZES[device])
                    self.assertEqual(img.mode, "RGB")

    def test_iphone_dynamic_island_is_dark(self) -> None:
        for theme in ("light", "dark"):
            with self.subTest(device="iphone", theme=theme):
                img = self.render("iphone", theme)
                px = img.load()
                x = img.width // 2
                # The island splits the white screen, so this run starts below it.
                top = self.white_run(img, x)[0]
                for y in range(top - 10, top):
                    r, g, b = px[x, y]
                    self.assertTrue(r < 35 and g < 35 and b < 35,
                                    f"Dynamic Island not dark at row {y}: {(r, g, b)}")
                # A white row above the pill proves the pill sits inside the screen.
                self.assertTrue(
                    any(px[x, y] == WHITE for y in range(max(0, top - int(img.width * 0.1)), top - 10)),
                    "no white screen strip above the Dynamic Island",
                )

    def test_ipad_top_center_screen_is_bright(self) -> None:
        for theme in ("light", "dark"):
            with self.subTest(device="ipad", theme=theme):
                img = self.render("ipad", theme)
                px = img.load()
                x = img.width // 2
                top = self.white_run(img, x)[0]
                for y in range(top, min(img.height, top + int(img.width * 0.25))):
                    r, g, b = px[x, y]
                    self.assertTrue(r > 200 and g > 200 and b > 200,
                                    f"dark pixel at top-center row {y}: {(r, g, b)}")

    def test_honey_editorial_posters(self) -> None:
        cases = [
            ("iphone", "everything"),
            ("iphone", "beyond"),
            ("iphone", "private-ai"),
            ("ipad", "everything"),
            ("ipad", "triptych"),
        ]
        for device, kind in cases:
            with self.subTest(device=device, kind=kind):
                out = self.tmp / f"poster-{device}-{kind}.png"
                appstore_shots.make_poster(out, device, kind)
                self.assertTrue(out.exists())
                img = Image.open(out)
                img.load()
                self.assertEqual(img.size, appstore_shots.SIZES[device])
                self.assertEqual(img.mode, "RGB")
                # Top-left corner must be Styli honey (high R, warm G, low B).
                r, g, b = img.getpixel((10, 10))
                self.assertTrue(r > 210 and 120 < g < 190 and b < 45,
                                f"expected honey background, got {(r, g, b)}")


if __name__ == "__main__":
    unittest.main()
