// Pure helpers for the itinerary screens: moving and removing entries, the
// relative links between vault files, the body the editor saves, the state
// wording and the Markdown of a new path. No DOM here, so it can be tested
// with `node --test`.
import { noteFileName } from "./names.js";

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
export function saveBody(path, base) {
  return {
    title: path.title,
    description: path.description,
    entries: path.entries.map((e) => ({ title: e.title, path: e.path, id: e.id, comment: e.comment })),
    base,
  };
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
