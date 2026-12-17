#!/usr/bin/env python3
"""Syncs Styli's Google Play Store listing text and graphics (never promotes a release track).

Uses the same PLAY_SERVICE_ACCOUNT_JSON environment variable as .github/workflows/play.yml,
authenticating via RS256 JWT (PyJWT + cryptography) with no extra Google SDK required.

Usage:
  python3 android/tools/play_sync.py [play_assets_dir]
"""

from __future__ import annotations

import json
import os
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

import jwt

PACKAGE = "app.styli.ink"
LOCALE = "en-US"
SCOPE = "https://www.googleapis.com/auth/androidpublisher"
API = f"https://androidpublisher.googleapis.com/androidpublisher/v3/applications/{PACKAGE}"
UPLOAD_API = f"https://androidpublisher.googleapis.com/upload/androidpublisher/v3/applications/{PACKAGE}"

TITLE = "Styli: Private Ink & Notes"
SHORT_DESC = "Handwrite on tablet, type Markdown & transcribe on-device — zero cloud."
FULL_DESC = """Styli is a private, local-first notes app built for people who think with a stylus, a keyboard, and their voice — without handing their notes to a third-party cloud.

Handwrite notebooks and annotate PDFs with low-latency stylus ink on Android tablets, type in standard CommonMark Markdown anywhere, record and transcribe lectures or meetings on-device with Whisper, and explore how every note connects on an interactive star-chart map.

Tabularium — Your notebooks and Markdown together
• Low-latency handwriting canvas with pen, highlighter, shapes, tables, charts, and PDF annotation
• Standard CommonMark Markdown files with Mermaid diagrams and math (KaTeX) — plain files in your own folder
• Import existing notes from Notability (.note), GoodNotes (.goodnotes), Samsung Notes (.sdocx), Evernote (.enex), Notion exports, and PDFs

Nexus — See how your ideas connect
• Interactive star-chart map of every linked note and topic
• Build curated Paths through your notes for studying, projects, or research
• Switch between the constellation map and a searchable topic list

Audire — On-device recording & transcription
• Record meetings, lectures, or voice memos right from any screen
• On-device Whisper transcription and speaker separation keep every word on your hardware
• Tap any word in the transcript to jump straight to that moment in the audio

Private by design — Your devices, your server
• Works completely offline with no account required
• Optional self-hosted sync across your own trusted devices over Wi-Fi/LAN or your VPN via your own Styli atrium
• Zero tracking, zero analytics, zero third-party cloud storage, and no Google Play Services dependency"""


def access_token(sa: dict) -> str:
    now = int(time.time())
    assertion = jwt.encode(
        {"iss": sa["client_email"], "scope": SCOPE, "aud": sa["token_uri"], "iat": now, "exp": now + 3600},
        sa["private_key"],
        algorithm="RS256",
    )
    body = urllib.parse.urlencode(
        {"grant_type": "urn:ietf:params:oauth:grant-type:jwt-bearer", "assertion": assertion}
    ).encode()
    req = urllib.request.Request(sa["token_uri"], method="POST", data=body,
                                 headers={"Content-Type": "application/x-www-form-urlencoded"})
    with urllib.request.urlopen(req, timeout=30) as r:
        return json.loads(r.read())["access_token"]


def call(tok: str, method: str, url: str, body=None, content_type="application/json"):
    data = None if body is None else (body if isinstance(body, (bytes, bytearray)) else json.dumps(body).encode())
    req = urllib.request.Request(url, method=method, data=data,
                                 headers={"Authorization": "Bearer " + tok, "Content-Type": content_type})
    try:
        with urllib.request.urlopen(req, timeout=60) as r:
            raw = r.read()
            return r.status, json.loads(raw) if raw else None
    except urllib.error.HTTPError as e:
        raw = e.read()
        try:
            return e.code, json.loads(raw)
        except ValueError:
            return e.code, {"raw": raw.decode(errors="replace")}


def must(tok: str, method: str, url: str, body=None, content_type="application/json"):
    status, out = call(tok, method, url, body, content_type)
    if status >= 300:
        sys.exit(f"{method} {url} answered {status}: {json.dumps(out)[:500]}")
    return out


def upload_images(tok: str, edit_id: str, image_type: str, files: list[Path]) -> None:
    if not files:
        return
    call(tok, "DELETE", f"{API}/edits/{edit_id}/listings/{LOCALE}/{image_type}")
    for f in files[:8]:
        must(tok, "POST", f"{UPLOAD_API}/edits/{edit_id}/listings/{LOCALE}/{image_type}?uploadType=media",
             body=f.read_bytes(), content_type="image/png")
        print(f"uploaded {image_type}: {f.name}")


def main() -> int:
    raw_sa = os.environ.get("PLAY_SERVICE_ACCOUNT_JSON", "").strip()
    if not raw_sa:
        sys.exit("PLAY_SERVICE_ACCOUNT_JSON is not set")
    sa = json.loads(raw_sa)
    tok = access_token(sa)

    assets_dir = Path(sys.argv[1]) if len(sys.argv) > 1 else None

    edit_id = must(tok, "POST", f"{API}/edits", body={})["id"]
    print(f"opened Play edit {edit_id}")

    must(
        tok,
        "PUT",
        f"{API}/edits/{edit_id}/listings/{LOCALE}",
        body={"language": LOCALE, "title": TITLE, "shortDescription": SHORT_DESC, "fullDescription": FULL_DESC},
    )
    print(f"updated Play listing ({LOCALE}): title, short description, full description")

    if assets_dir and assets_dir.is_dir():
        fg = assets_dir / "feature-graphic.png"
        if fg.is_file():
            upload_images(tok, edit_id, "featureGraphic", [fg])
        for folder, img_type in [
            ("phone", "phoneScreenshots"),
            ("tablet7", "sevenInchScreenshots"),
            ("tablet", "tenInchScreenshots"),
            ("wear", "wearScreenshots"),
        ]:
            d = assets_dir / folder
            if d.is_dir():
                upload_images(tok, edit_id, img_type, sorted(d.glob("*.png")))

    must(tok, "POST", f"{API}/edits/{edit_id}:commit", body={})
    print("committed Play Store listing changes (release tracks untouched)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
