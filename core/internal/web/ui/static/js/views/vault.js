// The Tabularium tab: the folder tree, and beside it either a folder (its
// covers and a list of what is in it) or open notes. Notes open in tabs, each
// with its own editor, undo history and save state, kept alive while you look at
// another one; a second note can be shown beside the first (split view).
// The address says which note is in front (#/note/<id>); the tabs and the
// split are remembered on this device.
import { api, ApiError } from "../api.js";
import { h, setChildren } from "../dom.js";
import { icon } from "../icons.js";
import { showMenu } from "../menu.js";
import { href } from "../router.js";
import { fullDate } from "../time.js";
import { showToast } from "../toast.js";
import { prefs } from "../prefs.js";
import { dirname } from "../folders.js";
import { createNotePane } from "./note.js";
import { createHistoryPane } from "./history.js";
import { createFolderView } from "./folderview.js";
import { createFolderTree } from "./foldertree.js";

let app = { refreshFolders() {}, folders: () => [] };
let folder = ""; // the folder last shown, for "back"
let pendingEdit = null; // a note just created: open it in the editor
let activeId = null; // the note in front
let sideId = null; // the note beside it (split view), if any
let view = "list";
const pool = new Map(); // note id -> { inst, wrap, opened }
let tabs = prefs.get().tabs.slice();

const wide = () => window.matchMedia("(min-width: 900px)").matches;

// ---- the folder tree and its drawer ----
let narrowTree = false; // on a narrow window the tree is a drawer, shut until asked for
function toggleTree() {
  if (wide()) prefs.set({ treeHidden: !prefs.get().treeHidden });
  else narrowTree = !narrowTree;
  drawLayout();
}
function drawLayout() {
  const shown = wide() ? !prefs.get().treeHidden : narrowTree;
  element.classList.toggle("tree-shown", shown);
  tree.element.hidden = !shown;
  drawPanes();
}

