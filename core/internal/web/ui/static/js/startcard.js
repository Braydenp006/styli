// "Where to next?": the first things to try, after the tour and from Help, until each is done (GettingStarted.swift).
// The apps' ink editor is left out: a computer shows handwriting but doesn't write it.
import { h } from "./dom.js";
import { icon, pathIcon } from "./icons.js";
import { getCommand, runCommand } from "./keys.js";
import { openToday } from "./daily.js";

const KEY = "styli.start.done";
const BRANCHES = [
  ["markdown", "See the Markdown editor", "M5 6h14M5 10h10M5 14h14M5 18h8", () => runCommand("file.newNote")],
  ["folder", "Make your first folder", "M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z", () => runCommand("file.newNoteInNewFolder")],
  ["daily", "Open today's daily note", "M5 5h14v15H5zM5 10h14M9 3v4M15 3v4", () => openToday()],
  ["importNotes", "Import notes from another app", "M12 4v11M7 10l5 5 5-5M5 20h14", () => runCommand("file.importNotes")],
  ["record", "Record your first meeting", "M12 4a2.5 2.5 0 0 1 2.5 2.5v5a2.5 2.5 0 0 1-5 0v-5A2.5 2.5 0 0 1 12 4zM6.5 11.5a5.5 5.5 0 0 0 11 0M12 17v3", () => runCommand("audire.record"), () => getCommand("audire.record")?.when()],
];

function done() {
  try { return new Set(JSON.parse(localStorage.getItem(KEY) || "[]")); } catch { return new Set(); }
}

/** Shows the card with what is left to try; [all] also shows what is done, ticked. Nothing left shows nothing. */
export function startCard({ all = false } = {}) {
  const ticked = done();
  const list = BRANCHES.filter(([id, , , , can]) => (all || !ticked.has(id)) && (!can || can()));
  if (!list.length) return;
  const row = ([id, label, path, run]) => h("li", {}, h("button", { class: "start-row", type: "button", onclick: () => {
    try { localStorage.setItem(KEY, JSON.stringify([...done().add(id)])); } catch { /* it is offered again */ }
    dlg.close();
    run();
  } }, ticked.has(id) ? icon("check", 20) : pathIcon(path, 20), h("span", {}, label), ticked.has(id) ? h("span", { class: "sr-only" }, "done") : null, icon("chevron", 16)));
  const dlg = h("dialog", { class: "dialog start-card", "aria-labelledby": "start-title" }, h("div", { class: "dialog-form" },
    h("h2", { id: "start-title" }, "Where to next?"),
    h("p", { class: "dialog-text" }, "Pick one to try. The Help menu keeps this list until each is done."),
    h("ul", { class: "start-list" }, list.map(row)),
    h("div", { class: "dialog-actions" }, h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => dlg.close() }, "Later"))));
  dlg.addEventListener("close", () => dlg.remove());
  document.body.append(dlg);
  dlg.showModal();
}
