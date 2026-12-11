// One path, opened: its title, its description and its entries, curated in
// place. Every change saves the whole path, one save at a time, so a slow
// answer can never carry an older version back over a newer one.
import { api, ApiError } from "../api.js";
import { h, setChildren } from "../dom.js";
import { icon } from "../icons.js";
import { href } from "../router.js";
import { showToast } from "../toast.js";
import { dropIndex, entryFor, moveEntry, removeEntry, saveBody, stateText } from "../itinlogic.js";
import { createBoard } from "./itinboard.js";
import { here } from "../itinhere.js";
import { END, endingNotes, MAX_PATH_NOTES, quizNotes, scores, scoreText, skippedTitles } from "../itinquiz.js";
import { openQuiz } from "./itinquizview.js";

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
  let dragFrom = null; // the entry a drag started on, null when none is in flight
  let dropAfter = false; // the pointer was in the lower half of the row it is over
  let mode = "read"; // "read": the list; "arrange": the board
  let editingEnding = false; // the ending's text is open in a box
  const board = createBoard({ save: () => save(), quiz: (stop) => quiz(stop), showEnding });

  // First the pending save of the previous path, then this one.
  async function load(nextId) {
    const mine = ++seq;
    searchOpen = false;
    editingEnding = false;
    dragFrom = null;
    setChildren(body);
    setChildren(notice);
    saveStatus.textContent = "";
    loadStatus.textContent = "Loading…";
    await chain;
    if (mine !== seq) return;
    try {
      const [answer, note] = await Promise.all([
        api.get(`/api/itineraria/${encodeURIComponent(nextId)}`),
        api.get(`/api/notes/${encodeURIComponent(nextId)}?cover=1`), // only its path is used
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

  // Read or Arrange: two buttons, the one showing pressed.
  function modeSwitch() {
    const button = (value, label) => h("button", {
      type: "button", "data-mode": value, "aria-pressed": String(mode === value),
      onclick: () => {
        if (mode === value) return;
        mode = value;
        draw();
        body.querySelector(`.seg [data-mode="${value}"]`)?.focus();
      },
    }, label);
    return h("div", { class: "seg itin-mode", role: "group", "aria-label": "How to show this path" },
      button("read", "Read"), button("arrange", "Arrange"));
  }

  function conflictBanner() {
    return h("div", { class: "banner", role: "note" },
      h("span", { class: "grow" }, "This path was changed on two devices. Settle it in the note editor first."),
      h("a", { class: "sty-btn sty-btn--secondary", href: href.note(path.id) }, "Open in the editor"));
  }

  function draw() {
    const locked = Boolean(path.conflict);
    if (mode === "arrange") {
      setChildren(body,
        locked ? conflictBanner() : null,
        modeSwitch(),
        h("h2", { class: "itin-board-title" }, path.title || "Untitled path"),
        board.draw({ path, filePath, locked }));
      return;
    }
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
    if (!locked) {
      list.addEventListener("dragleave", (e) => {
        if (e.relatedTarget && list.contains(e.relatedTarget)) return; // still on the list
        clearDropMarks();
      });
    }
    setChildren(body,
      locked ? conflictBanner() : null,
      modeSwitch(),
      h("label", { class: "sty-field", for: "itin-title" }, h("span", {}, "Title"), titleInput),
      h("label", { class: "sty-field", for: "itin-description" }, h("span", {}, "Description"), description),
      path.entries.length
        ? list
        : h("p", { class: "itin-empty" }, "Nothing here yet. Add a note to start the path."),
      addSection(locked),
      path.entries.length ? endingSection(locked) : null);
    restoreFocus();
  }

  function entryRow(entry, i, locked) {
    const text = stateText(entry.state);
    const row = h("li", { "data-index": String(i) },
      locked
        ? null
        : h("span", { class: "itin-grip", "aria-hidden": "true", title: "Drag to reorder" }, icon("grip", 18)),
      h("span", { class: "itin-entry-number" }, String(i + 1) + "."),
      entry.state === "here"
        ? h("a", { class: "itin-entry-title", href: href.note(entry.id), onclick: () => here().set(path.id, entry.id) }, entry.title)
        : h("span", { class: "itin-entry-title" }, entry.title),
      here().at(path.id) === entry.id ? h("span", { class: "sty-chip sty-chip--success itin-here" }, "You are here") : null,
      text
        ? h("span", { class: "sty-chip " + (entry.state === "missing" ? "sty-chip--danger" : "sty-chip--honey") }, text)
        : null,
      ...quizBits(entry, i),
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
    // The buttons above stay the accessible way to reorder; the handle is extra.
    if (!locked) attachDrag(row, i);
    return row;
  }

  // Only the handle arms the row, so text in the comment box stays selectable.
  function attachDrag(row, i) {
    const grip = row.querySelector(".itin-grip");
    const arm = () => { row.draggable = true; };
    const disarm = () => { row.draggable = false; };
    grip.addEventListener("pointerdown", arm);
    grip.addEventListener("pointerup", disarm);
    grip.addEventListener("pointercancel", disarm);
    row.addEventListener("dragstart", (e) => {
      e.dataTransfer.effectAllowed = "move";
      e.dataTransfer.setData("text/plain", String(i));
      dragFrom = i;
      row.classList.add("is-dragging");
    });
    row.addEventListener("dragover", (e) => {
      if (dragFrom === null) return;
      e.preventDefault();
      e.dataTransfer.dropEffect = "move";
      const rect = row.getBoundingClientRect();
      dropAfter = e.clientY > rect.top + rect.height / 2;
      clearDropMarks();
      row.classList.add(dropAfter ? "is-drop-after" : "is-drop-before");
    });
    row.addEventListener("drop", (e) => {
      if (dragFrom === null) return;
      e.preventDefault();
      const from = dragFrom;
      const to = dropIndex(from, i, dropAfter);
      resetDrag();
      if (to !== from) move(from, to, false);
    });
    row.addEventListener("dragend", () => resetDrag());
  }

  function clearDropMarks() {
    for (const row of body.querySelectorAll(".itin-entries > li")) {
      row.classList.remove("is-drop-before", "is-drop-after");
    }
  }

  // Back to rest: no drag in flight, no row armed, no row marked.
  function resetDrag() {
    dragFrom = null;
    for (const row of body.querySelectorAll(".itin-entries > li")) {
      row.draggable = false;
      row.classList.remove("is-dragging", "is-drop-before", "is-drop-after");
    }
  }

  // "Quiz me" on a stop, on it and the stops before it, with the last score
  // here. Quizzes save nothing in the path, so they work while it is in conflict.
  function quizBits(entry, i) {
    if (!quizNotes(path.entries, i).focus) return [];
    const last = scores().last(path.id, entry.id);
    return [
      h("button", {
        class: "sty-btn sty-btn--ghost", type: "button", "aria-label": `Quiz me up to ${entry.title}`,
        onclick: () => quiz(i),
      }, "Quiz me"),
      last ? h("span", { class: "sty-chip itin-score" }, scoreText(last)) : null,
    ];
  }

  // A quiz at stop index `at`, or at the ending (END).
  function quiz(at) {
    const { notes, focus } = quizNotes(path.entries, at);
    if (!notes.length) return;
    const stop = at === END ? END : path.entries[at].id;
    openQuiz({
      pathId: path.id, stop, notes, focus,
      heading: at === END ? "Quiz on the whole path" : `Quiz up to ${path.entries[at].title}`,
      titleOf,
      onDone: () => { if (mode === "read") draw(); else board.refresh?.(); },
    });
  }

  // From the board's Finis: Read, scrolled to the ending.
  function showEnding() {
    mode = "read";
    draw();
    const section = body.querySelector(".itin-ending");
    section?.scrollIntoView({ block: "start" });
    section?.querySelector("button")?.focus();
  }

  function titleOf(noteId) {
    return path.entries.find((e) => e.id === noteId)?.title || "";
  }

  // The ending: a few lines the reader writes from every stop, on a tap, kept
  // in the path's file; and a quiz on the whole path.
  function endingSection(locked) {
    const ending = path.ending && path.ending.text ? path.ending : null;
    const ids = endingNotes(path.entries);
    const tooMany = ids.length > MAX_PATH_NOTES;
    const problem = h("p", { class: "itin-card-problem", role: "alert" });
    const parts = [h("h2", { class: "itin-ending-title", id: "itin-ending" }, "Ending")];

    if (editingEnding) {
      const box = h("textarea", { class: "sty-input", id: "itin-ending-text", rows: 6, "aria-label": "The ending" }, ending?.text || "");
      parts.push(box, h("div", { class: "itin-ending-actions" },
        h("button", {
          class: "sty-btn sty-btn--primary", type: "button",
          onclick: () => {
            const text = box.value.trim();
            path.ending = text ? { ...(ending || {}), text } : { text: "" };
            editingEnding = false;
            save();
            draw();
          },
        }, "Save"),
        h("button", { class: "sty-btn sty-btn--ghost", type: "button", onclick: () => { editingEnding = false; draw(); } }, "Cancel")));
      return h("section", { class: "itin-ending", "aria-labelledby": "itin-ending" }, ...parts);
    }

    if (ending) {
      parts.push(h("div", { class: "itin-ending-text" },
        ...ending.text.split("\n").filter((l) => l.trim()).map((l) => h("p", {}, l))));
      if (ending.stale) parts.push(h("span", { class: "sty-chip sty-chip--honey" }, "Stops changed since this was written"));
      const left = skippedTitles(path.entries, ending.skip);
      if (left.length) parts.push(h("p", { class: "itin-card-hint" }, `Left out because they are locked or empty: ${left.join(", ")}.`));
    } else {
      parts.push(h("p", { class: "itin-card-hint" }, "A few lines that sum up the whole path, written by your reader when you ask."));
    }
    if (tooMany) parts.push(h("p", { class: "itin-card-hint" }, `An ending takes up to ${MAX_PATH_NOTES} stops.`));

    const writeLabel = ending ? "Write it again" : "Write the ending";
    const write = h("button", {
      class: "sty-btn " + (ending ? "sty-btn--ghost" : "sty-btn--secondary"), type: "button",
      disabled: locked || tooMany || !ids.length,
      onclick: async () => {
        const at = path;
        write.disabled = true;
        write.textContent = "Writing…";
        problem.textContent = "";
        try {
          const r = await api.post("/api/itineraria/ending", { notes: ids });
          if (path !== at) return; // another path was opened meanwhile
          path.ending = { ...(path.ending || {}), text: r.text, made: r.made, skip: r.skip || [], stale: false };
          save();
          draw();
        } catch (err) {
          problem.textContent = err instanceof ApiError ? err.message : "Something went wrong.";
          write.disabled = false;
          write.textContent = writeLabel;
        }
      },
    }, writeLabel);
    const last = scores().last(path.id, END);
    parts.push(h("div", { class: "itin-ending-actions" },
      write,
      ending ? h("button", {
        class: "sty-btn sty-btn--ghost", type: "button", disabled: locked,
        onclick: () => { editingEnding = true; draw(); body.querySelector("#itin-ending-text")?.focus(); },
      }, "Edit") : null,
      ending ? h("button", {
        class: "sty-btn sty-btn--ghost", type: "button", disabled: locked,
        onclick: () => { path.ending = { text: "" }; save(); draw(); },
      }, "Remove") : null,
      ids.length ? h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => quiz(END) }, "Quiz me on the whole path") : null,
      last ? h("span", { class: "sty-chip itin-score" }, scoreText(last)) : null),
      problem);
    return h("section", { class: "itin-ending", "aria-labelledby": "itin-ending" }, ...parts);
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

  // A drag passes focus = false: the row it landed on need not take a button.
  function move(from, to, focus = true) {
    path.entries = moveEntry(path.entries, from, to);
    focusAfterDraw = focus ? { index: to, action: to < from ? "up" : "down" } : null;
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
