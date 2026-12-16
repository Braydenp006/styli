# Still to do

Everything planned for Styli that is not built yet, gathered from `DESIGN.md`, the plan files in `docs/`, `notes.txt`, `newidea.txt` and the `shortcut:` comments in the code. Written 2026-12-11, for review. Each item says where it is planned. Built work is in `DESIGN.md` and `HANDOFF.md`.

## Where we are (2026-12-14, end of session)

- **Last commit:** `0fb98f3` "importing notes (good notes, md files)", pushed to main: whole-folder import (Obsidian, Logseq, Joplin, Bear, Markdown folders, folders of Notability, Samsung and GoodNotes files) on every platform, the GoodNotes reader, and the last two Swift ports. CI on that commit was still running when this was written: check it first (`gh run list --commit 0fb98f3`). It is the first build of the Swift code written on Linux that day (`FolderImport.swift`, the iOS import screen in `SettingsView.swift`, `LibraryModel.swift`, `CoreBridge.swift`, `CanvasDrawing.swift`, `CanvasSelection.swift`).
- **Not tried on a device yet:** folder import and GoodNotes import on the tablet (release build), the iPhone and iPad, and the desktop app's folder dialog and "Find notes on this computer".
- **Waiting on you:** sample files, all throwaway, never real notes, in `samples/` (ignored by git): a richer GoodNotes notebook (colours, highlighter, pencil, a text box, a picture, a shape, several pages, a page on a PDF); a few handwritten PDF exports from other apps; Samsung Notes with a text box; Notability with styled text.
- **Suggested next, in order:** (1) try the imports on the tablet; (2) editable PDFs, phase E1 (ink annotations and hand-drawn paths to strokes, a cleaned PDF copy; needs no samples: test PDFs can be made); (3) Evernote (`.enex`) and Notion importers (item 28; no samples needed); (4) backups (item 18, Opus); (5) phase 6 leftovers (items 3, 5, 6, 7). Open question in `goodnotes-and-editable-pdf-plan.md`: where the "Make handwriting editable" button goes.

## Features still planned

