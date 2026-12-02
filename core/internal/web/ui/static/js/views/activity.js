// The Atrium's Activity tab: what happened on this atrium, newest first, with
// a filter by kind, and above it what the AI moved on this atrium's behalf.
// The feed is only a record; the moves card is the one place that undoes.
import { api, ApiError } from "../api.js";
import { h, setChildren } from "../dom.js";
import { relativeTime, fullDate } from "../time.js";
import { atriumTabs, soonButton } from "../atriumparts.js";
import { moveText } from "./notebook.js";

const KINDS = [["all", "Everything"], ["maid", "Cleanup"], ["device", "Devices"], ["browser", "Browsers"], ["conflict", "Conflicts"], ["zombie", "Zombie files"], ["rollback", "Rollbacks"], ["failed", "Failed changes"], ["ai", "AI reading"]];
let events = [];
let moves = [];
let kind = "all";
let seq = 0;

const status = h("p", { class: "list-status", role: "status", "aria-live": "polite" });
const chips = h("div", { class: "act-chips", role: "group", "aria-label": "Show" });
const list = h("ul", { class: "trash-list act-list" });
const moveList = h("ul", { class: "act-moves" });
const movesCard = h("section", { class: "act-card", "aria-labelledby": "act-moves-title", hidden: true },
  h("h2", { class: "act-card-title", id: "act-moves-title" }, "Moved by the AI"),
  h("p", { class: "act-card-sub" }, "Notes the AI filed somewhere else. Undo puts a note back where it was and keeps it there."),
  moveList);
export const element = h("section", { class: "trash-view" },
  h("header", { class: "fv-head" },
    h("div", { class: "fv-titles" }, h("h1", { class: "view-title" }, "Atrium")),
    h("div", { class: "fv-tools" }, soonButton("Phone notifications…"))),
  atriumTabs("activity"),
  h("p", { class: "view-sub" }, "What happened on this Atrium. Nothing here holds the text of your notes."),
  movesCard,
  chips, status, list);

export async function show() {
  document.title = "Activity — Styli";
  const mine = ++seq;
  status.textContent = "Loading…";
  loadMoves(mine);
  try {
    const res = await api.get("/api/activity");
    if (mine !== seq) return;
    events = res.events;
    draw();
  } catch (err) {
    if (mine !== seq) return;
    status.textContent = "";
    setChildren(list, h("li", { class: "banner banner--danger", role: "alert" },
      err instanceof ApiError ? err.message : "Couldn't load the activity.",
      h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: show }, "Try again")));
  }
}

// The moves are looked at once, with the feed; nothing here polls. A failure leaves the card out rather than
// standing in the way of the feed.
async function loadMoves(mine) {
  try {
    const res = await api.get("/api/ai/moves");
    if (mine !== seq) return;
    moves = Array.isArray(res.moves) ? res.moves : [];
  } catch {
    if (mine !== seq) return;
    moves = [];
  }
  drawMoves();
}

function drawMoves() {
  movesCard.hidden = !moves.length;
  setChildren(moveList, moves.map((m) => moveRow(m)));
}

const stampOf = (at) => (typeof at === "number" && Number.isFinite(at) ? new Date(at * 1000).toISOString() : "");

function moveRow(m) {
  const when = stampOf(m?.at);
  const error = h("p", { class: "field-error act-move-error", role: "alert", hidden: true });
  const label = moveText(m);
  let action;
  if (m?.undone) {
    action = h("span", { class: "act-move-undone" }, "Undone");
  } else {
    const undo = h("button", { class: "sty-btn sty-btn--secondary act-move-undo", type: "button", "aria-label": `Undo: ${label}` }, "Undo");
    undo.addEventListener("click", () => undoMove(m, undo, error));
    action = undo;
  }
  return h("li", { class: "act-move" },
    h("span", { class: "act-move-text" }, label),
    h("time", { class: "note-item-meta", datetime: when, title: when ? fullDate(when) : "" }, relativeTime(when)),
    action,
    error);
}

async function undoMove(m, button, error) {
  if (button.disabled) return;
  button.disabled = true;
  error.textContent = "";
  error.hidden = true;
  try {
    await api.post(`/api/ai/moves/${encodeURIComponent(m.id)}/undo`);
    await loadMoves(seq);
  } catch (err) {
    button.disabled = false;
    error.textContent = err instanceof ApiError ? err.message : "That move could not be undone.";
    error.hidden = false;
  }
}

function draw() {
  setChildren(chips, KINDS.map(([k, label]) =>
    h("button", { class: "sty-chip", type: "button", "aria-pressed": String(k === kind), onclick: () => { kind = k; draw(); } }, label)));
  const shown = events.filter((e) => kind === "all" || e.kind === kind);
  status.textContent = shown.length ? `${shown.length} ${shown.length === 1 ? "event" : "events"}` : "";
  if (!shown.length) {
    setChildren(list, h("li", { class: "empty" }, h("h2", {}, "Nothing yet"),
      h("p", {}, events.length ? "No events of this kind." : "Cleanups, devices pairing, sign-ins and conflicts will show up here.")));
    return;
  }
  setChildren(list, shown.map((e) =>
    h("li", { class: "trash-item act-item" },
      h("span", { class: "act-kind act-kind--" + e.kind }, (KINDS.find(([k]) => k === e.kind) || [, e.kind])[1]),
      h("span", { class: "act-text" }, e.text),
      h("time", { class: "note-item-meta", datetime: e.time, title: fullDate(e.time) }, relativeTime(e.time)))));
}
