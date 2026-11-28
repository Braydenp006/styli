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
import * as trashPage from "./trash.js";
import * as conflictsPage from "./conflicts.js";
import * as dashboardPage from "./dashboard.js";
import * as settingsPage from "./settings.js";
import * as soon from "./soon.js";
import { onBindingsChange } from "../keys.js";
import { editorKeyMap } from "../editorkeys.js";

let app = { refreshFolders() {}, folders: () => [] };
let folder = ""; // the folder last shown, for "back"
let pendingEdit = null; // a note just created: open it in the editor
let activeId = null; // the note in front
let sideId = null; // the note beside it (split view), if any
let view = "list";
const pool = new Map(); // tab key -> { inst, wrap, opened } for a note, { page, wrap, opened } for a page

// Besides notes, these open as tabs too, so any of them can sit beside a note in a split.
const PAGES = {
  "@settings": { title: "Settings", mod: settingsPage, to: () => href.settings() },
  "@trash": { title: "Trash", mod: trashPage, to: () => href.trash() },
  "@dashboard": { title: "Atrium", mod: dashboardPage, to: () => href.dashboard() },
  "@conflicts": { title: "Conflicts", mod: conflictsPage, to: () => href.conflicts() },
  "@nexus": { title: "Nexus", el: () => soon.view("Nexus", "Your notes as a map of links will live here."), to: () => href.nexus() },
  "@itinerarium": { title: "Itinerarium", el: () => soon.view("Itinerarium", "Paths through your notes will live here."), to: () => href.itinerarium() },
};
const isPage = (key) => key.startsWith("@");
const hrefFor = (key) => (isPage(key) ? PAGES[key].to() : href.note(key));
export const pageKey = (route) => ({ settings: "@settings", trash: "@trash", dashboard: "@dashboard", conflicts: "@conflicts", nexus: "@nexus", itinerarium: "@itinerarium" })[route.name] || null;
let tabs = prefs.get().tabs.filter((k) => !isPage(k) || PAGES[k]);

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

function entry(key) {
  let e = pool.get(key);
  if (!e) {
    if (isPage(key)) {
      const p = PAGES[key];
      const body = p.mod ? p.mod.element : p.el();
      const wrap = h("div", { class: "note-pane page-pane", "data-note": key, hidden: true }, h("div", { class: "page" }, body));
      panes.append(wrap);
      e = { page: p, wrap, opened: false };
    } else {
      const inst = createNotePane(hostFor(key));
      const wrap = h("div", { class: "note-pane", "data-note": key, hidden: true }, inst.pane);
      panes.append(wrap);
      e = { inst, wrap, opened: false };
    }
    pool.set(key, e);
  }
  return e;
}

