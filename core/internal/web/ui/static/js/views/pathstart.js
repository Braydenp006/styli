// Start a path from a note: the note becomes the first stop of a new path. The path is a note in the Paths folder
// (marker and title only), then a save puts the first stop in, so the server writes and escapes the link.
import { api } from "../api.js";
import { href } from "../router.js";
import { openDialog, textField, UserError } from "../dialogs.js";
import { newPathFile, newPathText, entryFor, saveBody } from "../pathlogic.js";

// Creates the path with `title` whose first stop is `note` ({id, title}); resolves to the new path's id.
export async function startPath(title, note) {
  const trimmed = title.trim();
  if (!trimmed) throw new UserError("Give the path a title.");
  const n = await api.get("/api/notes/" + encodeURIComponent(note.id) + "?cover=1");
  const r = await api.post("/api/notes", { path: newPathFile(trimmed), text: newPathText(trimmed) });
  await api.put("/api/paths/" + encodeURIComponent(r.id), saveBody({
    title: trimmed,
    description: "",
    entries: [entryFor({ id: note.id, title: note.title, path: n.path }, r.path)],
  }, r.version));
  return r.id;
}

// The dialog a note's card in the Nexus opens: ask for a title, then start the path and show it.
export function startPathDialog(note) {
  openDialog({
    title: "Start a path",
    description: "The path starts with this note. Tap more notes on the map, or find them by name, to add them in order.",
    fields: [textField({ label: "Title", name: "title", required: true, value: note.title })],
    submitLabel: "Create path",
    onSubmit: async (form) => {
      const id = await startPath(String(form.get("title") || ""), note);
      location.hash = href.nexusPath(id);
    },
  });
}
