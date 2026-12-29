// "Where to next?": the first things to try, at the end of the tour and from Help, until each is done (GettingStarted.swift).
// The apps' ink editor is left out: a computer shows handwriting but doesn't write it.
import { h } from "./dom.js";
import { icon, pathIcon } from "./icons.js";
import { getCommand, runCommand } from "./keys.js";
import { openToday } from "./daily.js";
import { href } from "./router.js";

const KEY = "styli.start.done";
const BRANCHES = [
  ["markdown", "See the Markdown editor", "M5 6h14M5 10h10M5 14h14M5 18h8", () => runCommand("file.newNote")],
  ["folder", "Make your first folder", "M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z", () => runCommand("file.newNoteInNewFolder")],
  ["daily", "Open today's daily note", "M5 5h14v15H5zM5 10h14M9 3v4M15 3v4", () => openToday()],
  ["importNotes", "Import notes from another app", "M12 4v11M7 10l5 5 5-5M5 20h14", () => runCommand("file.importNotes")],
  ["record", "Record your first meeting", "M12 2.5l3.5 2v7.5L12 15l-3.5-3V4.5zM5 10.5c0 4 3 7.5 7 7.5s7-3.5 7-7.5M12 18v3.5", () => runCommand("audire.record"), () => getCommand("audire.record")?.when()],
  ["pair", "Link another device", "M9 7H7a5 5 0 0 0 0 10h2M15 7h2a5 5 0 0 1 0 10h-2M8 12h8", () => { location.hash = href.pairDevice(); }],
];
const SEEN = new Set(["markdown", "daily"]); // done once opened; the rest when they have really been done (startDone)

function done() {
  try { return new Set(JSON.parse(localStorage.getItem(KEY) || "[]")); } catch { return new Set(); }
}

/** Ticks a row off: called where the thing itself is done. */
export function startDone(id) {
  try { localStorage.setItem(KEY, JSON.stringify([...done().add(id)])); } catch { /* it is offered again */ }
}

/** The rows left to try; [all] also gives the done ones, ticked. [before] runs before a row's own action. In
    For developers' [trial] of the tour every row shows, none done, and a click only runs [before]. */
export function startRows({ all = false, before = () => {}, trial = false } = {}) {
  const ticked = trial ? new Set() : done();
  return BRANCHES.filter(([id, , , , can]) => (all || !ticked.has(id)) && (!can || can())).map(([id, label, path, run]) => h("li", {}, h("button", { class: "start-row", type: "button", onclick: () => {
    if (SEEN.has(id) && !trial) startDone(id);
    before();
    if (!trial) run();
  } }, ticked.has(id) ? icon("check", 20) : pathIcon(path, 20), h("span", {}, label), ticked.has(id) ? h("span", { class: "sr-only" }, "done") : null, icon("chevron", 16))));
}

/** Shows them as a card. Nothing left shows nothing. */
export function startCard({ all = false } = {}) {
  const list = startRows({ all, before: () => dlg.close() });
  if (!list.length) return;
  const dlg = h("dialog", { class: "dialog start-card", "aria-labelledby": "start-title" }, h("div", { class: "dialog-form" },
    h("h2", { id: "start-title" }, "Where to next?"),
    h("p", { class: "dialog-text" }, "Pick one to try. The Help menu keeps this list until each is done."),
    h("ul", { class: "start-list" }, list),
    h("div", { class: "dialog-actions" }, h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => dlg.close() }, "Later"))));
  dlg.addEventListener("close", () => dlg.remove());
  document.body.append(dlg);
  dlg.showModal();
}
