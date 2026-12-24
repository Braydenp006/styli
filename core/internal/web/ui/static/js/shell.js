// The app itself: the tab bar (a left rail on a wide window, a bar along the
// bottom on a phone, like the tablet's), the views and routing. app.js loads it
// once the browser is signed in (or on a device, whose page needs no sign-in).
import { api, ApiError } from "./api.js";
import { h, setChildren } from "./dom.js";
import { icon } from "./icons.js";
import { href, onRouteChange } from "./router.js";
import * as vault from "./views/vault.js";
import * as trash from "./views/trash.js";
import * as dashboard from "./views/dashboard.js";
import * as nexus from "./views/nexus.js";
import { prefs } from "./prefs.js";
import { attentionItems } from "./attention.js";
import { defineCommand, handleKeydown, bindingOf, onBindingsChange } from "./keys.js";
import { defineEditorCommands } from "./editorkeys.js";
import { createMenuBar, commandItem } from "./views/menubar.js";
import { openPalette } from "./views/quickopen.js";
import { openQuickNote } from "./quicknote.js";
import { importDialog, offerImportOnce } from "./importnotes.js";
import { mountToasts } from "./toasts.js";
import { countNotes, offerCrashReport } from "./artcards.js";
import { startCard } from "./startcard.js";
import { offerUpdate } from "./updates.js";
import { inWindow, quitApp, lockWindow } from "./desktopapp.js";
import { moveLineElement } from "./atriummove.js";
import { mountRecordingBar, startRecording, markMoment, canRecordHere, recorder } from "./audire.js";

const app = document.getElementById("app");
const brand = h("a", { class: "brand", href: href.home(), "aria-label": "Styli, tabularium" },
  h("picture", {},
    h("source", { srcset: "/static/img/styli-mark-dark-bg.svg", media: "(prefers-color-scheme: dark)" }),
    h("img", { src: "/static/img/styli-mark-light-bg.svg", alt: "", width: "32", height: "32" })));
const pill = h("span", { class: "sty-pill", "aria-hidden": "true" });
const tabbar = h("nav", { class: "sty-bar tabbar", "aria-label": "Main" }, brand, pill);
const main = h("main", { id: "main", class: "main", tabindex: "-1" });
const shell = h("div", { class: "shell" }, tabbar, main);
// The menu bar is created further down, once the commands it lists exist.
let menubar = null;

let folders = [];
let route = { name: "home" };
let counts = { trash: 0, atrium: 0 };

// [tab, label, icon, where it goes, the routes that belong to it]
const TABS = [
  ["tabularium", "Tabularium", "library", href.home(), ["home", "folder", "note", "history"]],
  ["nexus", "Nexus", "nexus", href.nexus(), ["nexus"]],
  ["audire", "Audire", "audire", href.audire(), ["audire"]],
  ["trash", "Trash", "trash", href.trash(), ["trash"]],
  ["atrium", "Atrium", "atrium", href.dashboard(), ["dashboard", "conflicts", "activity"]],
  ["settings", "Settings", "settings", href.settings(), ["settings"]],
];

const tabEls = new Map();
for (const [key, label, ic, to] of TABS) {
  const el = h("a", { class: "sty-tab", href: to, "data-tab": key }, icon(ic, 24), h("span", {}, label));
  tabEls.set(key, el);
  tabbar.append(el);
}

