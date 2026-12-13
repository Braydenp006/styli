// The side panel on the right of a note: its sticky notes and to-dos, related
// notes, and the note's saved versions when it keeps them. It opens and closes with a toggle on its left
// edge, and remembers being open between visits.
import { h, setChildren } from "../dom.js";
import { icon } from "../icons.js";
import { api } from "../api.js";
import { href } from "../router.js";
import { relativeTime, fullDate } from "../time.js";
import { createNoteCards } from "./notecards.js";

const STORAGE_KEY = "styli.sidepanel";

// True only when the stored choice is exactly "open"; a missing or
// unreadable storage simply means closed.
export function panelOpen(storage) {
  try {
    return storage?.getItem(STORAGE_KEY) === "open";
  } catch {
    return false;
  }
}

// The saved versions as rows for the panel's list: when each was saved and
// where to see it.
export function versionRows(res, id) {
  return (res?.versions ?? []).map((v) => ({ time: v.time, href: href.history(id, v.id) }));
}

// createSidePanel(id, relatedEl, history) -> { element, reload() }
//   relatedEl is the element the related-notes list is drawn into.
//   history is { toggle } when the note has a version-history switch, or
//   null when it has no versions at all.
//   cards is false for a file with no note, which can't hold sticky notes or to-dos.
export function createSidePanel(id, relatedEl, history, { cards = true } = {}) {
  const versions = h("ol", { class: "side-versions" });
  const body = h("div", { class: "side-body" }, cards ? createNoteCards(id).element : null, relatedEl);
  if (history !== null) {
    body.append(h("section", { class: "side-history" },
      h("h2", {}, "Version history"),
      history.toggle ?? null,
      versions));
  }
  const toggle = h("button", {
    class: "side-toggle", type: "button",
    "aria-expanded": "false", "aria-label": "Show or hide the side panel",
  }, icon("back"));
  const element = h("aside", { class: "side-panel" }, toggle, body);

  let open = false;

  function applyOpen(next) {
    open = next;
    element.classList.toggle("is-open", open);
    toggle.setAttribute("aria-expanded", String(open));
    body.hidden = !open;
  }

  async function reload() {
    if (history === null) return;
    try {
      const res = await api.get(`/api/notes/${encodeURIComponent(id)}/history`);
      const rows = versionRows(res, id);
      setChildren(versions, rows.length
        ? rows.map((v) => h("li", {}, h("a", { href: v.href, title: fullDate(v.time) }, relativeTime(v.time))))
        : h("li", { class: "side-note" }, "No saved versions yet"));
    } catch {
      setChildren(versions, h("li", { class: "side-note" }, "Couldn't load the versions."));
    }
  }

  toggle.addEventListener("click", () => {
    applyOpen(!open);
    try {
      localStorage.setItem(STORAGE_KEY, open ? "open" : "closed");
    } catch {
      // storage refused: the panel still opens for this visit
    }
    if (open) reload();
  });

  applyOpen(panelOpen(localStorage));
  if (open) reload();

  return { element, reload };
}
