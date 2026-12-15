# Plan: Missing notes on iPhone and iPad

Approved by the user on 2026-12-14. "Delete everywhere" is on the Opus-only list (CLAUDE.md): Claude writes all of it on Opus, no handoff workers. Tests use sample data only.

## What it is

DESIGN.md, "Deleted outside the app": a note whose files were all removed from the notes folder outside the app (the Files app, a computer) is never deleted on its own. Settings, Sync lists it with two choices: *Get it back from the atrium* and *Delete everywhere* (asks first). A note with only some files gone is not listed.

## Where things stand

- Go, done and tested: `core/mobile/missing.go` (`MissingJSON`, `GetBack`, `DeleteMissing`). They refuse if any file of the note is back, and an edit made on another device is kept on the atrium. Nothing changes in Go.
- iOS: `missingJSON()` is already in `CoreThrows.swift`; `getBack(_:)` and `deleteMissing(_:)` return only an error, so gomobile imports them as `throws` already.
- Android reference: `MissingNotes.kt` (the section) and `SyncCore.kt` lines 305 to 320 (`missing`, `getBack`, `deleteMissing`).

## Steps

1. **Parser (StyliKit).** `struct MissingNote { id, paths }` and `parseMissing(json) throws -> [MissingNote]` for `[{"id","paths":[...]}]`, beside `parseCoreTrash`. A missing id throws, as `getString` does.
2. **CoreBridge.** Three calls run on the core's queue through `call { }`:
   - `missing() -> [MissingNote]`, empty when not paired;
   - `getBack(id)` and `deleteMissing(id)`, which then call `coreDidChange()` so the library looks at the folder again (Android's `changes.trySend`).
3. **Settings, Sync (`SettingsView.swift`).** A `MissingNotesSection` view in `SyncCard`, after the waiting list, as in SettingsScreen.kt.
   - It is hidden when the list is empty. It reloads when `status.lastSync` changes and after each action.
   - Heading: "Missing from this device". (Android says "this tablet"; "this device" fits both iPhone and iPad.)
   - It uses Android's wording for the note, the buttons ("Get it back from the atrium", and "Delete everywhere" as a red `DangerButtonStyle`) and the confirm dialog ("Delete everywhere?" / "... goes to the trash on every device. If it was changed on another device since, that version is kept on the atrium.").
   - One action at a time: every button is disabled while one is running. The result shows as `model.notice` ("... is coming back from the atrium.", "... was deleted everywhere.", or "Not done: <why>").
   - Remove "the missing notes" from the left-out list in SettingsView.swift's comment.
4. **Tests (StyliKit):** the parser on sample JSON: two notes with several paths, an empty list, a missing id, and a note without `paths` (empty list).

The core's own refusals (files back, out of reach, deleted everywhere) are covered by the Go tests in `core/mobile`. The Swift side only passes the core's sentence through.

## Not in this plan

- Storage states (what this device keeps) in Settings, Storage and Sync: a separate plan.