1. **Android as the atrium.** The tablet (or a phone) runs the atrium. Your answers: it may be the tablet you write on and it should still write, or we say openly that a tablet atrium has limits and a PC or server is better; the web UI for other devices can wait. The plan must be rewritten for those answers before any code. (Phase 6, `ANDROID-ATRIUM.md`)
2. **Worker pull.** A paired device with a worker role takes AI reading jobs from the atrium. Moved to phase 7 (2026-12-15). (AI conversion rules in `DESIGN.md`)
3. ~~**Windows service install.**~~ Built 2026-12-15: `styli service install --vault DIR`. Try it on Windows in phase 6.5.
4. **Phone notifications** (optional). The Activity tab already has a disabled "Phone notifications…" button. (Phase 6, build plan)
5. **Desktop app on Windows and macOS.** Linux, macOS (Apple silicon and Intel) and Windows 0.1 builds come from `release.yml` on a `v*` tag since 2026-12-15. Open at sign-in and locking with the computer are Linux only (phase 7, `DESKTOP-APP.md`)
6. **Confirming a replacement atrium from a desktop device's window.** The tablet can, and so can `styli join --confirm-atrium` on a computer. (`ATRIUM-HANDOVER.md`)
7. **Windows names, the last parts.** A sync push does not check the name, so a Windows atrium holds such a note with the general "held" reason instead of "This note's name can't be used on Windows"; the tablet has no check of its own when a name is typed. (`WINDOWS-NAMES.md`, steps 4 and 5)
8. ~~**App backup opt-in on Android.**~~ Built 2026-12-15, settings only (`StyliBackupAgent.kt`).
9. **GoodNotes: the rest; CollaNote.** GoodNotes handwriting is read since 2026-12-14 (`importer/goodnotes.go`); its text boxes, shapes, pictures and strokes moved after drawing are left out and counted until a richer sample notebook shows how they are stored. CollaNote's `.cnote` has no public description or reader; it is refused with a message to export as PDF. (Phase 7, `goodnotes-and-editable-pdf-plan.md`)
10. **Samsung Notes text boxes, Notability fonts and colours.** Still counted, not read: there is no public description of either, and no sample file here holds them. Needs a few sample files made in each app (never real notes) before a reader can be built and tested. (Phase 7, `importer/samsung.go`, `importer/notability.go`)
11. **Reader fine-tuning.** A small local vision model trained to write Styli's Markdown, Mermaid and `[?]` format, from corrected output and, as an opt-in, your own edits. Never sent outside. (Phase 7)
12. **Stroke-based text recognition.** Read text straight from the ink's points and timing, without pictures. (Phase 7)
13. **Linking fine-tuning.** Tune the threshold and the reader's check once your real notes are in your own atrium. (Phase 7)
14. **Dragging notes in the tablet Nexus,** with their spots saved to the atrium. You chose to leave it for later. (Phase 7)
15. **Optimisation pass.** Go through every known limit together (see Speed and known limits below). (Phase 7)
16. **A real chart palette.** Chart colours come from a placeholder until `design/tokens.json` has one. (Phase 3 leftover)
17. **Branches in a path.** A path that splits into others and can join again, drawn only in the Nexus (decided 2026-12-13). (`newidea.txt`; `audire-and-nexus-paths-plan.md`, Part 1)
18. **Backups.** Styli-made backups and restore of the vault, ink, attached files, history and `.ids/`, with a tested restore. The Atrium page has a disabled "Backups" card. (Your to-do, 2026-12-11; List for the future)
19. **Audire, meeting notes in the style of Granola** (decided 2026-12-13). Record, jot notes alongside, transcribe on the device that recorded, then the AI fills out the notes by itself (or on a tap) with timestamp links into the kept audio, on the device or on the reader; speakers are You, Speaker 1, Speaker 2…, renamed per recording; computers also record calls. Planned, not built. (`audire-and-nexus-paths-plan.md`, Part 4, phases A0 to A5)
20. **Your own PDF view.** Whether to keep the browser's PDF viewer or draw PDFs ourselves. (Open question in `DESIGN.md`)
21. ~~**The Swift app's missing parts.**~~ All ported by 2026-12-14 (the last two, the angle readout and moving a selection to another page, on 2026-12-14). Written on Linux: CI on a Mac is their first build, and none has been tried on a real iPad yet. (`APPLE.md`)
22. **The phone layouts on real devices.** The iPhone app and the Android phone layout have only been checked by builds and simulators. (`HANDS-ON-TESTS.md`)
23. ~~**Paths in the Nexus**~~ Built 2026-12-13 on the web, the tablet and the iPhone (decided 2026-12-13). A Paths section in the Nexus replaces the Itinerarium tab: selecting a path fades the notes not on it and draws its route; tapping a stop shows its page preview and its sticky notes and to-dos. Web first, then the tablet and the iPhone. (`audire-and-nexus-paths-plan.md`, Part 1, phases P1, P4, P7)
24. ~~**Sticky notes and to-dos on notes**~~ Built 2026-12-13; the iPhone waits for a note sheet to show them inside a note (decided 2026-12-13). They belong to the note and show everywhere it appears, kept in the note's own files. (`audire-and-nexus-paths-plan.md`, Part 2, phases P2 and P3)
25. ~~**Removing the Itinerarium**~~ Done 2026-12-13 on every platform: the tab, board, endings and quizzes are gone. No paths had been made yet, so nothing was moved over. (`audire-and-nexus-paths-plan.md`, Part 3, phases P5 and P6)
26. **First-run tours on every version.** The app is hard to understand when it opens empty and has few descriptions, so the Android and Swift apps, the desktop app and the atrium each get a short tour that plays the first time they open, with an option to skip it and not show it again. Built once all the functionality is in. (Your to-do, 2026-12-13)