// ---- commands: everything the app can do, with a key that can be changed in Settings ----
const ws = vault.workspace;
const go = (to) => () => { location.hash = to; };
const def = (id, label, group, keys, run, when) => defineCommand({ id, label, group, keys, run, when });
def("file.newNote", "New note", "File", "Mod+n", () => ws.newNote());
def("file.quickNote", "Quick note", "File", "Mod+Alt+n", () => openQuickNote());
def("file.newNoteInNewFolder", "New note in a new folder", "File", "Mod+Shift+n", () => ws.newNote({ newFolder: true }));
def("file.importNotes", "Import notes…", "File", null, () => importDialog());
def("file.closeTab", "Close tab", "File", "Mod+w", () => ws.closeTab(), ws.hasActive);
def("nav.quickOpen", "Go to note…", "Go", "Mod+p", () => openPalette());
def("nav.commands", "Command palette", "Go", "Mod+Shift+p", () => openPalette({ commands: true }));
def("nav.search", "Search all notes", "Go", "Mod+Shift+f", () => ws.search());
def("nav.nextTab", "Next tab", "Go", "Mod+Alt+ArrowRight", () => ws.nextTab(), ws.hasTabs);
def("nav.prevTab", "Previous tab", "Go", "Mod+Alt+ArrowLeft", () => ws.prevTab(), ws.hasTabs);
def("nav.moveTabLeft", "Move the tab left", "Go", "Mod+Shift+PageUp", () => ws.moveTab(-1), ws.hasActive);
def("nav.moveTabRight", "Move the tab right", "Go", "Mod+Shift+PageDown", () => ws.moveTab(1), ws.hasActive);
def("nav.tabularium", "Go to the Tabularium", "Go", "Alt+1", go(href.home()));
def("nav.nexus", "Go to the Nexus", "Go", "Alt+2", go(href.nexus()));
def("nav.audire", "Go to Audire", "Go", "Alt+3", go(href.audire()));
def("audire.record", "New recording", "File", null, () => startRecording(), canRecordHere);
def("audire.mark", "Mark this moment in the recording", "Writing", null, () => markMoment(), () => !!recorder()?.live);
def("nav.trash", "Go to the trash", "Go", "Alt+4", go(href.trash()));
def("nav.atrium", "Go to the Atrium", "Go", "Alt+5", go(href.dashboard()));
def("nav.settings", "Go to Settings", "Go", "Alt+6", go(href.settings()));
def("nav.focusTree", "Focus the folders", "Go", "Mod+Shift+e", () => ws.focusTree());
def("nav.focusList", "Focus the list of notes", "Go", "Mod+Shift+l", () => ws.focusList());
def("view.toggleTree", "Show or hide the folders", "View", "Mod+\\", () => ws.toggleTree());
def("view.split", "Split view: open beside, or close the split", "View", "Mod+Shift+\\", () => ws.toggleSplit(), () => ws.hasActive() || ws.isSplit());
def("view.markdown", "Switch between Document and Markdown", "View", "Mod+Shift+m", () => ws.toggleMarkdown(), ws.hasNote);
def("view.read", "Switch to Read, and back", "View", "Mod+Shift+r", () => ws.toggleRead(), ws.hasNote);
def("view.modeDocument", "Document view", "View", null, () => ws.setMode("document"), ws.hasNote);
def("view.modeMarkdown", "Markdown view", "View", null, () => ws.setMode("markdown"), ws.hasNote);
def("view.modeRead", "Read view", "View", null, () => ws.setMode("preview"), ws.hasNote);
// Only the atrium pairs devices; a device's /api/sync answers, the atrium's says not_device.
let isAtrium = false;
api.get("/api/sync").catch((err) => { isAtrium = err instanceof ApiError && err.code === "not_device"; });
def("devices.pair", "Pair new device", "File", null, go(href.pairDevice()), () => isAtrium);
def("help.start", "Where to next?", "Help", null, () => startCard({ all: true }));
def("help.shortcuts", "Keyboard shortcuts", "Help", "F1", go("#/settings/keys"));
defineEditorCommands((name, arg) => ws.exec(name, arg), ws.hasNote);
document.addEventListener("keydown", handleKeydown, true);