function ensureOpen(key, edit = false, route = null) {
  const e = entry(key);
  if (e.page) { if (route || !e.opened) e.page.mod?.show?.(route); e.opened = true; return e; }
  if (!e.opened) { e.opened = true; e.inst.open(key, { edit }); }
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
const titleOf = (id) => (isPage(id) ? PAGES[id].title : prefs.get().titles[id] || "Note");

const TAB_TYPE = "application/x-styli-tab";
let dragging = false; // while a tab is being dragged, the strip must not be redrawn under the pointer
function drawTabs() {
  if (dragging) return;
  strip.hidden = tabs.length === 0;
  const items = tabs.map((id) => {
    const on = id === activeId && view !== "list";
    const side = id === sideId;
    const e = pool.get(id);
    const dirty = e?.inst ? e.inst.isDirty() : e?.page?.mod?.isDirty?.();
    const main = h("button", { class: "tab-main", type: "button", role: "tab", "aria-selected": String(on), "data-tab-id": id, title: titleOf(id) },
      dirty ? h("span", { class: "tab-dot", title: "Not saved yet" }) : null, side ? icon("panel", 14) : null, h("span", { class: "tab-title" }, titleOf(id)));
    main.addEventListener("click", (e) => {
      if (e.ctrlKey || e.metaKey) return openSide(id);
      location.hash = hrefFor(id);
    });
    main.draggable = true;
    main.addEventListener("dragstart", (e) => {
      e.dataTransfer.setData(TAB_TYPE, id);
      e.dataTransfer.effectAllowed = "move";
      dragging = true;
      document.body.classList.add("is-tab-dragging");
    });
    main.addEventListener("dragend", () => { dragging = false; document.body.classList.remove("is-tab-dragging"); drawTabs(); });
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
    const el = h("div", { class: "tab" + (on ? " is-active" : "") + (side ? " is-side" : "") }, main, close);
    // Dropping another tab on this one puts it just before this one.
    el.addEventListener("dragover", (e) => { if ([...e.dataTransfer.types].includes(TAB_TYPE)) { e.preventDefault(); el.classList.add("is-drop"); } });
    el.addEventListener("dragleave", () => el.classList.remove("is-drop"));
    el.addEventListener("drop", (e) => {
      el.classList.remove("is-drop");
      const key = e.dataTransfer.getData(TAB_TYPE);
      if (!key || key === id || !tabs.includes(key)) return;
      e.preventDefault();
      tabs = tabs.filter((k) => k !== key);
      tabs.splice(tabs.indexOf(id), 0, key);
      prefs.set({ tabs });
      dragging = false;
      drawTabs();
    });
    return el;
  });
  const plus = h("button", { class: "tab-new", type: "button", "aria-label": "New note", title: "New note", onclick: () => workspace_.newNote() }, icon("plus", 16));
  setChildren(strip, items, plus, sideId && wide() ? h("button", { class: "tab-split", type: "button", onclick: closeSide }, icon("close", 14), "Close split") : null);
}
setInterval(() => { if (document.visibilityState === "visible" && tabs.length) drawTabs(); }, 800); // keeps the "not saved yet" dots honest

function addTab(id) {
  if (!tabs.includes(id)) { tabs.push(id); prefs.set({ tabs }); }
}

// Saves, then closes. Resolves false (and stays on the tab) if the note couldn't be saved.
async function closeTab(id, { stay = false } = {}) {
  const e = pool.get(id);
  // A note is saved first; a page (Settings) asks if it has unsaved changes. Either can say no.
  const ok = !e ? true : e.inst ? await e.inst.flush() : await (e.page.mod?.canLeave?.({ name: "closing" }) ?? true);
  if (!ok) {
    if (id !== activeId) location.hash = hrefFor(id);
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
    if (!stay) location.hash = next ? hrefFor(next) : (folder ? href.folder(folder) : href.home());
  }
  drawTabs();
  drawPanes();
}

function openSide(id) {
  if (!activeId || id === activeId || !wide() || view !== "note") { location.hash = hrefFor(id); return; }
  addTab(id);
  sideId = id;
  ensureOpen(id);
  drawPanes();
  drawTabs();
}

// Puts the note in front beside the one that was beside it, and the other way round.
function swapSides() {
  if (!activeId || !sideId) return;
  const a = activeId;
  const b = sideId;
  sideId = a;
  location.hash = hrefFor(b);
}

function dropTabOn(where, key) {
  if (where === "right") {
    if (key === activeId) swapSides();
    else openSide(key);
  } else if (key === sideId) swapSides();
  else if (key !== activeId) location.hash = hrefFor(key);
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
// While a tab is dragged, the window shows two drop areas: here, or beside.
function dropArea(where, label) {
  const el = h("div", { class: "split-zone split-zone--" + where }, h("span", {}, label));
  el.addEventListener("dragover", (e) => { if ([...e.dataTransfer.types].includes(TAB_TYPE)) { e.preventDefault(); el.classList.add("is-drop"); } });
  el.addEventListener("dragleave", () => el.classList.remove("is-drop"));
  el.addEventListener("drop", (e) => {
    el.classList.remove("is-drop");
    const key = e.dataTransfer.getData(TAB_TYPE);
    if (!key || !tabs.includes(key)) return;
    e.preventDefault();
    dragging = false;
    document.body.classList.remove("is-tab-dragging");
    dropTabOn(where, key);
  });
  return el;
}
const noteScreen = h("div", { class: "note-screen" }, panes, h("div", { class: "split-drop" }, dropArea("left", "Open here"), dropArea("right", "Open beside")));
const workspaceEl = h("div", { class: "workspace" }, strip, tab.element, noteScreen, historyView.pane);
// data-view says what is on screen: a folder, a note, or a note's version history.
export const element = h("div", { class: "vault", "data-view": "list" }, tree.element, workspaceEl);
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
  return e?.inst ? e.inst.canLeave(nextRoute) : true; // a page keeps its state in its own tab, so leaving it is always fine
};

export function show(route) {
  if (route.name === "history") {
    view = "history";
    element.dataset.view = "history";
    drawPanes();
    historyView.show(route.id);
    return;
  }
  const page = pageKey(route);
  if (page) {
    view = "note";
    element.dataset.view = "note";
    activeId = page;
    if (sideId === page) sideId = null;
    addTab(page);
    ensureOpen(page, false, route);
    if (sideId) ensureOpen(sideId);
    drawPanes();
    drawTabs();
    tree.setCurrent({ folder, note: null });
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

// ---- what the commands (shortcuts, menus, the palette) can ask of the workspace ----
const activeInst = () => (view === "note" && activeId && !isPage(activeId) ? pool.get(activeId)?.inst : null);
const folderNow = () => folder;
const step = (d) => {
  if (!tabs.length) return;
  const i = tabs.indexOf(activeId);
  location.hash = hrefFor(tabs[(i < 0 ? (d > 0 ? 0 : tabs.length - 1) : (i + d + tabs.length) % tabs.length)]);
};

const workspace_ = {
  // A new note goes in the folder you are in (or the folder of the note you are reading).
  newNote: ({ newFolder = false } = {}) => tab.newNote({ newFolder, inFolder: folderNow() }),
  hasNote: () => !!activeInst(),
  hasActive: () => view === "note" && !!activeId,
  hasTabs: () => tabs.length > 0,
  closeTab: () => { if (activeId && view === "note") closeTab(activeId); },
  nextTab: () => step(1),
  prevTab: () => step(-1),
  toggleTree,
  toggleSplit() {
    if (sideId) return closeSide();
    if (view !== "note" || tabs.length < 2) return;
    openSide(tabs[(tabs.indexOf(activeId) + 1) % tabs.length]);
  },
  isSplit: () => !!sideId,
  focusTree() {
    if (!wide() && !narrowTree) toggleTree();
    else if (wide() && prefs.get().treeHidden) toggleTree();
    tree.focus();
  },
  focusList() { if (view === "list") tab.focusList(); else location.hash = folderNow() ? href.folder(folderNow()) : href.home(); },
  search() {
    if (view !== "list") location.hash = folderNow() ? href.folder(folderNow()) : href.home();
    setTimeout(() => tab.searchFocus(), 150);
  },
  exec: (name, arg) => activeInst()?.exec(name, arg),
  mode: () => activeInst()?.mode(),
  setMode: (m) => activeInst()?.setMode(m),
  // Document <-> Markdown, and to Read and back.
  toggleMarkdown() { const m = activeInst()?.mode(); if (m) activeInst().setMode(m === "document" ? "markdown" : "document"); },
  toggleRead() {
    const i = activeInst();
    if (!i) return;
    if (i.mode() === "preview") i.setMode(lastEditMode); else { lastEditMode = i.mode(); i.setMode("preview"); }
  },
  noteMenu: () => activeInst()?.menu() ?? [],
};
let lastEditMode = "document";
export const workspace = workspace_;

// A changed shortcut reaches every open editor.
onBindingsChange(() => { const keys = editorKeyMap(); for (const e of pool.values()) e.inst.setKeys(keys); });
