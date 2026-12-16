// Pure helpers for paths in the Nexus: moving and removing stops, the relative
// links between vault files, the body a save sends, the state wording, the
// Markdown of a new path, the stops an overview covers, a stop's Roman numeral
// and where each stop is on the map. No DOM here, so it can be tested with
// `node --test`.
import { noteFileName } from "./names.js";

export const PATH_MARKER = "<!-- styli:path -->";
export const PATHS_FOLDER = "Paths";
export const MAX_PATH_NOTES = 60; // keep in step with aiqueue.MaxPathNotes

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

// The body a save sends for `path`, given the version GET answered in `base`.
// The overview goes in only when it is an object ({text: ""} removes it);
// without it the server keeps what the file already has. The path's own cards
// are always kept by the server.
export function saveBody(path, base) {
  const body = {
    title: path.title,
    description: path.description,
    entries: path.entries.map((e) => {
      const out = { title: e.title, path: e.path, id: e.id, comment: e.comment };
      if (e.from?.length) out.from = e.from.slice();
      return out;
    }),
    base,
  };
  if (path.overview && typeof path.overview === "object") body.overview = overviewBody(path.overview);
  return body;
}

// The overview as the server takes it back.
export function overviewBody(overview) {
  const body = { text: overview.text || "" };
  if (overview.made) body.made = overview.made;
  if (overview.skip?.length) body.skip = overview.skip;
  if (overview.extra) body.extra = overview.extra;
  return body;
}

// The stops an overview covers: every stop with a note ID that is still about, in order.
export function overviewNotes(entries) {
  return entries.filter((e) => e.id && e.state !== "missing" && e.state !== "trash").map((e) => e.id);
}

// The titles of the stops an overview left out, in path order.
export function skippedTitles(entries, skip) {
  const left = new Set(skip || []);
  return entries.filter((e) => left.has(e.id)).map((e) => e.title);
}

// A stop's number on the map, in Roman numerals: 4 is IV, 1999 is MCMXCIX.
// Numbers past 3999, which Roman numerals can't write, stay as digits.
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

// The entry indexes that lead directly into stop `i`. When `entries[i].from`
// lists parent stop IDs, those are used (skipping unknown or self IDs);
// otherwise stop `i` follows stop `i - 1` (the linear default).
export function parentsOf(entries, i) {
  const e = entries[i];
  if (!e) return [];
  if (e.from?.length) {
    const out = [];
    for (const id of e.from) {
      const j = entries.findIndex((x) => x.id && x.id === id);
      if (j >= 0 && j !== i && !out.includes(j)) out.push(j);
    }
    return out;
  }
  return i > 0 ? [i - 1] : [];
}

// The entry indexes that stop `i` leads directly into (a fork has 2+).
export function childrenOf(entries, i) {
  const out = [];
  for (let j = 0; j < entries.length; j++) {
    if (j !== i && parentsOf(entries, j).includes(i)) out.push(j);
  }
  return out;
}

// Toggles parent `parentId` on entry `i` (keeping default linear `from: []`
// when the only parent is the previous stop).
export function toggleParent(entries, i, parentId) {
  const cur = parentsOf(entries, i).map((j) => entries[j]?.id).filter(Boolean);
  const next = cur.includes(parentId) ? cur.filter((id) => id !== parentId) : cur.concat([parentId]);
  const prevId = i > 0 ? entries[i - 1]?.id : "";
  if (next.length === 0 || (next.length === 1 && next[0] === prevId)) return [];
  return next;
}

// Where each stop is on the map: `indexOf` gives a note ID's place among the
// map's notes, or undefined. Answers { at: a map index or -1 for each entry,
// route: [{ a, b, linked }] between placed stops following branches (or linear
// order when `from` is absent), skipping off-map stops }. `linked(a, b)` says
// whether the map has a link between two of its notes.
export function routeOf(entries, indexOf, linked) {
  const at = entries.map((e) => {
    if (!e.id || e.state === "missing" || e.state === "trash") return -1;
    const i = indexOf(e.id);
    return Number.isInteger(i) ? i : -1;
  });
  const route = [];
  const seenEdge = new Set();
  for (let j = 0; j < entries.length; j++) {
    if (at[j] < 0) continue;
    // Walk past any off-map ancestors to connect to the nearest placed parent(s).
    const visited = new Set([j]);
    const queue = [...parentsOf(entries, j)];
    while (queue.length) {
      const p = queue.shift();
      if (visited.has(p)) continue;
      visited.add(p);
      if (at[p] >= 0) {
        const a = at[p];
        const b = at[j];
        const key = `${a}->${b}`;
        if (a !== b && !seenEdge.has(key)) {
          seenEdge.add(key);
          route.push({ a, b, linked: Boolean(linked(a, b)) });
        }
      } else {
        for (const gp of parentsOf(entries, p)) if (!visited.has(gp)) queue.push(gp);
      }
    }
  }
  return { at, route };
}

// What to say about a note that is not simply here.
export function stateText(state) {
  if (state === "not_here") return "Not on this device";
  if (state === "trash") return "This note is in the trash";
  if (state === "missing") return "Can't find this note";
  return "";
}

// Why a stop has no spot on the map, for the panel.
export function offMapText(entry) {
  if (entry.state === "not_here") return "Not on the map: this note isn't on this device.";
  if (entry.state === "trash") return "Not on the map: this note is in the trash.";
  if (entry.state === "missing") return "Not on the map: this note can't be found.";
  return "Not on the map yet.";
}

// The file a new path named `title` is written to.
export function newPathFile(title) {
  return PATHS_FOLDER + "/" + noteFileName(title) + ".md";
}

// The Markdown of a new path: marker and title. Its stops go in with a save
// (saveBody), so the server writes the links and escapes them.
export function newPathText(title) {
  return PATH_MARKER + "\n# " + title.trim() + "\n";
}

// One step of a suggested path: its title, then the note it starts from when
// there is one.
export function suggestedStepText(step) {
  const note = (step.note || "").trim();
  return note ? step.title + " — " + note : step.title;
}

// "3 stops".
export function stopCount(n) {
  return `${n} ${n === 1 ? "stop" : "stops"}`;
}
