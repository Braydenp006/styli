#!/usr/bin/env python3
"""Syncs Styli's App Store Connect draft metadata and framed screenshots (never submits for review).

Uses the same App Store Connect API key env vars as testflight_distribute.py:
  ASC_KEY_ID, ASC_ISSUER_ID, ASC_KEY_P8

Usage:
  python3 apple/tools/appstore_sync.py [framed_screenshots_dir]
"""

from __future__ import annotations

import hashlib
import json
import os
import struct
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

import jwt

API = "https://api.appstoreconnect.apple.com/v1"
BUNDLE = "app.styli.ink"
LOCALE = "en-US"
SUPPORT_URL = "https://styli.ink/support.html"
MARKETING_URL = "https://styli.ink"
PRIVACY_URL = "https://styli.ink/privacy.html"

APP_NAME = "Styli: Private Ink & Notes"
SUBTITLE = "Handwriting, Markdown & Audio"
KEYWORDS = "notebook,journal,pdf,annotate,transcribe,voice,offline,selfhosted,sync,graph,diagram,stylus,tablet"
PROMO_TEXT = (
    "Handwrite on iPad, type in plain Markdown, record and transcribe on-device, "
    "and map how your ideas connect — synced only between your own devices, with zero cloud."
)
DESCRIPTION = """Styli is a private, local-first notes app built for people who think with a pen, a keyboard, and their voice — without handing their notes to a third-party cloud.

Handwrite notebooks and annotate PDFs with Apple Pencil on iPad, type fast in standard CommonMark Markdown on iPhone, record and transcribe lectures or meetings on-device, and explore how every note connects on an interactive star-chart map.

Tabularium — Your notebooks and Markdown together
• Natural handwriting canvas with pen, highlighter, shapes, tables, charts, and PDF annotation
• Standard CommonMark Markdown files with Mermaid diagrams and math (KaTeX) — plain files you always own
• Visible in the Files app under On My iPad / On My iPhone
• Import existing notes from Notability (.note), GoodNotes (.goodnotes), Samsung Notes (.sdocx), Evernote (.enex), Notion exports, and PDFs

Nexus — See how your ideas connect
• Interactive star-chart map of every linked note and topic
• Build curated Paths through your notes for studying, projects, or research
• Switch effortlessly between the constellation map and a searchable topic list

Audire — On-device recording & transcription
• Record meetings, lectures, or voice memos right from any screen — the bottom bar grows to show live levels and transcription
• On-device speech recognition turns recordings into searchable transcripts and structured notes
• Tap any word in the transcript to jump straight to that moment in the audio

Private by design — Your devices, your server
• Works completely offline with no account required
• Optional self-hosted sync across your own trusted devices over Wi-Fi/LAN or your VPN via your own Styli atrium
• Zero tracking, zero analytics, zero third-party cloud storage

Built for iOS & iPadOS
• Native Liquid Glass interface with automatic Light and Dark mode
• Thoughtful accessibility: VoiceOver labels, Reduce Motion support, and high-contrast outlines"""

REVIEW_NOTES = """No account or external server required: Styli works completely offline out of the box. You do not need to pair with a self-hosted server ("atrium") to review the app.

How to test core features:
1. Tabularium: Tap + (or hold down the Tabularium tab icon) to create a new Markdown note or handwritten Ink notebook.
2. Nexus: Open the Nexus tab to view the map (the built-in interactive tour also includes a sample map and sample recordings).
3. Audire: Open the Audire tab (or hold down the Audire tab icon -> Start recording) to record audio and see live on-device transcription. Background audio keeps active recordings running if the screen locks.
4. Local Network (_styli._tcp): Used strictly to discover the user's own self-hosted Styli atrium on their LAN if they choose to pair devices in Settings -> Sync."""

DISPLAY_TYPES = [
    ("iphone", "APP_IPHONE_67"),
    ("ipad", "APP_IPAD_PRO_3GEN_129"),
]

