# Styli on iPad and iPhone

Started 2026-12-11. One Swift app for iPad and iPhone, ported from the Android tablet app. The design doc's Architecture and Decision log say why; this file says how it is built and where it stands.

## Layout

```
apple/
  Frameworks/Stylicore.xcframework   the Go core (make ios-core, on a Mac; not committed)
  Frameworks/sherpa-onnx.xcframework, onnxruntime.xcframework   Audire's voice model runner (make ios-sherpa; not committed)
  StyliKit/                          Swift package: the tablet's logic, ported from Kotlin, with its tests (plus AppGroupSnapshot models)
  Shared/                            design tokens and the Tabularium's shelf cards, compiled into both the app and StyliMessages
  Styli/                             the app (SwiftUI), iPad and iPhone; project.yml makes the Xcode project
  StyliWidgets/                      WidgetKit extension: Daily Note widget (styli://daily) and Nexus Map chart widget (styli://nexus)
  StyliMessages/                     iMessage extension: preview cards for all notes, full-file send (.md/.pdf), and ink-to-PDF export
  StyliWatch/                        watchOS companion app: record meetings on Apple Watch and transfer audio via WatchConnectivity into Audire
```

- **The Go core** is the same `core/mobile` package the Android tablet uses, bound with gomobile for iOS. Sync, pairing, deletes and clearing stay in Go: nothing of that is written again in Swift.
- **StyliKit** holds everything from the Kotlin app that is not a screen: the ink log, the page model, geometry (erasing, lasso, shapes, connectors, lines, ruler), tables, formulas, charts, notebooks and the notes folder, path rules and note cards. It is plain Swift with no UIKit, so it builds and runs its tests on Linux as well as on a Mac (`cd apple/StyliKit && swift test`).
- **The app** draws the screens with SwiftUI and the canvas with its own Apple Pencil view, on top of StyliKit and the core. `Shared/` holds the design tokens (`Tokens.swift`, `Depth.swift`) and the shelf's cards (`ShelfCards.swift`: the bound folder, a note's card and the page it shows), which `project.yml` compiles into the app and the iMessage extension alike, so the Messages picker draws the Tabularium's own folders and covers instead of a copy of them.

## Building on a Mac

1. `make ios-core` (needs Xcode, then `go install golang.org/x/mobile/cmd/gomobile@latest`, `go install golang.org/x/mobile/cmd/gobind@latest` and `gomobile init`). It writes `apple/Frameworks/Stylicore.xcframework`, for devices and the simulator, iOS 17 and up.
   Then `make ios-sherpa`: it downloads sherpa-onnx and onnxruntime (checked by SHA-256) into `apple/Frameworks`. llama.cpp comes through the `native/llama` package, which Xcode fetches; it has no simulator library, so on a simulator remove the StyliLlama lines from `project.yml` first, as `.github/workflows/apple.yml` does.
2. `brew install xcodegen`, then `cd apple/Styli && xcodegen`. It writes `Styli.xcodeproj` from `project.yml` (the project file is not committed, so it never goes out of step).
3. Open `Styli.xcodeproj`, pick your team under Signing (a free Apple ID can install on your own devices for 7 days), and run on an iPad, an iPhone or a simulator.

## Installing on an iPhone or iPad from Linux

The Apple workflow on GitHub builds an unsigned `Styli.ipa` for devices and keeps it for 14 days as the run's `Styli-ipa` artifact, except on runs that go to TestFlight, which compile the device app only once. Start the workflow by hand, without the TestFlight box, to get one from `main`. [xtool](https://github.com/xtool-org/xtool) signs it with your Apple ID as it installs; it needs `usbmuxd`, but not Swift or Xcode, since nothing is built here.

1. Once: put xtool on your PATH, `xtool auth login` (not `xtool setup`, which also wants Xcode for building), turn on Developer Mode on the device, connect it by USB and tap Trust.
2. Each build: `gh run download -n Styli-ipa`, then `xtool install Styli.ipa` (`--network` once the device is paired, to install over Wi-Fi).

### TestFlight (no cable)

