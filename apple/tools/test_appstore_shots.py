#!/usr/bin/env python3
"""Tests for the seven-card App Store sequence built by appstore_shots.py.

Every sample capture is pure white, so a card's screen area is easy to find and
the honey poster cards are told apart by their warm top-left corner.
"""

from __future__ import annotations

import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

from PIL import Image

sys.path.insert(0, str(Path(__file__).resolve().parent))

import appstore_shots
import appstore_sync

SCRIPT = Path(appstore_shots.__file__).resolve()
WHITE = (255, 255, 255)

EXPECTED = {
    "iphone": [
        "01-iphone-canvas.png",
        "02-iphone-nexus.png",
        "03-iphone-audire.png",
        "04-iphone-beyond.png",
        "05-iphone-tabularium.png",
        "06-iphone-private-ai.png",
        "07-iphone-everything.png",
    ],
    "ipad": [
        "01-ipad-canvas.png",
        "02-ipad-nexus.png",
        "03-ipad-audire.png",
        "04-ipad-beyond.png",
        "05-ipad-tabularium.png",
        "06-ipad-private-ai.png",
        "07-ipad-everything.png",
    ],
    "iphone-duo": [
        "01-iphone-duo-canvas.png",
        "02-iphone-duo-nexus.png",
        "03-iphone-duo-audire.png",
        "04-iphone-duo-beyond.png",
        "05-iphone-duo-tabularium.png",
        "06-iphone-duo-private-ai.png",
        "07-iphone-duo-everything.png",
    ],
}

HONEY_CARDS = ("04", "06", "07")


def is_honey(px: tuple[int, int, int]) -> bool:
    r, g, b = px
    return r > 210 and 120 < g < 190 and b < 45


class SequenceTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        cls._tmpdir = tempfile.TemporaryDirectory()
        root = Path(cls._tmpdir.name)
        cls.shots = root / "shots"
        cls.out = root / "out"
        cls.shots.mkdir()
        for cards in appstore_shots.SEQUENCE.values():
            for card in cards:
                for name in card.sources + card.popout_sources:
                    Image.new("RGB", (1200, 2600), WHITE).save(cls.shots / name)
        cls.batch = subprocess.run(
            [sys.executable, str(SCRIPT), str(cls.shots), str(cls.out)],
            capture_output=True, text=True, timeout=900,
        )

    @classmethod
    def tearDownClass(cls) -> None:
        cls._tmpdir.cleanup()

    def names(self, device: str) -> list[str]:
        return sorted(p.name for p in (self.out / device).iterdir())

    def open_card(self, device: str, name: str) -> Image.Image:
        img = Image.open(self.out / device / name)
        img.load()
        return img

    def test_batch_builds_twenty_one_cards(self) -> None:
        self.assertEqual(self.batch.returncode, 0, self.batch.stderr)
        self.assertIn("21 slide(s) built", self.batch.stdout)
        for device in ("iphone", "ipad", "iphone-duo"):
            with self.subTest(device=device):
                self.assertTrue((self.out / device).is_dir())
        self.assertEqual(sorted(p.name for p in self.out.iterdir()), ["ipad", "iphone", "iphone-duo"])

    def test_exact_filenames(self) -> None:
        for device, expected in EXPECTED.items():
            with self.subTest(device=device):
                self.assertEqual(self.names(device), expected)

    def test_cards_are_rgb_at_device_size(self) -> None:
        for device, expected in EXPECTED.items():
            for card, name in zip(appstore_shots.SEQUENCE[device], expected):
                with self.subTest(device=device, card=name):
                    img = self.open_card(device, name)
                    self.assertEqual(img.mode, "RGB")
                    expected_size = appstore_shots.SIZES[card.frame_device or device]
                    self.assertEqual(img.size, expected_size)

    def test_honey_cards_have_honey_backgrounds(self) -> None:
        for device, expected in EXPECTED.items():
            for name in expected:
                if name[:2] not in HONEY_CARDS:
                    continue
                with self.subTest(device=device, card=name):
                    px = self.open_card(device, name).getpixel((10, 10))
                    self.assertTrue(is_honey(px), f"expected honey background, got {px}")

    def test_sequence_never_repeats_a_ui_less_card(self) -> None:
        for device in ("iphone", "ipad"):
            with self.subTest(device=device):
                cards = appstore_shots.SEQUENCE[device]
                self.assertEqual(len(cards), 7)
                for index, card in enumerate(cards, start=1):
                    self.assertEqual(
                        appstore_shots.card_filename(device, index, card), EXPECTED[device][index - 1]
                    )
                pairs = zip(cards, cards[1:])
                for left, right in pairs:
                    self.assertTrue(
                        left.has_ui or right.has_ui,
                        f"cards {left.slug} and {right.slug} are both without UI",
                    )

    def test_fallback_capture_names(self) -> None:
        only_fallbacks = Path(self._tmpdir.name) / "fallbacks"
        only_fallbacks.mkdir(exist_ok=True)
        Image.new("RGB", (1200, 2600), WHITE).save(only_fallbacks / "shot-tabularium.png")
        lead = appstore_shots.SEQUENCE["iphone"][0]
        self.assertEqual(
            appstore_shots.pick_source(only_fallbacks, lead.sources).name, "shot-tabularium.png"
        )
        self.assertIsNone(appstore_shots.pick_source(only_fallbacks, ("shot-note.png",)))

    def test_single_mode(self) -> None:
        out = Path(self._tmpdir.name) / "single-waveform.png"
        run = subprocess.run(
            [sys.executable, str(SCRIPT), "--single", str(self.shots / "shot-note.png"),
             "--out", str(out), "--device", "ipad", "--layout", "waveform",
             "--eyebrow", "AUDIRE", "--title", "Record\\non-device",
             "--subtitle", "Private transcription."],
            capture_output=True, text=True, timeout=900,
        )
        self.assertEqual(run.returncode, 0, run.stderr)
        self.assertTrue(out.exists())
        img = Image.open(out)
        img.load()
        self.assertEqual(img.mode, "RGB")
        self.assertEqual(img.size, appstore_shots.SIZES["ipad"])

    def test_single_mode_needs_an_output_path(self) -> None:
        run = subprocess.run(
            [sys.executable, str(SCRIPT), "--single", str(self.shots / "shot-note.png")],
            capture_output=True, text=True, timeout=900,
        )
        self.assertNotEqual(run.returncode, 0)