# Hand-captured Messages screenshots land under imessage/{iphone,ipad} after validation.
IMESSAGE_DISPLAY_TYPES = [
    ("imessage/iphone", "IMESSAGE_APP_IPHONE_67"),
    ("imessage/ipad", "IMESSAGE_APP_IPAD_PRO_3GEN_129"),
]

PREVIEW_TYPES = [
    ("iphone", "IPHONE_67"),
    ("ipad", "IPAD_PRO_3GEN_129"),
]

# App Asset Library creative placements (Product Page Header & Search Results).
CREATIVE_ASSETS = [
    ("header/header.mp4", "PRODUCT_PAGE_HEADER_ASSET"),
    ("search-results/search-results.mp4", "APP_STORE_SEARCH_RESULTS_ASSET"),
]


def watch_display_type(watch_dir: Path) -> str:
    """The watch display type that matches the first watch screenshot's exact size."""
    first = next(iter(sorted(watch_dir.glob("*.png"))), None)
    if first is None:
        return "APP_WATCH_SERIES_10"
    width, height = struct.unpack(">II", first.read_bytes()[16:24])
    return "APP_WATCH_ULTRA" if (width, height) == (422, 514) else "APP_WATCH_SERIES_10"


def token() -> str:
    now = int(time.time())
    return jwt.encode(
        {"iss": os.environ["ASC_ISSUER_ID"], "iat": now, "exp": now + 1200, "aud": "appstoreconnect-v1"},
        os.environ["ASC_KEY_P8"],
        algorithm="ES256",
        headers={"kid": os.environ["ASC_KEY_ID"], "typ": "JWT"},
    )


def call(method: str, path: str, body=None):
    req = urllib.request.Request(
        API + path,
        method=method,
        data=None if body is None else json.dumps(body).encode(),
        headers={"Authorization": "Bearer " + token(), "Content-Type": "application/json"},
    )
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


def must(method: str, path: str, body=None):
    status, out = call(method, path, body)
    if status >= 300:
        sys.exit(f"{method} {path} answered {status}: {json.dumps(out)[:500]}")
    return out


def upload_screenshot(set_id: str, path: Path) -> None:
    data = path.read_bytes()
    md5 = hashlib.md5(data).hexdigest()
    res = must(
        "POST",
        "/appScreenshots",
        {
            "data": {
                "type": "appScreenshots",
                "attributes": {"fileSize": len(data), "fileName": path.name},
                "relationships": {
                    "appScreenshotSet": {"data": {"type": "appScreenshotSets", "id": set_id}}
                },
            }
        },
    )["data"]
    sid = res["id"]
    for op in res["attributes"].get("uploadOperations", []):
        chunk = data[op["offset"] : op["offset"] + op["length"]]
        headers = {h["name"]: h["value"] for h in op.get("requestHeaders", [])}
        req = urllib.request.Request(op["url"], method=op["method"], data=chunk, headers=headers)
        with urllib.request.urlopen(req, timeout=120):
            pass
    must(
        "PATCH",
        f"/appScreenshots/{sid}",
        {
            "data": {
                "type": "appScreenshots",
                "id": sid,
                "attributes": {"uploaded": True, "sourceFileChecksum": md5},
            }
        },
    )