27. ~~**Importing whole folders from other apps**~~ Built 2026-12-14: Obsidian and Logseq vaults, Joplin and Bear Markdown exports, any Markdown folder, and folders of Notability or Samsung Notes files; found on their own on the desktop app and the tablet, picked in Files on the iPhone and iPad, or uploaded as a zip from any browser. Copy only. (Importing whole folders in `DESIGN.md`)
28. **Evernote, Notion and Apple Notes import.** Not built: each is its own export format (Evernote `.enex` XML, Notion's zip of Markdown and CSV with IDs in every name, Apple Notes with no export of its own on the Mac beyond PDF or a third-party tool). (Phase 7)
29. **Universal import: editable PDFs and scans.** Making any PDF's handwriting editable (ink annotations and hand-drawn paths to strokes, a cleaned copy of the PDF, on import and as a button), filled-outline ink, then scanned pages and photos through the AI reader. Decided 2026-12-14, phase 7. (`goodnotes-and-editable-pdf-plan.md`, phases E1 to E4)

## For the future (List for the future in `DESIGN.md`)

- Device-to-device sync when the atrium can't be reached.
- iOS and macOS as the main device, a native iPhone app that works offline, and an iPad app (Swift and PencilKit). The Swift port is under way on the `swift-port` branch, not on `main`.
- Encryption at rest on each device.
- Merging by CRDT, if three-way merge ever falls short.
- Lua scripts for your own rules and AI prompts.
- Branding, the final name and a simple favicon.
- Pairing made more seamless still (a first pass is built).

## Ideas from your notes (`notes.txt`)

- Handwriting to text as a tool (low priority), and handwriting search.
- Look into Heptabase.
- Canvases (to be renamed to fit the theme): pages and PDFs arranged on a board.
- Templates for handwritten and Markdown pages.
- Attached source references.
- Links that write links into the Markdown files.
- Objects (books, people, projects, sources) with their own properties and views.
- Write something, lasso it, and add it to the graph as its own note.
- Sharing notes so others can edit them.

## Fixes and polish

From your tablet notes (`notes.txt`):

- In landscape, the right side of the Tabularium doesn't scroll.
- The animated highlight button and the folder panel's first slide-out are choppy; the overview transitions could use a little more polish (marked for later).
- Deleting a table row or column doesn't delete the selected one.
- Menus such as the table menu should be draggable with the pen.
- Tables should allow more than 20 rows and columns.
- The pen button is finicky, its settings could move into Penmanship, and pressing it sometimes brings up Android's own UI.

From your web UI notes (`notes.txt`; some may have changed since they were written):

- No All, Ink, Markdown and PDF chips.
- Pins, recents and folder colours are kept on one device only.
- No way to make an empty folder through the API.
- Delete in Select mode asks once for each note.
- The note screen is a stopgap and isn't redesigned yet.

Other:

- ~~**The Itinerarium board's look.**~~ Dropped with the board (decided 2026-12-13).
- **Throwaway test code to remove** once testing is over: the Chart samples button (`ChartDemo.kt`), sample notes (`SampleLibrary.kt`) and test clips (`ClipSamples.kt`).
- **A home-screen web app on the iPhone can't sign in yet.**

## Checks before real use

- **A full security review** of sync, pairing and sign-in. (Build plan)
- **The pairing PAKE** (`filippo.io/cpace`) is unaudited; revisit when CPace is an RFC or an audited Go version exists. (Open question in `DESIGN.md`)
- **A release signing key.** Release builds still use the debug key. (Yours)
- **`govulncheck`.** (Yours)

## Hand checks

All gathered in phase 6.5 of the roadmap in `DESIGN.md` (2026-12-15); the full list is `HANDS-ON-TESTS.md`. The main ones:

- A real atrium move between two machines (handover and recovery).
- Pairing the tablet with the three steps, and the storage choice sticking.
- Trying the desktop app on Linux for a while, and checking what Wails sends as `Origin` and `Sec-Fetch-Site`.
- Palm rejection with the real pen, and everything else built 2026-12-11 on the tablet.
- Windows names on a Windows machine (a VM is enough).

## Speed and known limits

Each is a `shortcut:` comment in the code, so `/ponytail-debt` lists them.

- The first scan hashes every file while holding the vault's lock (`vault/scan.go`), and Reindex rereads every note (`store/index.go`).
- The device reads every base on each call (`syncdev/storage.go`), and a version over 16 MiB can't be fetched (`syncdev/history.go`).
- Ink merging compares every pair of objects (`ink/merge.go`).
- The web Nexus draws every note and link each frame (`nexus.js`); the folder tree fetches up to 5,000 titles on each reload (`foldertree.js`).
- The editor copies the whole note on each keystroke (`tools/editor/src/editor.js`).
- Only 500 topics are named (`web/ai.go`).
- The diff view has no proper Myers diff (`diff.js`).
- PDF export draws no pen pressure and fills some shapes slightly wrong (`inkdraw/png.go`); bold text is approximated (`inkdraw/text.go`).
- Inline maths must close on the same line (`mdrender/math.go`).
- The tablet takes one pen at a time (`InkCanvasView.kt`) and uses an experimental Compose list API (`LibraryScreen.kt`).
- Saving a file checks and renames in two steps, not one (`atomicfile.go`).
- Atrium discovery reads the network interfaces once (`discovery.go`) and its responder has no probing or rate limit (`responder.go`).
- A browser removed from the atrium keeps its PDF thumbnails until it next shows the signed-out screen (`thumbcache.js`).
- The AI queue copies the web UI's notebook lookup (`aiqueue/queue.go`).

## Docs and housekeeping

- Once their last steps are done, move the decisions of `DESKTOP-APP.md`, `WINDOWS-NAMES.md`, `ATRIUM-HANDOVER.md` and `ANDROID-ATRIUM.md` into `DESIGN.md` and delete those files.
- `README.md` still shows the project at phase 1 and says "hub". It is left as you wrote it until you want it changed.
- Prune the merged branches on GitHub. (Yours: GitHub refused deletes from here.)
- Once agreed, move the decisions of `audire-and-nexus-paths-plan.md` into `DESIGN.md` and delete that file, like the other plans.
