# Messages screenshots

Screenshots for the Styli Messages experience, captured by hand and committed here. CI
validates and copies them; it never captures them.

## Why CI does not automate MobileSMS

Messages is Apple's own app, so photographing it in CI would mean driving `MobileSMS` through
the simulator: tapping coordinates that shift with the OS, signing in to iMessage on a runner
that has no account, and timing a real conversation. Every one of those steps breaks silently
on an Xcode or iOS update, and a broken step leaves a half-empty screenshot set on the App
Store page rather than a red build. `apple/Styli/screenshots/` holds the seven-card story that
*is* reproducible from simulator captures; the Messages shots are not, so they are static files
committed by a person and only checked here.

## Where to put the PNGs

```
apple/StyliMessages/screenshots/
  iphone/   6.7" or 6.9" iPhone captures
  ipad/     13" iPad portrait captures
```

Commit the PNGs into those two folders. During the App Store job,
`apple/tools/appstore_shots.py --imessage-dir apple/StyliMessages/screenshots` checks each file
and copies it to `imessage/{iphone,ipad}/`, apart from the framed `iphone/`, `ipad/` and raw
`watch/` folders. `apple/tools/appstore_sync.py` then uploads those folders as
`IMESSAGE_APP_IPHONE_67` and `IMESSAGE_APP_IPAD_PRO_3GEN_129`.

## Required conversation states

Capture a real Messages conversation using sample data only, never real conversations:

1. **Compact drawer in a mock chat** — a short sample thread with the Styli drawer open, so the
   reader sees the note list sitting above the keyboard.
2. **Sent message bubble** — a note sent into that thread, showing the card the recipient gets.
3. **Expanded view (optional)** — the card opened full screen, only if the drawer and the bubble
   do not already say what the feature does.

Two states are enough. Three only if the third adds information the first two lack.

## Accepted sizes

| Device | Exact pixels | Notes |
| --- | --- | --- |
| iPhone | `1290x2796` or `1320x2868` | 6.7" or 6.9" portrait |
| 13" iPad | `2064x2752` or `2048x2732` | portrait |

Flattened RGB PNGs only: no alpha channel, no transparency anywhere in the image.
Anything else, or a file that does not decode, fails validation with the exact reason, so the
job reports a broken screenshot instead of uploading it.

## Sticker catalog

`apple/StyliMessages/` currently has no rectangular Messages `.stickersiconset` or asset catalog
yet, only the extension sources and entitlements. Until one exists, this pipeline validates and
uploads screenshots only and adds no sticker assets.