def sync_screenshots(loc_id: str, shots_dir: Path, display_types: list[tuple[str, str]] | None = None) -> None:
    existing = must("GET", f"/appStoreVersionLocalizations/{loc_id}/appScreenshotSets?limit=50")["data"]
    by_type = {s["attributes"]["screenshotDisplayType"]: s["id"] for s in existing}

    for folder, display_type in (display_types if display_types is not None else DISPLAY_TYPES):
        files = sorted((shots_dir / folder).glob("*.png")) if (shots_dir / folder).is_dir() else []
        if not files:
            continue
        set_id = by_type.get(display_type)
        if not set_id:
            set_id = must(
                "POST",
                "/appScreenshotSets",
                {
                    "data": {
                        "type": "appScreenshotSets",
                        "attributes": {"screenshotDisplayType": display_type},
                        "relationships": {
                            "appStoreVersionLocalization": {
                                "data": {"type": "appStoreVersionLocalizations", "id": loc_id}
                            }
                        },
                    }
                },
            )["data"]["id"]

        old = must("GET", f"/appScreenshotSets/{set_id}/appScreenshots?limit=50")["data"]
        for item in old:
            call("DELETE", f"/appScreenshots/{item['id']}")

        for f in files[:10]:
            upload_screenshot(set_id, f)
            print(f"uploaded {display_type}: {f.name}")


def upload_preview(set_id: str, path: Path) -> None:
    data = path.read_bytes()
    md5 = hashlib.md5(data).hexdigest()
    res = must(
        "POST",
        "/appPreviews",
        {
            "data": {
                "type": "appPreviews",
                "attributes": {"fileSize": len(data), "fileName": path.name, "mimeType": "video/mp4"},
                "relationships": {
                    "appPreviewSet": {"data": {"type": "appPreviewSets", "id": set_id}}
                },
            }
        },
    )["data"]
    pid = res["id"]
    for op in res["attributes"].get("uploadOperations", []):
        chunk = data[op["offset"] : op["offset"] + op["length"]]
        headers = {h["name"]: h["value"] for h in op.get("requestHeaders", [])}
        req = urllib.request.Request(op["url"], method=op["method"], data=chunk, headers=headers)
        with urllib.request.urlopen(req, timeout=180):
            pass
    must(
        "PATCH",
        f"/appPreviews/{pid}",
        {
            "data": {
                "type": "appPreviews",
                "id": pid,
                "attributes": {
                    "uploaded": True,
                    "sourceFileChecksum": md5,
                    "previewFrameTimeCode": "00:00:08:00",
                },
            }
        },
    )


def clear_previews(loc_id: str) -> None:
    """Remove any old App Store preview videos from this draft version."""
    existing = must("GET", f"/appStoreVersionLocalizations/{loc_id}/appPreviewSets?limit=50")["data"]
    for pset in existing:
        set_id = pset["id"]
        old = must("GET", f"/appPreviewSets/{set_id}/appPreviews?limit=20")["data"]
        for item in old:
            call("DELETE", f"/appPreviews/{item['id']}")
            print(f"removed old app preview: {item['id']}")


