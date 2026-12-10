// The Itinerarium tab: the paths through your notes. A path is a file in the
// vault whose entries are links to notes, so the list is what the server says
// the itineraria are, and one path opens beside it (the next step builds it).
// Below the list, the paths the AI suggests wait for an accept or a dismiss.
import { api, ApiError } from "../api.js";
import { h, setChildren } from "../dom.js";
import { href } from "../router.js";
import { relativeTime } from "../time.js";
import { showToast } from "../toast.js";
import { openDialog, textField, UserError } from "../dialogs.js";
import { newPathFile, newPathText, suggestedStepText } from "../itinlogic.js";
import { createPathView } from "./itinpath.js";

let loadSeq = 0; // a late answer from an earlier load is dropped

const status = h("p", { class: "list-status", role: "status", "aria-live": "polite" });
const list = h("div", { class: "fv-list", role: "list", "aria-label": "Paths" });
const newBtn = h("button", { class: "sty-btn sty-btn--primary", type: "button", onclick: () => newPath() }, "New path");
const suggestedList = h("div", { class: "fv-list itin-suggestion-list", role: "list" });
const suggested = h("section", { class: "itin-suggested", hidden: true, "aria-label": "Suggested paths" },
  h("h2", {}, "Suggested"),
  h("p", { class: "hint" }, "Paths the AI put together from notes that belong together. Nothing is saved until you accept one."),
  suggestedList);
const listPane = h("section", { class: "itinerarium-list" },
  h("header", { class: "fv-head" },
    h("div", { class: "fv-titles" }, h("h1", { class: "view-title" }, "Itinerarium")),
    h("div", { class: "fv-tools" }, newBtn)),
  status, list, suggested);
const detail = h("section", { class: "itinerarium-detail", hidden: true });
const pathView = createPathView();
export const element = h("div", { class: "itinerarium-page" }, listPane, detail);

// route is null or { name: "itinerarium" }: the list; { id }: one path.
export async function show(route) {
  document.title = "Itinerarium — Styli";
  if (route && route.id) {
    listPane.hidden = true;
    detail.hidden = false;
    setChildren(detail, pathView.element);
    await pathView.load(route.id);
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
    } else {
      setChildren(list, ...paths.map(row)); // the server's order
    }
    loadSuggested(seq);
  } catch (err) {
    if (seq !== loadSeq) return;
    status.textContent = "";
    setChildren(list, errorBanner(err, load));
  }
}

// The suggestions are a bonus: a failed call hides the section and says
// nothing, so the paths above stay the whole story.
async function loadSuggested(seq) {
  suggested.hidden = true;
  setChildren(suggestedList);
  let r;
  try {
    r = await api.get("/api/itineraria/suggested");
  } catch {
    return;
  }
  if (seq !== loadSeq) return;
  const items = r.suggested || [];
  if (!items.length) return;
  setChildren(suggestedList, ...items.map(suggestion));
  suggested.hidden = false;
}

function suggestion(s) {
  const accept = h("button", { class: "sty-btn sty-btn--primary", type: "button" }, "Accept");
  const dismiss = h("button", { class: "sty-btn sty-btn--secondary", type: "button" }, "Not now");
  const el = h("div", { class: "fv-row itin-suggestion", role: "listitem" },
    h("span", { class: "fv-title" }, s.title || ""),
    s.about ? h("p", { class: "hint" }, s.about) : null,
    h("ol", {}, ...(s.steps || []).map((step) => h("li", {}, suggestedStepText(step)))),
    h("div", { class: "itin-suggestion-actions" }, accept, dismiss));

  // One call at a time: both buttons go quiet until it answers.
  const run = (fn) => async () => {
    accept.disabled = true;
    dismiss.disabled = true;
    try {
      await fn();
    } catch (err) {
      showToast(err instanceof ApiError ? err.message : "Something went wrong.");
      accept.disabled = false;
      dismiss.disabled = false;
    }
  };
  const url = "/api/itineraria/suggested/" + encodeURIComponent(s.key);

  accept.onclick = run(async () => {
    const r = await api.post(url + "/accept");
    location.hash = href.itinerariumPath(r.id);
  });
  dismiss.onclick = run(async () => {
    await api.post(url + "/dismiss");
    el.remove();
    if (!suggestedList.querySelector(".itin-suggestion")) suggested.hidden = true;
  });
  return el;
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
