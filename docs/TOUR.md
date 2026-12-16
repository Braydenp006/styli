# The first-run tour, redone: plan (2026-12-15, waiting for your OK)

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
- **What your AI does (2026-12-15):** a chart step after "Beyond one device": a carved tablet, I Handwriting (read into Markdown), II Sketches (turned into diagrams), III Links (found between your notes), IV Recordings (written up as notes), each row fading in with a small honey sketch drawing beside it. Mockup IV of the AI tour options. The card says the AI runs on the person's atrium, since on-device AI is not shipped yet.
