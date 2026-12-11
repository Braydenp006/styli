// Quick notes (design: "Quick notes", phase 7): jot something down in a small box and get on with what you were
// doing. The note goes in the top-level Quick notes folder, named by the time, and the AI files it once it has been left
// alone (Settings, AI, "File quick notes", on by default). The naming is pure and tested without a browser.
import { api, ApiError } from "./api.js";
import { h } from "./dom.js";
import { formatCombo } from "./keys.js";
import { showToast } from "./toast.js";

// The folder quick notes are made in, on every device (aiqueue.QuickNotesFolder).
export const QUICK_NOTES_FOLDER = "Quick notes";

const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
const two = (n) => String(n).padStart(2, "0");

// A quick note's name from the time it was made, in local time: "Dec 11 14.32" (a dot, since a colon cannot be in a
// file name everywhere). `n` above 1 is the n-th note of the same minute: "Dec 11 14.32 2", as the tablet names it.
export function quickNoteName(date, n = 1) {
  const name = `${MONTHS[date.getMonth()]} ${date.getDate()} ${two(date.getHours())}.${two(date.getMinutes())}`;
  return n > 1 ? `${name} ${n}` : name;
}

// The path a quick note is made at.
export const quickNotePath = (name) => `${QUICK_NOTES_FOLDER}/${name}.md`;

// The note's text as typed, with surrounding blank lines dropped and one newline at the end; "" when there is nothing.
export function quickNoteText(typed) {
  const t = String(typed).replace(/^\s*\n/, "").trimEnd();
  return t.trim() ? t + "\n" : "";
}

// Ctrl+Enter (Cmd+Enter on a Mac) saves.
export const isSaveKey = (e) => e.key === "Enter" && Boolean(e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey;

// save makes the note, trying the next free name when one of the same minute is there: at most `tries` names.
export async function saveQuickNote(text, { now = new Date(), post = (body) => api.post("/api/notes", body), tries = 20 } = {}) {
  for (let n = 1; n <= tries; n++) {
    try {
      return await post({ path: quickNotePath(quickNoteName(now, n)), text });
    } catch (err) {
      if (!(err instanceof ApiError && err.code === "exists")) throw err;
    }
  }
  throw new Error("no free name");
}

let open = null; // the dialog while it is up, so a second press does not stack another

// openQuickNote shows the box. It resolves to the new note's id, or null when it was closed without saving.
// `onSaved` runs after a save, for the views that list notes.
export function openQuickNote({ onSaved } = {}) {
  if (open) { open.querySelector("textarea").focus(); return Promise.resolve(null); }
  return new Promise((resolve) => {
    const area = h("textarea", { class: "sty-input quicknote-text", "aria-label": "Quick note", rows: "6", spellcheck: "true",
      placeholder: "Write it down. The AI files it for you later." });
    const error = h("p", { class: "dialog-error", role: "alert", hidden: true });
    const save = h("button", { class: "sty-btn sty-btn--primary", type: "submit", title: formatCombo("Mod+Enter") }, "Save");
    const cancel = h("button", { class: "sty-btn sty-btn--ghost", type: "button", onclick: () => dlg.close() }, "Cancel");
    const form = h("form", { class: "dialog-form", method: "dialog" },
      h("h2", { id: "quicknote-title" }, "Quick note"),
      area,
      h("p", { class: "sty-help" }, `Saved in ${QUICK_NOTES_FOLDER}. ${formatCombo("Mod+Enter")} saves.`),
      error,
      h("div", { class: "dialog-actions" }, cancel, save));
    const dlg = h("dialog", { class: "dialog quicknote", "aria-labelledby": "quicknote-title" }, form);
    let id = null;
    // Esc would throw away what was written: with text in the box, only Cancel does.
    dlg.addEventListener("cancel", (e) => { if (area.value.trim()) { e.preventDefault(); area.focus(); } });
    area.addEventListener("keydown", (e) => { if (isSaveKey(e)) { e.preventDefault(); form.requestSubmit(); } });
    form.addEventListener("submit", async (e) => {
      e.preventDefault();
      const text = quickNoteText(area.value);
      if (!text) { dlg.close(); return; } // nothing written: nothing made
      save.disabled = cancel.disabled = true;
      error.hidden = true;
      try {
        id = (await saveQuickNote(text)).id;
        dlg.close();
        showToast(`Saved in ${QUICK_NOTES_FOLDER}`);
        onSaved?.(id);
        document.dispatchEvent(new CustomEvent("styli:quicknote-saved", { detail: id }));
        return;
      } catch (err) {
        error.textContent = err instanceof ApiError ? err.message : "The note was not saved. Try again.";
        error.hidden = false;
      }
      save.disabled = cancel.disabled = false;
    });
    dlg.addEventListener("close", () => { dlg.remove(); open = null; resolve(id); });
    document.body.append(dlg);
    open = dlg;
    dlg.showModal();
    area.focus();
  });
}