Every push to `main` that changes the app, and any run on `main` started by hand with "Also send it to TestFlight" ticked (`gh workflow run apple.yml --ref main -f testflight=true`), signs the app with the Apple Distribution certificate in the `APPLE_DIST_P12` and `APPLE_DIST_PASSWORD` secrets (or Xcode's cloud signing when that doesn't load) and uploads it. The signing is a job of its own, `testflight`: the job before it builds the Go core and the Xcode project with every outside tool and has no secrets, and hands both over. Both stores' secrets are in the `stores` environment, which only `main` may use (Settings, Environments, stores, Deployment branches: `main`), so a workflow on another branch can't read them. `apple/tools/testflight_distribute.py` then waits for App Store Connect to process it, gives it the export compliance answer of the build before (it never answers by itself: the first build is answered by hand), and adds it to the internal tester groups. External testers are emailed for every build they get, so they get one only when asked: run the workflow by hand with both boxes ticked (`gh workflow run apple.yml --ref main -f testflight=true -f external=true`), which also submits it to Beta App Review for them (Apple usually passes later builds at once). The build number is the workflow's run number. Once:

1. The Apple Developer Program ($99 a year): TestFlight needs it.
2. App Store Connect, Apps, +, New App: iOS, bundle ID `app.styli.ink` (register it under Certificates, Identifiers and Profiles first if it isn't offered), any free name, SKU `styli`. Then TestFlight, Internal testing: add a group with yourself in it.
3. An API key with the **Admin** role (Users and Access, Integrations; cloud signing needs Admin), and four secrets in the `stores` environment: `gh secret set ASC_KEY_ID --env stores`, `gh secret set ASC_ISSUER_ID --env stores`, `gh secret set ASC_KEY_P8 --env stores < AuthKey_XXXX.p8`, `gh secret set APPLE_TEAM_ID --env stores` (Membership details).
4. `Info.plist` sets `ITSAppUsesNonExemptEncryption: false` and `Resources/PrivacyInfo.xcprivacy` declares Styli's 4 Required Reason APIs (`UserDefaults`, file timestamps, disk space, `systemUptime`) with `NSPrivacyTracking: false` and no collected data.

### App Store listing draft

Each CI run on `main` also frames the simulator screenshots into 6.9" iPhone (`1320×2868`) and 13" iPad (`2064×2752`) marketing slides (`apple/tools/appstore_shots.py`), records the auto-playing onboarding tour (`-styliPreview YES`, ~26s) into App Store Preview MP4s (`886×1920` iPhone, `1200×1600` iPad, 30 fps H.264 + AAC), uploads them as the `appstore-screenshots` artifact, and syncs the draft metadata, App Review notes, screenshots, and App Previews to App Store Connect (`apple/tools/appstore_sync.py`, never submitting for review). Full copy, Custom Product Page variants, and the Featuring Nomination pitch live in `docs/APPSTORE.md`; `Sources/ReviewPrompt.swift` handles gentle in-app `StoreKit` rating prompts after meaningful use.

Each runner has an empty keychain, so Xcode makes a new Apple Development certificate for every archive, and Apple caps how many an account holds. `apple/tools/ci_dev_certs.py` keeps them from piling up: before the archive it revokes the ones earlier runs left (older than an hour), and afterwards it revokes the run's own. It only touches development certificates the API key made (named "Created via API"), never distribution certificates or ones made by hand.

On Linux, `make apple-check` checks that `core/mobile` still compiles for iOS and still binds (it writes the Objective-C headers Swift will see), and `swift test` in `apple/StyliKit` runs the ported tests.

## How Swift sees the core

gomobile turns `core/mobile` into an Objective-C framework, and Swift calls it directly:

| Go | Swift |
| --- | --- |
| `mobile.Open(vaultDir, configDir, deviceName, log, keeper)` | `MobileOpen(vaultDir, configDir, deviceName, log, keeper, &error)` returns `MobileCore?` (a plain C function, so the error comes back through `&error`, not `throws`) |
| `(*Core).SyncNow() error` | `try core.syncNow()` |
| `(*Core).Status() string` | `core.status()` |
| `(*Core).History(id) (string, error)` | `core.history(id, error: &e)`, because the result can't be nil; `apple/Styli/Sources/CoreThrows.swift` adds `try core.history(id)` for each such method (regenerate it with `apple/tools/core_throws.py` after adding one) |
| `mobile.Logger`, `NotebookKeeper`, `PairListener`, `ChangeListener` | protocols `MobileLogger` and so on, which a Swift class adopts |
| `mobile.Version()`, `RenderMarkdown`, `FindAtriums`, `CheckWords` | `MobileVersion()`, `MobileRenderMarkdown(text, &error)` and so on |

## iOS differences to know about

- **Finding the atrium.** iOS asks the user before an app talks to the local network (the app sets `NSLocalNetworkUsageDescription` and lists `_styli._tcp` under `NSBonjourServices`). The Go core's own mDNS sends multicast from a plain socket, which iOS allows only with Apple's multicast entitlement (`com.apple.developer.networking.multicast`, granted on request from an Apple Developer account). Until that is granted, the app finds atriums with Apple's own Bonjour browser (`NWBrowser`) and hands the address to the core's `Pair`; typing an address by hand works too. **Untested:** whether the core's sync, when the atrium's address changes, finds it again on iOS without the entitlement.
- **Where the notes live (planned).** The app's own Documents folder, shown in the Files app as On My iPad, Styli (and On My iPhone, Styli), with the same layout as the Android tablet's Tabularium. Unlike Android, iOS deletes that folder when the app is removed, so the atrium's copy is the safe one. Settings, Storage will let the person choose another folder instead (kept as a security-scoped bookmark), with cloud drives refused, as on Android.
- **The typed-note editor** is the same CodeMirror editor as the web UI and the Android tablet, in a `WKWebView` loading from the app's own files, with no network. On phones, the settings menu stays 2-column without dismissing the keyboard, and a floating hide-keyboard button sits above the format pill bar.
- **App Group, widgets, iMessage and Apple Watch.** `Styli`, `StyliWidgets` (`app.styli.ink.widgets`) and `StyliMessages` (`app.styli.ink.messages`) share the App Group `group.app.styli.ink` (declared in each target's `.entitlements`). `WidgetSync` writes daily-note and Nexus-map snapshots for the widgets; `SharedNotesSync` mirrors up to 100 recent notes for the iMessage preview-card picker (sending full `.md`/`.pdf` files and prompting to export `.ink` notes to PDF via `InkPdfRenderer`, with a `styli://export-pdf` fallback). `StyliWatch` (`app.styli.ink.watchkitapp`) records 16 kHz mono AAC audio on watchOS and transfers finished recordings over `WatchConnectivity` (`WCSession.transferFile`) to `WatchReceiver` on iPhone, which decodes them to 16 kHz PCM and feeds `AudireRecorder`'s normal Opus + transcribe + Fill Out pipeline. Deep links use `styli://daily`, `styli://nexus`, and `styli://export-pdf?path=...`.

## Where it stands

Checked on 2026-12-11 by GitHub's Mac (`.github/workflows/apple.yml`, Xcode 26) on every push to swift-port.

- [x] Go core binds for iOS (`make ios-core`): the xcframework builds on the Mac.
- [x] StyliKit: the tablet's logic and tests in Swift, 699 tests, passing on Linux, macOS and in an iPad simulator.
- [x] The app for iPad and iPhone builds for the simulator. **Not yet run:** nobody has opened it on a screen, so how it looks and behaves is untested.
- [x] Android phone layout (`Phone.kt`, under 600 dp): builds and passes its tests in CI; not yet tried on a phone.
- [x] Pairing in three steps (find the atrium, what this device keeps and the room for opened notes, then the words and emoji), ported 2026-12-11; written on Linux, so first checked when CI builds it.
- [x] Ported on the swift-finish branch (2026-12-13, written on Linux, first checked when CI builds it): the atrium handover and move screens, PDF export of chosen pages, the overview taps, the laser, ruler, paint bucket and connectors (with bend points and their handles), a selection bar over what the lasso picks, and the chart and table data windows. Path endings are gone with the Itinerarium, so they are not ported.
- [x] Ported since (checked in the code 2026-12-14, written on Linux, first checked when CI builds it): a PDF under the page (`CanvasPdf.swift`), placing pictures, the clip shelf, the colour dropper, crop handles, scrolling locked to the grid, and scrolling at the edge while a page is carried.
- [x] Ported 2026-12-14 (written on Linux by handoff workers, reviewed; first compiled by CI on commit 0fb98f3): the angle readout while drawing (`drawAngle` in `CanvasDrawing.swift`) and moving a selection to another page (`moveToOtherPage` in `CanvasSelection.swift`: copied there first, then taken off this page). Nothing from the Android tablet's list is left unported.
- [x] Added 2026-12-17 (commit `0d4cf9c`): Markdown editor 2-column settings menu keeping the keyboard open + floating hide-keyboard button; attaching an in-flight Audire recording to the currently open note (moving the unused auto-created shell note to Trash); `StyliWidgets` (Daily Note & Nexus Map chart widgets); `StyliMessages` (iMessage preview-card picker with full-file send and ink-to-PDF export); and `StyliWatch` (Apple Watch meeting recorder with `WatchConnectivity` ingest into Audire).
- [ ] On a real device: needs an Apple ID (a free one installs for 7 days at a time; TestFlight and the App Store need the $99 a year developer programme, with App Group `group.app.styli.ink` enabled on the app and extension IDs).
