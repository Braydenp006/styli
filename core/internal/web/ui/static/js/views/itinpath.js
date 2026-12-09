// One path, opened: its title, its description and its entries, curated in
// place. Every change saves the whole path, one save at a time, so a slow
// answer can never carry an older version back over a newer one.
import { api, ApiError } from "../api.js";
import { h, setChildren } from "../dom.js";
import { href } from "../router.js";
import { showToast } from "../toast.js";
import { entryFor, moveEntry, removeEntry, saveBody, stateText } from "../itinlogic.js";

export function createPathView() {
  const notice = h("div", { class: "itin-notice" });
  const loadStatus = h("p", { class: "itin-status", role: "status", "aria-live": "polite" });
  const saveStatus = h("p", { class: "itin-status", role: "status", "aria-live": "polite" });
  const body = h("div", { class: "itin-body" });
  const element = h("div", { class: "itin-path" },
    h("a", { class: "sty-btn sty-btn--secondary", href: href.itinerarium() }, "All paths"),
    notice, loadStatus, saveStatus, body);

  let path = null; // the GET answer, edited in place
  let base = null; // the version it was read at
  let filePath = null; // the path's own file, for the entries' relative links
  let id = null; // the path being shown
  let seq = 0; // a late answer from an earlier load is dropped
  let chain = Promise.resolve(); // saves run one after the other
  let searchSeq = 0; // a late search answer is dropped too
  let searchOpen = false;
  let focusAfterDraw = null;

  // First the pending save of the previous path, then this one.
  async function load(nextId) {
    const mine = ++seq;
    searchOpen = false;
    setChildren(body);
    setChildren(notice);
    saveStatus.textContent = "";
    loadStatus.textContent = "Loading…";
    await chain;
    if (mine !== seq) return;
    try {
      const [answer, note] = await Promise.all([
        api.get(`/api/itineraria/${encodeURIComponent(nextId)}`),
        api.get(`/api/notes/${encodeURIComponent(nextId)}`),
      ]);
      if (mine !== seq) return;
      loadStatus.textContent = "";
      id = nextId;
      path = answer;
      base = answer.version;
      filePath = note.path;
      draw();
    } catch (err) {
      if (mine !== seq) return;
      loadStatus.textContent = "";
      setChildren(notice, errorBanner(err, () => load(nextId)));
    }
  }

  function draw() {
    const locked = Boolean(path.conflict);
    const titleInput = h("input", {
      class: "sty-input", id: "itin-title", type: "text", value: path.title || "",
      disabled: locked,
      onchange: () => { path.title = titleInput.value; save(); },
    });
    const description = h("textarea", {
      class: "sty-input", id: "itin-description", rows: 2, maxlength: 400,
      disabled: locked,
      onchange: () => { path.description = description.value; save(); },
    }, path.description || "");
    const list = h("ol", { class: "itin-entries" },
      ...path.entries.map((entry, i) => entryRow(entry, i, locked)));
    setChildren(body,
      path.conflict
        ? h("div", { class: "banner", role: "note" },
          h("span", { class: "grow" }, "This path was changed on two devices. Settle it in the note editor first."),
          h("a", { class: "sty-btn sty-btn--secondary", href: href.note(path.id) }, "Open in the editor"))
        : null,
      h("label", { class: "sty-field", for: "itin-title" }, h("span", {}, "Title"), titleInput),
      h("label", { class: "sty-field", for: "itin-description" }, h("span", {}, "Description"), description),
      path.entries.length
        ? list
        : h("p", { class: "itin-empty" }, "Nothing here yet. Add a note to start the path."),
      addSection(locked));
    restoreFocus();
  }

  function entryRow(entry, i, locked) {
    const text = stateText(entry.state);
    return h("li", { "data-index": String(i) },
      h("span", { class: "itin-entry-number" }, String(i + 1) + "."),
      entry.state === "here"
        ? h("a", { class: "itin-entry-title", href: href.note(entry.id) }, entry.title)
        : h("span", { class: "itin-entry-title" }, entry.title),
      text
        ? h("span", { class: "sty-chip " + (entry.state === "missing" ? "sty-chip--danger" : "sty-chip--honey") }, text)
        : null,
      h("textarea", {
        class: "sty-input", rows: 2, "aria-label": "About this entry", disabled: locked,
        onchange: (ev) => { entry.comment = ev.target.value; save(); },
      }, entry.comment || ""),
      h("button", {
        class: "sty-btn sty-btn--ghost", type: "button", "data-action": "up",
        "aria-label": `Move ${entry.title} up`, disabled: locked || i === 0,
        onclick: () => move(i, i - 1),
      }, "Move up"),
      h("button", {
        class: "sty-btn sty-btn--ghost", type: "button", "data-action": "down",
        "aria-label": `Move ${entry.title} down`, disabled: locked || i === path.entries.length - 1,
        onclick: () => move(i, i + 1),
      }, "Move down"),
      h("button", {
        class: "sty-btn sty-btn--ghost", type: "button", "aria-label": `Remove ${entry.title} from this path`,
        disabled: locked, onclick: () => remove(i),
      }, "Remove"),
      entry.state === "trash"
        ? h("button", { class: "sty-btn sty-btn--ghost", type: "button", disabled: locked, onclick: () => restore(entry.id) }, "Restore")
        : null,
      entry.state === "not_here"
        ? h("button", { class: "sty-btn sty-btn--ghost", type: "button", disabled: locked, onclick: () => download(entry.id) }, "Download")
        : null);
  }

  function addSection(locked) {
    if (!searchOpen) {
      return h("div", { class: "itin-add" },
        h("button", {
          class: "sty-btn sty-btn--secondary", type: "button", disabled: locked,
          onclick: () => { searchOpen = true; draw(); },
        }, "Add a note"));
    }
    const results = h("div", { class: "itin-search-results" });
    let timer = null;
    const find = h("input", {
      class: "sty-input", id: "itin-find", type: "search",
      oninput: () => {
        clearTimeout(timer);
        const q = find.value.trim();
        const mine = ++searchSeq;
        if (!q) {
          setChildren(results);
          return;
        }
        timer = setTimeout(async () => {
          try {
            const r = await api.get(`/api/notes?q=${encodeURIComponent(q)}&limit=8`);
            if (mine !== searchSeq) return;
            showResults(results, r.notes || []);
          } catch (err) {
            if (mine !== searchSeq) return;
            setChildren(results, h("p", { class: "itin-empty" },
              err instanceof ApiError ? err.message : "Something went wrong."));
          }
        }, 250);
      },
    });
    return h("div", { class: "itin-add" },
      h("label", { class: "sty-field", for: "itin-find" }, h("span", {}, "Find a note"), find),
      results);
  }

  function showResults(container, notes) {
    const found = notes.filter((note) => note.id !== path.id);
    if (!found.length) {
      setChildren(container, h("p", { class: "itin-empty" }, "No notes found."));
      return;
    }
    setChildren(container, ...found.map((note) => {
      const already = path.entries.some((e) => e.id === note.id);
      return h("button", {
        class: "sty-btn sty-btn--ghost", type: "button", disabled: already,
        onclick: () => addNote(note),
      },
        h("span", { class: "itin-result-title" }, note.title),
        h("span", { class: "itin-result-path" }, note.path),
        already ? h("span", { class: "itin-result-note" }, "Already in this path") : null);
    }));
  }

  function addNote(note) {
    path.entries = path.entries.concat([{ ...entryFor(note, filePath), state: "here" }]);
    save();
    draw(); // the box is redrawn empty
  }

  function move(from, to) {
    path.entries = moveEntry(path.entries, from, to);
    focusAfterDraw = { index: to, action: to < from ? "up" : "down" };
    save();
    draw(); // same entries, new order, same button focused
  }

  function remove(i) {
    path.entries = removeEntry(path.entries, i);
    save();
    draw();
  }

  async function restore(noteId) {
    try {
      await api.post(`/api/trash/${encodeURIComponent(noteId)}/restore`);
      await load(id);
    } catch (err) {
      setChildren(notice, errorBanner(err, () => restore(noteId)));
    }
  }

  async function download(noteId) {
    try {
      const r = await api.post(`/api/notes/${encodeURIComponent(noteId)}/download`);
      if (r && r.here === false) showToast("It will arrive at the next sync.");
      await load(id);
    } catch (err) {
      setChildren(notice, errorBanner(err, () => download(noteId)));
    }
  }

  // One save at a time: the body is built when the save runs, so a save queued
  // behind another carries the newest entries and the newest version.
  function save() {
    const at = path;
    const pathId = id;
    saveStatus.textContent = "Saving…";
    chain = chain.then(async () => {
      if (path !== at) return;
      try {
        const r = await api.put(`/api/itineraria/${encodeURIComponent(pathId)}`, saveBody(at, base));
        base = r.version;
        saveStatus.textContent = "Saved";
        setChildren(notice);
      } catch (err) {
        saveStatus.textContent = "";
        saveFailed(err, pathId);
      }
    });
  }

  function saveFailed(err, pathId) {
    if (err instanceof ApiError && err.code === "conflict") {
      setChildren(notice, h("div", { class: "banner banner--danger", role: "alert" },
        h("span", { class: "grow" }, "This path changed elsewhere. Reload to see the latest."),
        h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => load(pathId) }, "Reload")));
      return;
    }
    setChildren(notice, errorBanner(err, () => save()));
  }

  function restoreFocus() {
    if (!focusAfterDraw) return;
    const { index, action } = focusAfterDraw;
    focusAfterDraw = null;
    const button = body.querySelector(`.itin-entries li[data-index="${index}"] [data-action="${action}"]`);
    if (button) button.focus();
  }

  return { element, load };
}

function errorBanner(err, retry) {
  return h("div", { class: "banner banner--danger", role: "alert" },
    h("span", { class: "grow" }, err instanceof ApiError ? err.message : "Something went wrong."),
    h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: retry }, "Try again"));
}
