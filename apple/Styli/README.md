# Styli for iPad, iPhone, and Apple Watch

The SwiftUI app and companion extensions, generated from `project.yml` with `xcodegen`. See `docs/APPLE.md` for full build, simulator, and TestFlight instructions.

## Open it (on a Mac)

1. From the repo root: `make ios-core` (writes `apple/Frameworks/Stylicore.xcframework`; see `docs/APPLE.md` for gomobile).
   Then `make ios-sherpa` (sherpa-onnx and onnxruntime for Audire's speakers). For a simulator, see `docs/APPLE.md`: llama.cpp has no simulator library.
2. `brew install xcodegen`, then in `apple/Styli`: `xcodegen` (writes `Styli.xcodeproj` and `Info.plist` files from `project.yml`; none are committed).
3. `open Styli.xcodeproj`, pick your team under Signing (with App Group `group.app.styli.ink` enabled on `Styli`, `StyliWidgets`, and `StyliMessages`), and run on an iPad, iPhone, Apple Watch, or simulator.

## Targets in `project.yml`

- **`Styli`** (`app.styli.ink`): iPad and iPhone app (Tabularium, ink canvas, Markdown editor, Nexus, Audire with attach-to-note recording and Watch ingest, Trash, Settings, on-device AI). Handles `styli://daily`, `styli://nexus`, and `styli://export-pdf` deep links.
- **`StyliWidgets`** (`app.styli.ink.widgets`): WidgetKit extension with the **Daily Note** widget and **Nexus Map** chart widget, reading JSON snapshots written to `group.app.styli.ink` by `WidgetSync`.
- **`StyliMessages`** (`app.styli.ink.messages`): iMessage extension showing all notes as searchable preview cards, sending full `.md`/`.pdf` files, and prompting to export `.ink` notes to PDF (`InkPdfRenderer`).
- **`StyliWatch`** (`app.styli.ink.watchkitapp`): watchOS companion app for recording meetings (16 kHz AAC, background audio) and transferring audio to iPhone via `WatchConnectivity` (`WatchReceiver` → `AudireRecorder`).
