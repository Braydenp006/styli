# The first-run tour, redone: plan (2026-12-15, built on every platform)

The tour built on 2026-12-15 had the right steps but drew imitation cards over the real screens, pointed at those imitations, and showed the mesh as a diagram in no style of the app's. This redo keeps the steps and the wording, and changes how each step is shown.

## Decided (2026-12-15)

1. **Real screens with sample notes.** Each step shows the real screen (Tabularium, Nexus, Audire, Trash, Settings), filled with a sample library held in memory only. The vault is never opened, read or written by the tour.
2. **The mesh is a simple hand-drawn chart** of your phone, tablet and computer linked through the atrium, drawn in as if by pen. Mockup A chosen (https://claude.ai/artifact/NnPCugQCTnf4VQHrWZEW8j): the atrium as a small temple in the middle, phone, tablet and computer around it with a note each, handwriting labels, honey links.
3. **Pointing: spotlight and trail.** The screen dims except the element explained, which gets a honey ring; a honey trail runs from the caption card to the ring. The trail is a solid line drawn in like a pen stroke, as in mockup A (about 2.2 pt, slightly wobbly, round caps), not dotted.
4. **The iPhone first,** then the same on Android and the web.
5. **The Nexus step is a grand reveal.** It shows a made-up map about the size of a real, well-used vault (hundreds of notes in many topics), built constellation by constellation: each topic's stars gather and its links draw in, then the next. The nodes and links don't have to be real notes; the sample library on the other steps stays small (2026-12-15).
6. **All eight steps stay;** the sample content is as below.

## How it works

### One sample, every platform

The sample lives in the core, as one JSON file (`core/internal/tour/sample.json`), served by `mobile.TourSampleJSON()` and `GET /api/tour/sample`: about a dozen notes in three folders (Work, Reading, Ideas) with covers, two topics with links (so the Nexus has a map and a path), two Audire recordings with transcripts and speakers, and three items in the trash. Every platform shows the same sample, and changing it is one file. No real note is in it.

### Feeding the real screens

| Screen | Where its data comes from today | For the tour |
| --- | --- | --- |
| Tabularium, Trash | `LibraryModel.lib`, from the vault | A second `LibraryModel` made from the sample, with no vault attached (`LibraryModel.sample()`), passed in place of the real one while the tour runs |
| Nexus, Paths | `NexusView` reads the map from the core | `NexusView(sample:)`: given a map, it skips the read; the sample path is picked on the Paths step |
| Audire | `AudireView` lists recordings from the core | `AudireView(sample:)`: given a list, it skips the read |
| Settings, Sync | Real | Real: nothing to fill, the step points at "Pair a device" |

While the tour runs, the screens take no touches (only the tour's own buttons do), so nothing can be opened, moved or deleted, and no screen asks the core for anything.

### Pointing at real elements

Each element a step explains is marked in the screen's own code with `.tourTarget("tabularium.search")`; the mark does nothing outside the tour. The tour reads where the marked elements are and draws the dim layer with a hole, the ring and the trail to it. A step can point at a few things in turn (Next moves to the next one).

### The steps

| # | Screen | Points at |
| --- | --- | --- |
| I | Welcome (the real, empty Tabularium) | Nothing: a centered card, *Take a tour* or *Skip* |
| II | Tabularium (sample) | Search, then the type chips, then a notebook card, then a folder, then + |
| III | Nexus (the generated big map) | The map building itself topic by topic, then a note's star and its card |
| IV | Paths (sample) | The Paths button, then the route with its numbered stops, then the stop card |
| V | Audire (sample) | The record button, then a recording's transcript with its speakers |
| VI | Trash (sample) | An item, then "Restore", then "Delete everywhere" |
| VII | Beyond one device | The hand-drawn chart (pick from the mockups) |
| VIII | Link your first device | The real Settings, Sync, "Pair a device"; *Do it later* or *Pair my first device* |

Reduced motion: no drawing-in or travelling trail; the ring and the card simply appear.

## What goes

`TourOverlay.swift` (786 lines of imitation screens) is replaced. Once the iPhone is right, `TourOverlay.kt` and `tour.js` go the same way.

## Steps

| # | Step | Who |
| --- | --- | --- |
| 1 | The sample JSON, `mobile.TourSampleJSON`, `/api/tour/sample`, and a test that it parses into each platform's models | Me |
| 2 | iPhone: `LibraryModel.sample()`, `NexusView(sample:)`, `AudireView(sample:)`, the `.tourTarget` marks | Me (Swift compiles only in CI) |
| 3 | iPhone: the tour itself (steps, spotlight, trail, the star chart) | Me |
| 4 | You try it on the iPhone through TestFlight; fixes | You, then me |
| 5 | Android and the web, the same design | Workers with briefs, reviewed by me |

## Risks

- **Each iPhone round goes through CI and TestFlight,** so steps 2 and 3 take a few rounds. I'll check what I can in StyliKit's tests (the sample parses, the sample model has no vault) before each push.
- **Nexus reveal:** the big map is generated with a saved layout, so it opens settled and only the reveal animates; the Nexus renderer needs a way to show one topic at a time, appearing in turn.

## Final pass (2026-12-15)

- Between sections the person taps the next tab themselves (Next is hidden on those points; only that tab takes the tap). The phone's system tab bar can't be marked, so its buttons are found in the window's UIKit views.
- No flicker on Next: the spotlight keeps its last spot until the next part is measured, and the card no longer fades out and in.
- The sample map is spread out (`spread`, `loose` in core/internal/tour) with about three links a note, so the dots draw at their usual size.
- The Nexus reveal follows the old star charts: constellations in turn round the chart from the top, clockwise; in each the best-linked stars flare in first, then the rest drift in; lines are traced star to star; the constellation's name shows in Roman capitals (Marcellus), centred right above its own cluster's bounds, then fades. Related topics share nearby palette tones (Study & writing, Work & planning, Home & daily life, Outdoors & health, Science & arts).
- **Back button (all three):** from step I onward, Back returns to the previous point and skips trailing tab-tap prompts so the previous screen opens directly with no tab tap needed.
- **Polish (2026-12-15):** on iOS, the card and mesh chart use the key window's real `safeAreaInsets` so the Dynamic Island never overlaps them; replaying the tour resets scroll position and `openFolder` to the top of Tabularium, Audire, and Trash; tab-switch prompts highlight the tab icon itself with a bordered honey squircle (tracking the exact icon above each tab label on iOS); and stale spotlight targets clear on every step change so the final "Link your first device" step never points back to Settings.
- **What your AI does (2026-12-15):** a chart step after "Beyond one device": a carved tablet, I Handwriting (read into Markdown), II Sketches (turned into diagrams), III Links (found between your notes), IV Recordings (written up as notes), each row fading in with a small honey sketch drawing beside it. Mockup IV of the AI tour options. The card says the AI runs on the person's atrium or on their phone or tablet.

## The welcome, and something of your own (2026-12-29)

A first start now opens on the person's own notes before the sample, and the walk round explains more. The steps, on every platform:

| Step | What happens |
| --- | --- |
| Welcome | What Styli is, in one line. The apps ask which app you come from. "I already use Styli on another device" goes to pairing. |
| Start with something of yours | A name, what you know, what needs doing, what you want to find out. Each part written becomes a Markdown note in a folder of that name, kept in the vault. "Look around with sample notes instead" passes it by. First start only: a replay makes nothing. |
| The Tabularium | Their notes and folder, or the sample; then search, New note and Quick note. |
| The Nexus | Their notes as a small chart. Drawing a line through them keeps them as a path. Needs two notes. |
| As it grows, the map's views, Paths, Audire, Trash | The real screens with the sample, as before. |
| Keeping your devices in step | Four points, each under a picture of its own: one device is enough, and more stay in step through the atrium (the mesh chart); where the atrium runs and how to turn it on; how to pair a device, from the four magic words to the six symbols; at home, away over a VPN, and with no signal. |
| What your AI does, Styli on your other devices | The second says where the apps are: styli.ink, as plain words, not a link, until its downloads are up. |
| That's the whole of it | Opens their folder, and lists what is left to try. On a tablet it offers a page written by hand in that folder. |

- **The list of things to try** ticks a row when the thing itself is done (a folder made, notes brought in, a recording started, a device paired), not when it is opened. "Link another device" joined it.
- **One set of words for the notes:** `core/internal/tour/first.go` says what the four answers become; the web's server makes them (`POST /api/tour/first`), the apps make them with their own library (`Mobile.tourFirstNotes`), so they show at once. `POST /api/tour/join` and `JoinFirstNotes` keep the path.
- **Trying it on a device with notes:** Settings, For developers, **Try the welcome** runs a first start on a made-up library. It opens empty, the notes made live only in memory, the path is not saved, and no setting, tick or "tour done" mark changes. The iPhone and iPad app shows For developers in TestFlight and debug builds only, never in an App Store one.
- **The Nexus with nothing set up** shows the notes as they are, with a line on how to link them, in place of "Run the Nexus on your atrium".
- **Nothing comes up over the tour:** the import offer shows only to someone whose notes folder already has notes. On Android the folder for a copy of the notes is asked after the tour, and a new vault no longer starts with made-up notes.
- **CI pictures:** `-styliTour <step>` (iPhone, iPad) and `--es styliTour <step>` (Android) open the tour at one step.

## Mini tours and the syncing pictures (2026-12-30)

- **Every row of "Where to next?" opens a mini tour**: three or four short points on the real screen (the ink editor has seven or eight), with Skip, Back and Next. The last card offers the thing itself (New note, Make a folder, Today's note, Choose files), or Done. The desktop's list leaves out the ink editor. The steps are in `MiniTour.swift`, `MiniTour.kt` and `MINI` in `tour.js`.
- **The editors open on a practice note** that is in no library: a file in the app's temporary folder, an ink page in memory, and on the web a note the page answers for itself (`tour-practice`). It goes when the tour ends. The Markdown page says where its own parts are (`window.styliSpots` in `host.js`), so the spotlight can sit on them.
- **Trying them:** Settings, For developers, **Mini tours** lists every one, and the list at the end of Try the welcome opens them too. In a trial they run over the sample, end back at For developers, and tick nothing, record nothing, import nothing and pair nothing.
- **The syncing step's pictures** after the first are drawn once, in `core/internal/tour/charts.go`, and sent with the sample. Each app draws them with the pen it draws the mesh chart with.
- **Tapping through fast** closed the iPhone app on Dec 29: the read of the person's own map, started at the join step, finished after the sample map was up and took its place, and the sample path was then drawn on a map that didn't have those notes. A read that has been overtaken now changes nothing, and the sample path is only ever drawn on the sample map, on every platform. A second tap on a step already left does nothing.
- **A first start on iPhone and iPad** offers the tour only once the app is active. Put up while the app was still launching, its layer never drew again, and a new person stayed on the first card. A trial starts long after that, so it never showed there.
- **Android phones:** a screen that asks Settings for one page (the tour's Sync, Trash settings) now gets that page, not the list.
- **CI:** the Tours workflow taps through the welcome (fast, and in the ordinary way) and through every mini tour on an iPhone, an iPad, an Android phone and an Android tablet, and keeps a picture of each point (`apple/StyliToursUITests`, `android/tools/tours.py`).
