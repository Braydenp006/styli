#!/usr/bin/env python3
"""Unit tests for apple/tools/appstore_header.py (Product Page Header & Search Results)."""

from __future__ import annotations

import sys
import tempfile
import unittest
from pathlib import Path

from PIL import Image

sys.path.insert(0, str(Path(__file__).resolve().parent))
import appstore_header


class HeaderAndSearchAssetsTest(unittest.TestCase):
    def setUp(self) -> None:
        self._tmpdir = tempfile.TemporaryDirectory()
        self.tmp = Path(self._tmpdir.name)

    def tearDown(self) -> None:
        self._tmpdir.cleanup()

    def test_static_header_and_search_pngs(self) -> None:
        appstore_header.build_all(self.tmp, static_only=True)
        h_path = self.tmp / "header" / "header.png"
        s_path = self.tmp / "search-results" / "search-results.png"
        self.assertTrue(h_path.exists())
        self.assertTrue(s_path.exists())

        with Image.open(h_path) as h_img:
            self.assertEqual(h_img.size, appstore_header.HEADER_SIZE)
            self.assertEqual(h_img.mode, "RGB")
            r, g, b = h_img.getpixel((10, 10))
            self.assertTrue(r > 210 and 120 < g < 190 and b < 45, f"expected honey bg, got {(r, g, b)}")

        with Image.open(s_path) as s_img:
            self.assertEqual(s_img.size, appstore_header.SEARCH_SIZE)
            self.assertEqual(s_img.mode, "RGB")
            r, g, b = s_img.getpixel((10, 10))
            self.assertTrue(r > 210 and 120 < g < 190 and b < 45, f"expected honey bg, got {(r, g, b)}")

    def test_animation_progresses_over_time(self) -> None:
        bg, strokes, texts = appstore_header._build_search_scene(960, 640)
        early = appstore_header.render_frame(bg, strokes, texts, 0.0, post_fn=appstore_header._draw_phone_island_overlay).convert("RGB")
        late = appstore_header.render_frame(bg, strokes, texts, 6.0, post_fn=appstore_header._draw_phone_island_overlay).convert("RGB")
        self.assertNotEqual(early.tobytes(), late.tobytes(), "expected animated strokes/text to change frame over time")


if __name__ == "__main__":
    unittest.main()
