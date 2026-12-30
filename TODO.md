# To do

Written 2026-12-14 from the code on `main` (284e7ad, "Drag and drop for iPhone") and the docs in `docs/`. Two parts: what the iPhone app is missing, and everything else that is planned but not built. Tick or strike an item when it is done.

`docs/stilltodo.md` (2026-12-11, updated since) covers much of the second part. This file brings it up to date; the two can be merged into one once you decide which to keep.

---

# Part 1: What the iPhone app is missing

The iPhone and iPad share one Swift app (`apple/`), so everything here applies to both. "Android" means the tablet and phone app; "desktop" means the web UI and the Wails app. Each item was checked in the Swift code, most against a `shortcut:` or `TODO` comment that names it.

## Drawing and pages

- [ ] **Placing pictures, and the camera.** The canvas can draw a picture (`InkCanvasView.insertPicture`), but nothing calls it: the rail's image button is left out until there is a photo picker (`ToolRail.swift`).
- [ ] **The clip shelf.** Saving a selection as a clip and putting clips down again; "Save clip" is missing from the selection bar (`SelectionBar.swift`).
- [ ] **The eyedropper** in the colour pickers (`Popouts.swift`).
- [ ] **Crop handles** on a picture, and the crop buttons in the selection bar (`CanvasSelection.swift`, `SelectionBar.swift`).
- [ ] **The angle readout** while drawing a straight line (`CanvasDrawing.swift`).
- [ ] **Grid scrolling.** The setting is there, but the canvas only scrolls freely; Android keeps to one row or column at a time while a page is fitted (`CanvasGestures.swift`).
- [x] **Scrolling at the screen's edge** while dragging a selection: done 2026-12-29, as Android's `lassoScroll` (within 48 points of an edge the page scrolls that way, and the drag keeps up).
- [ ] **Moving a selection to another page** when it is dropped mostly over that page (`CanvasSelection.swift`).
- [x] **"Snap to PDF text"** for the highlighter: done 2026-12-29. PDFKit reads the words of the page behind the ink and the highlighter takes them in as highlights, as on Android (`CanvasPdfText.swift`), and the rail's chip is back. A turned PDF page (its /Rotate is not 0) keeps the free highlighter until the mapping for one is written.
- [ ] **Holding the pen's side button.** No Apple Pencil match; the Pencil Pro squeeze could stand in (`ToolRail.swift`).
- [ ] **The note header's other buttons:** full screen, add an image, Convert now and the page menu, plus the page bar under the page (`NoteScreen.swift`).
- [ ] **The page menu:** each page's look (fixed page or canvas, paper style, size, way up), applied to this page or every page, and "Use for new notes" (Android's `PageSettings.kt`).
- [ ] **Covers of your own:** "Cover..." on a note, the cover editor, and saved cover designs (Android's `CoverPages.kt`, "Save as a cover design").
- [ ] **Saving a page as a template** ("Save as template").

## Tabularium and notes

- [ ] **Covers and PDF export leave out pictures and PDFs.** Pictures placed on a page and the PDF behind it are not drawn, so a PDF note's cover does not show its first page (`PagePicture.swift`, `PdfOut.swift`).
- [ ] **Exporting several notes at once** as PDF from Select mode (Android has "Export as PDF" there).
- [ ] **Search by text.** The iPhone searches names only; Android also asks the atrium, so notes are found by their words, including notes not on the device.
- [x] **Notes on the atrium that are not on this device.** Done 2026-12-29: the Tabularium, a folder and a search list them as dashed rows to open or download, as Android does.
- [x] **"Add a Markdown file"**, bringing in an existing `.md` file: done 2026-12-16 through the plus button's "Import files", which takes any file on both apps.
- [ ] **Opening handwritten notes from the Nexus and Audire.** Only Markdown notes open from there so far (`Common.swift`, `LocalNote.canOpen`).

## The note sheet and the AI

Android's note sheet (`ConvertedSheet`) has no iPhone version yet, so all of these are missing:

- [ ] **Converted text** and **Convert now**.
- [ ] **Related notes** the atrium's AI found.
- [ ] **Saved versions** of a note (Android's `Versions.kt`; the desktop's history view).
- [ ] **The AI switches:** keep the AI out, and keep it in its folder (Android's `AiFlags.kt`).
- [ ] **Sticky notes and to-dos inside a note.** They show in the Nexus and on path stops, but not in the open note (`NoteCardsSection.swift`).

## Sync, storage and settings

- [ ] **Storage settings once paired:** changing what this device keeps and the room for opened notes after pairing (it can only be set while pairing), and the maid (Android's `StorageStateSettings.kt`).
- [ ] **Missing notes in Settings, Sync:** the list of notes whose files were removed outside the app. The iPhone only shows a single missing note when you open it (Android's `MissingNotes.kt`).
- [ ] **Settings in the vault.** The iPhone keeps them in its own preferences; Android keeps them in the vault (`SettingsView.swift`).
- [ ] **Finding the atrium again after its address changes.** Untested without Apple's multicast entitlement (`docs/APPLE.md`).
- [ ] **Telling cloud folders apart** when you choose another notes folder: a Files extension such as Google Drive looks like a local folder (`NotesFolder.swift`).
- [ ] **The design system's icons.** SF Symbols stand in for the Lucide line icons (`AppShell.swift`).

## Audire

- [ ] **Mark,** a link to this moment while recording (the desktop has it).
- [ ] **Recording into a note that's already open** (every recording makes a new note in the Audire folder).
- [ ] **Filling out on this device** with Apple's on-device model; the iPhone always uses the atrium's reader (plan phase A5).
- [ ] **Apple's newer long-form speech API** (iOS 26); the app uses `SFSpeechRecognizer` in 50-second pieces.

## Not tried for real

- [ ] **The app has never run on a real iPhone or iPad.** Most Swift files say "written on Linux, not compiled until it is built on a Mac"; the Mac CI builds them and opens the app in simulators, but nobody has used it on a device. Smaller guesses to check there: a straight-line pressure curve in place of Android's, a fixed 132 points per inch, and one fixed size ratio from the SM-P620.

---

# Part 2: Everything else planned and not done yet

## Features

1. **Android as the atrium.** Rewrite the plan for your answers first (a writing tablet can be the atrium, or we say plainly a PC or server is better; the web UI for other devices can wait). (`docs/ANDROID-ATRIUM.md`)
2. **Worker pull.** A paired device with a worker role takes AI reading jobs from the atrium. Waits for the Android atrium.
3. **Windows service install** for the atrium.
4. **Phone notifications** (optional). The Activity page's button is there but off.
5. **The desktop app on Windows and macOS:** builds, icons, open at sign-in, locking the window with the computer. Linux has all three. (`docs/DESKTOP-APP.md`)
6. **Confirming a replacement atrium from a desktop window.** The tablet can, and so can `styli join --confirm-atrium`. (`docs/ATRIUM-HANDOVER.md`)
7. **Windows names, the last parts:** a sync push doesn't check the name, and the tablet doesn't check a name as it is typed. (`docs/WINDOWS-NAMES.md`, steps 4 and 5)
8. **App backup opt-in on Android:** a Settings switch, with a warning.
9. **GoodNotes import.** It can't be implemented until we find a way to do it properly; `.goodnotes` files are refused for now.
   - **CollaNote import** (added 2026-12-14). CollaNote's own note files are not documented, and its help pages offer only PDF export, so a real importer needs sample files to work the format out from, as GoodNotes does. Until then, a note exported from CollaNote as a PDF comes in with "Add a PDF", with the writing flat on the page rather than as strokes.
   - **Obsidian vault import, with its links in the Nexus** (added 2026-12-14). Two parts. The import copies the vault's Markdown files and attachments into a folder and rewrites `[[wikilinks]]` (with aliases, headings and `![[embeds]]`) as relative Markdown links, since Styli keeps no wikilinks. The Nexus then needs links written in notes as a source of its own: today its lines come only from the AI linker's confirmed links (`aiqueue/linker.go`, `syncdev/nexus.go`), even though `DESIGN.md` says it is built from the notes' links. Needs a plan first, since it writes notes and changes what the Nexus shows on every device.
10. **Samsung Notes text boxes** are counted but not read; Notability text loses its fonts and colours.
11. **Reader fine-tuning:** a small local vision model trained on Styli's Markdown, Mermaid and `[?]` format. Never sent outside.
12. **Stroke-based text recognition,** read from the ink's points and timing.
13. **Linking fine-tuning** once your real notes are in your own atrium.
14. **Dragging notes in the tablet Nexus,** with their spots saved to the atrium. You chose to leave it for later.
15. **Optimisation pass** over every known limit (see Speed and known limits).
16. **A real chart palette** in `design/tokens.json`; charts use placeholder colours.
17. **Branches in a path,** drawn only in the Nexus.
18. **Making a path from a selection on the Nexus map** (later, not in the first build of paths).
19. **Backups:** Styli-made backups and restore of the vault, ink, attached files, history and `.ids/`, with a tested restore. The Atrium page's Backups card is there but off.
20. **Your own PDF view,** or keep the browser's (open question in `DESIGN.md`).
21. **First-run tours** on the Android and Swift apps, the desktop app and the atrium, with a way to skip them. Built once all the functionality is in.

## Audire, what's left

Recording, transcribing, playing, renaming speakers and filling out are built on the Linux desktop, Android and the iPhone. Still to do:

- **Who spoke (voiceprint tuning):** splitting a recording into speakers with CAM++ (`sherpa-onnx`) and "Remember my voice" are wired, but currently enrolling a voiceprint causes every speaker in a recording to match as `You`. Needs real multi-speaker testing and threshold tuning (e.g. `selfLikeness = 0.50` in `core/mobile/voiceprint.go` vs `DefaultSelfThreshold = 0.68` in `core/internal/audire/diarize.go`).
- **Mark during recording** on Android (attaching an in-progress recording to an open note is built on both iOS and Android).
- **Filling out on this device** on Android, where a device has a model the app can use.
- **Recording calls on Windows and macOS** (waits for those desktop builds).
- **Dropping the repeated lines** a speaker's echo makes on a call.
- **"Add these as to-dos":** action items become a to-do card on the note.
- **"Remove the audio, keep the transcript"** per recording.
- **A live transcript** beyond the guide line in the recording bar (your to-do for the future).

## For the future (`DESIGN.md`, List for the future)

- Device-to-device sync when the atrium can't be reached.
- iOS and macOS as the atrium.
- Encryption at rest on each device.
- Merging by CRDT, if three-way merge ever falls short.
- Lua scripts for your own rules and AI prompts.
- Branding, the final name and a simple favicon.
- More seamless pairing (a first pass is built).

## Ideas from your notes (`docs/notes.txt`)

- Handwriting to text as a tool, and handwriting search.
- Look into Heptabase.
- Canvases: pages and PDFs arranged on a board (to be renamed to fit the theme).
- Templates for handwritten and Markdown pages.
- Attached source references.
- Links that write links into the Markdown files.
- Objects (books, people, projects, sources) with their own properties and views.
- Lasso something you wrote and add it to the graph as its own note.
- Sharing notes so others can edit them.

## Fixes and polish

From your tablet notes:

- In landscape, the right side of the Tabularium doesn't scroll.
- The animated highlight button and the folder panel's first slide-out are choppy.
- Deleting a table row or column doesn't delete the selected one.
- Menus such as the table menu should be draggable with the pen.
- Tables should allow more than 20 rows and columns.
- The pen button is finicky, its settings could move into Penmanship, and pressing it sometimes brings up Android's own UI.

From your web UI notes (some may have changed since):

- ~~No All, Ink, Markdown and PDF chips.~~ Built 2026-12-29: the four chips, and the list says which kind each note is.
- Pins, recents and folder colours are kept on one device only.
- ~~No way to make an empty folder through the API.~~ Built 2026-12-29: `POST /api/folders`, New folder in the library's menu, and the folder list shows empty folders.
- Delete in Select mode asks once for each note.
- The note screen is a stopgap and isn't redesigned yet.

Other:

- ~~Remove the throwaway test code.~~ Removed 2026-12-29: `ChartDemo.kt`, `SampleLibrary.kt`, `ClipSamples.kt` and the Swift `clipSamples` copy are gone. CI's Android screenshots no longer start with made-up notes, so they show an empty Tabularium until they get a fixture of their own.
- A home-screen web app on the iPhone can't sign in yet.

## Checks and setup before real use

- **A full security review** of sync, pairing and sign-in.
- **The pairing PAKE** (`filippo.io/cpace`) is unaudited; revisit when CPace is an RFC or an audited Go version exists.
- **Android signing and Play:** make the upload key, add the GitHub secrets, then the Play Console steps (`docs/ANDROID-PLAY.md`). Your Google developer account is verified (2026-12-14), so nothing waits on Google. Yours.
- **`govulncheck`** in `core/`. Yours.

## Hand checks

The full list is `docs/HANDS-ON-TESTS.md`. The main ones:

- The iPhone and iPad app on real devices (see Part 1), and the Android phone layout on a real phone.
- A real atrium move between two machines (handover and recovery).
- Pairing with the three steps, and the storage choice sticking.
- The desktop app on Linux for a while, including what Wails sends as `Origin` and `Sec-Fetch-Site`.
- Palm rejection with the real pen, and the rest built 2026-12-11 on the tablet.
- Audire on every app: recording, transcribing and filling out.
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
- The iPhone draws every page stroke by stroke, where Android draws small pages from a cached picture (`CanvasDrawing.swift`), and keeps pictures with no size cap (`InkCanvasView.swift`).

## Docs and housekeeping

- Move the decisions of `DESKTOP-APP.md`, `WINDOWS-NAMES.md`, `ATRIUM-HANDOVER.md`, `ANDROID-ATRIUM.md` and `audire-and-nexus-paths-plan.md` into `DESIGN.md` once their last steps are done, and delete those files.
- `README.md` still shows the project at phase 1 and says "hub". Left as you wrote it until you want it changed.
- Merge `docs/stilltodo.md` and this file into one.
- Prune the merged branches on GitHub (swift-port, iphone-layout, tabularium-menu, nexus-paths and the rest). Yours: GitHub refused deletes from here.
