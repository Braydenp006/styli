// The Paths section of the Nexus (DESIGN.md, "Nexus paths"): the list of paths, the suggested ones, and one path,
// selected and edited in place. The map beside it is the Nexus's own; this panel tells it what to show through `host`:
//   host.selected(path, { fit })  a path was picked (fit: ease the camera onto it) or changed; null when cleared
//   host.focusStop(i)             show stop i on the map, with its card
//   host.adding(on)               tap-to-add is on or off: the next taps on the map add notes
//   host.urlChanged(id)           the path shown changed, for the address bar (null: none)
// Every change saves the whole path, one save at a time, so a slow answer can never carry an older version back over
// a newer one.
import { pathSuggestions } from "../nexuspalette.js";
import { api, ApiError } from "../api.js";
import { h, setChildren } from "../dom.js";
import { icon } from "../icons.js";
import { href } from "../router.js";
import { showToast } from "../toast.js";
import { openDialog, textField, UserError } from "../dialogs.js";
import {
  dropIndex, entryFor, moveEntry, removeEntry, saveBody, stateText, newPathFile, newPathText, suggestedStepText,
  overviewNotes, skippedTitles, MAX_PATH_NOTES, roman, stopCount, offMapText, parentsOf, childrenOf, toggleParent,
} from "../pathlogic.js";
import { here } from "../pathhere.js";

