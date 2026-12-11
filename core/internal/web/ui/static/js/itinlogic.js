// Pure helpers for the itinerary screens: moving and removing entries, the
// relative links between vault files, the body the editor saves, the state
// wording and the Markdown of a new path. No DOM here, so it can be tested
// with `node --test`.
import { noteFileName } from "./names.js";
import { endingBody } from "./itinquiz.js";

// A new array with entry `from` moved to index `to`. Out-of-range indexes and
// the no-op case return a copy; the input is never touched.
export function moveEntry(entries, from, to) {
  const copy = entries.slice();
  if (from < 0 || from >= entries.length || to < 0 || to >= entries.length || from === to) return copy;
  const [entry] = copy.splice(from, 1);
  copy.splice(to, 0, entry);
  return copy;
}

// Where entry `from` lands when it is dropped on entry `over`, before it
// (`after` false) or after it (`after` true), once `from` has been taken out.
export function dropIndex(from, over, after) {
  const t = over + (after ? 1 : 0);
  return from < t ? t - 1 : t;
}

// A new array without entry `i`. Out of range: a copy.
export function removeEntry(entries, i) {
  const copy = entries.slice();
  if (i < 0 || i >= entries.length) return copy;
  copy.splice(i, 1);
  return copy;
}

// The link from the file `fromFile` to `toFile`, both vault paths.
export function relativePath(fromFile, toFile) {
  const fromDir = fromFile.split("/").slice(0, -1);
  const to = toFile.split("/");
  const toDir = to.slice(0, -1);
  let common = 0;
  while (common < fromDir.length && common < toDir.length && fromDir[common] === toDir[common]) common++;
  const up = fromDir.slice(common).map(() => "..");
  return up.concat(to.slice(common)).join("/");
}

// A path entry for `note`, linked from the file `pathFile`.
export function entryFor(note, pathFile) {
  return {
    title: note.title,
    path: relativePath(pathFile, note.path),
    id: note.id,
    comment: "",
  };
}

// The body the editor saves for `path`, given what GET answered in `base`.
// The board goes in only when the path has one as a list, and the ending only
// when it is an object ({text: ""} removes it); without them the server keeps
// what the file already has.
export function saveBody(path, base) {
  const body = {
    title: path.title,
    description: path.description,
    entries: path.entries.map((e) => ({ title: e.title, path: e.path, id: e.id, comment: e.comment })),
    base,
  };
  if (Array.isArray(path.board)) body.board = path.board.map(cardBody);
  if (path.ending && typeof path.ending === "object") body.ending = endingBody(path.ending);
  return body;
}

// One board card as the server takes it: what the screen added (a note's
// state) is left out.
export function cardBody(c) {
  const body = {
    id: c.id, kind: c.kind, on: c.on || "", x: c.x, y: c.y, text: c.text || "",
    items: (c.items || []).map((it) => ({ done: Boolean(it.done), text: it.text })),
    notes: (c.notes || []).map((n) => {
      const note = { title: n.title, path: n.path, id: n.id };
      if (n.part) note.part = n.part; // which part of the note a piece shows
      if (n.area) note.area = n.area;
      return note;
    }),
  };
  // An overview's tag of the text it was written from, and settings a newer
  // Styli wrote, go back as they came. Neither is sent when empty.
  if (c.made) body.made = c.made;
  if (c.extra) body.extra = c.extra;
  return body;
}

// ---- pieces and overviews ----
// A piece card shows one part of one note, live: under a heading of a typed
// note ("heading:Krebs cycle"), or a page of a notebook ("page:0002.ink"),
// maybe cut to a box on it. The box is four numbers from 0 to 1: left, top,
// width and height, as parts of the page's width and height.

// What a piece shows: {kind: "heading" | "page" | "", value}.
export function piecePart(part) {
  const at = (part || "").indexOf(":");
  if (at < 0) return { kind: "", value: "" };
  const kind = part.slice(0, at);
  if (kind !== "heading" && kind !== "page") return { kind: "", value: "" };
  return { kind, value: part.slice(at + 1) };
}

// "0.1,0.2,0.5,0.3" as {x, y, w, h}, or null when it is not a box on the page.
export function parseArea(text) {
  if (!text) return null;
  const n = text.split(",").map(Number);
  if (n.length !== 4 || n.some((v) => !Number.isFinite(v))) return null;
  const [x, y, w, h] = n;
  if (x < 0 || y < 0 || w <= 0 || h <= 0 || x + w > 1.0001 || y + h > 1.0001) return null;
  return { x, y, w, h };
}

// The box from two corners a drag picked (each {x, y} from 0 to 1, in any
// order), as the file keeps it: three decimals, inside the page. A box too
// small to read is null.
export function areaText(a, b) {
  const clamp = (v) => Math.min(1, Math.max(0, v));
  const round = (v) => Math.round(v * 1000) / 1000;
  // Edges are rounded first, so the box never ends past the page.
  const x = round(clamp(Math.min(a.x, b.x))), y = round(clamp(Math.min(a.y, b.y)));
  const w = round(round(clamp(Math.max(a.x, b.x))) - x), h = round(round(clamp(Math.max(a.y, b.y))) - y);
  if (w < 0.02 || h < 0.02) return null;
  return [x, y, w, h].join(",");
}

