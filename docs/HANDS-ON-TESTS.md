# Hands-on tests still to do

Things that are built but only unit-tested or never tried on a real device. Tick each when you have tried it, with the date and anything you found. Use the test atrium (`~/styli-test-atrium`) and copies of notebooks, not notes you can't lose. Started 2026-12-01.

## Sync (tablet and atrium)

- [ ] Two tablets on one atrium: draw on the same page of one notebook on both while offline, then sync both.
- [ ] A PDF changed on both sides.
- [ ] A cover changed on both sides.
- [ ] A big notebook (many pages, many strokes): first sync, then a change.
- [ ] Delete a notebook for good on the tablet ("everywhere"), then check the atrium and the other devices.
- [ ] Settle a real conflict with the pen: draw the same page on both sides, then press each choice (keep the atrium's, keep the device's, keep both, merge) on separate copies.
- [ ] The new conflict screen in light mode, and with a delete-versus-edit conflict (the delete confirm dialog, "Keep the page").
- [ ] A conflict on a cover, and on a picture or a PDF ("Mark as settled").
- [ ] "Put it back" and "Forget" on a missing note.
- [ ] The copy kept on a conflict (`Vault.saveCopy`).

## Notebook and page settings

- [ ] A saved cover design used on another note.
- [ ] Rename a notebook.
- [ ] "Apply to all pages" with a colour.
- [ ] Cornell, music and to-do pages.
- [ ] A dark custom page colour.
- [ ] "Use for new notes".
- [ ] Covers on PDF notes.
- [ ] Charts and shapes on a dark page.

## Drawing and tools

- [ ] The eyedropper (every colour picker, plus pen and highlighter colour).
- [ ] The pen's side button.
- [ ] The camera (insert a picture).
- [ ] Edge auto-scroll while moving a lasso selection.
- [ ] Real strokes in the conflict cards (my test used fake ones, so they showed as dots).

## PDFs and export

- [ ] Group export (several notes at once).
- [ ] A second PDF into a note that already has one.
- [ ] A PDF with a password (refused: check the message is clear).
- [ ] Zoom a PDF page past 2048 px (known to be soft).
- [ ] "All pages" size on a PDF page (known to stretch it).

## Web UI

