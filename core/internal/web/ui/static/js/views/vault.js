// The Tabularium tab: the folder tree, and beside it either a folder (its
// covers and a list of what is in it) or open notes. Notes open in tabs, each
// with its own editor, undo history and save state, kept alive while you look at
// another one; a second note can be shown beside the first (split view).
// The address says which note is in front (#/note/<id>); the tabs and the
// split are remembered on this device.
import { calm } from "../a11y.js";
import { api, ApiError } from "../api.js";
import { h, setChildren } from "../dom.js";
import { icon } from "../icons.js";
import { showMenu } from "../menu.js";
import { href } from "../router.js";
import { fullDate } from "../time.js";
import { showToast } from "../toast.js";
import { PRACTICE } from "../tour.js";
import { prefs } from "../prefs.js";
import { dirname } from "../folders.js";
import { createNotePane } from "./note.js";
import { createHistoryPane } from "./history.js";
import { createPdfPane } from "./pdfview.js";
import { createFolderView } from "./folderview.js";
import { createFolderTree } from "./foldertree.js";
import { slideTabs } from "../atriumparts.js";
import * as trashPage from "./trash.js";
import * as conflictsPage from "./conflicts.js";
import * as activityPage from "./activity.js";
import * as dashboardPage from "./dashboard.js";
import * as settingsPage from "./settings.js";
import * as nexus from "./nexus.js";
import * as audirePage from "./audire.js";
import { onBindingsChange } from "../keys.js";
import { editorKeyMap } from "../editorkeys.js";

let app = { refreshFolders() {}, folders: () => [] };
let folder = ""; // the folder last shown, for "back"
let pendingEdit = null; // a note just created: open it in the editor
let activeId = null; // the note in front
let sideId = null; // the note beside it (split view), if any
let view = "list";
const pool = new Map(); // tab key -> { inst, wrap, opened } for a note, { page, wrap, opened } for a page

// The Atrium is one tab: Overview, Conflicts and Activity show in place of one another.
const ATRIUM = "@dashboard";
const atriumPages = { dashboard: dashboardPage, conflicts: conflictsPage, activity: activityPage };
let atriumPage = "dashboard"; // the one last shown, so the tab comes back to it
let atriumShown = null; // the Atrium page on screen last, for the tab slide
const atrium = {
  element: h("div", { class: "atrium-page" }),
  show(route) {
    if (route) atriumPage = route.name;
    const page = atriumPages[atriumPage];
    if (atrium.element.firstChild !== page.element) setChildren(atrium.element, page.element);
    page.show();
    slideTabs(page.element, atriumShown, atriumPage);
    atriumShown = atriumPage;
  },
};

// Besides notes, these open as tabs too, so any of them can sit beside a note in a split.
const PAGES = {
  "@settings": { title: "Settings", mod: settingsPage, to: () => href.settings() },
  "@trash": { title: "Trash", mod: trashPage, to: () => href.trash() },
  [ATRIUM]: { title: "Atrium", mod: atrium, to: () => href[atriumPage]() },
  "@nexus": { title: "Nexus", mod: nexus.page, to: () => href.nexus() },
  "@audire": { title: "Audire", mod: audirePage, to: () => href.audire() },
};
const isPage = (key) => key.startsWith("@");
const hrefFor = (key) => (isPage(key) ? PAGES[key].to() : href.note(key));
export const pageKey = (route) => ({ settings: "@settings", trash: "@trash", dashboard: ATRIUM, conflicts: ATRIUM, activity: ATRIUM, nexus: "@nexus", audire: "@audire" })[route.name] || null;
let tabs = prefs.get().tabs.filter((k) => !isPage(k) || PAGES[k]);

const wide = () => window.matchMedia("(min-width: 900px)").matches;

// ---- the folder tree and its drawer ----
let narrowTree = false; // on a narrow window the tree is a drawer, shut until asked for
function toggleTree() {
  if (wide()) prefs.set({ treeHidden: !prefs.get().treeHidden });
  else narrowTree = !narrowTree;
  drawLayout();
}
// The folders only show when they matter: beside a folder or a note, not beside Settings or the Trash.
function treeRelevant() {
  if (view !== "note") return true;
  const split = sideId && wide();
  return [activeId, split ? sideId : null].some((k) => k && !isPage(k));
}
function applyTree() {
  const shown = (wide() ? !prefs.get().treeHidden : narrowTree) && treeRelevant();
  element.classList.toggle("tree-shown", shown);
  tree.element.hidden = !shown;
}
function drawLayout() {
  applyTree();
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
  pinsChanged: () => tree.reload(), // called after the list loads, so notes made, moved or trashed show in the tree
};
const tab = createFolderView(shared);
const tree = createFolderTree(shared);
document.addEventListener("folders-changed", () => tree.reload());
window.matchMedia("(min-width: 900px)").addEventListener("change", drawLayout);