const modeItem = (id, mode) => commandItem(id, { checked: ws.mode() === mode });
menubar = createMenuBar({
  openPalette: () => openPalette(),
  quickNote: () => openQuickNote(),
  menus: [
    { label: "File", items: () => [commandItem("file.newNote"), commandItem("file.quickNote"), commandItem("file.newNoteInNewFolder"), commandItem("file.importNotes"), ...(canRecordHere() ? [commandItem("audire.record")] : []), { separator: true }, commandItem("file.closeTab"), { separator: true }, commandItem("nav.quickOpen"),
      ...(isAtrium ? [{ separator: true }, commandItem("devices.pair")] : []),
      ...(inWindow ? [{ separator: true }, ...(isAtrium ? [{ label: "Lock Styli", onSelect: lockWindow }] : []), { label: "Quit Styli", onSelect: quitApp }] : [])] },
    { label: "Edit", items: () => [
      commandItem("editor.undo"), commandItem("editor.redo"), { separator: true },
      commandItem("editor.bold"), commandItem("editor.italic"), commandItem("editor.strike"), commandItem("editor.code"), commandItem("editor.link"), { separator: true },
      { label: "Paragraph style", items: ["editor.h0", "editor.h1", "editor.h2", "editor.h3"].map((id) => commandItem(id)) },
      { label: "Lists and quotes", items: ["editor.bullet", "editor.number", "editor.task", "editor.quote"].map((id) => commandItem(id)) },
      { separator: true }, commandItem("nav.search"),
    ] },
    { label: "View", items: () => [
      commandItem("view.toggleTree"), commandItem("view.split"), { separator: true },
      modeItem("view.modeDocument", "document"), modeItem("view.modeMarkdown", "markdown"), modeItem("view.modeRead", "preview"),
      { separator: true }, ...(ws.hasNote() ? [{ label: "This note", items: ws.noteMenu() }] : []),
    ] },
    { label: "Go", items: () => [
      commandItem("nav.tabularium"), commandItem("nav.nexus"), commandItem("nav.audire"), commandItem("nav.trash"), commandItem("nav.atrium"), commandItem("nav.settings"), { separator: true },
      commandItem("nav.nextTab"), commandItem("nav.prevTab"), commandItem("nav.moveTabLeft"), commandItem("nav.moveTabRight"), { separator: true }, commandItem("nav.quickOpen"), commandItem("nav.commands"), commandItem("nav.focusTree"), commandItem("nav.focusList"),
    ] },
    { label: "Help", items: () => [commandItem("help.start"), commandItem("help.shortcuts")] },
  ],
});
const syncJump = () => { menubar.refreshJump(bindingOf("nav.quickOpen")); menubar.refreshQuick(bindingOf("file.quickNote")); };
onBindingsChange(syncJump);
syncJump();
// The first thing Tab reaches: past the menu bar and the tabs, straight to the page (focus, not the address: the address is the route).
const skip = h("a", { class: "skip-link", href: "#", onclick: (e) => { e.preventDefault(); main.focus(); } }, "Skip to content");
setChildren(app, skip, menubar.element, moveLineElement(), shell); // the line says when the atrium moves

// Dropping notes on the Trash tab asks to delete them (the dialog still asks, so a slip loses nothing).
const trashTab = tabEls.get("trash");
trashTab.addEventListener("dragover", (e) => {
  if (![...e.dataTransfer.types].includes("application/x-styli-notes")) return;
  e.preventDefault();
  e.dataTransfer.dropEffect = "move";
  trashTab.classList.add("is-drop");
});
trashTab.addEventListener("dragleave", () => trashTab.classList.remove("is-drop"));
trashTab.addEventListener("drop", (e) => {
  trashTab.classList.remove("is-drop");
  const raw = e.dataTransfer.getData("application/x-styli-notes");
  if (!raw) return;
  e.preventDefault();
  try {
    document.dispatchEvent(new CustomEvent("styli:trash-drop", { detail: JSON.parse(raw).filter((x) => typeof x === "string") }));
  } catch { /* not ours */ }
});

// The honey pill slides to the tab that is open.
let pillPlaced = false;
function movePill() {
  const active = tabbar.querySelector(".sty-tab.is-active");
  if (!active) { pill.style.opacity = "0"; return; }
  pill.style.opacity = "1";
  pill.style.width = active.offsetWidth + "px";
  pill.style.height = active.offsetHeight + "px";
  pill.style.transition = pillPlaced ? "" : "none"; // the first placement does not slide in from the corner
  pill.style.transform = `translate(${active.offsetLeft}px, ${active.offsetTop}px)`;
  if (!pillPlaced) requestAnimationFrame(() => { pill.style.transition = ""; });
  pillPlaced = true;
}
window.addEventListener("resize", movePill);
document.fonts?.ready.then(movePill);

function drawTabs() {
  const here = TABS.find((t) => t[4].includes(route.name))?.[0];
  for (const [key, label] of TABS.map((t) => [t[0], t[1]])) {
    const el = tabEls.get(key);
    el.classList.toggle("is-active", key === here);
    if (key === here) el.setAttribute("aria-current", "page"); else el.removeAttribute("aria-current");
    for (const old of el.querySelectorAll(".sty-tab-badge, .sty-tab-count")) old.remove();
    const n = key === "trash" ? counts.trash : key === "atrium" ? counts.atrium : 0;
    if (n) {
      el.append(h("span", { class: "sty-tab-badge", "aria-hidden": "true" }, n > 99 ? "99+" : String(n)));
      el.append(h("span", { class: "sr-only sty-tab-count" }, `, ${n} ${key === "trash" ? (n === 1 ? "item" : "items") : (n === 1 ? "thing needs" : "things need") + " your attention"}`));
    }
  }
  movePill();
}

