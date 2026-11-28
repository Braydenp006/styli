// The Tabularium tab: the Tabularium screen, and, when a note is open, the note
// (full width, its details underneath) or its version history. It keeps the
// Tabularium's state while you read a note, so you come back to the same place.
import { api, ApiError } from "../api.js";
import { h } from "../dom.js";
import { href } from "../router.js";
import { fullDate } from "../time.js";
import { showToast } from "../toast.js";
import { prefs } from "../prefs.js";
import { createNotePane } from "./note.js";
import { createHistoryPane } from "./history.js";
import { createTabularium } from "./tabularium.js";

let app = { refreshFolders() {}, folders: () => [] };
let folder = ""; // the folder the Tabularium last showed, for "back"
let pendingEdit = null; // a note just created: open it in the editor

function trashedToast({ id, title, local }) {
  document.dispatchEvent(new CustomEvent("trash-changed"));
  showToast(local ? `Deleted “${title}” from this device. It's still on the atrium.` : `Moved “${title}” to the trash everywhere.`, {
    actionLabel: "Undo",
    onAction: async () => {
      try {
        await api.post(`/api/trash/${encodeURIComponent(id)}/restore`, {});
        tab.reload();
        app.refreshFolders();
        document.dispatchEvent(new CustomEvent("trash-changed"));
      } catch (err) {
        showToast(err instanceof ApiError ? err.message : "Couldn't bring it back.");
      }
    },
  });
}

const tab = createTabularium({
  folders: () => app.folders(),
  refreshFolders: () => app.refreshFolders(),
  noteTrashed: trashedToast,
  createdNote(id) {
    pendingEdit = id;
    location.hash = href.note(id);
  },
});

const note = createNotePane({
  folders: () => app.folders(),
  listHref: () => (folder ? href.folder(folder) : href.home()),
  noteChanged() {},
  noteMoved() {
    app.refreshFolders();
  },
  noteTrashed(t) {
    location.hash = folder ? href.folder(folder) : href.home();
    app.refreshFolders();
    trashedToast(t);
  },
});

const historyView = createHistoryPane({
  restored(id, title, when) {
    note.invalidate(); // the note on screen is now out of date
    showToast(`Restored “${title}” to the version from ${fullDate(when)}. The text it replaced is still in the history.`);
    location.hash = href.note(id);
  },
});

const noteScreen = h("div", { class: "note-screen" }, note.pane, note.details);
// data-view says what is on screen: the Tabularium, a note, or a note's version history.
export const element = h("div", { class: "vault", "data-view": "list" }, tab.element, noteScreen, historyView.pane);

export function init(callbacks) {
  app = callbacks;
}

// Settling a note on the Conflicts screen changes its "Disputed" chip.
document.addEventListener("conflicts-changed", () => { if (element.dataset.view === "list") tab.reload(); });

// May the app leave the open note? Saves it first; false means it could not be saved.
export const canLeave = (nextRoute) => note.canLeave(nextRoute);

export function show(route) {
  if (route.name === "history") {
    element.dataset.view = "history";
    historyView.show(route.id);
    return;
  }
  if (route.name === "note") {
    element.dataset.view = "note";
    const edit = pendingEdit === route.id;
    if (edit) pendingEdit = null;
    prefs.opened(route.id);
    note.open(route.id, { edit });
    return;
  }
  element.dataset.view = "list";
  note.clear();
  folder = route.name === "folder" ? route.path : "";
  tab.show(folder);
}
