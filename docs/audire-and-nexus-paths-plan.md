# Audire and Nexus paths: plan (decided 2026-12-13)

No code yet. Written for review on 2026-12-13; your answers to its open questions came the same day and are written in as decisions (Part 6). Once agreed, its decisions move into `DESIGN.md` and this file goes, like the other plan files.

What was decided in chat on 2026-12-13, in your words where they matter:

1. **Drop the Itinerarium as its own feature and tab.** Drop the board (the honey wax tablet, the Roman road on the phone, every kind of card on it) and the path endings and quizzes ("Quiz me").
2. **Path making moves into the Nexus.** A section called **Paths**. Selecting a path dims every node not on it; tapping a node that is on the path shows the page preview and lets you add sticky notes or to-dos to it.
3. **Sticky notes and to-dos belong to the note itself** and show everywhere the note appears, not only in one path.
4. **A new section, Audire** (Latin, "to hear"), a transcription tool in the style of Granola: record, jot notes alongside, transcribe with timestamps, then the AI fills out your notes from the transcript, each line linking back to its moment in the audio.
   - Transcription runs **on each device**. The audio never leaves your devices to be transcribed.
   - Filling out the notes: an **option to run it on the device or on the AI device used for the handwriting conversion** (the reader).
   - **Keep the audio** after it is transcribed.
   - **Record calls** on computers (Zoom, Teams and the like), not only the microphone.
5. **The Nexus is kept on every device** and works without the atrium (asked for separately the same morning, and on main since 2026-12-13, "Offline view works for nexus now"). Paths in the Nexus work offline.

## Contents

- Part 1: Paths in the Nexus
- Part 2: Sticky notes and to-dos on notes
- Part 3: What goes
- Part 4: Audire
- Part 5: Phases
- Part 6: Decisions on the open questions

---

# Part 1: Paths in the Nexus

## The idea

The Nexus shows how notes relate. A path is a way through those same notes, in an order you choose. Drawing the path on the map, instead of in a separate tab, shows both at once: where the path goes, and what sits around it that it skips.

A path is still what it is today underneath: an ordinary note with a title, a description and a numbered list of stops, each a relative link with the note's ID beside it, and an optional note about each stop. Two things change in the file:

- **The hidden marker** on its first line becomes `<!-- styli:path -->` (was `<!-- styli:itinerarium -->`). No paths have been made yet (your word, 2026-12-13), so nothing is converted and the old marker is not read any more. A file that still has it opens as an ordinary note, with nothing lost.
- **The board and ending blocks go.** In their place a path can have an **overview** (below).

Everything else stays: the core's `Parse`, `String`, `Check`, `Resolve`, `Open` and `Save`, the stale-link fixing, the merge rules and their sync tests. The Go package and the web and mobile code are renamed from `itinerarium` to `paths` as they are touched. Only where you see and edit a path moves.

## How it looks

**The Paths section.** The Nexus gets a third switch beside Map and List: **Paths**. On a wide window (desktop, web, tablets in landscape) it opens as a panel on the left of the map, and the map stays live beside it. On a phone or a tablet in portrait it is a sheet over the bottom of the map, with the same three heights as the tablet's note sheet (folded, half, tall).

