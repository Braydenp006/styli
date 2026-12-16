# Note app survey: features worth borrowing (2026-12-16, for your review)

Phase 8 asked for a look at what other note apps offer. This file lists what fits Styli, best first, and what to leave out. **Picked 2026-12-16 and moved into `DESIGN.md` (phase 8):** 1, 2, 3, 4 (with the button in the plus menu and on holding the quick note, and a setting to turn it off), 5 and 12. Idea 6 went to the List for the future. The rest are still open: nothing is built until you pick it.

Apps looked at: GoodNotes, Notability, OneNote, Samsung Notes, Nebo (handwriting); Obsidian, Logseq, Notion, Evernote, Apple Notes, Heptabase (typed notes and knowledge). They were checked against what Styli already has: AI conversion to Markdown and Mermaid, the Nexus and paths, Audire, backlinks in note details, sticky notes and to-dos, related notes (embeddings), quick notes the AI files, imports from every app above, shapes, connectors, charts, tables, laser, ruler, lasso, clips, PDF notebooks and editable PDF ink.

Each idea gives who has it, why it fits Styli, a rough size (S: a day or two, M: about a week, L: more) and anything risky.

## Tier 1: fits Styli well, and you have asked for some already

1. **Search that finds the spot in the handwriting.** GoodNotes, Notability, OneNote and Samsung Notes all highlight a searched word right on the handwritten page. Styli already finds words in a handwritten note through its converted Markdown, but opens the note at the top. *Fits:* your notes.txt asks for handwriting search. *How:* the reader already knows which page each part came from (the page comments). Step one jumps to the page (S). Step two highlights the words on the page, which needs word positions on the page; the stroke-based reading in phase 11 would give them (L). *Risk:* none to data.

2. **Search by meaning.** Evernote v11 (Semantic Search), Notion AI and OneNote Copilot let you search for what you mean, not only the exact words. *Fits:* Styli already makes an embedding for every note to find related notes, all on your own hardware, so it costs little more than a second search box mode ("Matching words" / "Matching meaning"). Size M. *Risk:* none; with no embedding reader set, the choice is hidden.

3. **Templates for typed and handwritten notes.** Obsidian, Notion, GoodNotes, OneNote and Logseq all have them. Styli has paper styles and cover designs, but no note template. *Fits:* your notes.txt asks for templates "both for handwritten and markdown pages". *How:* a `Templates/` folder in the vault, ordinary notes and notebooks; "New from template" copies one (and fills `{{date}}` and `{{title}}` in Markdown). So they sync, import and back up like any note. Size M.

4. **Daily notes.** Obsidian (Daily notes), Logseq (Journals), Notion and Apple Notes (Quick Note) open today's note in one tap. *Fits:* goes with quick notes and templates: one button "Today" opens or makes `Daily/2026-12-16.md` (or a handwritten page) from the daily template. The AI's filing leaves daily notes where they are. Size S once templates exist.

5. **A board: cards and pages laid out freely.** Heptabase (whiteboards of cards, one card on many boards), Obsidian Canvas, GoodNotes' new Whiteboards. *Fits:* your notes.txt asks for "canvases… to arrange pages and pdfs… on a bulletin board", and the lasso idea (write something, lasso it, make it its own note on the board and in the Nexus). Obsidian's board file format, **JSON Canvas**, is open and plain text, so a board stays readable by other tools, the way Styli's notes stay plain Markdown. The name would follow the Latin theme. Size L (a new screen on four platforms). *Risk:* a board file merges like any note; two devices moving cards at once is the case to test.

6. **Audio tied to the ink.** Notability's best known feature (also Samsung Notes and OneNote): record while you write, then tap any stroke to hear what was said at that moment. *Fits:* Audire already records, transcribes on the device and links times into the audio, and every stroke already carries its time. Joining the two in a notebook is mostly a screen: a record button in the notebook's header, and a tap on a stroke plays from its time. Size M to L. *Risk:* the audio files are large; they would follow Audire's storage rules.

## Tier 2: good, but less pressing

7. **Replay the handwriting.** OneNote (Ink replay) and Notability play a page back stroke by stroke. Styli's ink log already holds every stroke in order with times, so this is a playback control on the page. Size S to M. Good for revision and for teaching, and it pairs with 6.

8. **Study cards from your notes.** Notability (Learn quizzes), GoodNotes (Study sets), Logseq (cards with spaced review). *How:* the reader writes question and answer pairs from a note into a plain Markdown file beside it, and a small review screen shows what is due. Plain files, so it syncs and imports like the rest. Size M. Only if you study from your notes; otherwise skip.

9. **Views over notes by their properties.** Obsidian Bases, Notion databases, Logseq queries: a table or board of every note that has, say, `status: reading`, from each note's frontmatter. *Fits:* your notes.txt idea of "objects (books, people, projects, sources) with their own properties and views". *How:* a view is a small file (which folder or tag, which columns, which sort), filled from the search index; the notes themselves stay ordinary Markdown with frontmatter. Size L. Worth doing after templates, since templates are how notes get the same properties.

