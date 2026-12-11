# Android as the atrium: plan (proposed 2026-12-10, answered; the plan must be rewritten for the answers before it is agreed)

No code for atrium mode yet (only the backup fix below). Once agreed, the decisions move into `DESIGN.md` and this file goes.

## What the first version does

An Android phone or tablet holds the vault and serves your other devices: pairing, sync, history, trash, the web UI and the AI queue, the same core as on Linux.

**Atrium only (proposed).** A device set up as the atrium does not also work as a handwriting device. It shows one Atrium screen. Handwriting on the atrium itself would mean the Kotlin app and the Go core writing the same folder at once, which needs its own locking and merge design. Left for later.

## How it fits together

| Part | Proposal |
| --- | --- |
| Starting the core | `core/mobile` gets `StartAtrium` and `StopAtrium`, which run the existing `app.Run` |
| Vault | `Documents/Tabularium`, so notes survive removing the app |
| Key, settings, AI results | The app's private folder, outside the vault, as on Linux |
| Search index | The app's cache folder, passed in (Android has no default Go can use) |
| Pairing and admin | The existing web UI in a WebView, on 127.0.0.1 only, signed in with a one-time link from the core |
| Staying alive | Foreground service with a permanent notification, type `specialUse`, plus a request to skip battery optimisation and a Wi-Fi lock |
| After a reboot | Starts again by itself after the first unlock |
| Being found | Android's own `NsdManager` announces `_styli._tcp` with the same two fields as today; the Go announcer is off |
| AI | The reader setting points at a computer on your network. Pages wait while it is off |

`specialUse` rather than `dataSync`: Android 15 stops a `dataSync` service after 6 hours a day.

## Not in the first version

- Web UI for other devices (the iPhone) over the network.
- Handwriting on the atrium device. - if a tablet is the atrium it needs to be able to also be able to write, is your solution 2 seperate apps, one as the atrium and one as the styli app itself? I thnk that is clunky, it should just change the styli app itself if the tablet is granted atrium permissions
- Turning a paired device that already has notes into the atrium. Setup offers atrium mode only before pairing, with an empty `Documents/Tabularium`.
- Worker pull. A reader address already covers AI on a computer.
- Moving an existing atrium to the phone (handover, its own plan).

## Steps

| # | Step | Model |
| --- | --- | --- |
| 1 | Spike: run the core as an atrium on the tablet with sample notes. Check that it starts, announces, pairs, and survives an hour with the screen off | Opus (keys, pairing) |
| 2 | `StartAtrium` / `StopAtrium`, folders, tests | Opus (keys) |
| 3 | Foreground service, notification, battery, reboot | Sonnet |
| 4 | Announce with `NsdManager` | Sonnet |
| 5 | Setup choice and Atrium screen with the WebView sign-in | Opus (login) |
| 6 | Data tests on the tablet's own storage (it ignores case), killed mid-write | Opus |

I would write these myself: `.handoff.json` keeps workers out of `core/mobile`.

## Risks, none checked on a device yet

1. **Android may stop the service anyway.** Samsung is known for it. Step 1 measures this before anything is built on it.
2. **Go may not be able to list network interfaces on Android 11 and later** (a known Go limitation). That would break the announcer, and may mean the tablet's "find my atrium" has never worked by itself. Check on the tablet.
3. **Outside edits** (a file manager changing a note) may not raise file events on shared storage. May need a timed rescan.
4. **Removing the app deletes the atrium's key.** The notes stay, but every device has to pair again.

## Found while planning: app backup is on

`AndroidManifest.xml` does not set `android:allowBackup`, which means on. Android may copy the app's private folder, including this device's key, to the user's Google account. That is true of the tablet app today, and in atrium mode the AI's output would go too. The design says no third-party cloud. The fix is `android:allowBackup="false"` and a data extraction rule excluding device-to-device transfer. It should be done now, whatever happens to this plan.

**Done (security audit, 2026-12-10):** `android:allowBackup="false"` and `dataExtractionRules` are set, so backup is off. **Not built:** the opt-in in Settings, with a warning, that answer 3 asks for.

## Questions

1. Which device would be the atrium: a spare phone, or the tablet you write on? If the tablet, "atrium only" does not work for you and the plan changes a lot.
2. Is it fine to keep the web UI for other devices (the iPhone) out of the first version?
3. Fix the backup setting now?

## Answers:

1. yeah the tablet as the atrium would be a possibility, and your solutiuon does not work, we can do what I posed above, or we can openly say that having a tablet or mobile device as the atrium will have it's limitations and just push it as far as we can while making it known that a PC or server for it would be better
2. yes thats fine
3. yes have it off by default, but allow the users to turn it on in settings with our warning, some may want it 