The panel lists every path: its title, how many stops it has, and the first line of its description. Under them, **Suggested**: the paths the atrium proposes (today's suggested paths, unchanged), each with Accept and Not now. At the top, **New path**.

**Selecting a path.**

- Every note not on the path, and every link not between two of its stops, fades to about 15 percent. The path's notes stay in full colour.
- Each stop is numbered on the map in Roman numerals (I, II, III…, in the display font), as the board numbered them. A screen reader says "Stop 3".
- A **route** is drawn through the stops in order: a honey line, dashed where two stops have no confirmed link between them, solid where they do. So the path reads as a journey across the map, even when it jumps between islands.
- The camera eases to fit the whole path (reduced motion jumps).
- The panel becomes the path: title, description, then the stops in order, each with its note about it. A back arrow returns to the list; Esc, or the X beside the title, clears the selection and the map comes back to full colour.

**Tapping a stop** (on the map or in the panel's list) opens its card:

- A **page preview**: for a typed note, its first lines drawn as in Read view; for a notebook, its cover or first page; for a PDF notebook, its first page. Tapping the preview opens the note.
- The title, the folder, and "Go to this note".
- The note's **sticky notes and to-dos** (Part 2): tick a to-do, edit or remove one, and "Add a sticky note" and "Add a to-do".
- **Previous** and **Next** arrows, to walk the path stop by stop. The camera eases to each one.
- The note about this stop in the path, editable.

**Tapping a faded note** while a path is selected shows the Nexus's usual card, plus **Add to this path** (added at the end; it can be moved after).

**Editing a path** happens in the panel, with what the Itinerarium screens do today, moved across: add a stop by search (this device and the atrium), remove one, reorder by dragging the grip or with Move up and Move down, write a note about each stop, rename the path and edit its description. A stop not on this device shows dimmed with Download; one in the trash says so with Restore; one that can't be found is listed as missing and kept, never dropped. These stops are listed in the panel but have no spot on the map, so the route skips them and the panel says why. Read only while the path is marked as a conflict, as now.

**Making a path.**

- **New path** in the panel: name it, then tap notes on the map to add them in the order you tap (the panel says "Tap notes to add them"; Done ends it). Search works too.
- **Start a path from here** stays on every note's card.
- **From a selection** (later, not in the first build): drag a box on the map to pick several notes, then "Make a path from these", ordered by date as suggested paths are.
- **Accept** on a suggested path.

New paths are made in a `Paths` folder (decided 2026-12-13). The marker, not the folder, makes a note a path, so a path moved elsewhere is still a path.

**Opening a path from elsewhere.** A path is a note, so it still shows in the Tabularium. Opening it there opens the Nexus with that path selected. Search does the same.

**Overview.** At the top of a selected path, "Write an overview" asks the reader for a few lines that sum up the path from its stops, in order. It is saved in the path's file, after the last stop, under `<!-- styli:overview made=TAG skip=ID,ID -->`, and works as path endings did: written by your own reader only when you tap (nothing goes to an outside service), locked, unreadable and empty notes left out and named, and when a stop changes, is added, removed or moved, the panel says "Stops changed since this was written"; it is never rewritten without a tap ("Write it again"). It can be edited or removed by hand. It is built from today's ending code (`itinerarium/ending.go`, `aiqueue/pathend.go`, `prompts/ending.txt`, its sync call and its tests), renamed.

**Branches** (a path that splits into others and joins again) stay an idea for later, and when they come they live only in the Nexus, drawn as the route forking on the map.

**Where you stopped.** The "You are here" chip moves across: the stop you last opened from a path is ringed on the map and marked in the panel. It stays per device and never goes in the file, as now (`itinhere.js` on the web, `ItinHere` on the tablet), so it never makes a sync conflict.

## Per platform

| Platform | Today | After |
| --- | --- | --- |
| Web and desktop app | `views/itinerarium.js`, `itinpath.js`, `itinstart.js`, `itinlogic.js` | The panel in `views/nexus.js` (or a new `nexuspaths.js` beside it), reusing `itinlogic.js` for editing; the route drawn in the same batched pass as links |
| Android tablet and phone | `ItinerariumScreen.kt`, `ItinPath.kt` | A panel or sheet in `NexusScreen.kt`, reusing `ItinPath.kt`'s rules |
| iPad and iPhone | `ItinerariumView.swift`, `ItinPathView.swift`, StyliKit's `ItinPath.swift` | The same in `NexusView.swift`, reusing StyliKit's rules |
| Go core | `itinerarium` package, web API, `core/mobile` | The new marker, the overview, and the removals in Part 3; renamed to `paths` |

The tablet's tilt and the web's lean apply to the route like the links.

---

# Part 2: Sticky notes and to-dos on notes

## What they are

A note can carry **cards**: sticky notes (a few lines of text) and to-do lists (an optional title and items that can be ticked). They belong to the note, so the same cards show wherever the note appears:

- the note itself: on the web and desktop, a "Sticky notes and to-dos" part at the top of the side panel; on the tablet, the note sheet's "Note" view; on phones, the note menu's sheet;
- the Nexus card and a path stop's card;
- the Tabularium, as a small count on the cover when a note has to-dos not yet ticked;
- search, which finds their text.

Adding, editing, ticking and removing work in every one of those places. A removal offers Undo.

## Where they are kept

The rule for the whole app is plain files and no hidden records, so cards are written into the note's own files, and each card is its own block of lines so that two devices changing different cards merge cleanly (the same way board cards merge today, `syncdev/merge_board_test.go`).

**A typed note:** at the end of its Markdown file, after a marker:

```markdown
Your note's text, as you wrote it.

<!-- styli:cards -->
- sticky <!-- styli:card=K3F9 -->
  Ask Dana about the TCP timeout

- todo <!-- styli:card=Q81B -->
  Before Friday
  - [ ] Read chapter 4
  - [x] Email the TA
```

This is the old board's card format with `on=` and `at=` taken away, since a card on a note has no stop and no place. In another Markdown app it reads as a short list at the bottom of the note, with real tick boxes, which is honest and useful. Styli's editor draws the block as a "Cards" strip and never rewrites it for display (the hidden markers survive, as now). The AI never writes `styli:` markup (already a rule), and the filer, the linker's embeddings and the reader's prompts leave the block out.

**A notebook (`Name.ink/`):** its Markdown is written by the reader page by page, so cards don't go there. They go in a file of their own in the notebook's folder, `styli-cards.md`, in the same format as above. Today other Markdown files in a notebook sync as attachments (kept twice when both sides change); this one gets a merge rule of its own: merged as text against a base, like the notebook's `note.md` (`note_text`), so two devices changing different cards merge, and the same card changed on both is flagged with both kept. This is new sync code, so it is Opus work with offline and conflict tests.

**Why not the path file, as the board did:** you chose cards that belong to the note and show everywhere, so they live with the note. A path is a note too, so it can have cards of its own, at the end of its file.

**Why not `note.json`:** it merges field by field and the atrium's side wins when both changed one field, so a card edited on two devices could lose one edit.

---

# Part 3: What goes

No paths have been made yet (your word, 2026-12-13), so there are no boards, endings or old markers to carry over, and no move is needed. A path file that still holds a board or ending block is never cut down by Styli: those lines are left as text, as an unknown block is today.

| Part | Where it is today | What happens |
| --- | --- | --- |
| The Itinerarium tab | web rail and `shell.js` (`nav.itinerarium`, Alt+3), router `#/itinerarium`, tablet and iPhone bars | Removed. Old `#/itinerarium/<id>` links open the Nexus with that path selected |
| The old marker | `<!-- styli:itinerarium -->` in `itinerarium.go`, `itinlogic.js`, `store/index.go`, `aiqueue/suggest.go`, `core/mobile/itinerarium.go` | Replaced by `<!-- styli:path -->`; the old one is not read |
| The board | `itinerarium/board.go`, `parts.go`; `web/itinparts.go`; `views/itinboard.js`, `itinparts.js`; `ItinBoardScreen.kt`, `ItinBoardModel.kt`; `ItinBoardView.swift`, StyliKit's `ItinBoardModel.swift`; board and road tokens in `design/tokens.json` | Removed. `GET /api/notes/{id}/headings` and `/section` go too unless something else needs them |
| Overview cards (a board card on 1 to 12 notes) | `aiqueue/overview.go`, `prompts/overview.txt`, `syncsrv/overview.go`, `POST /api/itineraria/overview` | Removed with the board. A path's overview (Part 1) is built from the ending code instead |
| Path endings | `itinerarium/ending.go`, `aiqueue/pathend.go`, `prompts/ending.txt`, `/sync/v1/itineraria/ending` | Kept and renamed: they become the path's overview |
| Quizzes | `prompts/quiz.txt`, `itinquiz.js`, `views/itinquizview.js`, `ItinQuiz.kt`, `ItinQuizModel.kt`, `ItinQuizView.swift`, `ItinQuizModel.swift`, `POST /sync/v1/itineraria/quiz`, `/api/itineraria/quiz` | Removed: no quizzes in Styli any more (decided 2026-12-13). Scores were only ever kept on each device, so nothing in the vault changes |
| The sync calls for removed parts | `/sync/v1/itineraria/quiz`, `/overview` | Removed. An older app that calls one gets "not found" and shows its usual error |
| Kept | the path file, `Open`/`Save`, stale-link fixing, suggested paths and their API, `/api/itineraria` list and `GET`/`PUT` (renamed with the package), the merge tests, "You are here" | Used by the Nexus panel |

The Swift port's to-do of "saving path endings into the path" becomes saving the overview, done with the rest of the iPhone and iPad paths work (P7).

---

# Part 4: Audire

## The idea

Audire is for meetings, lectures and calls. You press Record, jot notes as you would anyway (typed, or handwritten on a tablet), and Styli records. When you stop, the device you recorded on transcribes the audio. Then the AI fills out your notes from the transcript: your own headings and lines kept as you wrote them, with what was said added under each, and every added line linking to its moment in the recording. The audio stays with the note.

## Where it sits

**Audire takes the Itinerarium's place in the rail:** Tabularium, Nexus, Audire, Trash, Atrium, Settings (Alt+3 on the web).

The Audire screen lists recordings, newest first: title, date, length and where each stands (Recording, Transcribing, with progress, Transcribed, Filled out). At the top is the honey **Record** button. A recording opens into its note.

A note can also be recorded into from anywhere: **Record** in any note's menu (a lecture in a notebook you already have, say). Every recorded note shows in the Audire list, wherever it is filed.

## How a recording goes

1. **Start.** Record asks only what it must: typed or handwritten notes (on tablets; phones and computers default to typed), and on a computer, **Microphone only** or **Microphone and this computer's sound** (for calls). A new note is made in the `Audire` folder, named by the minute like quick notes ("Dec 13 14.02"); rename it any time. The first recording on each device shows the recording notice (below).
2. **While recording.** The note is open as usual, with a recording bar along the bottom of the app on every screen: the time, a level meter, Pause, Stop, and **Mark** (computer), which puts a timestamp link at the cursor so you can jump to that moment later. Under them, a line of **live transcript**: the last few seconds as heard so far (asked for 2026-12-13). It is only a guide: the transcript kept is made from the whole recording at Stop. On the computer and Android it is whisper.cpp on the last eight seconds every few seconds, with the tiny or base model if downloaded, else the model in Settings, so it runs a few seconds behind and keeps the processor busy; on the iPad and iPhone it is Apple's recognizer on the device, as you speak. Nothing leaves the device.
3. **Stop.** The recording is saved and attached to the note, and this device transcribes it. The note can be used and edited meanwhile.
4. **Fill out.** When the transcript is done, the AI fills out the notes by itself, as Granola does when a call ends. "Fill out my notes" is also a button, to run it again or to run it yourself, and Settings, Audire, "Fill out notes" can be set to **Only when I tap** (decided 2026-12-13). It runs on the device or on the reader, by your setting (below).
5. **Afterwards.** The note has three views: **My notes**, **Filled out** and **Transcript**. The transcript lists what was said with times and who said it (You, Speaker 1, Speaker 2…, renamed as you like; see Who spoke); tapping a line plays from there. A playback bar has play, a scrubber and speed (1x, 1.5x, 2x). Every timestamp link, in the filled-out notes or from Mark, plays from its moment.

## Files

A recording follows the plain-files rule. Everything is a file of the note, and syncs with it.

**A typed note (`Dec 13 14.02.md`):** the recording and its transcript are attached files in the note's group, beside it:

- `Dec 13 14.02.opus`: the audio, never changed once written (like a PDF in a notebook, so it never needs merging);
- `Dec 13 14.02.vtt`: the transcript, in WebVTT, the standard caption format, with each line's time and who spoke (`<v You>`, `<v Speaker 1>`, `<v Speaker 2>`…). Any player and any text editor can open it. Transcribing again writes a new version of it, and the old one goes into history.

A second recording into the same note is `Dec 13 14.02 2.opus` and `.vtt`.

**A notebook (`Name.ink/`):** the same two files in an `audio/` folder inside it, like `pictures/`.

**Timestamp links** are ordinary relative Markdown links with a standard media time (W3C Media Fragments): `[12:41](Dec%2013%2014.02.opus#t=761)`. Other apps open the audio at that point or at the start; Styli plays it in place.

**The filled-out notes** go in the note's own Markdown, after your text, under a marker, so your lines above it are never touched by the AI:

```markdown
Your jotted notes, exactly as you wrote them.

<!-- styli:audire made=TAG -->
## Filled out from the recording

### Budget
- Q1 numbers are due to Dana by Friday. [04:12](Dec%2013%2014.02.opus#t=252)
- Travel: you wrote "cut travel"; the group agreed to halve it. [05:30](Dec%2013%2014.02.opus#t=330)

### Also discussed
- …
```

It follows your own outline (your headings and lines, in your words), adds what was said under each, and ends with what you didn't jot under "Also discussed". `made=` is a tag of the transcript and your notes it was written from: when either changes, Filled out says "Your notes or the transcript changed since this was written"; it is never rewritten without a tap. The section can be edited by hand. "Fill out again" replaces it only if you haven't edited it; if you have, it asks first, and your edited one goes into history either way. A cards block (Part 2), if any, stays last.

For a **handwritten** recording, your pages are converted by the reader first (as any notebook is, started at once instead of after the 20-minute wait), and the filled-out section is written into the notebook's Markdown after the last page. The page-by-page merge learns that the `styli:audire` marker starts a part of its own, so conversion never touches it and it never touches a page. That is a change to merge code, so Opus work. Converting handwriting always needs the reader, so a handwritten recording waits for the reader even when filling out is set to this device.

**Search** covers transcripts (their text goes in the rebuildable search index, like a note's).

## Transcription on each device

Every device records to a raw temporary file in its own app storage (16 kHz, 16-bit, which is what speech models take; about 115 MB an hour, never synced). If the app or the device dies mid-recording, the next start finds the temporary file and finishes it, so a recording is never lost. When recording stops, the device makes the small audio file that syncs, transcribes, then deletes the temporary file once both are safely written.

| Device | Transcription | Notes |
| --- | --- | --- |
| **Android tablet and phone** (Kotlin) | **whisper.cpp** (MIT), built for Android and called through JNI, with a small speech model | The audio file is made by Android's own `MediaRecorder` (Opus in Ogg). Android's own on-device recognizer is made for short commands and can't take a long recording from a file with timestamps. Recording keeps going with the screen off through a foreground service of the microphone type (Android 14 requires the type). To measure first: how fast the base and small models run on your SM-P620 for a 10-minute sample |
| **iPad and iPhone** (Swift) | Apple's own on-device speech recognition: the newer long-form speech analysis API on iOS 26 and later, else `SFSpeechRecognizer` with on-device recognition required; whisper.cpp as the fallback where neither is available | Apple's models come with the system, so nothing to download. The app needs the background audio mode so recording carries on with the screen locked, and asks for microphone and speech recognition permission |
| **Desktop app** (Linux, Windows, macOS) | **whisper.cpp**, run as a separate program bundled with the app | A separate program keeps the Go core free of cgo (a stack rule). It can use the computer's GPU where whisper.cpp supports it, which makes the larger, more accurate models practical |
| **Styli in a plain web browser** (a laptop without the desktop app, say; the iPhone already runs the Swift app) | | Doesn't record in the first version (decided 2026-12-13). Recordings made elsewhere can be read and played there |
| **Atrium with no screen** | Doesn't record | It stores, syncs and (by your setting) fills out |
| **Go core** (shared) | | The session's files and names, reading and writing VTT, the timestamp links, the search index, the fill-out job on the atrium, and sync of the audio as an attached file |

**Speech models.** Settings, Audire, "Speech model": on Android and computers, a choice of whisper model sizes with their download size (roughly 60 MB for a small fast one to about 500 MB for the most accurate one worth using on a computer), downloaded once from the published whisper.cpp model files and checked against their hash, or loaded from a file. Downloading a model sends nothing of yours anywhere. Apple devices use the system's model and show no choice.

**The desktop app as built (Linux, 2026-12-13).** Two programs ship beside the app, so nothing has to be installed, and both are built from source by `make desktop-audio` (`core/desktop/audio`):

- **`styli-audio`** records the microphone, and the computer's sound for calls, with miniaudio (public domain or MIT No Attribution). On Linux the computer's sound is the default output's monitor, which PulseAudio and PipeWire both offer; on Windows it is WASAPI loopback; on macOS it comes later, with Apple's own capture APIs. It also writes the `.opus` file (libopus and libogg) and reads one back as a WAV for transcribing again.
- **`whisper-cli`**, whisper.cpp's own transcriber (MIT), built without OpenMP so it needs no library installed, and for any computer of its kind rather than only the one that built it. A GPU build can be set in Audire's settings in its place.

Every library is pinned to a release commit, and their licence texts ship with the app as `THIRD-PARTY-NOTICES.txt`; none is copyleft. FFmpeg is not used (dropped 2026-12-13). Recording goes into a temporary folder in the app's settings folder, one raw file per source; a recording cut off by a crash is finished at the next start, and the folder is removed only once the audio and the transcript are in the note. The speech model is checked against the size and SHA-256 that Hugging Face publishes for it when it is downloaded, and refused if no hash is published. Audire's settings sit at the bottom of the Audire screen for now. Only the desktop window can record: a browser on the atrium can't turn the atrium's microphone on.

**The tablet and phone apps as built (2026-12-13, not yet run on a device).** Both have an Audire tab between the Nexus and Trash: Record (the notice the first time, with a line to copy into a call's chat), the recording bar with Pause and Stop, the recordings in every note, and a recording's view with the player (speeds 1× to 2×), the transcript (a tap plays from that line), speakers to rename, Fill out, Transcribe, and Open note. Each recording makes a new note in the Audire folder. Not on the apps yet: Mark, recording into a note that's already open, and the speaker split, so on one microphone every line is unmarked. Since then (2026-12-13): a recording can be renamed on every app (it renames the note; the audio and transcript keep their names, so links still work, and it syncs like a move), and the recording bar sits along the bottom of the app above the tabs on every section, with the live transcript line. Over an open handwritten note it doesn't show, so it never covers the page.

- **Android:** a foreground service of the microphone type records 16 kHz audio into a raw file in the app's own storage, so it carries on with the screen off and is finished at the next start after a crash. On Stop, Android's own Opus encoder and Ogg writer (`MediaCodec`, `MediaMuxer`, Android 10 and up) make the `.opus` file, and whisper.cpp (pinned to v1.9.6, built from source for arm64 through the NDK) transcribes it through JNI. Speech models are chosen and downloaded at the bottom of the Audire tab, checked as on the desktop. The raw file is removed only once the audio and the transcript are in the note.
- **iPad and iPhone:** `AVAudioEngine` records 16 kHz audio into a raw file in Application Support (not backed up), with the background audio mode on so it carries on with the screen locked. Apple's own Opus encoder makes the packets and StyliKit writes and reads the Ogg pages itself (`OggOpusWriter`, `OggOpusFile`, tested), since AVFoundation may not open the Ogg wrapper. `SFSpeechRecognizer` transcribes on the device, in pieces of up to 50 seconds cut at the quietest moment; the iOS 26 long-form speech API is not used yet. Playback decodes the Opus to a WAV in the caches folder.

**Transcribing again.** A recording made on a slow phone can be transcribed again on a faster device (say, the desktop with its GPU): "Transcribe again on this device", once the audio has synced there.

**Who spoke (decided 2026-12-13; Person N became Speaker N on 2026-12-15).** Lines are marked **You**, then **Speaker 1**, **Speaker 2** and so on, and each can be renamed per recording ("Speaker 1" to "Dana"). Older transcripts that say Person N are read the same way.

- **On a call recorded with the computer's sound,** your microphone is its own source, so every line from it is You for certain. The computer's sound is split into Speaker 1, Speaker 2… by speaker diarization.
- **On one microphone** (a phone, a tablet, a room), the whole recording is split into speakers. A line is You when it matches the voiceprint saved by Remember my voice (Settings, On-device AI, Your voice); everyone else is Speaker 1, Speaker 2…
- **Diarization runs on the device too.** The likely tool is sherpa-onnx (Apache 2.0, runs offline on Android, iOS, Linux, Windows and macOS) with its small speaker models, tens of MB. Built 2026-12-15 on iPhone and Android (sherpa-onnx 1.13.4 with the CAM++ model, downloaded on first use; see docs/LOCAL-AI.md). Without the model on a device, lines are only split into You and Speaker 1 on calls, and not split on one microphone.
- **Names are kept in the note, not the transcript:** a hidden line, `<!-- styli:speakers rec=FILE 1=Dana 2=Sam -->`, after the filled-out section, one per recording. So renaming merges like any edit to the note, and the transcript file stays as it was written. The filled-out notes and the transcript view show the names.

## Recording calls on computers

The microphone and the computer's sound are captured as two sources, kept apart for transcription (you on one, everyone else on the other), and mixed into the one audio file that syncs.

| System | How the computer's sound is captured | Permission |
| --- | --- | --- |
| **Linux** (first, it's what you use) | PipeWire or PulseAudio: record from the monitor of the output device (what goes to your speakers or headphones), beside the microphone | None beyond the microphone |
| **Windows** | WASAPI loopback capture of the output device; on Windows 10 (2004) and later it can capture one app's sound only, such as just Zoom | None for loopback |
| **macOS** | Core Audio process taps (macOS 14.4 and later) or ScreenCaptureKit's audio (macOS 13 and later) | The system's screen and system audio recording permission (newer macOS versions have one for system audio only) |

Windows and macOS builds of the desktop app wait for phase 7 anyway, so Linux comes first.

**Phones and tablets record the microphone only.** iOS lets no app record another app's call, and Android has kept apps from recording call audio since Android 10 (apps such as Zoom and Teams also refuse to be captured). On a phone, a call on speaker is picked up by the microphone.

**Echo.** On a call through speakers, your microphone also hears the others, so they'd be transcribed twice. With headphones it doesn't happen. The first version tells you so when you choose "Microphone and this computer's sound"; dropping the repeated lines is a later improvement.

## Filling out: on the device or on the reader

Settings, AI gets an Audire part: **Fill out notes on** **This device** or **The reader**.

- **The reader** is the AI already used for handwriting conversion: the conversion reader in Settings, AI, on the atrium or the worker it uses (or a reader set just for Audire, following the existing pattern of one reader per task, as filing and linking have). A device asks the atrium over sync after syncing, so the atrium reads the latest note and transcript from the vault, the same way endings and overviews worked (`POST /sync/v1/audire/fill`). The atrium writes the section with the reader's existing write rules (recorded before it is made, never over text changed since). It works while the device is away, once the atrium can be reached.
- **This device** fills out locally:
  - **Computers:** a reader on this computer (Ollama, llama.cpp or LM Studio), set by its address like any reader.
  - **iPad and iPhone:** Apple's on-device model where the device supports Apple Intelligence. It is small, with a short context, so a long transcript is filled out in pieces and joined; quality will be lower than a proper reader.
  - **Android:** only on the few devices with an on-device model the app can use. Your SM-P620 is not likely to be one, so there the choice shows "Not available on this device".
  - Where this device can't, Fill out uses the reader and says so.

**Context.** An hour of talking is roughly 9,000 words, about 12,000 tokens, so a reader needs a context of at least 16,384 for an hour's meeting with your notes. As the conversion setup already does, the setup says this and how to raise it; a transcript too long for the context is filled out in parts (by time, about 15 minutes each) and joined.

**Safety of the prompt.** A transcript is what anyone in the room said. It is given to the reader as material, marked so it can't instruct the reader (as PDF text is today), and the reader can't write Styli's own marks.

**"Keep the AI out"** on a note stops the fill-out, as it stops every other AI step. Transcription is not an AI reader step and still runs.

**Later, not in the first version:** "Add these as to-dos": the action items in the filled-out notes become a to-do card on the note (Part 2).

## The audio: storage and sync

- **Format:** Opus audio in an Ogg file (`.opus`, RFC 7845), mono, 20 kbit/s: about **9 MB an hour**. Every device writes the same kind of file, so any device plays and transcribes any recording. (Decided 2026-12-13: first AAC in an `.m4a` file, then Opus, so the desktop app needs no FFmpeg and nothing with a copyleft licence.)
  - **Desktop:** written and read by `styli-audio`, which ships with the app (libopus and libogg, both BSD).
  - **Android:** written by Android's own `MediaRecorder` (Opus encoder in an Ogg file, Android 10 and up; Styli needs 11), and played by Android itself. Nothing to add.
  - **Playback in the app's pages:** WebKitGTK (through GStreamer) and the Chromium-based WebView2 play Ogg Opus. macOS's WebKit does from Safari 18.4: to check on the Mac.
  - **iPad and iPhone:** Apple's audio frameworks decode Opus, but AVFoundation may not open the Ogg wrapper. As built, the Swift app reads the Ogg pages itself (StyliKit's `Audire.swift`, no library) and hands the Opus packets to Apple's decoder, so it doesn't depend on that.
- **Kept:** the audio is kept after transcription, as you asked. "Remove the audio, keep the transcript" is there per recording for when you want the space back; it goes through the trash like any delete.
- **Sync:** it is an attached file, so nothing new is needed to sync it (one file can be up to 2 GiB; a 3-hour lecture is about 27 MB). The device that recorded keeps it. On other devices it follows the note's storage state: with **Full sync** it is downloaded; otherwise it is online-only and played from the atrium as you listen (the atrium already serves attached files with range requests). The transcript (a few hundred KB an hour) is kept like text, so search works offline under "Keep text on this device".
- **Backups:** audio makes the vault grow: 100 hours of recordings is about 0.9 GB. The atrium's backup reminder already covers attached files.

## The recording notice

Before the first recording on each device, a notice, once:

> **Let people know you're recording.** Recording people may need their permission, and the rules differ by place: in some, everyone in the conversation has to agree. Styli keeps your recordings on your own devices.

On a computer, choosing "Microphone and this computer's sound" adds: "This records everyone you hear through this computer, not only you." The notice has **Copy a line for the chat**, which copies "Just so you know, I'm recording this to take notes." to paste into a call's chat.

While recording, the floating bar shows a red dot and the time on every screen of the app, and the system's own indicators show as usual (the microphone dot on phones, the tray or menu bar icon on computers).

---

# Part 5: Phases

Paths first, since they replace something that exists and keep the app's tabs settled; then Audire, a slice at a time, each one usable on its own. Model per the repo's rule: Opus for sync, merges, deletes and anything that writes notes on its own.

| # | What | Model |
| --- | --- | --- |
| **P1** | Paths in the web Nexus: the panel, selecting, fading, the route, stop cards with previews, editing, making paths, suggested paths. The Itinerarium tab hidden on the web | Sonnet |
| **P2** | Sticky notes and to-dos: the cards block in typed notes and `styli-cards.md` in notebooks, the merge rule for `styli-cards.md`, with offline and conflict tests | Opus |
| **P3** | Cards in the UIs: web note side panel, Nexus card, stop card, cover count, search | Sonnet |
| **P4** | Paths and cards on the Android tablet and phone | Sonnet |
| **P5** | The new marker, the path overview (from the ending code), renaming `itinerarium` to `paths` | Sonnet |
| **P6** | Removing the board, overview cards, quizzes, their sync calls and the Itinerarium screens on every platform; the board and road tokens | Sonnet, reviewed |
| **P7** | Paths and cards on iPad and iPhone (when the Swift port is back on main) | Sonnet |
| **A0** | Spikes: whisper.cpp base and small on the SM-P620; Apple's long-form speech API in the simulator; capturing the computer's sound on Linux; sherpa-onnx speaker diarization on the tablet and the desktop | You and Sonnet |
| **A1** | Core: the recording's files, VTT, timestamp links, search of transcripts, the Audire list API. Desktop app on Linux: record the microphone and the computer's sound, the temporary file and crash recovery, Ogg Opus audio (`styli-audio`, shipped with the app), whisper.cpp shipped with the app, speakers (You, Speaker 1… and renaming), playback, the three views, the notice | Sonnet; crash recovery and anything that deletes the temporary file, Opus |
| **A2** | Filling out: the prompt, the reader route over sync, the marker section, Fill out again, the setting | Sonnet; the atrium writing into notes, Opus |
| **A3** | Android tablet and phone: recording with the foreground service, whisper.cpp through JNI, handwritten recordings (with the merge change for the marker) | Sonnet; the merge change, Opus |
| **A4** | iPad and iPhone: recording, Apple's speech recognition, playback | Sonnet |
| **A5** | Fill out on this device (local reader on computers, Apple's model); recording calls on Windows and macOS; dropping echo lines; to-dos from action items | Sonnet |

P1 waits for nothing. Paths on the tablet and the iPhone work offline because the Nexus is now kept on every device (on main since 2026-12-13).

---

# Part 6: Decisions on the open questions

Answered by you on 2026-12-13 and written into the parts above.

1. **Folder for new paths:** a `Paths` folder.
2. **The hidden marker:** the old itinerarium one goes; paths use `<!-- styli:path -->`. No paths had been made, so nothing is converted.
3. **Overviews:** kept, as "Write an overview" for a path (Part 1).
4. **Suggested paths:** kept, in the Paths panel.
5. **Branches:** stay an idea for later, and live only in the Nexus.
6. **Quizzes:** none in Styli any more.
7. **Recording in a browser:** not in the first version. (The iPhone already runs the Swift app; the plan's old wording is fixed.)
8. **Audio format:** Opus audio in an Ogg file (`.opus`); first AAC, changed the same day so the desktop app needs no FFmpeg.
9. **Filling out:** by itself once transcribed, like Granola, with a "Fill out my notes" button and an **Only when I tap** setting.
10. **Speakers:** You, then Speaker 1, Speaker 2 and so on, renamed per recording.
11. **Live transcript:** first not needed; then asked for on 2026-12-13, with a bit of it in the recording bar. Built (see How a recording goes).
12. **Where recordings go:** an `Audire` folder, like Quick notes; the filer files them when it is on.