def sync_creative_assets(app_id: str, loc_id: str, shots_dir: Path) -> None:
    """Upload animated Product Page Header (21:9) & Search Results (3:2) MP4s to App Asset Library."""
    present = [(shots_dir / rel, ptype) for rel, ptype in CREATIVE_ASSETS if (shots_dir / rel).is_file()]
    if not present:
        return

    status, lib_res = call("GET", f"/apps/{app_id}/assetLibrary")
    if status >= 300 or not lib_res or not lib_res.get("data"):
        print(f"::warning::GET /apps/{app_id}/assetLibrary answered {status}: {json.dumps(lib_res)[:300]}")
        return
    lib_id = lib_res["data"]["id"]

    for path, placement_type in present:
        data = path.read_bytes()
        md5 = hashlib.md5(data).hexdigest()
        status, res = call(
            "POST",
            "/appAssetLibraryVideos",
            {
                "data": {
                    "type": "appAssetLibraryVideos",
                    "attributes": {"fileSize": len(data), "fileName": path.name},
                    "relationships": {
                        "appAssetLibrary": {"data": {"type": "appAssetLibraries", "id": lib_id}}
                    },
                }
            },
        )
        if status >= 300 or not res or not res.get("data"):
            print(f"::warning::POST /appAssetLibraryVideos ({path.name}) answered {status}: {json.dumps(res)[:300]}")
            continue

        vid = res["data"]["id"]
        for op in res["data"]["attributes"].get("uploadOperations", []):
            chunk = data[op["offset"] : op["offset"] + op["length"]]
            headers = {h["name"]: h["value"] for h in op.get("requestHeaders", [])}
            req = urllib.request.Request(op["url"], method=op["method"], data=chunk, headers=headers)
            with urllib.request.urlopen(req, timeout=180):
                pass

        # Commit upload (some Asset Library endpoints omit sourceFileChecksum; retry without it if 409/422).
        c_status, c_out = call(
            "PATCH",
            f"/appAssetLibraryVideos/{vid}",
            {
                "data": {
                    "type": "appAssetLibraryVideos",
                    "id": vid,
                    "attributes": {"uploaded": True, "sourceFileChecksum": md5},
                }
            },
        )
        if c_status >= 300:
            c_status, c_out = call(
                "PATCH",
                f"/appAssetLibraryVideos/{vid}",
                {"data": {"type": "appAssetLibraryVideos", "id": vid, "attributes": {"uploaded": True}}},
            )
        if c_status >= 300:
            print(f"::warning::PATCH /appAssetLibraryVideos/{vid} answered {c_status}: {json.dumps(c_out)[:300]}")
            continue
        print(f"uploaded creative asset video: {path.name} ({vid})")

        # Link asset to the localization's Header / Search Results placement (may require review first).
        p_status, p_out = call(
            "POST",
            "/appAssetLibraryPlacements",
            {
                "data": {
                    "type": "appAssetLibraryPlacements",
                    "attributes": {"placementType": placement_type},
                    "relationships": {
                        "video": {"data": {"type": "appAssetLibraryVideos", "id": vid}},
                        "appStoreVersionLocalization": {
                            "data": {"type": "appStoreVersionLocalizations", "id": loc_id}
                        },
                    },
                }
            },
        )
        if p_status < 300:
            print(f"linked creative placement {placement_type}: {path.name}")
        else:
            print(
                f"::warning::POST /appAssetLibraryPlacements ({placement_type}) answered {p_status} "
                f"(asset is in App Asset Library and may need approval before placement): {json.dumps(p_out)[:300]}"
            )


def attach_latest_build(app_id: str, ver_id: str) -> None:
    """Attach the newest VALID build to the draft App Store version so Apple displays the app icon."""
    status, res = call(
        "GET",
        f"/builds?filter[app]={app_id}&filter[processingState]=VALID&sort=-uploadedDate&limit=1",
    )
    if status >= 300 or not res or not res.get("data"):
        print(f"::warning::no VALID build found to attach (status {status})")
        return
    build = res["data"][0]
    bid = build["id"]
    bver = build.get("attributes", {}).get("version", bid)
    p_status, p_out = call(
        "PATCH",
        f"/appStoreVersions/{ver_id}/relationships/build",
        {"data": {"type": "builds", "id": bid}},
    )
    if p_status < 300:
        print(f"attached latest VALID build ({bver}) to App Store version draft (populates app icon)")
    else:
        print(f"::warning::attaching build {bver} answered {p_status}: {json.dumps(p_out)[:300]}")


def duo_only(app_id: str, shots_dir: Path) -> int:
    """Only the iPhone Duo's slides, for the Duo workflow: the listing's words and the other devices' pictures stay as
    the Apple workflow left them."""
    states = "PREPARE_FOR_SUBMISSION,DEVELOPER_REJECTED,REJECTED,METADATA_REJECTED"
    versions = must("GET", f"/apps/{app_id}/appStoreVersions?filter[platform]=IOS&filter[appStoreState]={states}&limit=5")["data"]
    if not versions:
        print("::warning::no editable iOS App Store version draft found in App Store Connect; create a version draft first")
        return 0
    vlocs = must("GET", f"/appStoreVersions/{versions[0]['id']}/appStoreVersionLocalizations?limit=50")["data"]
    vloc = next((l for l in vlocs if l["attributes"].get("locale") == LOCALE), vlocs[0] if vlocs else None)
    if not vloc:
        sys.exit(f"no {LOCALE} version localization found")
    if not any((shots_dir / "iphone-duo").glob("*.png")):
        sys.exit(f"no iPhone Duo slides in {shots_dir / 'iphone-duo'}")
    sync_screenshots(vloc["id"], shots_dir, [("iphone-duo", "APP_IPHONE_DUO")])
    print("App Store Connect iPhone Duo slides updated (not submitted for review)")
    return 0


