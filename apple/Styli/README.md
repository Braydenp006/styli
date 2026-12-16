# Styli for iPad and iPhone (the app)

The starting frame of the SwiftUI app, ported from the Android tablet app. **It has never been compiled**: it was written on Linux with no Xcode. Expect small fixes the first time it is built.

## Open it (on a Mac)

1. From the repo root: `make ios-core` (writes `apple/Frameworks/Stylicore.xcframework`; see docs/APPLE.md for gomobile).
   Then `make ios-sherpa` (sherpa-onnx and onnxruntime for Audire's speakers). For a simulator, see docs/APPLE.md: llama.cpp has no simulator library.
2. `brew install xcodegen`, then in `apple/Styli`: `xcodegen` (writes `Styli.xcodeproj` and `Info.plist` from `project.yml`; neither is committed).
3. `open Styli.xcodeproj`, pick your team under Signing, and run on an iPad, an iPhone or a simulator.

## What is real and what is placeholder

- Real: the theme (tokens, light and dark), the three depths, the rail on iPad and tab bar on iPhone, the notes folder (Documents/Tabularium, or a folder you choose; iCloud refused), the Go core started and stopped with the app, Settings (About, Storage, Sync status), and the Markdown editor page (not yet opened from anywhere).
- Placeholder: Tabularium, Nexus and Trash (a title and one sentence), pairing, the app icon (an empty entry), SF Symbols in place of the Lucide icons, and the fonts (fallbacks until Marcellus, Inter and JetBrains Mono are bundled).
- Not used yet: StyliKit (linked, but nothing imports it until its port is finished; TODO comments mark where it takes over).
