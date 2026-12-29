// Bringing notes in from other note apps: Notability (.note) and Samsung Notes
// (.sdocx), or a .zip of them, and whole folders of Markdown notes. Each note
// becomes a handwritten notebook or a Markdown note in the Imported folder.
// Offered once when this device first opens Styli, and kept in Settings and the
// File menu after that.
import { startDone } from "./startcard.js";
import { api, ApiError } from "./api.js";
import { inWindow } from "./desktopapp.js";
import { h, setChildren } from "./dom.js";
import { prefs } from "./prefs.js";
import { href } from "./router.js";
import { showToast } from "./toast.js";
import { folderSummary, foundLine } from "./importfolders.js";

export const IMPORT_FOLDER = "Imported";
const ACCEPT = ".note,.sdocx,.zip,.goodnotes,.enex,.pdf";
const MAX_BYTES = 256 * 1024 * 1024; // the atrium takes no more in one file
export const IMPORT_HELP = "Notability (.note), Samsung Notes (.sdocx) and GoodNotes (.goodnotes) files, a .zip of them, PDFs (handwriting on them becomes editable), Evernote exports (.enex), a Notion export (the .zip Notion makes with Markdown & CSV), or a zipped folder of Markdown notes (an Obsidian vault, a Logseq graph, a Joplin or Bear Markdown export). Notebooks open as handwritten notes; Evernote and Notion notes become Markdown notes with their attachments, and Notion databases become tables; Markdown notes keep their folders, and their [[links]] become ordinary links. CollaNote files can't be brought in: export them as PDF. Apple Notes can't be read directly: export its notes as Markdown and zip them, or as PDFs for handwriting.";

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
// which file is on its way. Resolves to the notes made, one line for each
// folder that came in as a whole, and one line for each file that could not be
// brought in or lost something on the way.
export async function importFiles(files, onProgress) {
  const notes = [];
  const lines = [];
  const folders = [];
  for (const [i, f] of files.entries()) {
    onProgress?.(files.length > 1 ? `Bringing in ${f.name} (${i + 1} of ${files.length})…` : `Bringing in ${f.name}…`);
    if (f.size > MAX_BYTES) { lines.push(`${f.name}: too large to bring in (over 256 MB).`); continue; }
    try {
      const res = await api.post("/api/import", { name: f.name, data: await base64(f) });
      notes.push(...res.notes);
      if (res.folder) folders.push(folderSummary(res));
      else if (res.skipped?.length) lines.push(`${f.name}: left out ${res.skipped.join(", ")}.`);
    } catch (err) {
      lines.push(`${f.name}: ${err instanceof ApiError ? err.message : "it couldn't be read."}`);
    }
  }
  if (notes.length || folders.length) startDone("importNotes");
  if (notes.length || folders.length) document.dispatchEvent(new CustomEvent("styli:notes-imported", { detail: notes.map((n) => n.id) }));
  return { notes, lines, folders };
}

// summary is what an import came to, in a sentence.
export function summary(notes) {
  if (!notes.length) return "No notes were brought in.";
  return notes.length === 1 ? `Brought in “${notes[0].title}” to ${IMPORT_FOLDER}.` : `Brought in ${notes.length} notes to ${IMPORT_FOLDER}.`;
}

function results(list, { notes, lines, folders = [] }) {
  setChildren(list,
    notes.filter((n) => n.id).map((n) => h("li", {}, h("a", { href: href.note(n.id) }, n.title))),
    folders.map((f) => h("li", {}, f)),
    lines.map((l) => h("li", { class: "field-error" }, l)));
}

// folderTools brings in whole folders from this computer: a folder you pick,
// or the ones Styli finds by itself. Desktop app only.
function folderTools(status) {
  if (!inWindow) return null;
  const list = h("ul", { class: "import-results" });
  const choose = h("button", { class: "sty-btn sty-btn--ghost", type: "button" }, "Choose a folder");
  const scan = h("button", { class: "sty-btn sty-btn--ghost", type: "button" }, "Find notes on this computer");

  const render = (found) => {
    if (!found.length) { setChildren(list); status.textContent = "Styli found no notes from other apps there."; return; }
    setChildren(list, found.map((f) => {
      if (!f.can_import) return h("li", {}, h("span", {}, foundLine(f)), h("p", { class: "hint" }, f.why));
      const bring = h("button", { class: "sty-btn sty-btn--ghost", type: "button" }, "Bring in");
      bring.addEventListener("click", async () => {
        bring.disabled = true;
        status.textContent = `Bringing in ${f.name}…`;
        try {
          const res = await api.post("/api/import/folder", { path: f.path });
          status.textContent = folderSummary(res);
          startDone("importNotes");
          document.dispatchEvent(new CustomEvent("styli:notes-imported", { detail: [] }));
          bring.textContent = "Brought in";
        } catch (err) {
          status.textContent = err instanceof ApiError ? err.message : "That folder couldn't be read.";
          bring.disabled = false;
        }
      });
      return h("li", {}, h("span", {}, foundLine(f)), bring);
    }));
  };

  const failed = (err) => { status.textContent = err instanceof ApiError ? err.message : "That folder couldn't be read."; };

  choose.addEventListener("click", async () => {
    try {
      const { path } = await api.post("/api/import/pick", {});
      if (!path) return;
      const { found } = await api.post("/api/import/detect", { path });
      render(found ?? []);
    } catch (err) { failed(err); }
  });
  scan.addEventListener("click", async () => {
    status.textContent = "Looking for notes…";
    try {
      const { found } = await api.get("/api/import/scan");
      render(found ?? []);
    } catch (err) { failed(err); }
  });

  return h("div", {},
    h("div", { class: "banner-actions" }, choose, scan),
    list);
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
    status.textContent = res.notes.length || !res.folders.length ? summary(res.notes) : "";
    results(list, res);
    choose.disabled = false;
  });
  return h("section", { class: "dash-card settings-card", "aria-labelledby": "import-card-title", id: "card-import-notes" },
    h("h2", { id: "import-card-title" }, "Import notes"),
    h("p", { class: "hint" }, `Bring in notes from another app: ${IMPORT_HELP}`),
    h("div", { class: "banner-actions" }, choose),
    folderTools(status), status, list);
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
        folderTools(status),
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
      status.textContent = res.notes.length || !res.folders.length ? summary(res.notes) : "";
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

// offerImportOnce shows the offer the first time this device opens the app, unless the tour runs: it offers the same.
export function offerImportOnce(toured) {
  if (prefs.get().importOffered) return;
  prefs.set({ importOffered: true });
  if (toured) return;
  // Where nothing can be remembered (a private window) the offer would come back every time: Settings has it instead.
  try { if (!JSON.parse(localStorage.getItem("styli.tabularium") || "{}").importOffered) return; } catch { return; }
  importDialog({ first: true }).then((made) => { if (made.length) showToast(summary(made)); });
}