// How to draw a page cut to `area`: the frame keeps the box's shape and the
// page picture is placed so only the box shows. Sizes are percentages of the frame.
export function cropStyle(area, pageW, pageH) {
  return {
    aspect: `${area.w * pageW} / ${area.h * pageH}`,
    left: `${(-area.x / area.w) * 100}%`,
    top: `${(-area.y / area.h) * 100}%`,
    width: `${100 / area.w}%`,
    height: `${100 / area.h}%`,
  };
}

// Where an overview card stands: "empty" before it is written, "stale" once
// one of its notes changed since, else "ready".
export function overviewState(card) {
  if (!card.made || !card.text) return "empty";
  return card.stale ? "stale" : "ready";
}

export const MAX_OVERVIEW_NOTES = 12; // keep in step with aiqueue.MaxOverviewNotes

// ---- the board (Arrange) ----
// Places are in board pixels. Stops sit on one track, left to right, in path
// order. A card tied to a stop keeps its place as an offset from that stop, so
// it follows the stop when the path is reordered.
// A stop's number on the board, in Roman numerals as on a wax tablet: 4 is IV,
// 1999 is MCMXCIX. Numbers past 3999, which Roman numerals can't write, stay
// as digits.
export function roman(n) {
  if (!Number.isInteger(n) || n < 1 || n > 3999) return String(n);
  const marks = [[1000, "M"], [900, "CM"], [500, "D"], [400, "CD"], [100, "C"], [90, "XC"],
    [50, "L"], [40, "XL"], [10, "X"], [9, "IX"], [5, "V"], [4, "IV"], [1, "I"]];
  let out = "";
  for (const [value, mark] of marks) {
    while (n >= value) { out += mark; n -= value; }
  }
  return out;
}

export const STOP_STEP = 280; // from one stop to the next
export const MAX_PLACE = 1000000; // the server refuses anything further out

export function stopPlace(i) {
  return { x: i * STOP_STEP, y: 0 };
}

// Where `card` is on the board. `stopIds` are the stops' note IDs in order. A
// card tied to a stop that is no longer on the path is shown at its offset.
export function cardPlace(card, stopIds) {
  const i = card.on ? stopIds.indexOf(card.on) : -1;
  if (i < 0) return { x: card.x, y: card.y };
  const s = stopPlace(i);
  return { x: s.x + card.x, y: s.y + card.y };
}

// `card` moved to the board place `at`: a copy with its saved offset. A card
// whose stop has left the path is untied.
export function placeCard(card, at, stopIds) {
  const i = card.on ? stopIds.indexOf(card.on) : -1;
  const s = i < 0 ? { x: 0, y: 0 } : stopPlace(i);
  const clamp = (n) => Math.max(-MAX_PLACE, Math.min(MAX_PLACE, Math.round(n)));
  return { ...card, on: i < 0 ? "" : card.on, x: clamp(at.x - s.x), y: clamp(at.y - s.y) };
}

// `card` tied to the stop `on` ("" for none), staying where it is on screen.
export function retieCard(card, on, stopIds) {
  const at = cardPlace(card, stopIds);
  return placeCard({ ...card, on }, at, stopIds);
}

// A fresh card name: a letter, then eight more from a-z and 0-9.
export function newCardId(random = Math.random) {
  let s = "c";
  for (let i = 0; i < 8; i++) s += "abcdefghijklmnopqrstuvwxyz0123456789"[Math.floor(random() * 36)];
  return s;
}

// True when a line of a card's text would read back as something else: a
// to-do item, a linked note, a card or a stop. The server refuses those, so
// the screen asks for other wording first.
export function textReadsAsMarkup(text) {
  return String(text).split("\n").some((line) => {
    const t = line.trim();
    return /^<!--/.test(t) || /<!--\s*styli:/.test(t) || /^-\s+\[( |x|X)\]\s/.test(t) || /^-\s+\[.*\]\(.*\)/.test(t) || /^\d+\.\s+\[.*\]\(.*\)/.test(t);
  });
}

// True when the link of a path entry goes to a handwritten notebook, which is
// a folder whose name ends in .ink.
export function isNotebookLink(path) {
  let p = String(path || "");
  try { p = decodeURI(p); } catch { /* keep it as written */ }
  return /\.ink\/?$/i.test(p);
}

// What to say about a note that is not simply here.
export function stateText(state) {
  if (state === "not_here") return "Not on this device";
  if (state === "trash") return "This note is in the trash";
  if (state === "missing") return "Can't find this note";
  return "";
}

// The file a new path named `title` is written to.
export function newPathFile(title) {
  return "Itineraria/" + noteFileName(title) + ".md";
}

// The Markdown of a new path: marker and title. Its first entry goes in with
// a save (saveBody), so the server writes the link and escapes it.
export function newPathText(title) {
  return "<!-- styli:itinerarium -->\n# " + title.trim() + "\n";
}

// One step of a suggested path: its title, then the note it starts from when
// there is one.
export function suggestedStepText(step) {
  const note = (step.note || "").trim();
  return note ? step.title + " — " + note : step.title;
}
