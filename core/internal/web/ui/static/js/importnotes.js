// Bringing notes in from other note apps: Notability (.note) and Samsung Notes
// (.sdocx), or a .zip of them. Each note becomes a handwritten notebook in the
// Imported folder. Offered once when this device first opens Styli, and kept
// in Settings and the File menu after that.
import { api, ApiError } from "./api.js";
import { h, setChildren } from "./dom.js";
import { prefs } from "./prefs.js";
import { href } from "./router.js";
import { showToast } from "./toast.js";

export const IMPORT_FOLDER = "Imported";
const ACCEPT = ".note,.sdocx,.zip,.goodnotes";
const MAX_BYTES = 256 * 1024 * 1024; // the atrium takes no more in one file
export const IMPORT_HELP = "Notability (.note) and Samsung Notes (.sdocx) files, or a .zip of them. Each note opens as a handwritten notebook you can keep writing in. GoodNotes files can't be brought in yet.";

// pickFiles opens the system's file picker. Resolves to the files chosen, or
// an empty list if the picker was closed.
export function pickFiles() {
  return new Promise((resolve) => {
    const input = h("input", { type: "file", accept: ACCEPT, multiple: true, hidden: true });
    input.addEventListener("change", () => { resolve([...input.files]); input.remove(); });
    input.addEventListener("cancel", () => { resolve([]); input.remove(); });
    document.body.append(input);
    input.click();
  });
}

function base64(file) {
  return new Promise((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(String(r.result).slice(String(r.result).indexOf(",") + 1));
    r.onerror = () => reject(new Error("read"));
    r.readAsDataURL(file);
  });
}

// importFiles sends each file to the atrium in turn. onProgress(text) says
// which file is on its way. Resolves to the notes made and one line for each
// file that could not be brought in or lost something on the way.
export async function importFiles(files, onProgress) {
  const notes = [];
  const lines = [];
  for (const [i, f] of files.entries()) {
    onProgress?.(files.length > 1 ? `Bringing in ${f.name} (${i + 1} of ${files.length})…` : `Bringing in ${f.name}…`);
    if (f.size > MAX_BYTES) { lines.push(`${f.name}: too large to bring in (over 256 MB).`); continue; }
    try {
      const res = await api.post("/api/import", { name: f.name, data: await base64(f) });
      notes.push(...res.notes);
      if (res.skipped?.length) lines.push(`${f.name}: left out ${res.skipped.join(", ")}.`);
    } catch (err) {
      lines.push(`${f.name}: ${err instanceof ApiError ? err.message : "it couldn't be read."}`);
    }
  }
  if (notes.length) document.dispatchEvent(new CustomEvent("styli:notes-imported", { detail: notes.map((n) => n.id) }));
  return { notes, lines };
}

// summary is what an import came to, in a sentence.
export function summary(notes) {
  if (!notes.length) return "No notes were brought in.";
  return notes.length === 1 ? `Brought in “${notes[0].title}” to ${IMPORT_FOLDER}.` : `Brought in ${notes.length} notes to ${IMPORT_FOLDER}.`;
}

function results(list, { notes, lines }) {
  setChildren(list,
    notes.filter((n) => n.id).map((n) => h("li", {}, h("a", { href: href.note(n.id) }, n.title))),
    lines.map((l) => h("li", { class: "field-error" }, l)));
}

// The Settings card ("On this device": the files come from this device).
export function importCard() {
  const status = h("p", { class: "hint", role: "status", "aria-live": "polite" });
  const list = h("ul", { class: "import-results" });
  const choose = h("button", { class: "sty-btn sty-btn--primary", type: "button" }, "Choose files");
  choose.addEventListener("click", async () => {
    const files = await pickFiles();
    if (!files.length) return;
    choose.disabled = true;
    setChildren(list);
    const res = await importFiles(files, (t) => { status.textContent = t; });
    status.textContent = summary(res.notes);
    results(list, res);
    choose.disabled = false;
  });
  return h("section", { class: "dash-card settings-card", "aria-labelledby": "import-card-title", id: "card-import-notes" },
    h("h2", { id: "import-card-title" }, "Import notes"),
    h("p", { class: "hint" }, `Bring in notes from another app: ${IMPORT_HELP}`),
    h("div", { class: "banner-actions" }, choose), status, list);
}

// importDialog asks for files and brings them in, showing how it went.
export function importDialog({ first = false } = {}) {
  return new Promise((resolve) => {
    const titleId = "import-dialog-title";
    const status = h("p", { class: "dialog-text", role: "status", "aria-live": "polite" });
    const list = h("ul", { class: "import-results" });
    const choose = h("button", { class: "sty-btn sty-btn--primary", type: "button" }, "Choose files");
    const close = h("button", { class: "sty-btn sty-btn--ghost", type: "button", onclick: () => dlg.close() }, first ? "Not now" : "Cancel");
    const dlg = h("dialog", { class: "dialog", "aria-labelledby": titleId },
      h("div", { class: "dialog-form" },
        h("h2", { id: titleId }, first ? "Bring notes over from another app?" : "Import notes"),
        h("p", { class: "dialog-text" }, IMPORT_HELP),
        first ? h("p", { class: "dialog-text" }, "You can do this later in Settings, under Import notes.") : null,
        status, list,
        h("div", { class: "dialog-actions" }, close, choose)));
    let made = [];
    choose.addEventListener("click", async () => {
      const files = await pickFiles();
      if (!files.length) return;
      choose.disabled = close.disabled = true;
      setChildren(list);
      const res = await importFiles(files, (t) => { status.textContent = t; });
      made = made.concat(res.notes);
      status.textContent = summary(res.notes);
      results(list, res);
      choose.disabled = close.disabled = false;
      choose.textContent = "Choose more files";
      close.textContent = "Done";
    });
    dlg.addEventListener("close", () => { dlg.remove(); resolve(made); });
    document.body.append(dlg);
    dlg.showModal();
  });
}

// offerImportOnce shows the offer the first time this device opens the app.
export function offerImportOnce() {
  if (prefs.get().importOffered) return;
  prefs.set({ importOffered: true });
  // Where nothing can be remembered (a private window) the offer would come back every time: Settings has it instead.
  try { if (!JSON.parse(localStorage.getItem("styli.tabularium") || "{}").importOffered) return; } catch { return; }
  importDialog({ first: true }).then((made) => { if (made.length) showToast(summary(made)); });
}
