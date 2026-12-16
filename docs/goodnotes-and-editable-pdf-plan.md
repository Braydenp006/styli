# GoodNotes import and editable PDFs: plan (written 2026-12-14)

Written for review 2026-12-14 and agreed the same day (see Part 4 for the decisions). G1, the GoodNotes reader, is built. Once agreed, its decisions move into `DESIGN.md` (Importing whole folders from other apps, and PDFs) and this file stays as the record of how we got there.

What was asked on 2026-12-14:

1. **Read GoodNotes notebooks directly**, since GoodNotes is popular. A sample `.goodnotes` file (a throwaway page saying "Hello Test") showed the ink is stored as real strokes, not pictures.
2. **Make any PDF editable**: handwriting in a PDF from an app Styli doesn't read becomes strokes you can move, recolour and erase. Offered as a choice on PDF import, and as a "Make handwriting editable" button on a PDF notebook.

## Contents

- Part 1: The GoodNotes reader
- Part 2: Making a PDF's handwriting editable
- Part 3: Phases
- Part 4: Open questions

---

# Part 1: The GoodNotes reader

## What the sample shows

A `.goodnotes` file is a zip:

| Member | What it holds |
| --- | --- |
| `index.notes.pb` | the pages, in order (Protocol Buffers) |
| `notes/<page id>` | one page: a run of length-prefixed Protocol Buffers records, one per object (stroke, shape, text, picture), each with a "deleted" flag |
| `attachments/<id>` | the paper and any PDF the notebook was made from, as PDFs (the sample's grid paper is a 455 × 588 pt PDF), and pictures |
| `index.attachments.pb`, `index.events.pb`, `search/…`, `thumbnail.jpg`, `schema.pb` | the attachment list, an edit log, handwriting search, the cover picture, the format version |

A stroke's points are packed with Apple's LZ4 framing (`bv41` … `bv4$`) into a small typed container (`tpl\0` plus a type signature such as `vuA(v)A(u…)`), holding floats: x, y and a width per point (the sample's 14 strokes decode to points such as (706.6, 507.0), (703.8, 511.2)…). Community notes ([goodparse](https://github.com/franzthiemann/goodparse), [InkLift](https://github.com/yellowHatpro/InkLift), [parser-for-goodnotes](https://github.com/Kaih1825/parser-for-goodnotes)) describe five stroke kinds (pressure pen, plain pen, marker, highlighter, pencil with tilt), shapes, text boxes (rich text, older ones as RTF) and pictures.

## How it would work

- **A new reader in `core/internal/importer/goodnotes.go`**, like the Notability and Samsung ones: it returns a `Notebook` (pages, strokes, pictures, text, and the paper PDFs as `PDFs` with each page's `PDFPage`), so writing it, the folder import and every app's Import notes take `.goodnotes` files with no other change. The refusal (`ErrGoodNotes`) goes.
- **Our own code**, written from the format as observed in samples. goodparse is GPL, so its code is not copied; what the format is (field numbers, framing) is fair to use. The LZ4 block decoder is about 40 lines, or the `pierrec/lz4` package if you prefer a library (pure Go, BSD).
- **Strokes** map onto Styli's: pen and pressure pen to the pen with widths per point, marker to the pen, highlighter to the highlighter (see-through), pencil to the pen in its colour (the grain is not carried). Shapes come in as strokes along their outline (or as Styli shapes when the kind is plain: line, rectangle, ellipse). Text boxes come in as text boxes with their words (fonts and sizes where Styli has them). Pictures come in as pictures. Deleted objects are left out.
- **Refuse rather than guess.** If a file's schema version, a container signature or a record is not one the reader knows, the whole notebook is refused with "This GoodNotes notebook was made by a version Styli can't read yet. In GoodNotes, export it as PDF and bring that in." Never half a notebook without saying so.
- **Samples, never real notes.** Sample notebooks go in `samples/` (ignored by git) and small made-up ones in `core/internal/importer/testdata/` for the tests. A GoodNotes update can change the format; a test per sample catches that the day it is tried.

---

# Part 2: Making a PDF's handwriting editable

## What a PDF can hold

| How the handwriting is stored | Can it become strokes? |
| --- | --- |
| Ink annotations (Acrobat, PDF Expert, Preview, many tablet apps) | Yes: each is a list of points with a colour and width |
| Stroked paths in the page (a line with a width) | Yes: each path becomes a stroke |
| Filled outlines (handwriting drawn as filled shapes) | Yes, with loss: a centerline step finds the stroke down the middle; the width becomes an average |
| A scan or photo | Only roughly; not in this plan (see Part 4) |

## Telling handwriting from the page

The hard part is leaving the printed page alone. A new package, `core/internal/pdfink`, reads each page's drawing commands (with the transforms, colours and line widths in force) and sorts them:

- **Ink:** ink annotations; stroked paths that look drawn by hand (many short curved segments, a thin even width, not a straight rule or a box edge); later, filled outlines that are long and thin.
- **Page:** text, pictures, form fields, large fills, straight rules, boxes and anything inside a pattern or a clipped figure.

When in doubt, a path stays on the page: a missed stroke is still visible, while a wrongly lifted table line would look broken. The result for each page says how many strokes were found and how many paths were left, so the person sees what happened.

## Not drawing the ink twice

Once the strokes are editable, the same ink is still printed on the PDF under them. So `pdfink` also writes **a cleaned copy of the PDF** with exactly the lifted paths and annotations taken out (rewriting each page's drawing commands; pdfcpu, already in the core, reads and writes the file).

- **The original PDF is never changed.** The cleaned copy is a new file in the notebook (`source-2.pdf`, …), and each converted page is pointed at it with a `PageSet` event (its `pdf_source` field), so the change is ordinary ink-log events: no new format, and undo points the page back and removes the strokes.
- Every app draws the cleaned copy the same way it draws any PDF, so nothing differs per platform.

## Where it runs

- **On import** (a choice on the PDF import sheet, and on folder or zip import: "Make handwriting editable"): the Go core writes the new notebook with the strokes and the cleaned copy in one go, on every platform. Nothing else is writing that notebook yet, so this is the safe, simple case, and it comes first.
- **On an existing PDF notebook** (a button in the notebook's menu on the tablet and the iPhone and iPad): the Go core returns the strokes and the cleaned copy; the app adds them through its own page writer, as one undo step per page, the same way a paste does. The notebook can be open, so the app's own writer must do the writing, never the core behind its back. The web UI can't draw on notebooks yet, so it gets only the import choice.

---

# Part 3: Phases

| Phase | What | Who |
| --- | --- | --- |
| G1 | GoodNotes reader: pages, pen, highlighter, pencil, paper PDF; refusal of unknown versions | Claude (format work), tests from samples |
| G2 | GoodNotes moved strokes, shapes, connectors, pictures (**built 2026-12-16** by Claude: the field meanings were design work); text boxes wait for a sample | Claude |
| E1 | `pdfink`: ink annotations and stroked paths to strokes; the cleaned PDF (**built 2026-12-16** by Claude) | Claude (rewriting a PDF must not lose the page) |
| E2 | "Make handwriting editable" on import, on every platform (**built 2026-12-16** by Claude, the first-open offer moved to E3) | Workers (UI), Claude (the core call) |
| E3 | The button on an existing PDF notebook, tablet and iPhone and iPad, and the offer on first open (**built 2026-12-16** by Claude) | Workers, reviewed against the paste code |
| E4 | Filled outlines: centerline; also GoodNotes' fountain-pen ink and eraser-cut strokes, which it stores as filled outlines | Claude. **Built 2026-12-16** (`pdfink/outline.go`; GoodNotes reads their middle line) |

G1 and E1 do not depend on each other. E2 needs E1.

---

# Part 4: Decisions and open questions

Decided 2026-12-14:

- **Start with GoodNotes** (G1, built the same day: pen, pressure pen, one-width pens, highlighter and pencil strokes, page order and size, the paper PDF; everything else left out and counted).
- **Editable PDFs and scanning are phase 7 work**, so import is truly universal: E1 to E4 below, plus scanned pages and photos through the AI reader (a phase of their own once E1 to E3 are in).
- **LZ4:** our own decoder (about 100 lines with every length checked, in `importer/applelz4.go`), not a new dependency.

Still open:

1. **Samples.** For G1 and G2: a throwaway notebook with a few pen colours and widths, a highlighter, a pencil stroke, a typed text box, a picture, a shape, two or three pages and one page on a PDF; if possible one from an older GoodNotes. For E1: PDFs exported from two or three apps we don't read (GoodNotes' own PDF export, and one or two others you use), with some handwriting on a printed page.
2. **Where the button goes.** In the notebook's menu only, or also offered once when a PDF with handwriting is opened ("This PDF has handwriting. Make it editable?")?