10. **Sources on a note.** Notion, Heptabase and Zotero-style apps keep where an idea came from (a book, a page of a PDF, a web address) and link back to it. Your notes.txt asks for "attached source references". *How:* a `sources:` list in the frontmatter, shown and edited in note details, with a link to the exact page of a PDF notebook. Size S to M. Fits with 9.

11. **Neater handwriting.** GoodNotes Restyle (2026) and Samsung Notes turn messy writing into a cleaner style while keeping it handwriting. Possible later with phase 11's stroke work; it would be a new copy of the page, never a change to your ink. Size L. Park it with phase 11.

12. **Sum up a note or a folder.** Every app above added this in 2025 and 2026 (Evernote AI Assistant, OneNote Copilot, Notion AI, Samsung Note Assist). Styli's reader already writes Markdown from notes, so "Sum up" on a note, a folder or a path is a short prompt and a new note with the summary, on your own reader. Size S to M.

## Tier 3: ideas you raised before, to decide on

13. **Sharing a note with someone outside your devices.** Every cloud app has it (Notion, GoodNotes, Notability, Evernote, OneNote). Your notes.txt says "a way to share notes and have them be editable". It runs against "your own trusted devices, no third-party cloud": a read-only page from your atrium through the web UI, behind a secret link and an expiry, is the version that fits, but it exposes the atrium to whoever has the link. Needs its own security plan (Opus) before anything else. Size L.

14. **Clip a web page into a note.** Evernote, Notion and Obsidian (Web Clipper) save a web page as Markdown. A browser extension that sends the page to your atrium over the web UI's sign-in. Size M, plus one extension per browser. Only if you save web pages often.

## Not worth borrowing (and why)

- **Real-time co-editing with other people** (GoodNotes, Notability for Business, Notion): needs a shared server and accounts, against the design.
- **AI agents that change your notes by themselves** (Notion Custom Agents, OneNote Copilot editing): Styli's AI only proposes, and every move has Undo. Keep it that way.
- **A store of stickers and paper packs** (GoodNotes, Notability): paid content, not a fit for a self-hosted app. Paper styles and saved clips cover it.
- **YouTube or web video import** (Notability): sends links to an outside service for the transcript.
- **A database instead of files** (Logseq DB, Notion): Logseq is now building a Markdown mirror back, which shows why plain files were the right call.
- **Outliner-style blocks with block references** (Logseq, Roam): a different way of writing, and block IDs would have to live inside your Markdown files. Relative links and headings cover most of it.
- **Maths that solves itself while you write** (Apple Math Notes, OneNote): Styli has formulas in tables and charts already; a full handwriting maths solver is a large project for a narrow use.

## Suggested order if you pick them

Templates (3) → daily notes (4) → jump to the page from search (1, step one) → search by meaning (2) → sources (10) → board (5) → audio tied to ink (6) with replay (7). The rest only if you want them.

## Sources

- GoodNotes: [What's new, July to September 2026](https://www.goodnotes.com/blog/whats-new-in-goodnotes-july-september-2026), [The new Goodnotes: whiteboards, text documents, AI](https://www.goodnotes.com/blog/the-new-goodnotes)
- Notability: [App update history](https://intercom.help/notability/en-us/articles/16300220-app-update-history), [Notability for Business](https://www.streetinsider.com/PRNewswire/Notability+for+Business+Brings+Handwriting-First+Productivity+to+Teams/26208410.html)
- OneNote: [Do more in the refreshed OneNote](https://techcommunity.microsoft.com/blog/microsoft365insiderblog/do-more-in-the-refreshed-onenote/4580408), [7 new features in OneNote for 2026](https://www.hubsite365.com/en-ww/crm-pages/7-new-features-in-microsoft-onenote-for-2026.htm)
- Obsidian: [v1.9.0, Bases](https://obsidian.md/changelog/2025-05-21-desktop-v1.9.0), [v1.12.4](https://obsidian.md/changelog/2026-02-27-desktop-v1.12.4/)
- Logseq: [What's new with Logseq DB, May 2026](https://discuss.logseq.com/t/whats-new-with-logseq-db-may-16th-2026/35020)
- Notion: [Releases 3.2](https://www.notion.com/releases/2026-01-20), [Releases 3.8](https://www.notion.com/id/releases/2026-10-13)
- Evernote: [v11 launch](https://www.techradar.com/pro/evernote-unveils-its-biggest-update-yet-and-unsurprisingly-theres-ai-involved), [115 improvements since v11](https://evernote.com/blog/115-improvements-since-v11)
- Apple Notes: [Everything new in iOS 26](https://9to5mac.com/2025/10/16/heres-everything-new-for-apple-notes-in-ios-26/), [MacRumors guide](https://www.macrumors.com/guide/ios-26-notes-app-reminders-app/)
- Heptabase: [Changelog](https://wiki.heptabase.com/changelog), [Roadmap](https://wiki.heptabase.com/roadmap)
- Samsung Notes and Nebo: no 2026 notes found; their long-standing features (synced audio, handwriting straightening, live conversion) are from general knowledge.
