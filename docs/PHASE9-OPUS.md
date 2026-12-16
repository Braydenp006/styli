# Phase 9 left for Opus

Written 2026-12-16. Phase 9's non-Opus items are built (DESIGN.md, phase 9 in the Roadmap); what is left moves sync or deletes (Opus per the repo's rules) or needs a Mac. Each item says what exists today, what is missing, and the questions a plan must settle first: sync and delete code needs a plan and the user's approval before it is written, and tests that simulate offline devices and conflicts. When an item is done, record the fact in DESIGN.md and this file can go.

## 1. Dragging notes in the tablet Nexus

What exists: the tablet only draws the map the atrium arranges. `GET /sync/v1/nexus` (`core/internal/syncsrv/nexus.go`) returns every note with its settled spot, and only the atrium saves positions (it arranges, then saves inside that handler). The web saves its own drags through `PUT /api/nexus/layout`: known note ids only, positions within a million of the centre, a second after the last settle. On the tablet, dragging pans the map; a note cannot be picked up (`NexusScreen.kt`).

Missing:

- A route under `/sync/v1/` for a paired device to save dragged spots to the atrium, carrying the web's rules (known ids, bounded positions, one save a second after the last move).
- The tablet UI: pick a note up (the web's leash rule is the model), move it, drop it, save. The UI half is ordinary work and can be split off to another worker once the route and its rules are settled.

Questions for the plan: two devices dragging at once (whole-layout last write like the web, or per note?); a device's local drags while offline (kept and pushed on reconnect, or dropped?); a spot saved by a device when the atrium has re-arranged since (honoured, or one more input to the settle?).

Tests: two devices saving, an offline device, the atrium re-arranging between saves, and a device with no reader atrium told there is no Nexus.

## 2. Audire: remove the audio, keep the transcript

What exists: nothing of it. The audio is kept after transcription on purpose; the plan gives each recording a way to drop it for the space back, through the trash like any delete (`docs/audire-and-nexus-paths-plan.md`, "The audio: storage and sync").

Missing:

- The core: removing a recording's audio (an attached file on the note) through the trash, keeping the transcript, the filled-out section and the speakers line.
- The UI on web, Android and Apple: one control per recording, with the trash's wording rules.

Questions for the plan: the removal is everywhere at once (one attached file per recording), so what a device holding the audio offline does when it comes back; what restore from the trash brings back and for how long; what the Audire views and playback show once the audio is gone (a transcript with no play button, and what the storage views count).

Tests: remove, restore, remove for good; a device syncing a note whose audio was removed elsewhere; playback and storage views afterwards.

## 3. macOS system-audio call capture

What exists: "Microphone and this computer's sound" on Linux (the output device's monitor) and Windows (WASAPI loopback) in `core/desktop/audio/styli-audio.c`; macOS records the microphone only. `styli-audio` builds on macOS in `release.yml` (the `desktop-macos` job), so CI can compile the change.

Missing: the computer's sound on macOS — Core Audio process taps (macOS 14.4 and later) or ScreenCaptureKit's audio (macOS 13 and later), kept apart from the microphone for transcription (you on one, everyone else on the other) and mixed into the one Opus file, with the system's screen or system-audio permission and the notice's extra line about recording everyone heard through the computer.

The C can be written on Linux (the Windows loopback code is the shape to follow), but it cannot be tried without a Mac, and the permission flow is checkable only there. Not sync or delete work; it is on this list because `core/desktop/` is closed to the handoff workers and a Mac is needed to try it.
