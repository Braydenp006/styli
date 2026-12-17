#!/usr/bin/env python3
"""Unit tests for android/tools/play_assets.py (Feature Graphic and the seven Play cards)."""

from __future__ import annotations

import sys
import tempfile
import unittest
from pathlib import Path

from PIL import Image

sys.path.insert(0, str(Path(__file__).resolve().parent))
import play_assets

HONEY_CARDS = ("04", "06", "07")

SAMPLE_SHOTS = (
    ("phone-light-tabularium.png", (1080, 2400)),
    ("phone-dark-nexus.png", (1080, 2400)),
    ("phone-light-audire.png", (1080, 2400)),
    ("phone-light-panel.png", (1080, 2400)),
    ("phone-dark-settings.png", (1080, 2400)),
    ("tablet-light-tabularium.png", (2560, 1600)),
    ("tablet-dark-nexus.png", (2560, 1600)),
    ("tablet-light-panel.png", (2560, 1600)),
)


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

    def test_writes_the_seven_cards_for_phone_tablet7_and_tablet(self) -> None:
        shots = self.tmp / "shots"
        shots.mkdir()
        for name, size in SAMPLE_SHOTS:
            Image.new("RGB", size, (246, 241, 231)).save(shots / name)

        out = self.tmp / "out"
        play_assets.build_play_assets(out, shots)

        self.assertTrue((out / "feature-graphic.png").is_file())
        for device in ("phone", "tablet7", "tablet"):
            names = sorted(p.name for p in (out / device).glob("*.png"))
            self.assertEqual(
                names,
                [f"{index}-{device}-{slug}.png" for index, slug in play_assets.PLAY_CARDS],
                device,
            )
            self.assertEqual(len(names), 7, device)
            for name in names:
                with Image.open(out / device / name) as img:
                    self.assertEqual(img.size, play_assets.PLAY_SIZES[device], name)
                    self.assertEqual(img.mode, "RGB", name)
                    if name[:2] in HONEY_CARDS:
                        r, g, b = img.getpixel((10, 10))
                        self.assertTrue(
                            r > 200 and 130 < g < 190 and b < 60,
                            f"{device}/{name} expected honey bg, got {(r, g, b)}",
                        )

    def test_play_sync_uploads_the_seven_inch_screenshots(self) -> None:
        text = (Path(__file__).resolve().parent / "play_sync.py").read_text(encoding="utf-8")
        self.assertIn('("tablet7", "sevenInchScreenshots")', text)
        self.assertIn('("tablet", "tenInchScreenshots")', text)


if __name__ == "__main__":
    unittest.main()
