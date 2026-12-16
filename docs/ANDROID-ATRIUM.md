# Android as the atrium: plan (rewritten and agreed 2026-12-15)

Steps 2 to 7 are built (2026-12-15). Step 8's tests run in Go on a temporary folder (`core/mobile/atrium_test.go`), not yet on the tablet's own storage. Still to do: step 1 (the spike on the tablet) and step 8 on the device. The backup switch (step 7) is shown since 2026-12-15 and backs up settings only (`StyliBackupAgent.kt`): never notes, the device key or pairing, decided with you because a Google backup is a third-party cloud and Android caps it at 25 MB. The atrium shares the tablet's one settings store as well as its vault (`app.Config.OpenSettings`). Settings, Atrium on the tablet atrium shows its pairing and devices first, then the same groups as on any device (AI, readers, history, trash, time check), changed in place with no password (`core/mobile/atriumsettings.go` `setLocalHub`); before 2026-12-15 it had no way to set its AI reader. Once verified, the decisions move into `DESIGN.md` and this file goes.

## What changed since the first plan (2026-12-10)

The first plan made the atrium device do nothing else. Your answers:

1. A tablet you write on can be the atrium. It stays the one Styli app: the app switches into atrium mode, with no second app and no "atrium only" device. We say plainly that a phone or tablet atrium has limits and a computer or server is the better home.
2. The web UI for other devices (the iPhone browser) stays out of the first version.
3. App backup stays off by default; Settings gets a switch to turn it on, with a warning.

## The key finding: the hard part already exists

The first plan said writing on the atrium "needs its own locking and merge design". It mostly doesn't. On the tablet today the Kotlin app and the Go vault already write the same folder, and they already share a lock: the app is the vault's **Keeper** (`core/internal/vault/keeper.go`, `NotebookKeeper` in `core/mobile/core.go`). Before the vault changes a notebook's folder it asks the app; while the app has the notebook open, the vault gets `ErrInUse` and touches nothing. Hand-written pages reach the vault by the scan, as they do now.

So in atrium mode the app keeps writing exactly as it does as a device. What changes is who else writes: instead of the device's sync pulling from an atrium, other devices push into this vault.

## What has to change

| Part | Change |
| --- | --- |
| One vault, not two | The atrium server (`app.Run`) today opens its own `vault.Vault`. On the tablet it must use the one `core/mobile` already holds, with the app as its Keeper. Two vault objects on one folder would each keep their own `.ids/` records and scans. `app.Config` gets the open vault (or the Keeper); `core/mobile` gets `StartAtrium` / `StopAtrium` that run `app.Run` with it. |
| A push into an open notebook | Today the atrium answers `ErrInUse` with a 500 (`syncsrv.go` `failErr` has no case for it), and a 500 ends the pushing device's whole sync pass (`syncdev/engine.go` `groupErr`). The atrium must answer 409 `in_use`, so the device holds back only that notebook and tries again next pass. Its changes stay safe on the device meanwhile. This is a sync change: tests with a notebook held open, the push retried after release, and the device going offline in between. |
| Waiting on release | When the app closes a notebook, `NotebookClosed` already wakes the vault (`Wake`). Devices pick up the change on their next pass; nothing new is needed unless the wait feels long, and then a "changes waiting" hint on the open notebook. |
| The app's own sync | In atrium mode the device sync engine doesn't run (there is no atrium to sync with). Its notes are the atrium's notes. |
| Becoming the atrium | First version: only from setup, before pairing, as the first plan said. Turning a paired tablet with notes into the atrium is the handover (`docs/ATRIUM-HANDOVER.md`), which already exists on the desktop; its Android screens come later. |
| Staying alive | Foreground service with a permanent notification, type `specialUse` (Android 15 stops `dataSync` after 6 hours a day), a request to skip battery optimisation, a Wi-Fi lock, start again after the first unlock following a reboot. |
| Being found | Android's `NsdManager` announces `_styli._tcp` with the same two fields as today; the Go announcer is off. |
| Pairing and admin | Native screens (agreed 2026-12-15), not the WebView the first plan proposed: Settings, Atrium already exists on the tablet (`930f607`) for settings. Add pairing words and emoji and the device list there. No web sign-in needed on the tablet itself. |
| AI | The reader setting points at a computer on the network. Pages wait while it is off. |
| App backup | `allowBackup` is already off. Add the opt-in switch in Settings with the warning (the device key and, on an atrium, every note would go to the Google account). |

## Saying the limits out loud

Shown when atrium mode is chosen in setup, and in Settings, Atrium (wording agreed 2026-12-15):

> It's recommended to use a computer as the atrium to get full functionality out of Styli. With a tablet as the atrium you miss out on:
> - Syncing while this tablet is off, asleep for long or away from home: your other devices can't sync with each other then.
> - The web UI, so no iPhone browser access and no admin from a browser.
> - AI reading on the atrium itself: it needs a computer on your network to read handwriting, and pages wait while that computer is off.
> - Steady background running: Android may pause Styli to save battery.
> - Moving the atrium here from a tablet that already has notes (start with an empty tablet instead).

## Not in the first version

- The web UI for the iPhone browser over the network.
- Turning a paired tablet that has notes into the atrium (the handover's Android screens).
- Worker pull: it waits for this, and is planned after it.

## Steps

| # | Step | Who |
| --- | --- | --- |
| 1 | Spike on the tablet with sample notes: the core as atrium, announce, pair a laptop, an hour with the screen off. Measures whether Samsung kills the service before anything is built on it. | Opus (keys, pairing) |
| 2 | One vault: `app.Config` takes the open vault, `StartAtrium` / `StopAtrium`, folders (search index in the cache folder, key and settings in the private folder). Tests. | Opus |
| 3 | 409 `in_use` for a push into a held notebook, device holds that group only. **Built 2026-12-15** (`syncsrv.go` `failErr`, test `syncdev/atriumkeeper_test.go`). | Opus (sync) |
| 4 | Foreground service, notification, battery, reboot. | Worker, with a short brief |
| 5 | `NsdManager` announce. | Worker |
| 6 | Setup choice with the limits text; pairing and devices in Settings, Atrium. | Opus (pairing) |
| 7 | Backup opt-in switch with the warning. | Worker |
| 8 | Data tests on the tablet's own storage (it ignores case), killed mid-write, while writing on the open notebook. | Opus |

## Risks, none checked on a device yet

1. **Android may stop the service anyway.** Samsung is known for it. Step 1 measures this.
2. **Go may not list network interfaces on Android 11 and later.** That is why the announce is Android's own.
3. **Outside edits** (a file manager changing a note) may raise no file events on shared storage. May need a timed rescan.
4. **Removing the app deletes the atrium's key.** The notes stay in `Documents/Tabularium`, but every device must pair again (or use recovery).
5. **A notebook left open for hours** holds back other devices' changes to it for that long. Acceptable for one person; the hint in "Waiting on release" covers it.

## Questions

1. ~~Native or WebView?~~ Native (answered 2026-12-15).
2. ~~Limits text?~~ Answered 2026-12-15, above.
3. Step 1 needs the tablet on adb and a laptop to pair. Fine to do it the next time you're at the computer?
