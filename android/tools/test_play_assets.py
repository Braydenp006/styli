#!/usr/bin/env python3
"""Unit tests for android/tools/play_assets.py (Feature Graphic, Android frames, honey posters)."""

from __future__ import annotations

import sys
import tempfile
import unittest
from pathlib import Path

from PIL import Image

sys.path.insert(0, str(Path(__file__).resolve().parent))
import play_assets


class PlayAssetsTest(unittest.TestCase):
    def setUp(self) -> None:
        self._tmpdir = tempfile.TemporaryDirectory()
        self.tmp = Path(self._tmpdir.name)

    def tearDown(self) -> None:
        self._tmpdir.cleanup()

    def test_feature_graphic_size_and_honey_bg(self) -> None:
        fg = self.tmp / "feature-graphic.png"
        play_assets.make_feature_graphic(fg)
        self.assertTrue(fg.exists())
        with Image.open(fg) as img:
            self.assertEqual(img.size, (1024, 500))
            self.assertEqual(img.mode, "RGB")
            r, g, b = img.getpixel((10, 10))
            self.assertTrue(r > 210 and 120 < g < 190 and b < 45, f"expected honey bg, got {(r, g, b)}")

    def test_phone_and_tablet_slides_and_posters(self) -> None:
        shots = self.tmp / "shots"
        shots.mkdir()
        for name, size in (
            ("phone-light-tabularium.png", (1080, 2400)),
            ("phone-dark-nexus.png", (1080, 2400)),
            ("tablet-light-tabularium.png", (2560, 1600)),
            ("tablet-dark-nexus.png", (2560, 1600)),
        ):
            Image.new("RGB", size, (246, 241, 231)).save(shots / name)

        out = self.tmp / "out"
        for device, out_name, src_name, theme, eyebrow, title, subtitle, accent in play_assets.PLAY_SLIDES:
            src = shots / src_name
            if not src.exists():
                continue
            dest = out / device / out_name
            play_assets.make_play_slide(src, dest, device, theme, eyebrow, title, subtitle, accent=accent)
            with Image.open(dest) as img:
                self.assertEqual(img.size, play_assets.PLAY_SIZES[device])
                self.assertEqual(img.mode, "RGB")

        for device, out_name, kind in play_assets.PLAY_POSTERS:
            dest = out / device / out_name
            play_assets.make_play_poster(dest, device, kind)
            with Image.open(dest) as img:
                self.assertEqual(img.size, play_assets.PLAY_SIZES[device])
                self.assertEqual(img.mode, "RGB")


if __name__ == "__main__":
    unittest.main()