// ---- one note pane per open note ----
const treeTitles = new Map(); // note id -> the title it had at its last save, so a save that keeps it changes nothing
function hostFor(id) {
  return {
    folders: () => app.folders(),
    toggleTree,
    listHref: () => (folder ? href.folder(folder) : href.home()),
    noteChanged(_id, patch) {
      if (patch.title) prefs.seen([{ id, title: patch.title, path: "Note" }]);
      drawTabs();
      // The tree shows titles only: a save that keeps the title does not fetch the whole list again.
      if (patch.title !== undefined && treeTitles.get(id) !== patch.title) {
        treeTitles.set(id, patch.title);
        tree.reload();
      }
    },
    noteShown(n) {
      const path = n.path || n.files?.[0]?.path || "";
      prefs.seen([{ id: n.id, title: n.title, path: path || "Note" }]); // so Recent, Pinned and the tabs can name it
      if (!treeTitles.has(n.id)) treeTitles.set(n.id, n.title);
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
  applyTree();
}

// ---- the tab strip ----
// The tabs are a tablist of their own (one may hold only tabs); New note and Close split follow it in the strip.
const tabList = h("div", { class: "tabstrip-tabs", role: "tablist", "aria-label": "Open notes" });
const strip = h("div", { class: "tabstrip", hidden: true }, tabList);
const titleOf = (id) => (isPage(id) ? PAGES[id].title : prefs.get().titles[id] || "Note");

const TAB_TYPE = "application/x-styli-tab";
let dragging = false;

const tabEls = new Map(); // key -> its <div class="tab">, kept between draws so tabs can slide, grow and shrink
let tabsDrawn = false; // the first draw (restoring the tabs) does not animate
const plus = h("button", { class: "tab-new", type: "button", "aria-label": "New note", title: "New note", onclick: () => workspace_.newNote() }, icon("plus", 16));
const splitBtn = h("button", { class: "tab-split", type: "button", onclick: () => closeSide() }, icon("close", 14), "Close split");

// Puts a tab before or after another. The strip animates the move.
function moveTab(key, targetKey, after = false) {
  if (key === targetKey || !tabs.includes(key) || !tabs.includes(targetKey)) return;
  tabs = tabs.filter((k) => k !== key);
  tabs.splice(tabs.indexOf(targetKey) + (after ? 1 : 0), 0, key);
  prefs.set({ tabs });
  drawTabs();
}
function moveToEnd(key) {
  if (!tabs.includes(key)) return;
  tabs = [...tabs.filter((k) => k !== key), key];
  prefs.set({ tabs });
  drawTabs();
}

function makeTab(id) {
  const main = h("button", { class: "tab-main", type: "button", role: "tab" });
  main.addEventListener("click", (e) => {
    if (e.ctrlKey || e.metaKey) return openSide(id);
    location.hash = hrefFor(id);
  });
  main.addEventListener("auxclick", (e) => { if (e.button === 1) { e.preventDefault(); closeTab(id); } });
  main.addEventListener("contextmenu", (e) => {
    e.preventDefault();
    const i = tabs.indexOf(id);
    showMenu([
      { label: "Open to the side", icon: "panel", disabled: id === activeId || !wide(), onSelect: () => openSide(id) },
      { label: "Move left", disabled: i <= 0, onSelect: () => moveTab(id, tabs[i - 1]) },
      { label: "Move right", disabled: i < 0 || i >= tabs.length - 1, onSelect: () => moveTab(id, tabs[i + 1], true) },
      { separator: true },
      { label: "Close", icon: "close", onSelect: () => closeTab(id) },
      { label: "Close others", disabled: tabs.length < 2, onSelect: async () => { for (const other of tabs.filter((x) => x !== id)) if (!(await closeTab(other, { stay: true }))) break; } },
    ], { x: e.clientX, y: e.clientY });
  });
  // For the pointer only: a tablist may hold only tabs, so keyboards and screen readers close a tab with Ctrl+W or its menu.
  const close = h("button", { class: "tab-close", type: "button", tabindex: "-1", "aria-hidden": "true", onclick: () => closeTab(id) }, icon("close", 14));
  const el = h("div", { class: "tab", draggable: "true", "data-tab": id }, main, close);
  el.addEventListener("dragstart", (e) => {
    e.dataTransfer.setData(TAB_TYPE, id);
    e.dataTransfer.effectAllowed = "move";
    dragging = true;
    document.body.classList.add("is-tab-dragging");
    requestAnimationFrame(() => el.classList.add("is-lifted"));
  });
  el.addEventListener("dragend", () => {
    dragging = false;
    document.body.classList.remove("is-tab-dragging");
    el.classList.remove("is-lifted");
    for (const t of strip.querySelectorAll(".drop-before, .drop-after")) t.classList.remove("drop-before", "drop-after");
  });
  // Over the left half of a tab it goes before it, over the right half after it.
  el.addEventListener("dragover", (e) => {
    if (![...e.dataTransfer.types].includes(TAB_TYPE)) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = "move";
    const r = el.getBoundingClientRect();
    const after = e.clientX > r.left + r.width / 2;
    el.classList.toggle("drop-before", !after);
    el.classList.toggle("drop-after", after);
  });
  el.addEventListener("dragleave", () => el.classList.remove("drop-before", "drop-after"));
  el.addEventListener("drop", (e) => {
    const after = el.classList.contains("drop-after");
    el.classList.remove("drop-before", "drop-after");
    const key = e.dataTransfer.getData(TAB_TYPE);
    if (!key) return;
    e.preventDefault();
    e.stopPropagation();
    moveTab(key, id, after);
  });
  return el;
}

// Dropping on the empty part of the strip puts the tab last.
strip.addEventListener("dragover", (e) => { if (e.target === strip && [...e.dataTransfer.types].includes(TAB_TYPE)) e.preventDefault(); });
strip.addEventListener("drop", (e) => {
  const key = e.dataTransfer.getData(TAB_TYPE);
  if (key && (e.target === strip || e.target === plus)) { e.preventDefault(); moveToEnd(key); }
});

function drawTabs() {
  strip.hidden = tabs.length === 0;
  const animate = tabsDrawn && !calm();
  const before = new Map([...tabEls].map(([k, el]) => [k, el.getBoundingClientRect().left]));

  // Tabs that are gone shrink away, then leave the page.
  for (const [key, el] of tabEls) {
    if (tabs.includes(key)) continue;
    tabEls.delete(key);
    el.inert = true;
    if (!animate) { el.remove(); continue; }
    const w = el.getBoundingClientRect().width;
    el.style.overflow = "hidden";
    el.animate([{ maxWidth: w + "px", opacity: 1 }, { maxWidth: "0px", opacity: 0 }], { duration: 170, easing: "ease-in" }).finished.then(() => el.remove(), () => el.remove());
  }

  // New tabs grow in; every tab is brought up to date and put in order.
  let prev = null;
  for (const key of tabs) {
    let el = tabEls.get(key);
    const fresh = !el;
    if (fresh) { el = makeTab(key); tabEls.set(key, el); }
    const on = key === activeId && view !== "list";
    const side = key === sideId;
    const e = pool.get(key);
    const dirty = e?.inst ? e.inst.isDirty() : e?.page?.mod?.isDirty?.();
    el.classList.toggle("is-active", on);
    el.classList.toggle("is-side", side);
    const main = el.firstChild;
    main.setAttribute("aria-selected", String(on));
    main.title = titleOf(key);
    const label = titleOf(key);
    const sig = (dirty ? "•" : "") + (side ? "▯" : "") + label;
    if (main.dataset.sig !== sig) {
      main.dataset.sig = sig;
      setChildren(main, dirty ? h("span", { class: "tab-dot", title: "Not saved yet" }) : null, side ? icon("panel", 14) : null, h("span", { class: "tab-title" }, label));
    }
    el.lastChild.setAttribute("aria-label", `Close ${label}`);
    const wantAfter = prev ? prev.nextSibling : tabList.firstChild;
    if (el !== wantAfter || el.parentNode !== tabList) tabList.insertBefore(el, wantAfter);
    if (fresh && animate) {
      el.style.overflow = "hidden";
      el.animate([{ maxWidth: "0px", opacity: 0 }, { maxWidth: "220px", opacity: 1 }], { duration: 190, easing: "ease-out" }).finished.then(() => { el.style.overflow = ""; }, () => { el.style.overflow = ""; });
    }
    prev = el;
  }
  // The new-tab and split buttons stay at the end.
  if (plus.parentNode !== strip) tabList.after(plus);
  if (sideId && wide()) strip.append(splitBtn); else splitBtn.remove();

  // Tabs that moved slide from where they were.
  if (animate) {
    for (const [key, el] of tabEls) {
      if (!before.has(key)) continue;
      const dx = before.get(key) - el.getBoundingClientRect().left;
      if (Math.abs(dx) > 1) el.animate([{ transform: `translateX(${dx}px)` }, { transform: "none" }], { duration: 170, easing: "cubic-bezier(.3,.9,.3,1)" });
    }
  }
  tabsDrawn = true;
}
// Keeps the "not saved yet" dots honest. It redraws only when a dot would change: a redraw measures every tab.
let lastDots = "";
setInterval(() => {
  if (document.visibilityState !== "visible" || !tabs.length) return;
  const dots = tabs.map((key) => {
    const e = pool.get(key);
    return (e?.inst ? e.inst.isDirty() : e?.page?.mod?.isDirty?.()) ? "1" : "0";
  }).join("");
  if (dots !== lastDots) { lastDots = dots; drawTabs(); }
}, 800);

function addTab(id) {
  if (tabs.includes(id)) return;
  tabs.push(id);
  if (id !== PRACTICE) prefs.set({ tabs }); // the tour's practice note is closed with it (below), and never remembered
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
  // With nothing beside the open tab there is no "here" to drop on, so the left half stays quiet.
  const accepts = () => where === "right" || !!(sideId && wide());
  el.addEventListener("dragover", (e) => { if (accepts() && [...e.dataTransfer.types].includes(TAB_TYPE)) { e.preventDefault(); el.classList.add("is-drop"); } });
  el.addEventListener("dragleave", () => el.classList.remove("is-drop"));
  el.addEventListener("drop", (e) => {
    el.classList.remove("is-drop");
    const key = e.dataTransfer.getData(TAB_TYPE);
    if (!key || !tabs.includes(key) || !accepts()) return;
    e.preventDefault();
    dragging = false;
    document.body.classList.remove("is-tab-dragging");
    dropTabOn(where, key);
  });
  return el;
}
const pdfView = createPdfPane();
const noteScreen = h("div", { class: "note-screen" }, panes, h("div", { class: "split-drop" }, dropArea("left", "Open here"), dropArea("right", "Open beside")));
const workspaceEl = h("div", { class: "workspace" }, strip, tab.element, noteScreen, historyView.pane, pdfView.pane);
// data-view says what is on screen: a folder, a note, or a note's version history.
export const element = h("div", { class: "vault", "data-view": "list" }, tree.element, workspaceEl);
drawLayout();
drawTabs();

export function init(callbacks) {
  app = callbacks;
}

document.addEventListener("styli:practice-over", () => dropTab(PRACTICE, { stay: true }));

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
    historyView.show(route.id, route.version);
    return;
  }
  if (route.name === "pdf") {
    view = "pdf";
    element.dataset.view = "pdf";
    drawPanes();
    pdfView.show(route.id, route.file, prefs.get().titles?.[route.id] || "PDF");
    return;
  }
  const page = pageKey(route);
  if (page) {
    view = "note";
    element.dataset.view = "note";
    // Choosing a page of an Atrium shown beside a note keeps the note in view.
    if (sideId === page) sideId = page === ATRIUM && activeId !== page ? activeId : null;
    activeId = page;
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
    if (route.id !== PRACTICE) prefs.opened(route.id);
    tree.draw();
    ensureOpen(route.id, edit);
    if (route.page) entry(route.id).inst.goToPage?.(route.page); // from a search hit inside a notebook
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
  moveTab(d) {
    const i = tabs.indexOf(activeId);
    const j = i + d;
    if (i < 0 || j < 0 || j >= tabs.length) return;
    moveTab(activeId, tabs[j], d > 0);
  },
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
onBindingsChange(() => { const keys = editorKeyMap(); for (const e of pool.values()) e.inst?.setKeys?.(keys); });
