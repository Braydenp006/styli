// The Atrium's Activity tab: what happened on this atrium, newest first, with
// a filter by kind. It is only a record; nothing here changes anything.
import { api, ApiError } from "../api.js";
import { h, setChildren } from "../dom.js";
import { relativeTime, fullDate } from "../time.js";
import { atriumTabs, soonButton } from "../atriumparts.js";

const KINDS = [["all", "Everything"], ["maid", "Cleanup"], ["device", "Devices"], ["browser", "Browsers"], ["conflict", "Conflicts"], ["zombie", "Zombie files"], ["rollback", "Rollbacks"], ["failed", "Failed changes"], ["ai", "AI reading"]];
let events = [];
let kind = "all";
let seq = 0;

const status = h("p", { class: "list-status", role: "status", "aria-live": "polite" });
const chips = h("div", { class: "act-chips", role: "group", "aria-label": "Show" });
const list = h("ul", { class: "trash-list act-list" });
export const element = h("section", { class: "trash-view" },
  h("header", { class: "fv-head" },
    h("div", { class: "fv-titles" }, h("h1", { class: "view-title" }, "Atrium")),
    h("div", { class: "fv-tools" }, soonButton("Phone notifications…"))),
  atriumTabs("activity"),
  h("p", { class: "view-sub" }, "What happened on this atrium. Nothing here holds the text of your notes."),
  chips, status, list);

export async function show() {
  document.title = "Activity — Styli";
  const mine = ++seq;
  status.textContent = "Loading…";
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