- [ ] Notebooks in the web list and folders after a restart (fixed 2026-12-01: check every notebook, not just 387A3).
- [ ] A PDF notebook, the charts notebook and a conflict, in the browser on the real atrium.
- [ ] Phone: home-screen shortcut with "Open as Web App" off (a home-screen web app can't sign in yet).
- [ ] The Nexus with real links (needs the embedding model): islands, AI topic names, the preview card and "Go to this note".
- [ ] The Nexus after adding notes on the real atrium: the map opens settled, new notes fade in beside their links, colours stay.
- [ ] The Nexus in dark mode, and on a phone (the card as a bottom sheet).

## Built 2026-12-11, not tried by hand yet

- [ ] Atrium move between two real machines: handover to a new atrium, and recovery from the devices' copies when the old one is gone.
- [ ] Pairing the tablet with the three steps (find the atrium, storage choice and room for opened notes, then the words and emoji); check the storage choice sticks after the first sync.
- [ ] The desktop app's setup wizard on a fresh computer, as a device and as "Become the atrium".
- [ ] Background sync with the window closed, and open at sign-in on Linux.
- [ ] Palm rejection with the real pen: resting a palm while writing, and the numbers it uses.
- [ ] Quick notes on the tablet and the web, and the filer moving them.
- [ ] Document view on the tablet: tables, images and maths.
- [ ] Charts fine tuning and maps on the tablet.
- [ ] Mermaid diagrams in the tablet's Read view.
- [ ] Notability and Samsung Notes import with real files (and a zip of them), at first start and from Settings.
- [ ] GoodNotes import with a real notebook: moved strokes, shapes, connectors and pictures where GoodNotes shows them.
- [ ] Evernote (.enex) and Notion (its Markdown & CSV zip) through Import notes on the tablet, the iPhone and the web: links between notes, pictures, checklists, code blocks, and a Notion database as a table.
- [ ] Folder import of a folder with folders inside (GoodNotes files and an Evernote export in subfolders): offered as one folder, and the layout kept.
- [ ] Add a PDF with handwriting (one with ink annotations, one exported from Xournal++ or a tablet app): the question shows, "Make it editable" gives strokes where the ink was and the printed ink is gone, "Keep it as it is" adds it as before.
- [ ] A PDF of handwriting saved by a fountain-pen app (GoodNotes, Notability, Apple Notes): the ink becomes strokes, printed text stays.
- [ ] The plus button's "Import files" on the tablet, a phone and the iPhone: pick a PDF, a .md, a .goodnotes and an Evernote export together inside a folder; each lands in that folder, read the right way. From the top of the Tabularium, the notes from other apps go to Imported.
- [ ] A turned PDF page with handwriting (scanned sideways): the strokes sit on the ink after "Make it editable". And a PDF added with an atrium preset still asks about its handwriting and keeps the preset.
- [ ] The Apple Notes guide (`docs/APPLE-NOTES.md`) on an iPhone with iOS 26: Export as Markdown, zip, Import notes.
- [ ] "Make handwriting editable" from a PDF notebook's menu, then undo on a page (the printed handwriting comes back) and redo; and the offer on first opening a PDF notebook that came by sync, shown once only.
- [ ] PDF export of chosen pages, and adding a page now takes two taps.
- [ ] Paths in the Nexus on the tablet and the iPhone: make a path by tapping notes, reorder stops, "Write an overview", a stop's card with Previous and Next, and sticky notes and to-dos on a note showing on the web too.
- [ ] Pinch to zoom on the tablet Nexus.
- [ ] Windows names on a Windows machine (a VM is enough).

## iPad, iPhone and Android phone apps (built 2026-12-11)

The Swift app builds on GitHub's Mac and opens on iPad and iPhone simulators, and the Android phone layout builds and passes its tests in CI. None of it has been on a real device yet; there is no Android phone to try it on for now.

- [ ] The Swift app on a real iPad with the pen: pairing, writing, the Tabularium, and the Nexus with its paths (needs an Apple ID to install; see `APPLE.md`).
- [ ] The Swift app on a real iPhone: the bottom bar, the Tabularium and opening a note.
- [ ] The Swift app's newer tools on an iPad: the laser, the ruler (drawing along it and its marks), the paint bucket, connectors and their bend points, the selection bar, the chart and table data windows, exporting chosen pages as a PDF, and moving the atrium.
- [ ] The Android phone layout on a real phone (or an emulator under 600 dp wide): the bottom tool bar, pop-outs above it, the smaller covers, Settings in one column, and turning the phone sideways.
- [ ] The Android tablet still looks as before after the phone layout (a split-screen window under 600 dp gets the phone layout).

## Atrium lock (desktop app on the atrium, built 2026-12-11)

- [ ] Set a password (Settings, Browsers), then Lock now: the lock screen covers the window, a wrong password says so, the right one brings back the note as it was.
- [ ] Type in a note and lock mid-sentence: after unlocking, the last words are saved.
- [ ] "Lock when this computer locks" on, then lock the computer (GNOME and KDE if you can; logind and the screensaver are both watched).
- [ ] Quit while locked and open Styli again: it opens locked.
- [ ] "Let my other devices lock it" on, then Settings, Atrium lock, "Lock the atrium's window" from the device's desktop app.
- [ ] Double-click the app on each system with no folder chosen yet: it asks where the notes live, opens on the folder, and the next double click opens straight into it.
- [ ] Forgotten password: `styli-desktop --vault DIR --clear-password` opens unlocked with every switch off.
- [ ] The iPhone's browser still works while the window is locked.

## Android brought level with iPhone and iPad (built 2026-12-23)

- [ ] Draw with the pen right up to and under the converted text sheet and the page bar, which now lie over the page: no lag, no line where they meet.
- [ ] Rename an open ink note and an open Markdown note by tapping the name, straight after writing in it: the last words are there under the new name.
- [ ] Swipe back out of a note and out of a folder, on a phone and with a three-button bar.
- [ ] Share a note from the message picker into Messages, WhatsApp and Gmail.
- [ ] The watch: record, pause, discard, and a recording made while the phone is away.
- [ ] A foldable: open and close it with a note open.

## Performance

- [ ] Overview of a heavy page: worst frames were about 55 to 60 ms (`adb shell dumpsys gfxinfo app.styli.ink`). Measure before changing anything.