def imessage_only(app_id: str, shots_dir: Path) -> int:
    """Only the iMessage app's screenshots, for the iMessage workflow: shots_dir/imessage/{iphone,ipad}. The listing's
    words and the other devices' pictures stay as the Apple workflow left them."""
    states = "PREPARE_FOR_SUBMISSION,DEVELOPER_REJECTED,REJECTED,METADATA_REJECTED"
    versions = must("GET", f"/apps/{app_id}/appStoreVersions?filter[platform]=IOS&filter[appStoreState]={states}&limit=5")["data"]
    if not versions:
        print("::warning::no editable iOS App Store version draft found in App Store Connect; create a version draft first")
        return 0
    vlocs = must("GET", f"/appStoreVersions/{versions[0]['id']}/appStoreVersionLocalizations?limit=50")["data"]
    vloc = next((l for l in vlocs if l["attributes"].get("locale") == LOCALE), vlocs[0] if vlocs else None)
    if not vloc:
        sys.exit(f"no {LOCALE} version localization found")
    types = [(folder, dtype) for folder, dtype in IMESSAGE_DISPLAY_TYPES if any((shots_dir / folder).glob("*.png"))]
    if not types:
        sys.exit(f"no iMessage screenshots under {shots_dir / 'imessage'}")
    sync_screenshots(vloc["id"], shots_dir, types)
    print("App Store Connect iMessage screenshots updated (not submitted for review)")
    return 0


