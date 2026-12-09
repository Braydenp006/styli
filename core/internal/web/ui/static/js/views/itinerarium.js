// The Itinerarium tab: the paths through your notes. A path is a file in the
// vault whose entries are links to notes, so the list is what the server says
// the itineraria are, and one path opens beside it (the next step builds it).
import { api, ApiError } from "../api.js";
import { h, setChildren } from "../dom.js";
import { href } from "../router.js";
import { relativeTime } from "../time.js";
import { openDialog, textField, UserError } from "../dialogs.js";
import { newPathFile, newPathText } from "../itinlogic.js";

let loadSeq = 0; // a late answer from an earlier load is dropped

const status = h("p", { class: "list-status", role: "status", "aria-live": "polite" });
const list = h("div", { class: "fv-list", role: "list", "aria-label": "Paths" });
const newBtn = h("button", { class: "sty-btn sty-btn--primary", type: "button", onclick: () => newPath() }, "New path");
const listPane = h("section", { class: "itinerarium-list" },
  h("header", { class: "fv-head" },
    h("div", { class: "fv-titles" }, h("h1", { class: "view-title" }, "Itinerarium")),
    h("div", { class: "fv-tools" }, newBtn)),
  status, list);
const detail = h("section", { class: "itinerarium-detail", hidden: true });
export const element = h("div", { class: "itinerarium-page" }, listPane, detail);

// route is null or { name: "itinerarium" }: the list; { id }: one path.
export async function show(route) {
  document.title = "Itinerarium — Styli";
  if (route && route.id) {
    listPane.hidden = true;
    detail.hidden = false;
    setChildren(detail,
      h("p", {}, "Opening a path comes in the next step."),
      h("a", { class: "sty-btn sty-btn--secondary", href: href.itinerarium() }, "All paths"));
    return;
  }
  detail.hidden = true;
  listPane.hidden = false;
  await load();
}

async function load() {
  const seq = ++loadSeq;
  status.textContent = "Loading…";
  setChildren(list);
  try {
    const r = await api.get("/api/itineraria");
    if (seq !== loadSeq) return;
    status.textContent = "";
    const paths = r.itineraria || [];
    if (!paths.length) {
      setChildren(list, h("p", { class: "list-empty" }, "No paths yet. A path is a line of thought through your notes."));
      return;
    }
    setChildren(list, ...paths.map(row)); // the server's order
  } catch (err) {
    if (seq !== loadSeq) return;
    status.textContent = "";
    setChildren(list, errorBanner(err, load));
  }
}

function row(p) {
  return h("div", { class: "fv-row", role: "listitem" },
    h("a", { class: "fv-name", href: href.itinerariumPath(p.id) },
      h("span", { class: "fv-title" }, p.title || p.path)),
    h("span", { class: "fv-meta" }, relativeTime(p.modified)));
}

// A new path is a note in the Itineraria folder, then it opens.
function newPath() {
  openDialog({
    title: "New path",
    fields: [textField({ label: "Title", name: "title", required: true })],
    submitLabel: "Create path",
    onSubmit: async (form) => {
      const title = String(form.get("title") || "").trim();
      if (!title) throw new UserError("Give the path a title.");
      const r = await api.post("/api/notes", { path: newPathFile(title), text: newPathText(title) });
      location.hash = href.itinerariumPath(r.id);
    },
  });
}

function errorBanner(err, retry) {
  return h("div", { class: "banner banner--danger", role: "alert" },
    h("span", { class: "grow" }, err instanceof ApiError ? err.message : "Something went wrong."),
    h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: retry }, "Try again"));
}