function trashedToast({ id, title, local }) {
  dropTab(id);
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

// The folder view and the tree share one host object: the view fills in the
// shared pieces (drop targets and menus) so both follow the same rules.
const shared = {
  folders: () => app.folders(),
  refreshFolders: () => app.refreshFolders(),
  noteTrashed: trashedToast,
  createdNote(id) {
    pendingEdit = id;
    location.hash = href.note(id);
  },
  toggleTree,
  openSide,
  pinsChanged: () => tree.draw(),
};
const tab = createFolderView(shared);
const tree = createFolderTree(shared);
document.addEventListener("folders-changed", () => tree.draw());
window.matchMedia("(min-width: 900px)").addEventListener("change", drawLayout);

// ---- one note pane per open note ----
function hostFor(id) {
  return {
    folders: () => app.folders(),
    toggleTree,
    listHref: () => (folder ? href.folder(folder) : href.home()),
    noteChanged(_id, patch) {
      if (patch.title) prefs.seen([{ id, title: patch.title, path: "Note" }]);
      drawTabs();
      tree.draw();
    },
    noteShown(n) {
      const path = n.path || n.files?.[0]?.path || "";
      prefs.seen([{ id: n.id, title: n.title, path: path || "Note" }]); // so Recent, Pinned and the tabs can name it
      if (id === activeId) { folder = dirname(path); tree.setCurrent({ folder, note: id }); }
      drawTabs();
    },
    noteMoved() { app.refreshFolders(); },
    noteTrashed(t) {
      location.hash = folder ? href.folder(folder) : href.home();
      app.refreshFolders();
      trashedToast(t);
    },
  };
}

function entry(id) {
  let e = pool.get(id);
  if (!e) {
    const inst = createNotePane(hostFor(id));
    const wrap = h("div", { class: "note-pane", "data-note": id, hidden: true }, inst.pane);
    panes.append(wrap);
    e = { inst, wrap, opened: false };
    pool.set(id, e);
  }
  return e;
}

function ensureOpen(id, edit = false) {
  const e = entry(id);
  if (!e.opened) { e.opened = true; e.inst.open(id, { edit }); }
  return e;
}

function drawPanes() {
  const split = sideId && wide();
  for (const [id, e] of pool) {
    e.wrap.hidden = !(view === "note" && (id === activeId || (split && id === sideId)));
    e.wrap.style.order = id === sideId ? "1" : "0"; // the note in front on the left, the one beside it on the right
  }
  panes.classList.toggle("is-split", !!split);
}

// ---- the tab strip ----
const strip = h("div", { class: "tabstrip", role: "tablist", "aria-label": "Open notes", hidden: true });
const titleOf = (id) => prefs.get().titles[id] || "Note";

function drawTabs() {
  strip.hidden = tabs.length === 0;
  const items = tabs.map((id) => {
    const on = id === activeId && view !== "list";
    const side = id === sideId;
    const dirty = pool.get(id)?.inst.isDirty();
    const main = h("button", { class: "tab-main", type: "button", role: "tab", "aria-selected": String(on), "data-tab-id": id, title: titleOf(id) },
      dirty ? h("span", { class: "tab-dot", title: "Not saved yet" }) : null, side ? icon("panel", 14) : null, h("span", { class: "tab-title" }, titleOf(id)));
    main.addEventListener("click", (e) => {
      if (e.ctrlKey || e.metaKey) return openSide(id);
      location.hash = href.note(id);
    });
    main.addEventListener("auxclick", (e) => { if (e.button === 1) { e.preventDefault(); closeTab(id); } });
    main.addEventListener("contextmenu", (e) => {
      e.preventDefault();
      showMenu([
        { label: "Open to the side", icon: "panel", disabled: id === activeId || !wide(), onSelect: () => openSide(id) },
        { label: "Close", icon: "close", onSelect: () => closeTab(id) },
        { label: "Close others", disabled: tabs.length < 2, onSelect: async () => { for (const other of tabs.filter((x) => x !== id)) if (!(await closeTab(other, { stay: true }))) break; } },
      ], { x: e.clientX, y: e.clientY });
    });
    const close = h("button", { class: "tab-close", type: "button", "aria-label": `Close ${titleOf(id)}`, onclick: () => closeTab(id) }, icon("close", 14));
    return h("div", { class: "tab" + (on ? " is-active" : "") + (side ? " is-side" : "") }, main, close);
  });
  setChildren(strip, items, sideId && wide() ? h("button", { class: "tab-split", type: "button", onclick: closeSide }, icon("close", 14), "Close split") : null);
}
setInterval(() => { if (document.visibilityState === "visible" && tabs.length) drawTabs(); }, 800); // keeps the "not saved yet" dots honest

function addTab(id) {
  if (!tabs.includes(id)) { tabs.push(id); prefs.set({ tabs }); }
}

// Saves, then closes. Resolves false (and stays on the tab) if the note couldn't be saved.
async function closeTab(id, { stay = false } = {}) {
  const e = pool.get(id);
  if (e && !(await e.inst.flush())) {
    if (id !== activeId) location.hash = href.note(id);
    return false;
  }
  dropTab(id, { stay });
  return true;
}

// Removes the tab (no saving: the note is saved, or gone).
function dropTab(id, { stay = false } = {}) {
  const i = tabs.indexOf(id);
  const e = pool.get(id);
  if (e) { e.wrap.remove(); pool.delete(id); }
  if (i < 0) return;
  tabs = tabs.filter((x) => x !== id);
  prefs.set({ tabs });
  if (sideId === id) sideId = null;
  if (activeId === id) {
    activeId = null;
    const next = tabs[Math.min(i, tabs.length - 1)];
    if (!stay) location.hash = next ? href.note(next) : (folder ? href.folder(folder) : href.home());
  }
  drawTabs();
  drawPanes();
}

function openSide(id) {
  if (!activeId || id === activeId || !wide() || view !== "note") { location.hash = href.note(id); return; }
  addTab(id);
  sideId = id;
  ensureOpen(id);
  drawPanes();
  drawTabs();
}

function closeSide() {
  sideId = null;
  drawPanes();
  drawTabs();
}

// ---- version history ----
const historyView = createHistoryPane({
  restored(id, title, when) {
    pool.get(id)?.inst.invalidate(); // the note on screen is now out of date
    if (pool.has(id)) pool.get(id).opened = false;
    showToast(`Restored “${title}” to the version from ${fullDate(when)}. The text it replaced is still in the history.`);
    location.hash = href.note(id);
  },
});

const panes = h("div", { class: "note-panes" });
const noteScreen = h("div", { class: "note-screen" }, panes);
const workspace = h("div", { class: "workspace" }, strip, tab.element, noteScreen, historyView.pane);
// data-view says what is on screen: a folder, a note, or a note's version history.
export const element = h("div", { class: "vault", "data-view": "list" }, tree.element, workspace);
drawLayout();
drawTabs();

export function init(callbacks) {
  app = callbacks;
}

// Settling a note on the Conflicts screen changes its "Disputed" chip.
document.addEventListener("conflicts-changed", () => { if (view === "list") tab.reload(); });

// May the app leave the note in front? Saves it first; false means it could not be saved.
export const canLeave = async (nextRoute) => {
  if (view !== "note" || !activeId) return true;
  const e = pool.get(activeId);
  return e ? e.inst.canLeave(nextRoute) : true;
};

export function show(route) {
  if (route.name === "history") {
    view = "history";
    element.dataset.view = "history";
    drawPanes();
    historyView.show(route.id);
    return;
  }
  if (route.name === "note") {
    view = "note";
    element.dataset.view = "note";
    const edit = pendingEdit === route.id;
    if (edit) pendingEdit = null;
    activeId = route.id;
    if (sideId === route.id) sideId = null;
    addTab(route.id);
    prefs.opened(route.id);
    tree.draw();
    ensureOpen(route.id, edit);
    if (edit) entry(route.id).inst.open(route.id, { edit }); // already open: ask for the editor
    if (sideId) ensureOpen(sideId);
    drawPanes();
    drawTabs();
    document.title = `${titleOf(route.id)} — Styli`;
    return;
  }
  view = "list";
  element.dataset.view = "list";
  activeId = null;
  drawPanes();
  folder = route.name === "folder" ? route.path : "";
  tree.setCurrent({ folder, note: null });
  tab.show(folder);
  drawTabs();
  if (!wide()) { narrowTree = false; drawLayout(); }
}