def main() -> int:
    args = [a for a in sys.argv[1:] if not a.startswith("--")]
    shots_dir = Path(args[0]) if args else None
    apps = must("GET", f"/apps?filter[bundleId]={BUNDLE}")["data"]
    if not apps:
        sys.exit(f"no app with bundle ID {BUNDLE} in App Store Connect")
    app_id = apps[0]["id"]
    if "--duo-only" in sys.argv[1:]:
        if shots_dir is None:
            sys.exit("--duo-only needs the screenshots folder")
        return duo_only(app_id, shots_dir)
    if "--imessage-only" in sys.argv[1:]:
        if shots_dir is None:
            sys.exit("--imessage-only needs the screenshots folder")
        return imessage_only(app_id, shots_dir)

    # 1. App Info (Name, Subtitle, Categories)
    infos = must("GET", f"/apps/{app_id}/appInfos?limit=10")["data"]
    editable_info = next(
        (i for i in infos if i["attributes"].get("appStoreState") in (
            "PREPARE_FOR_SUBMISSION", "DEVELOPER_REJECTED", "REJECTED", "METADATA_REJECTED", "WAITING_FOR_REVIEW"
        )),
        infos[0] if infos else None,
    )
    if editable_info:
        info_id = editable_info["id"]
        locs = must("GET", f"/appInfos/{info_id}/appInfoLocalizations?limit=50")["data"]
        loc = next((l for l in locs if l["attributes"].get("locale") == LOCALE), locs[0] if locs else None)
        if loc:
            status, out = call(
                "PATCH",
                f"/appInfoLocalizations/{loc['id']}",
                {
                    "data": {
                        "type": "appInfoLocalizations",
                        "id": loc["id"],
                        "attributes": {"name": APP_NAME, "subtitle": SUBTITLE, "privacyPolicyUrl": PRIVACY_URL},
                    }
                },
            )
            if status < 300:
                print(f"updated appInfoLocalization ({LOCALE}): name + subtitle")
            else:
                print(f"::warning::appInfoLocalization PATCH answered {status}: {json.dumps(out)[:300]}")
        status, out = call(
            "PATCH",
            f"/appInfos/{info_id}",
            {
                "data": {
                    "type": "appInfos",
                    "id": info_id,
                    "relationships": {
                        "primaryCategory": {"data": {"type": "appCategories", "id": "PRODUCTIVITY"}},
                        "secondaryCategory": {"data": {"type": "appCategories", "id": "EDUCATION"}},
                    },
                }
            },
        )
        if status < 300:
            print("updated categories: Productivity / Education")
        else:
            print(f"::warning::categories PATCH answered {status}: {json.dumps(out)[:300]}")

    # 2. Editable App Store Version (Description, Keywords, Promo Text, Screenshots, Review Notes)
    states = "PREPARE_FOR_SUBMISSION,DEVELOPER_REJECTED,REJECTED,METADATA_REJECTED"
    versions = must("GET", f"/apps/{app_id}/appStoreVersions?filter[platform]=IOS&filter[appStoreState]={states}&limit=5")["data"]
    if not versions:
        print("::warning::no editable iOS App Store version draft found in App Store Connect; create a version draft first")
        return 0

    ver_id = versions[0]["id"]
    attach_latest_build(app_id, ver_id)
    vlocs = must("GET", f"/appStoreVersions/{ver_id}/appStoreVersionLocalizations?limit=50")["data"]
    vloc = next((l for l in vlocs if l["attributes"].get("locale") == LOCALE), vlocs[0] if vlocs else None)
    if not vloc:
        sys.exit(f"no {LOCALE} version localization found on version {ver_id}")

    loc_id = vloc["id"]
    must(
        "PATCH",
        f"/appStoreVersionLocalizations/{loc_id}",
        {
            "data": {
                "type": "appStoreVersionLocalizations",
                "id": loc_id,
                "attributes": {
                    "description": DESCRIPTION,
                    "keywords": KEYWORDS,
                    "promotionalText": PROMO_TEXT,
                    "supportUrl": SUPPORT_URL,
                    "marketingUrl": MARKETING_URL,
                },
            }
        },
    )
    print(f"updated version localization ({LOCALE}): description, keywords, promotional text")

    # 3. Review notes
    status, detail = call("GET", f"/appStoreVersions/{ver_id}/appStoreReviewDetail")
    if status < 300 and detail and detail.get("data"):
        did = detail["data"]["id"]
        call("PATCH", f"/appStoreReviewDetails/{did}", {"data": {"type": "appStoreReviewDetails", "id": did, "attributes": {"notes": REVIEW_NOTES}}})
        print("updated App Review notes")

    # 4. Framed screenshots, App Preview videos, and Header / Search Results creative assets
    if shots_dir and shots_dir.is_dir():
        display_types = list(DISPLAY_TYPES)
        watch_dir = shots_dir / "watch"
        if watch_dir.is_dir() and any(watch_dir.glob("*.png")):
            display_types.append(("watch", watch_display_type(watch_dir)))
        for folder, dtype in IMESSAGE_DISPLAY_TYPES:
            if any((shots_dir / folder).glob("*.png")):
                display_types.append((folder, dtype))
        sync_screenshots(loc_id, shots_dir, display_types)
        duo_dir = shots_dir / "iphone-duo"
        if duo_dir.is_dir() and any(duo_dir.glob("*.png")):
            try:
                sync_screenshots(loc_id, shots_dir, [("iphone-duo", "APP_IPHONE_DUO")])
            except SystemExit as exc:
                print(f"::warning::APP_IPHONE_DUO upload skipped ({exc})")
        clear_previews(loc_id)
        sync_creative_assets(app_id, loc_id, shots_dir)

    print("App Store Connect draft updated (not submitted for review)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
