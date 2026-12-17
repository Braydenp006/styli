// Moving a note and moving it to the trash, as dialogs. The same ones are used
// from the open note's menu, from a card in the Tabularium and from select mode,
// so the wording, and what each choice deletes, is in one place.
import { api } from "./api.js";
import { h } from "./dom.js";
import { openDialog, textField, UserError } from "./dialogs.js";
import { folderPath } from "./names.js";

// moveNoteDialog({ id, here, files, folders, before })
//   here: the folder it is in now; files: how many attached files move with it;
//   folders: names for suggestions; before(): runs first and throws if the
//   note's unsaved text couldn't be saved (so nothing moves).
// Resolves to the new folder when it moved, or null if cancelled.
export async function moveNoteDialog({ id, here = "", files = 0, folders = [], before }) {
  let moved = null;
  const ok = await openDialog({
    title: "Move this note",
    description: files ? "The note and its attached files move together." : undefined,
    fields: [textField({ label: "Folder", name: "folder", value: here, suggestions: folders,
      help: "Leave it empty for the top level. Type a new name to make a new folder." })],
    submitLabel: "Move",
    onSubmit: async (data) => {
      const folder = folderPath(String(data.get("folder")));
      if (folder === null) throw new UserError("Folder names can't start with a dot or contain a colon.");
      await before?.();
      await api.post(`/api/notes/${encodeURIComponent(id)}/move`, { folder });
      moved = folder;
    },
  });
  return ok ? moved : null;
}

// trashNoteDialog({ id, files, before }) asks, then trashes.
// Resolves to { local } when it went to the trash (local: from this device only), or null if cancelled.
export async function trashNoteDialog({ id, files = 0, before }) {
  let days = null;
  let device = false; // only a device can delete from itself alone; the atrium holds the full copy
  await Promise.all([
    api.get("/api/settings").then((st) => { days = st.trash_retention_days; }).catch(() => {}), // the wording below copes
    api.get("/api/sync").then(() => { device = true; }).catch(() => {}),
  ]);
  const keep = days === 0 ? "It stays in the trash until you delete it for good."
    : days ? `It stays in the trash for ${days} ${days === 1 ? "day" : "days"}, then it is deleted for good.`
      : "You can bring it back from the trash.";
  const together = files ? `The note and its ${files === 1 ? "attached file" : files + " attached files"} move together. ` : "";
  let result = null;
  if (!device) {
    const ok = await openDialog({
      title: "Move this note to the trash everywhere?",
      description: `It goes to the trash on every device. ${together}${keep}`,
      submitLabel: "Move to trash everywhere",
      danger: true,
      onSubmit: async () => {
        await before?.();
        await api.post(`/api/notes/${encodeURIComponent(id)}/trash`);
        result = { local: false };
      },
    });
    return ok ? result : null;
  }
  const labels = { device: "Delete from this device", everywhere: "Move to trash everywhere" };
  const choice = (value, label, help, checked) => h("label", { class: "choice" },
    h("input", { type: "radio", name: "where", value, checked, onchange: (e) => {
      e.target.form.querySelector("[type=submit]").textContent = labels[value];
    } }),
    h("span", {}, h("strong", {}, label), h("span", { class: "sty-help" }, help)));
  const ok = await openDialog({
    title: "Delete this note?",
    description: `${together}${keep}`,
    fields: [h("fieldset", { class: "choices" },
      h("legend", { class: "sr-only" }, "Where to delete it"),
      choice("device", "This device only", "It moves to this device's trash and stays on the atrium and your other devices.", true),
      choice("everywhere", "Everywhere", "It goes to the trash on every device.", false))],
    submitLabel: labels.device,
    danger: true,
    onSubmit: async (form) => {
      await before?.();
      const local = form.get("where") === "device";
      await api.post(`/api/notes/${encodeURIComponent(id)}/${local ? "clear" : "trash"}`);
      result = { local };
    },
  });
  return ok ? result : null;
}

// trashManyDialog({ count, files }) asks once for a whole group (Select mode never asks per note), with the same
// choices as trashNoteDialog. It trashes nothing itself: it resolves to { local } — the caller trashes each note
// with that scope — or null when cancelled.
export async function trashManyDialog({ count, files = 0 }) {
  let days = null;
  let device = false; // only a device can delete from itself alone; the atrium holds the full copy
  await Promise.all([
    api.get("/api/settings").then((st) => { days = st.trash_retention_days; }).catch(() => {}), // the wording below copes
    api.get("/api/sync").then(() => { device = true; }).catch(() => {}),
  ]);
  const keep = days === 0 ? "They stay in the trash until you delete them for good."
    : days ? `They stay in the trash for ${days} ${days === 1 ? "day" : "days"}, then they are deleted for good.`
      : "You can bring them back from the trash.";
  const what = `${count} ${count === 1 ? "note" : "notes"}`;
  const together = files ? `The notes and their ${files === 1 ? "attached file" : files + " attached files"} move together. ` : "";
  if (!device) {
    const ok = await openDialog({
      title: `Move ${what} to the trash everywhere?`,
      description: `They go to the trash on every device. ${together}${keep}`,
      submitLabel: "Move to trash everywhere",
      danger: true,
      onSubmit: async () => {},
    });
    return ok ? { local: false } : null;
  }
  const labels = { device: "Delete from this device", everywhere: "Move to trash everywhere" };
  const choice = (value, label, help, checked) => h("label", { class: "choice" },
    h("input", { type: "radio", name: "where", value, checked, onchange: (e) => {
      e.target.form.querySelector("[type=submit]").textContent = labels[value];
    } }),
    h("span", {}, h("strong", {}, label), h("span", { class: "sty-help" }, help)));
  let local = false;
  const ok = await openDialog({
    title: `Delete ${what}?`,
    description: `${together}${keep}`,
    fields: [h("fieldset", { class: "choices" },
      h("legend", { class: "sr-only" }, "Where to delete them"),
      choice("device", "This device only", "They move to this device's trash and stay on the atrium and your other devices.", true),
      choice("everywhere", "Everywhere", "They go to the trash on every device.", false))],
    submitLabel: labels.device,
    danger: true,
    onSubmit: async (form) => { local = form.get("where") === "device"; },
  });
  return ok ? { local } : null;
}