// The Atrium tab shows how many things on the atrium need a decision, and how
// many notes are flagged after a merge.
let attentionCount = 0;
let conflictCount = 0;
const setAtrium = () => { counts.atrium = attentionCount + conflictCount; drawTabs(); };
async function refreshAttention() {
  try {
    const [status, missing] = await Promise.all([api.get("/api/status"), api.get("/api/missing")]);
    attentionCount = attentionItems({ run: status.last_maid_run, missing: missing.missing, failed: status.failed_commits, recovery: status.recovery, rollback: status.rollback }).length;
    setAtrium();
    if (route.name !== "note") { // never over what someone is writing
      countNotes(status.hub?.notes);
      if (inWindow) offerUpdate();
    }
  } catch {
    // keep the old number; the dashboard shows the real error if there is one
  }
}
document.addEventListener("attention-changed", refreshAttention);
document.addEventListener("attention-count", (e) => {
  if (e.detail !== attentionCount) { attentionCount = e.detail; setAtrium(); }
});
setInterval(() => { if (document.visibilityState === "visible") refreshAttention(); }, 60000);

async function refreshTrashCount() {
  try {
    counts.trash = (await api.get("/api/trash?count=1")).count;
    drawTabs();
  } catch {
    // leave the old number; the trash screen shows the real error if there is one
  }
}
document.addEventListener("trash-changed", () => { refreshTrashCount(); refreshAttention(); }); // recovery candidates count as attention

async function refreshConflictCount() {
  try {
    conflictCount = (await api.get("/api/conflicts?count=1")).count;
    setAtrium();
  } catch {
    // leave the old number; the Conflicts screen shows the real error
  }
}
document.addEventListener("conflicts-refresh", refreshConflictCount);
document.addEventListener("conflicts-changed", (e) => { conflictCount = e.detail; setAtrium(); });
setInterval(() => { if (document.visibilityState === "visible") refreshConflictCount(); }, 60000);

function simpleView(...children) {
  main.classList.remove("main--bleed");
  document.title = "Styli";
  setChildren(main, ...children);
}

function drawMain() {
  if (route.name === "notfound") {
    return simpleView(h("div", { class: "empty" }, h("h2", {}, "Nothing here"), h("p", {}, "That page doesn't exist. Use the tabs to find your notes.")));
  }
  main.classList.add("main--bleed"); // notes, folders and pages all live in the workspace, as tabs
  if (main.firstChild !== vault.element) setChildren(main, vault.element);
  vault.show(route);
}

async function refreshFolders() {
  try {
    folders = (await api.get("/api/folders")).folders;
    document.dispatchEvent(new CustomEvent("folders-changed"));
  } catch (err) {
    if (!(err instanceof ApiError)) throw err;
    // The note list shows its own error with a retry button; the tabs just keep what they had.
  }
}

vault.init({ refreshFolders, folders: () => folders });
trash.init({ refreshFolders, folders: () => folders });
dashboard.init({ refreshFolders });

// Moving away from a note first saves it. If it can't be saved, the person
// stays where they are with their text intact, and the address goes back.
let firstRoute = true;
let routeSeq = 0;
let shownHash = location.hash;
onRouteChange(async (r) => {
  const seq = ++routeSeq;
  const allowed = await vault.canLeave(r);
  if (seq !== routeSeq) return; // the person already went somewhere else
  if (!allowed) {
    history.replaceState(null, "", shownHash || "#/");
    return;
  }
  shownHash = location.hash;
  const leftNote = route.name === "note" && r.name !== "note";
  route = r;
  if (leftNote) refreshAttention(); // a milestone reached while writing shows now
  if (r.name === "nexus" && !prefs.get().nexusUsed) prefs.set({ nexusUsed: true });
  drawTabs();
  drawMain();
  if (!firstRoute) main.focus({ preventScroll: true });
  firstRoute = false;
});
refreshFolders();
refreshTrashCount();
refreshConflictCount();
refreshAttention();
if (inWindow) offerCrashReport();
mountToasts(); // the notification stack in the top right, mounted once
mountRecordingBar(); // the desktop app's recording bar, on every screen while recording
offerImportOnce(); // the first time this device opens the app: bring notes over from another app?
// For someone who uses the Nexus, it loads and settles its map in the background once the app is idle, so it is
// ready when opened. Building it costs a pass over every note, so a browser that never opened it does not.
if (prefs.get().nexusUsed) (window.requestIdleCallback || ((f) => setTimeout(f, 1000)))(() => nexus.view());
