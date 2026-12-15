# Plan: Trash and "Delete everywhere" on iPhone and iPad

Approved by the user on 2026-12-15. Deletes are on the Opus-only list (CLAUDE.md): Claude writes all of it on Opus, no handoff workers. Tests simulate offline devices and refusals, with sample data only.

## Where things stand

Most of it is already ported; what is missing is the link between the vault and the sync core, so every delete on iOS goes to this device's own trash today.

Already there (iOS):
- `apple/StyliKit/Sources/StyliKit/CoreTrash.swift`: the `CoreTrash` protocol (`idFor`, `deleteEverywhere`, `clearHere`, `list`, `restore`, `forever`), `CoreTrashed`, `canDeleteEverywhere`, `deleteItems` (line ~67), `purgeItems` (line ~103).
- `apple/StyliKit/Sources/StyliKit/Vault.swift`: `coreTrash` (line ~604, nil today), `applyCoreTrash(lib, entries)` (line ~621), the store's delete, restore and purge going through the core when it is set (lines ~650 to 680).
- `apple/StyliKit/Tests/StyliKitTests/VaultCoreTrashTest.swift` and `FakeCore`.
- `apple/Styli/Sources/Library/LibraryView.swift`: the delete dialog with "Delete everywhere" (line ~542), `paired` (line ~567, false while `vault.coreTrash` is nil), `deleteMessage`, and `delete(_:_:)` (line ~597, runs `deleteItems` on the main thread).
- `apple/Styli/Sources/Library/TrashView.swift`: list, Restore, Delete for good, Empty trash.
- `apple/Styli/Sources/CoreBridge.swift`: `call { core in ... }` runs a gomobile call on the core's queue (line ~142).

The Android reference:
- `android/app/src/main/kotlin/app/styli/ink/SyncCore.kt` lines 187 to 205 (the `CoreTrash` implementation: `idFor`, `deleteEverywhere`, `clearHere`, `restoreTrashed`, `deleteForever`, `trashJSON` parsed into `CoreTrashed`). Forbidden to workers; read it yourself.
- `MainActivity.kt` lines ~145 to 153 (`vault.coreTrash = sync`; after the core opens, `sync.list()` then `vault.applyCoreTrash`) and lines ~310 to 317 (the same after each sync, so a delete from another device shows).
- `SettingsScreen.kt` `TrashSettings` (the count and the red "Empty the trash for good").

## Steps

1. **Link to the sync core.** A small class in the app (`apple/Styli/Sources/CoreTrashBridge.swift`) that implements `CoreTrash` over the gomobile core, ported from SyncCore.kt 187 to 205:
   - `idFor`: throws "sync is still starting; try again in a moment" while the core is not open; nil when unpaired (then deletes use this device's own trash, as now); else the core's id for the path.
   - `deleteEverywhere`, `clearHere`, `restore` (`restoreTrashed`), `forever` (`deleteForever`): errors become `ModelError.io` with the core's sentence.
   - `list`: `trashJSON` parsed into `[CoreTrashed]`. The parsing goes in StyliKit (a pure function) so it can be tested.
   - Set `vault.coreTrash` when the vault opens (`LibraryModel.use`), as MainActivity does.
2. **Deleting off the main thread.** `LibraryView.delete` and TrashView's restore and purge run in the background (`Task.detached`), holding the library's disk lock as `deleteItems` already does, then draw again on the main thread. Nothing is cleared until the core has answered; a refusal leaves everything as it was and says why.
3. **The core's trash in the Trash screen.** After the core opens and after each sync (`core.changes`), `list()` off the main thread, then `vault.applyCoreTrash(lib, entries)` and `model.changed()`.
4. **Settings, Trash section.** The file count and a red "Empty the trash for good" (`DangerButtonStyle`), with the same text as TrashSettings; remove "the Trash count and Empty the trash for good" from the left-out list in SettingsView.swift's comment (line ~34).
5. **Tests (StyliKit, run by GitHub's Mac in the Apple workflow):**
   - the `trashJSON` parser on sample JSON (fields, a missing field, an empty list);
   - with `FakeCore`: "Delete everywhere" moves the note into the core's trash and out of the library;
   - "From this device only" (`clearHere`) clears nothing when the fake atrium has not confirmed that exact version, and the note stays;
   - restore puts the note back where it was;
   - a core that throws (offline) leaves the library and the disk unchanged.

Commit only when the user asks. Push, then read the Apple build's errors with `gh run view <id> --log-failed | grep error:`.

## Not in this plan (plan separately, Opus too)

- Missing notes (notes on the atrium but not here, with their own "Delete everywhere"; MissingNotes.kt) and storage states (what this device keeps): Settings, Storage and Sync.

## Other open items from the same session (2026-12-15)

- The Android tablet has no tap-on-the-name rename yet (iPhone and iPad have it; DESIGN.md says every device).
- Hands-on checks only a real device can do: eyedropper, crop, clip shelf, moving pages from afar and the bin, "Add the PDF as", the cover editor, the phone's note screen and toolbar sides, title-named Markdown and quick notes.
