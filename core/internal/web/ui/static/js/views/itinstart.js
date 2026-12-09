// Start a path from a note: the note becomes the first entry of a new path.
// The path is a note in the Itineraria folder (marker and title only), then a
// save puts the first entry in, so the server writes and escapes the link.
import { api } from "../api.js";
import { href } from "../router.js";
import { openDialog, textField, UserError } from "../dialogs.js";
import { newPathFile, newPathText, entryFor, saveBody } from "../itinlogic.js";

// Creates the path with `title` whose first entry is `note` ({id, title});
// resolves to the new path's id.
export async function startPath(title, note) {
  const trimmed = title.trim();
  if (!trimmed) throw new UserError("Give the path a title.");
  const n = await api.get("/api/notes/" + encodeURIComponent(note.id));
  const r = await api.post("/api/notes", { path: newPathFile(trimmed), text: newPathText(trimmed) });
  await api.put("/api/itineraria/" + encodeURIComponent(r.id), saveBody({
    title: trimmed,
    description: "",
    entries: [entryFor({ id: note.id, title: note.title, path: n.path }, r.path)],
  }, r.version));
  return r.id;
}

// The dialog the Nexus card opens: ask for a title, then start the path and
// open it.
export function startPathDialog(note) {
  openDialog({
    title: "Start a path",
    description: "The path starts with this note. You can add more notes and put them in order next.",
    fields: [textField({ label: "Title", name: "title", required: true, value: note.title })],
    submitLabel: "Create path",
    onSubmit: async (form) => {
      const id = await startPath(String(form.get("title") || ""), note);
      location.hash = href.itinerariumPath(id);
    },
  });
}
