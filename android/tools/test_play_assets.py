#!/usr/bin/env python3
"""Unit tests for android/tools/play_assets.py (Feature Graphic and the seven Play cards)."""

from __future__ import annotations

import sys
import tempfile
import unittest
from pathlib import Path

from PIL import Image, ImageDraw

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


class WearShotsTest(unittest.TestCase):
    """The watch pictures: raw, square and opaque, in their own folder."""

    WATCH = ("01-wear-ready.png", "02-wear-recording.png", "03-wear-synced.png")

    def setUp(self) -> None:
        self._tmpdir = tempfile.TemporaryDirectory()
        self.tmp = Path(self._tmpdir.name)
        self.shots = self.tmp / "shots"
        self.shots.mkdir()
        self.out = self.tmp / "out"

    def tearDown(self) -> None:
        self._tmpdir.cleanup()

    def test_square_rgb_pngs_at_least_384_without_alpha(self) -> None:
        Image.new("RGB", (450, 700), (24, 22, 20)).save(self.shots / "wear-ready.png")
        Image.new("RGB", (512, 512), (18, 16, 14)).save(self.shots / "wear-recording.png")
        Image.new("RGB", (200, 200), (12, 11, 10)).save(self.shots / "wear-synced.png")

        self.assertEqual(play_assets.export_wear_shots(self.shots, self.out), 3)

        for name in self.WATCH:
            with Image.open(self.out / "wear" / name) as img:
                self.assertEqual(img.mode, "RGB", name)
                self.assertNotIn("A", img.getbands(), name)
                self.assertEqual(img.width, img.height, name)
                self.assertGreaterEqual(img.width, play_assets.WEAR_MIN_SIZE, name)

    def test_crops_to_the_middle_of_a_rectangular_shot(self) -> None:
        shot = Image.new("RGB", (450, 700), (40, 40, 40))
        ImageDraw.Draw(shot).rectangle((200, 325, 250, 375), fill=(242, 162, 15))
        shot.save(self.shots / "wear-ready.png")

        self.assertEqual(play_assets.export_wear_shots(self.shots, self.out), 1)

        with Image.open(self.out / "wear" / self.WATCH[0]) as img:
            self.assertEqual(img.size, (450, 450))
            self.assertEqual(img.getpixel((225, 225)), (242, 162, 15))  # the middle, not the top edge
            self.assertEqual(img.getpixel((0, 0)), (40, 40, 40))

    def test_upscales_only_a_shot_smaller_than_384(self) -> None:
        Image.new("RGB", (200, 200), (12, 11, 10)).save(self.shots / "wear-synced.png")
        Image.new("RGB", (384, 384), (12, 11, 10)).save(self.shots / "wear-ready.png")

        self.assertEqual(play_assets.export_wear_shots(self.shots, self.out), 2)

        with Image.open(self.out / "wear" / self.WATCH[2]) as img:
            self.assertEqual(img.size, (384, 384))
        with Image.open(self.out / "wear" / self.WATCH[0]) as img:
            self.assertEqual(img.size, (384, 384))  # already big enough, not resampled

    def test_keeps_raw_pixels_and_flattens_alpha_onto_the_watch_black(self) -> None:
        Image.new("RGB", (512, 512), (222, 58, 47)).save(self.shots / "wear-recording.png")
        ring = Image.new("RGBA", (512, 512), (0, 0, 0, 0))
        ImageDraw.Draw(ring).ellipse((16, 16, 495, 495), fill=(242, 162, 15, 255))
        ring.save(self.shots / "wear-ready.png")

        self.assertEqual(play_assets.export_wear_shots(self.shots, self.out), 2)

        with Image.open(self.out / "wear" / self.WATCH[1]) as img:
            for xy in ((0, 0), (256, 256), (511, 511)):
                self.assertEqual(img.getpixel(xy), (222, 58, 47), xy)  # full bleed, no card, no bezel
            self.assertEqual(img.size, (512, 512))
        with Image.open(self.out / "wear" / self.WATCH[0]) as img:
            self.assertEqual(img.getpixel((256, 256)), (242, 162, 15))
            self.assertEqual(img.getpixel((0, 0)), play_assets.WEAR_BG)  # transparent corner, no alpha left

    def test_stays_isolated_in_the_wear_folder(self) -> None:
        for name in ("wear-ready.png", "wear-recording.png", "wear-synced.png"):
            Image.new("RGB", (400, 400), (24, 22, 20)).save(self.shots / name)
        for device in ("phone", "tablet7", "tablet"):
            (self.out / device).mkdir(parents=True)
            (self.out / device / f"01-{device}-canvas.png").write_bytes(b"not touched")

        self.assertEqual(play_assets.export_wear_shots(self.shots, self.out), 3)

        self.assertEqual(sorted(p.name for p in (self.out / "wear").glob("*.png")), list(self.WATCH))
        for device in ("phone", "tablet7", "tablet"):
            names = sorted(p.name for p in (self.out / device).iterdir())
            self.assertEqual(names, [f"01-{device}-canvas.png"], device)
            self.assertFalse([n for n in names if "wear" in n], device)

    def test_play_sync_uploads_the_watch_screenshots(self) -> None:
        text = (Path(__file__).resolve().parent / "play_sync.py").read_text(encoding="utf-8")
        self.assertIn('("wear", "wearScreenshots")', text)


if __name__ == "__main__":
    unittest.main()