class WatchShotsTest(unittest.TestCase):
    """Watch screenshots are uploaded raw as captured: exact pixels, flattened to RGB."""

    def setUp(self) -> None:
        self._tmpdir = tempfile.TemporaryDirectory()
        self.tmp = Path(self._tmpdir.name)
        self.shots = self.tmp / "shots"
        self.shots.mkdir()
        self.out = self.tmp / "out"

    def tearDown(self) -> None:
        self._tmpdir.cleanup()

    def source(self, size: tuple[int, int], name: str = "shot-watch-ready.png") -> Path:
        img = Image.new("RGB", size, (255, 255, 255))
        px = img.load()
        for x in range(size[0] // 2, size[0]):
            for y in range(size[1]):
                px[x, y] = (20, 120, 220)
        path = self.shots / name
        img.save(path)
        return path

    def test_export_watch_shots_keeps_full_bleed_pixels(self) -> None:
        for size in appstore_shots.WATCH_SIZES:
            with self.subTest(size=size):
                src = self.source(size)
                self.assertEqual(appstore_shots.export_watch_shots(self.shots, self.out), 1)
                out = self.out / "watch" / "01-watch-ready.png"
                self.assertTrue(out.exists(), f"missing {out}")
                img = Image.open(out)
                img.load()
                self.assertEqual(img.size, size)
                self.assertEqual(img.mode, "RGB")
                with Image.open(src) as raw:
                    self.assertEqual(img.tobytes(), raw.convert("RGB").tobytes())

    def test_export_watch_shots_flattens_alpha_onto_black(self) -> None:
        img = Image.new("RGBA", (416, 496), (255, 64, 0, 255))
        img.paste((255, 255, 255, 0), (208, 0, 416, 496))
        img.save(self.shots / "shot-watch-recording.png")
        self.assertEqual(appstore_shots.export_watch_shots(self.shots, self.out), 1)
        shot = Image.open(self.out / "watch" / "02-watch-recording.png")
        shot.load()
        self.assertEqual(shot.mode, "RGB")
        self.assertEqual(shot.getpixel((10, 10)), (255, 64, 0))
        self.assertEqual(shot.getpixel((400, 400)), (0, 0, 0))

    def test_watch_display_type_follows_the_capture_size(self) -> None:
        cases = ((416, 496, "APP_WATCH_SERIES_10"), (422, 514, "APP_WATCH_ULTRA"))
        for width, height, expected in cases:
            with self.subTest(size=(width, height)):
                self.source((width, height))
                self.assertEqual(appstore_sync.watch_display_type(self.shots), expected)


class ImessageShotsTest(unittest.TestCase):
    """Hand-captured Messages PNGs are checked for exact size and opacity, then copied untouched."""

    def setUp(self) -> None:
        self._tmpdir = tempfile.TemporaryDirectory()
        self.tmp = Path(self._tmpdir.name)
        self.imessage = self.tmp / "screenshots"
        self.out = self.tmp / "out"

    def tearDown(self) -> None:
        self._tmpdir.cleanup()

    def capture(self, dev: str, size: tuple[int, int], name: str = "01-messages.png") -> Path:
        path = self.imessage / dev / name
        path.parent.mkdir(parents=True, exist_ok=True)
        Image.new("RGB", size, WHITE).save(path)
        return path

    def test_accepts_every_accepted_size_into_its_own_folder(self) -> None:
        expected = {
            dev: [(size, self.capture(dev, size, f"0{index}-{dev}.png"))
                  for index, size in enumerate(sizes)]
            for dev, sizes in appstore_shots.IMESSAGE_SIZES.items()
        }
        total = sum(len(pairs) for pairs in expected.values())
        self.assertEqual(appstore_shots.validate_and_copy_imessage_shots(self.imessage, self.out), total)
        self.assertEqual(sorted(p.name for p in self.out.iterdir()), ["imessage"])
        for dev, pairs in expected.items():
            with self.subTest(device=dev):
                self.assertEqual(
                    sorted(p.name for p in (self.out / "imessage" / dev).iterdir()),
                    sorted(src.name for _, src in pairs),
                )
            for size, src in pairs:
                with self.subTest(device=dev, size=size):
                    out = self.out / "imessage" / dev / src.name
                    self.assertEqual(out.read_bytes(), src.read_bytes())
                    with Image.open(out) as img:
                        img.load()
                        self.assertEqual(img.mode, "RGB")
                        self.assertEqual(img.size, size)

    def test_accepts_fully_opaque_rgba_flattened_to_rgb(self) -> None:
        path = self.imessage / "iphone" / "01-drawer.png"
        path.parent.mkdir(parents=True)
        Image.new("RGBA", (1290, 2796), (14, 20, 30, 255)).save(path)
        self.assertEqual(appstore_shots.validate_and_copy_imessage_shots(self.imessage, self.out), 1)
        with Image.open(self.out / "imessage" / "iphone" / path.name) as img:
            img.load()
            self.assertEqual(img.mode, "RGB")
            self.assertEqual(img.getpixel((10, 10)), (14, 20, 30))

    def test_rejects_wrong_dimensions(self) -> None:
        self.capture("iphone", (1290, 2795), "01-drawer.png")
        with self.assertRaises(ValueError):
            appstore_shots.validate_and_copy_imessage_shots(self.imessage, self.out)
        self.assertFalse((self.out / "imessage").exists())

    def test_rejects_transparent_png(self) -> None:
        path = self.imessage / "ipad" / "01-drawer.png"
        path.parent.mkdir(parents=True)
        img = Image.new("RGBA", (2064, 2752), (14, 20, 30, 255))
        img.paste((14, 20, 30, 0), (0, 0, 200, 200))
        img.save(path)
        with self.assertRaises(ValueError):
            appstore_shots.validate_and_copy_imessage_shots(self.imessage, self.out)
        self.assertFalse((self.out / "imessage").exists())

    def test_sync_declares_messages_display_types(self) -> None:
        self.assertEqual(
            appstore_sync.IMESSAGE_DISPLAY_TYPES,
            [
                ("imessage/iphone", "IMESSAGE_APP_IPHONE_67"),
                ("imessage/ipad", "IMESSAGE_APP_IPAD_PRO_3GEN_129"),
            ],
        )
        self.assertEqual(
            appstore_sync.DISPLAY_TYPES,
            [("iphone", "APP_IPHONE_67"), ("ipad", "APP_IPAD_PRO_3GEN_129")],
        )


if __name__ == "__main__":
    unittest.main()