export function createPathsPanel(host) {
  const sizeBtn = h("button", { class: "paths-grab", type: "button", "aria-label": "Make the paths panel taller or shorter" });
  const body = h("div", { class: "paths-body" });
  const element = h("aside", { class: "paths-panel", hidden: true, "aria-label": "Paths", "data-size": "half" }, sizeBtn, body);

  let path = null; // the selected path, as GET answered it, edited in place
  let base = null; // the version it was read at
  let pathId = null;
  let seq = 0; // a late answer from an earlier load is dropped
  let chain = Promise.resolve(); // saves run one after the other
  let searchSeq = 0;
  let searchOpen = false;
  let adding = false; // tap-to-add
  let editingOverview = false;
  let dragFrom = null;
  let dropAfter = false;
  let focusAfterDraw = null;
  let listed = null; // the list's last answer, while it is shown
  let stop = null; // a stop of the selected path shown on its own ({ k, folder, onDevice, cards }), while the map has it in front
  const notice = h("div", { class: "paths-notice" });
  const saveStatus = h("p", { class: "paths-status", role: "status", "aria-live": "polite" });

  // On a narrow window the panel is a sheet over the map: folded, half or tall.
  sizeBtn.addEventListener("click", () => {
    const next = { folded: "half", half: "tall", tall: "folded" }[element.dataset.size] || "half";
    element.dataset.size = next;
  });

  // ---- the list ----

  async function showList() {
    const mine = ++seq;
    path = null;
    stop = null;
    pathId = null;
    setAdding(false);
    host.selected(null);
    host.urlChanged(null);
    const status = h("p", { class: "paths-status", role: "status", "aria-live": "polite" }, "Loading…");
    const list = h("ul", { class: "paths-list", "aria-label": "Paths" });
    const suggestedList = h("div", { class: "paths-suggestions" });
    const suggested = h("section", { class: "paths-suggested", hidden: true, "aria-labelledby": "paths-suggested-title" },
      h("h3", { id: "paths-suggested-title" }, "Suggested"),
      h("p", { class: "paths-hint" }, "Paths put together from notes that belong together. Nothing is saved until you accept one."),
      suggestedList);
    setChildren(body,
      h("header", { class: "paths-head" },
        h("h2", { class: "paths-title" }, "Paths"),
        h("button", { class: "sty-btn sty-btn--primary", type: "button", onclick: newPath }, "New path"),
        h("button", { class: "sty-icon-btn", type: "button", "aria-label": "Close the paths panel", onclick: () => host.close() }, icon("close", 18))),
      status, list, suggested);
    try {
      const r = listed && listed.fresh ? listed : await api.get("/api/paths");
      listed = null;
      if (mine !== seq) return;
      status.textContent = "";
      const paths = r.paths || [];
      setChildren(list, paths.length
        ? paths.map((p) => h("li", {}, h("button", { class: "paths-row", type: "button", onclick: () => open(p.id, { fit: true }) },
          h("span", { class: "paths-row-title" }, p.title || p.path),
          h("span", { class: "paths-row-meta" }, stopCount(p.stops || 0)),
          p.about ? h("span", { class: "paths-row-about" }, p.about) : null)))
        : h("li", { class: "paths-empty" }, "No paths yet. A path is a way through your notes, in the order you choose."));
    } catch (err) {
      if (mine !== seq) return;
      status.textContent = "";
      setChildren(list, h("li", {}, errorBanner(err, showList)));
      return;
    }
    // The suggestions are a bonus: a failed call hides the section and says nothing. Settings, Nexus can turn them off.
    if (!pathSuggestions()) return;
    try {
      const r = await api.get("/api/paths/suggested");
      if (mine !== seq) return;
      const items = r.suggested || [];
      if (!items.length) return;
      setChildren(suggestedList, items.map((s) => suggestion(s, suggested, suggestedList)));
      suggested.hidden = false;
    } catch {
      // nothing to say
    }
  }

  function suggestion(s, section, holder) {
    const accept = h("button", { class: "sty-btn sty-btn--primary", type: "button" }, "Accept");
    const dismiss = h("button", { class: "sty-btn sty-btn--secondary", type: "button" }, "Not now");
    const el = h("div", { class: "paths-suggestion" },
      h("strong", {}, s.title || ""),
      s.about ? h("p", { class: "paths-hint" }, s.about) : null,
      h("ol", {}, (s.steps || []).map((step) => h("li", {}, suggestedStepText(step)))),
      h("div", { class: "paths-actions" }, accept, dismiss));
    const run = (fn) => async () => {
      accept.disabled = dismiss.disabled = true;
      try {
        await fn();
      } catch (err) {
        showToast(err instanceof ApiError ? err.message : "Something went wrong.");
        accept.disabled = dismiss.disabled = false;
      }
    };
    const url = "/api/paths/suggested/" + encodeURIComponent(s.key);
    accept.onclick = run(async () => {
      const r = await api.post(url + "/accept");
      await open(r.id, { fit: true });
    });
    dismiss.onclick = run(async () => {
      await api.post(url + "/dismiss");
      el.remove();
      if (!holder.firstChild) section.hidden = true;
    });
    return el;
  }

  // A new path: name it, then tap notes on the map to add them in order.
  function newPath() {
    openDialog({
      title: "New path",
      description: "Next, tap notes on the map to add them in the order you tap.",
      fields: [textField({ label: "Title", name: "title", required: true })],
      submitLabel: "Create path",
      onSubmit: async (form) => {
        const title = String(form.get("title") || "").trim();
        if (!title) throw new UserError("Give the path a title.");
        const r = await api.post("/api/notes", { path: newPathFile(title), text: newPathText(title) });
        await open(r.id, { fit: false });
        setAdding(true);
      },
    });
  }

  // ---- one path ----

  // Opens path `id` in the panel and on the map. Waits for the previous path's saves first.
  async function open(id, { fit = true } = {}) {
    const mine = ++seq;
    searchOpen = false;
    editingOverview = false;
    dragFrom = null;
    stop = null;
    setAdding(false);
    setChildren(notice);
    saveStatus.textContent = "";
    setChildren(body, h("p", { class: "paths-status", role: "status" }, "Loading…"));
    await chain;
    if (mine !== seq) return false;
    try {
      const answer = await api.get(`/api/paths/${encodeURIComponent(id)}`);
      if (mine !== seq) return false;
      path = answer;
      base = answer.version;
      pathId = id;
      host.urlChanged(id);
      draw();
      host.selected(path, { fit });
      return true;
    } catch (err) {
      if (mine !== seq) return false;
      path = null;
      pathId = null;
      host.selected(null);
      setChildren(body, backBar(), errorBanner(err, () => open(id, { fit })));
      return false;
    }
  }

  function backBar() {
    const name = h("input", {
      class: "sty-input paths-name paths-bar-name", id: "paths-name", type: "text", value: path?.title || "", disabled: locked(), "aria-label": "Path name",
      onchange: () => { if (!path) return; path.title = name.value; save(); },
    });
    // From a stop, back goes to the path's overview (two steps to every path), and which stop it is sits beside the name.
    const back = stop
      ? h("button", { class: "sty-btn sty-btn--ghost", type: "button", onclick: () => host.leaveStop?.() }, icon("back", 18), "Path overview")
      : h("button", { class: "sty-btn sty-btn--ghost", type: "button", onclick: () => { host.leaveStop?.(); showList(); } }, icon("back", 18), "All paths");
    const where = stop && path ? h("span", { class: "paths-bar-stop" }, `Stop ${roman(stop.k + 1)} of ${path.entries.length}`) : null;
    return h("div", { class: "paths-bar" },
      back,
      where ? h("div", { class: "paths-bar-title" }, name, where) : name,
      h("button", { class: "sty-icon-btn", type: "button", "aria-label": "Clear the selected path", onclick: () => { host.leaveStop?.(); clear(); } }, icon("close", 18)));
  }

  // Back to the list, and the map back to full colour.
  function clear() {
    if (!path) return;
    showList();
  }

  const locked = () => Boolean(path?.conflict);

  function draw() {
    if (!path) return;
    const lock = locked();
    if (stop && path.entries[stop.k]) {
      setChildren(body, backBar(), notice, stopView(lock));
      return;
    }
    const description = h("textarea", {
      class: "sty-input", id: "paths-description", rows: 2, maxlength: 400, disabled: lock, placeholder: "What this path is for",
      onchange: () => { path.description = description.value; save(); },
    }, path.description || "");
    const list = h("ol", { class: "paths-stops", "aria-label": "Stops" }, path.entries.map((e, i) => stopRow(e, i, lock)));
    if (!lock) {
      list.addEventListener("dragleave", (e) => {
        if (e.relatedTarget && list.contains(e.relatedTarget)) return;
        clearDropMarks();
      });
    }
    setChildren(body,
      backBar(),
      lock ? h("div", { class: "banner", role: "note" },
        h("span", { class: "grow" }, "This path was changed on two devices. Settle it in the note editor first."),
        h("a", { class: "sty-btn sty-btn--secondary", href: href.note(path.id) }, "Open in the editor")) : null,
      notice,
      description,
      saveStatus,
      path.entries.length ? overviewSection(lock) : null,
      h("h3", { class: "paths-sub" }, path.entries.length ? stopCount(path.entries.length) : "Stops"),
      path.entries.length ? list : h("p", { class: "paths-empty" }, "No stops yet. Tap notes on the map, or find one by name."),
      addSection(lock));
    restoreFocus();
  }

  // One stop of the selected path, on its own, while the map has its note in front: the arrows and a swipe move along
  // the path, the note about the stop is written here.
  function stopView(lock) {
    const k = stop.k;
    const entries = path.entries;
    const entry = entries[k];
    const prevs = parentsOf(entries, k);
    const nexts = childrenOf(entries, k);
    const navControls = (targets, isNext) => {
      if (targets.length > 1) {
        return h("div", { class: "paths-branch-choices" }, targets.map((t) => h("button", {
          class: "sty-btn sty-btn--secondary paths-branch-btn", type: "button",
          "aria-label": `${isNext ? "Next stop" : "Previous stop"}: ${entries[t].title}`,
          title: entries[t].title,
          onclick: () => host.focusStop(t),
        }, isNext ? `${roman(t + 1)} ›` : `‹ ${roman(t + 1)}`)));
      }
      const target = targets[0];
      return h("button", {
        class: isNext ? "paths-stop-arrow is-next" : "paths-stop-arrow", type: "button",
        "aria-label": isNext ? "Next stop" : "Previous stop", disabled: target === undefined,
        onclick: () => { if (target !== undefined) host.focusStop(target); },
      }, icon("back", 18));
    };
    const about = h("textarea", {
      class: "sty-input", rows: 2, "aria-label": "About this stop", placeholder: "About this stop", disabled: lock,
      onchange: (ev) => setComment(k, ev.target.value),
    }, entry.comment || "");
    const el = h("div", { class: "paths-stop" },
      // The note's name on the left with its folder beside it, and the arrows (or Roman numeral fork choices) on the right.
      h("div", { class: "paths-stop-main" },
        h("div", { class: "paths-stop-name" },
          h("h3", { class: "paths-stop-title" }, entry.title),
          stop.folder && stop.folder !== "." ? h("span", { class: "nexus-card-muted" }, stop.folder) : null),
        navControls(prevs, false),
        navControls(nexts, true)),
      about,
      stop.cards || null,
      stop.onDevice
        ? h("a", {
          class: "sty-btn sty-btn--primary", href: href.note(entry.id),
          onclick: () => { here().set(path.id, entry.id); draw(); },
        }, "Go to this note")
        : h("p", { class: "paths-empty" }, stateText(entry.state)),
      lock ? null : h("div", { class: "paths-stop-move" },
        h("button", {
          class: "sty-btn sty-btn--secondary", type: "button", disabled: k === 0,
          onclick: () => { move(k, k - 1, false); host.focusStop(k - 1); },
        }, "Move up"),
        h("button", {
          class: "sty-btn sty-btn--secondary", type: "button", disabled: k === entries.length - 1,
          onclick: () => { move(k, k + 1, false); host.focusStop(k + 1); },
        }, "Move down")));
    let down = null;
    el.addEventListener("pointerdown", (ev) => { down = { x: ev.clientX, y: ev.clientY }; });
    el.addEventListener("pointercancel", () => { down = null; });
    el.addEventListener("pointerup", (ev) => {
      if (!down) return;
      const dx = ev.clientX - down.x;
      const dy = ev.clientY - down.y;
      down = null;
      if (Math.abs(dx) > 60 && Math.abs(dy) < Math.abs(dx) / 2) {
        const targets = dx < 0 ? nexts : prevs;
        if (targets.length === 1 && path?.entries[targets[0]]) host.focusStop(targets[0]);
      }
    });
    return el;
  }

  function stopRow(entry, i, lock) {
    const text = stateText(entry.state);
    const atHere = here().at(path.id) === entry.id;
    const earlier = i > 0 ? path.entries.slice(0, i).map((e, idx) => ({ e, idx })).filter(({ e }) => Boolean(e.id)) : [];
    const curParents = parentsOf(path.entries, i);
    const branchRow = !lock && earlier.length > 1
      ? h("div", { class: "paths-branch-edit" },
        h("span", { class: "paths-branch-label" }, "From:"),
        earlier.map(({ e, idx }) => {
          const on = curParents.includes(idx);
          return h("button", {
            class: on ? "sty-chip sty-chip--honey paths-branch-chip" : "sty-chip paths-branch-chip",
            type: "button", title: e.title, "aria-pressed": on ? "true" : "false",
            onclick: () => { entry.from = toggleParent(path.entries, i, e.id); save(); draw(); },
          }, roman(idx + 1));
        }))
      : null;
    const row = h("li", { "data-index": String(i), class: atHere ? "is-here" : "" },
      h("div", { class: "paths-stop-head" },
        lock ? null : h("span", { class: "paths-grip", "aria-hidden": "true", title: "Drag to reorder" }, icon("grip", 18)),
        h("span", { class: "paths-numeral", "aria-label": `Stop ${i + 1}` }, roman(i + 1)),
        h("button", { class: "paths-stop-title", type: "button", onclick: () => host.focusStop(i) }, entry.title),
        atHere ? h("span", { class: "sty-chip sty-chip--success" }, "You are here") : null),
      text ? h("span", { class: "sty-chip " + (entry.state === "missing" ? "sty-chip--danger" : "sty-chip--honey") }, text) : null,
      host.onMap(entry) ? null : h("p", { class: "paths-hint" }, offMapText(entry)),
      branchRow,
      h("textarea", {
        class: "sty-input", rows: 1, "aria-label": `About ${entry.title} on this path`, placeholder: "About this stop", disabled: lock,
        onchange: (ev) => { entry.comment = ev.target.value; save(); },
      }, entry.comment || ""),
      h("div", { class: "paths-actions" },
        h("button", { class: "sty-btn sty-btn--ghost", type: "button", "data-action": "up", "aria-label": `Move ${entry.title} up`, disabled: lock || i === 0, onclick: () => move(i, i - 1) }, "Move up"),
        h("button", { class: "sty-btn sty-btn--ghost", type: "button", "data-action": "down", "aria-label": `Move ${entry.title} down`, disabled: lock || i === path.entries.length - 1, onclick: () => move(i, i + 1) }, "Move down"),
        h("button", { class: "sty-btn sty-btn--ghost", type: "button", "aria-label": `Remove ${entry.title} from this path`, disabled: lock, onclick: () => remove(i) }, "Remove"),
        entry.state === "trash" ? h("button", { class: "sty-btn sty-btn--ghost", type: "button", disabled: lock, onclick: () => restore(entry.id) }, "Restore") : null,
        entry.state === "not_here" ? h("button", { class: "sty-btn sty-btn--ghost", type: "button", disabled: lock, onclick: () => download(entry.id) }, "Download") : null));
    if (!lock) attachDrag(row, i);
    return row;
  }

  function attachDrag(row, i) {
    const grip = row.querySelector(".paths-grip");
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
    row.addEventListener("dragend", resetDrag);
  }

  function clearDropMarks() {
    for (const row of body.querySelectorAll(".paths-stops > li")) row.classList.remove("is-drop-before", "is-drop-after");
  }

  function resetDrag() {
    dragFrom = null;
    for (const row of body.querySelectorAll(".paths-stops > li")) {
      row.draggable = false;
      row.classList.remove("is-dragging", "is-drop-before", "is-drop-after");
    }
  }

  // The overview: a few lines that sum up the path from its stops, written by your own reader only on a tap, kept in
  // the path's file. Never written again without a tap.
  function overviewSection(lock) {
    const overview = path.overview && path.overview.text ? path.overview : null;
    const ids = overviewNotes(path.entries);
    const tooMany = ids.length > MAX_PATH_NOTES;
    const problem = h("p", { class: "paths-problem", role: "alert" });
    const parts = [h("h3", { class: "paths-sub", id: "paths-overview" }, "Overview")];
    if (editingOverview) {
      const box = h("textarea", { class: "sty-input", id: "paths-overview-text", rows: 6, "aria-label": "The overview" }, overview?.text || "");
      parts.push(box, h("div", { class: "paths-actions" },
        h("button", {
          class: "sty-btn sty-btn--primary", type: "button",
          onclick: () => {
            const text = box.value.trim();
            path.overview = text ? { ...(overview || {}), text } : { text: "" };
            editingOverview = false;
            save();
            draw();
          },
        }, "Save"),
        h("button", { class: "sty-btn sty-btn--ghost", type: "button", onclick: () => { editingOverview = false; draw(); } }, "Cancel")));
      return h("section", { class: "paths-overview", "aria-labelledby": "paths-overview" }, ...parts);
    }
    if (overview) {
      parts.push(h("div", { class: "paths-overview-text" }, overview.text.split("\n").filter((l) => l.trim()).map((l) => h("p", {}, l))));
      if (overview.stale) parts.push(h("span", { class: "sty-chip sty-chip--honey" }, "Stops changed since this was written"));
      const left = skippedTitles(path.entries, overview.skip);
      if (left.length) parts.push(h("p", { class: "paths-hint" }, `Left out because they are locked or empty: ${left.join(", ")}.`));
    } else {
      parts.push(h("p", { class: "paths-hint" }, "A few lines that sum up the path, written by your reader when you ask."));
    }
    if (tooMany) parts.push(h("p", { class: "paths-hint" }, `An overview takes up to ${MAX_PATH_NOTES} stops.`));
    const label = overview ? "Write it again" : "Write an overview";
    const write = h("button", {
      class: "sty-btn " + (overview ? "sty-btn--ghost" : "sty-btn--secondary"), type: "button",
      disabled: lock || tooMany || !ids.length,
      onclick: async () => {
        const at = path;
        write.disabled = true;
        write.textContent = "Writing…";
        problem.textContent = "";
        try {
          const r = await api.post("/api/paths/overview", { notes: ids });
          if (path !== at) return; // another path was opened meanwhile
          path.overview = { ...(path.overview || {}), text: r.text, made: r.made, skip: r.skip || [], stale: false };
          save();
          draw();
        } catch (err) {
          problem.textContent = err instanceof ApiError ? err.message : "Something went wrong.";
          write.disabled = false;
          write.textContent = label;
        }
      },
    }, label);
    parts.push(h("div", { class: "paths-actions" },
      write,
      overview ? h("button", { class: "sty-btn sty-btn--ghost", type: "button", disabled: lock, onclick: () => { editingOverview = true; draw(); body.querySelector("#paths-overview-text")?.focus(); } }, "Edit") : null,
      overview ? h("button", { class: "sty-btn sty-btn--ghost", type: "button", disabled: lock, onclick: () => { path.overview = { text: "" }; save(); draw(); } }, "Remove") : null),
    problem);
    return h("section", { class: "paths-overview", "aria-labelledby": "paths-overview" }, ...parts);
  }

  function addSection(lock) {
    const tap = h("button", {
      class: "sty-btn " + (adding ? "sty-btn--primary" : "sty-btn--secondary"), type: "button", disabled: lock, "aria-pressed": String(adding),
      onclick: () => setAdding(!adding),
    }, adding ? "Done" : "Tap notes to add them");
    if (!searchOpen) {
      return h("div", { class: "paths-add" },
        adding ? h("p", { class: "paths-hint", role: "status" }, "Tap notes on the map to add them, in order.") : null,
        h("div", { class: "paths-actions" }, tap,
          h("button", { class: "sty-btn sty-btn--ghost", type: "button", disabled: lock, onclick: () => { searchOpen = true; draw(); body.querySelector("#paths-find")?.focus(); } }, "Find a note")));
    }
    const results = h("div", { class: "paths-results" });
    let timer = null;
    const find = h("input", {
      class: "sty-input", id: "paths-find", type: "search", placeholder: "Find a note",
      onkeydown: (e) => { if (e.key === "Escape") { searchOpen = false; draw(); } },
      oninput: () => {
        clearTimeout(timer);
        const q = find.value.trim();
        const mine = ++searchSeq;
        if (!q) { setChildren(results); return; }
        timer = setTimeout(async () => {
          try {
            const r = await api.get(`/api/notes?q=${encodeURIComponent(q)}&limit=8`);
            if (mine !== searchSeq) return;
            showResults(results, r.notes || []);
          } catch (err) {
            if (mine !== searchSeq) return;
            setChildren(results, h("p", { class: "paths-empty" }, err instanceof ApiError ? err.message : "Something went wrong."));
          }
        }, 250);
      },
    });
    return h("div", { class: "paths-add" },
      h("label", { class: "sty-field", for: "paths-find" }, h("span", {}, "Find a note"), find),
      results,
      h("button", { class: "sty-btn sty-btn--ghost", type: "button", onclick: () => { searchOpen = false; draw(); } }, "Done"));
  }

  function showResults(container, notes) {
    const found = notes.filter((n) => n.id !== path.id);
    if (!found.length) {
      setChildren(container, h("p", { class: "paths-empty" }, "No notes found."));
      return;
    }
    setChildren(container, found.map((note) => {
      const already = path.entries.some((e) => e.id === note.id);
      return h("button", { class: "sty-btn sty-btn--ghost paths-result", type: "button", disabled: already, onclick: () => addNote(note) },
        h("span", { class: "paths-result-title" }, note.title),
        h("span", { class: "paths-result-path" }, already ? "Already on this path" : note.path));
    }));
  }

  function setAdding(on) {
    const next = Boolean(on) && Boolean(path) && !locked();
    if (adding === next) return;
    adding = next;
    host.adding(adding);
    if (path) draw();
  }

  // Adds a note ({ id, title, path? }) at the end. A note from the map has no path: it is asked for.
  async function addNote(note) {
    if (!path || locked()) return false;
    if (path.entries.some((e) => e.id === note.id)) {
      showToast(`“${note.title}” is already on this path.`);
      return false;
    }
    if (note.id === path.id) return false;
    const at = path;
    let file = note.path;
    if (!file) {
      try {
        file = (await api.get(`/api/notes/${encodeURIComponent(note.id)}?cover=1`)).path;
      } catch (err) {
        showToast(err instanceof ApiError ? err.message : "Couldn't add that note.");
        return false;
      }
      if (path !== at) return false;
    }
    path.entries = path.entries.concat([{ ...entryFor({ id: note.id, title: note.title, path: file }, path.path), state: "here" }]);
    save();
    draw();
    host.selected(path, { fit: false });
    return true;
  }

  function move(from, to, focus = true) {
    path.entries = moveEntry(path.entries, from, to);
    focusAfterDraw = focus ? { index: to, action: to < from ? "up" : "down" } : null;
    save();
    draw();
    host.selected(path, { fit: false });
  }

  function remove(i) {
    path.entries = removeEntry(path.entries, i);
    save();
    draw();
    host.selected(path, { fit: false });
  }

  // The note about stop i, changed on its card.
  function setComment(i, text) {
    if (!path || locked() || !path.entries[i]) return;
    path.entries[i].comment = text;
    save();
    draw();
  }

  async function restore(noteId) {
    try {
      await api.post(`/api/trash/${encodeURIComponent(noteId)}/restore`);
      await open(pathId, { fit: false });
    } catch (err) {
      setChildren(notice, errorBanner(err, () => restore(noteId)));
    }
  }

  async function download(noteId) {
    try {
      const r = await api.post(`/api/notes/${encodeURIComponent(noteId)}/download`);
      if (r && r.here === false) showToast("It will arrive at the next sync.");
      await open(pathId, { fit: false });
    } catch (err) {
      setChildren(notice, errorBanner(err, () => download(noteId)));
    }
  }

  function save() {
    const at = path;
    const id = pathId;
    saveStatus.textContent = "Saving…";
    chain = chain.then(async () => {
      if (path !== at) return;
      try {
        const r = await api.put(`/api/paths/${encodeURIComponent(id)}`, saveBody(at, base));
        base = r.version;
        saveStatus.textContent = "Saved";
        setChildren(notice);
        const stale = Boolean(r.stale); // the server says whether the overview still matches the stops
        if (at.overview?.text && Boolean(at.overview.stale) !== stale) {
          at.overview = { ...at.overview, stale };
          if (path === at && !editingOverview) draw();
        }
      } catch (err) {
        saveStatus.textContent = "";
        if (err instanceof ApiError && err.code === "conflict") {
          setChildren(notice, h("div", { class: "banner banner--danger", role: "alert" },
            h("span", { class: "grow" }, "This path changed elsewhere. Reload to see the latest."),
            h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => open(id, { fit: false }) }, "Reload")));
          return;
        }
        setChildren(notice, errorBanner(err, save));
      }
    });
  }

  function restoreFocus() {
    if (!focusAfterDraw) return;
    const { index, action } = focusAfterDraw;
    focusAfterDraw = null;
    body.querySelector(`.paths-stops li[data-index="${index}"] [data-action="${action}"]`)?.focus();
  }

  return {
    element,
    showList,
    open,
    clear,
    addNote,
    setComment,
    path: () => path,
    adding: () => adding,
    setAdding,
    // A stop was opened on the map: the panel shows it on its own, until the map lets it go.
    showStop(k, info) {
      stop = { k, ...info };
      draw();
    },
    hideStop() {
      if (!stop) return;
      stop = null;
      draw();
    },
    // A stop was opened on the map: it becomes "You are here" and is marked in the list.
    visited(i) {
      if (!path?.entries[i]) return;
      here().set(path.id, path.entries[i].id);
      draw();
    },
  };
}

function errorBanner(err, retry) {
  return h("div", { class: "banner banner--danger", role: "alert" },
    h("span", { class: "grow" }, err instanceof ApiError ? err.message : "Something went wrong."),
    h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: retry }, "Try again"));
}
