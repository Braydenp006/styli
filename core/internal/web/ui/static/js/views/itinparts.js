// The board's two cards that show other notes: a piece, one part of one note
// shown live (under a heading of a typed note, or a page of a notebook, maybe
// cut to a box), and an overview, a few lines the reader wrote from the notes
// it lists. Both keep a link to each real note. The board (itinboard.js) owns
// the card itself; these only draw its body and call `changed(patch)`.
import { api, ApiError } from "../api.js";
import { h, setChildren } from "../dom.js";
import { icon } from "../icons.js";
import { href } from "../router.js";
import { renderMarkdown } from "../render.js";
import {
  areaText, cropStyle, entryFor, isNotebookLink, MAX_OVERVIEW_NOTES, overviewState, parseArea, piecePart, stateText,
} from "../itinlogic.js";

const darkNow = () => matchMedia("(prefers-color-scheme: dark)").matches;
const failText = (err) => (err instanceof ApiError ? err.message : "Something went wrong.");

// A search box that finds notes and calls onPick(note) for the one chosen.
// `taken(note)` marks a note that is already on the card. Shared with the group card.
export function noteFinder({ locked, placeholder, exclude, taken, onPick }) {
  const results = h("div", { class: "itin-card-results" });
  let timer = null;
  let seq = 0; // only the newest search may fill the results
  const find = h("input", {
    class: "sty-input itin-card-find", type: "search", placeholder, "aria-label": placeholder, disabled: locked,
    oninput: () => {
      clearTimeout(timer);
      const q = find.value.trim();
      const mine = ++seq;
      if (!q) { setChildren(results); return; }
      timer = setTimeout(async () => {
        try {
          const r = await api.get(`/api/notes?q=${encodeURIComponent(q)}&limit=6`);
          if (mine !== seq) return;
          const found = (r.notes || []).filter((note) => note.id !== exclude);
          setChildren(results, found.length ? found.map((note) => {
            const already = taken(note);
            return h("button", {
              class: "sty-btn sty-btn--ghost", type: "button", disabled: already,
              onclick: () => onPick(note),
            }, note.title, already ? h("span", { class: "itin-result-note" }, "Already here") : null);
          }) : h("p", { class: "itin-empty" }, "No notes found."));
        } catch (err) {
          if (mine !== seq) return;
          setChildren(results, h("p", { class: "itin-empty" }, failText(err)));
        }
      }, 250);
    },
  });
  return { find: locked ? null : find, results };
}

// One note's line on a card: its title as a link to the real note when it is
// on this device, and a chip when it is not.
function noteLine(n, onRemove, locked) {
  const text = stateText(n.state);
  return h("li", {},
    n.state === "here"
      ? h("a", { href: href.note(n.id), title: "Open " + n.title }, icon("link", 14), n.title)
      : h("span", { title: n.path }, n.title),
    text ? h("span", { class: "sty-chip sty-chip--honey" }, text) : null,
    onRemove ? h("button", {
      class: "sty-btn sty-btn--ghost", type: "button", "aria-label": `Take ${n.title} off this card`, disabled: locked,
      onclick: onRemove,
    }, icon("close", 14)) : null);
}

// ---- a piece ----

export function pieceBody(card, { locked, changed, redraw, path, filePath }) {
  const problem = h("p", { class: "itin-card-problem", role: "alert" });
  const note = (card.notes || [])[0];
  if (!note) {
    const { find, results } = noteFinder({
      locked, placeholder: "Find the note", exclude: path.id, taken: () => false,
      onPick: (picked) => {
        changed({ notes: [{ ...entryFor(picked, filePath), state: "here" }] });
        redraw(isNotebookLink(picked.path) ? ".itin-piece-page" : ".itin-piece-heading");
      },
    });
    return h("div", { class: "itin-card-body" },
      h("p", { class: "itin-card-hint" }, "Pick a note, then the part of it to show here."),
      find, results, problem);
  }

  const set = (patch) => changed({ notes: [{ ...note, ...patch }] });
  const top = h("ul", { class: "itin-card-notes" }, noteLine(note, locked ? null : () => {
    changed({ notes: [] });
    redraw(".itin-card-find");
  }, locked));
  if (note.state !== "here") {
    return h("div", { class: "itin-card-body" }, top,
      h("p", { class: "itin-card-hint" }, "This part shows once the note is on this device."));
  }
  const view = h("div", { class: "itin-piece-view", "aria-live": "polite" });
  const body = h("div", { class: "itin-card-body" }, top);
  if (isNotebookLink(note.path)) pageChoice(body, view, note, { locked, set, problem, redraw });
  else headingChoice(body, view, note, { locked, set, problem });
  body.append(view, problem);
  return body;
}

// A typed note: pick a heading, then the text under it shows, as it is now.
function headingChoice(body, view, note, { locked, set, problem }) {
  const part = piecePart(note.part);
  const chosen = part.kind === "heading" ? part.value : "";
  const pick = h("select", {
    class: "sty-input itin-piece-heading", "aria-label": "The heading to show", disabled: locked,
    onchange: () => {
      set({ part: pick.value ? "heading:" + pick.value : "", area: "" });
      showSection(view, note.id, pick.value, problem);
    },
  }, h("option", { value: "" }, "Pick a heading"));
  body.append(pick);
  const url = "/api/notes/" + encodeURIComponent(note.id);
  api.get(url + "/headings").then(({ headings = [] }) => {
    if (!headings.length) {
      pick.replaceWith(h("p", { class: "itin-card-hint" }, "This note has no headings yet. Add one to show a part of it."));
      return;
    }
    const seen = new Set();
    for (const hd of headings) {
      if (seen.has(hd.text.toLowerCase())) continue; // the first of two alike is the one shown
      seen.add(hd.text.toLowerCase());
      pick.append(h("option", { value: hd.text, selected: hd.text === chosen }, " ".repeat(Math.max(0, hd.level - 1)) + hd.text));
    }
    // A heading that was renamed or removed stays picked, so the card says what it was looking for.
    if (chosen && !seen.has(chosen.toLowerCase())) pick.append(h("option", { value: chosen, selected: true }, chosen + " (gone)"));
  }).catch((err) => { problem.textContent = failText(err); });
  if (chosen) showSection(view, note.id, chosen, problem);
}

async function showSection(view, id, heading, problem) {
  problem.textContent = "";
  if (!heading) { setChildren(view); return; }
  try {
    const r = await api.get(`/api/notes/${encodeURIComponent(id)}/section?heading=${encodeURIComponent(heading)}`);
    if (!r.found) {
      setChildren(view, h("p", { class: "itin-card-hint" }, `The heading "${heading}" isn't in this note anymore. Pick another.`));
      return;
    }
    if (!r.text.trim()) {
      setChildren(view, h("p", { class: "itin-card-hint" }, "Nothing is written under this heading yet."));
      return;
    }
    const out = h("div", { class: "prose itin-piece-text" });
    await renderMarkdown(out, r.text);
    setChildren(view, out);
  } catch (err) {
    problem.textContent = failText(err);
  }
}

// A notebook: pick a page, then maybe drag a box on it to show only that.
function pageChoice(body, view, note, { locked, set, problem, redraw }) {
  const part = piecePart(note.part);
  const chosen = part.kind === "page" ? part.value : "";
  const url = "/api/notes/" + encodeURIComponent(note.id);
  const pick = h("select", {
    class: "sty-input itin-piece-page", "aria-label": "The page to show", disabled: locked,
    onchange: () => { set({ part: pick.value ? "page:" + pick.value : "", area: "" }); redraw(".itin-piece-page"); },
  }, h("option", { value: "" }, "Pick a page"));
  body.append(pick);
  api.get(url + "/pages").then(({ pages = [] }) => {
    const good = pages.filter((p) => !p.error);
    good.forEach((p, k) => pick.append(h("option", { value: p.name, selected: p.name === chosen }, `Page ${k + 1}`)));
    if (!chosen) return;
    const page = good.find((p) => p.name === chosen);
    if (!page) {
      setChildren(view, h("p", { class: "itin-card-hint" }, "That page isn't in this notebook anymore. Pick another."));
      return;
    }
    showPage(view, `${url}/pages/${page.index}`, page, note, { locked, set, redraw });
  }).catch((err) => { problem.textContent = failText(err); });
}

function showPage(view, src, page, note, { locked, set, redraw }) {
  const img = h("img", { src: src + (darkNow() ? "?dark=1" : ""), alt: "", draggable: "false" });
  const area = parseArea(note.area);
  if (area) {
    // Only the box shows: the picture is larger than its frame and moved so the box fills it.
    const s = cropStyle(area, page.width || 1, page.height || 1);
    const frame = h("div", { class: "itin-piece-crop" }, img);
    frame.style.aspectRatio = s.aspect;
    Object.assign(img.style, { left: s.left, top: s.top, width: s.width, height: s.height });
    setChildren(view, frame, locked ? null : h("button", {
      class: "sty-btn sty-btn--ghost", type: "button",
      onclick: () => { set({ area: "" }); redraw(".itin-piece-page"); },
    }, "Show the whole page"));
    return;
  }
  // The whole page, with a box to drag over the part to keep.
  const box = h("div", { class: "itin-piece-box", hidden: true });
  const frame = h("div", { class: "itin-piece-whole" }, img, box);
  setChildren(view, frame, locked ? null : h("p", { class: "itin-card-hint" }, "Drag over the page to show only part of it."));
  if (locked) return;
  let from = null;
  const at = (e) => {
    const r = frame.getBoundingClientRect();
    return { x: (e.clientX - r.left) / r.width, y: (e.clientY - r.top) / r.height };
  };
  const draw = (a, b) => {
    box.hidden = false;
    box.style.left = `${Math.max(0, Math.min(a.x, b.x)) * 100}%`;
    box.style.top = `${Math.max(0, Math.min(a.y, b.y)) * 100}%`;
    box.style.width = `${Math.abs(a.x - b.x) * 100}%`;
    box.style.height = `${Math.abs(a.y - b.y) * 100}%`;
  };
  frame.addEventListener("pointerdown", (e) => {
    if (e.button !== 0) return;
    e.preventDefault();
    e.stopPropagation(); // not a drag of the card
    frame.setPointerCapture(e.pointerId);
    from = at(e);
  });
  frame.addEventListener("pointermove", (e) => { if (from) draw(from, at(e)); });
  const end = (e) => {
    if (!from) return;
    const text = areaText(from, at(e));
    from = null;
    box.hidden = true;
    if (text) { set({ area: text }); redraw(".itin-piece-page"); }
  };
  frame.addEventListener("pointerup", end);
  frame.addEventListener("pointercancel", () => { from = null; box.hidden = true; });
}

// ---- an overview ----

export function overviewBody(card, { locked, changed, redraw, path, filePath }) {
  const problem = h("p", { class: "itin-card-problem", role: "alert" });
  const notes = card.notes || [];
  const list = h("ul", { class: "itin-card-notes" }, ...notes.map((n, k) => noteLine(n, locked ? null : () => {
    changed({ notes: notes.filter((_, j) => j !== k), stale: Boolean(card.made) }); // the text no longer fits the list
    redraw(".itin-card-find");
  }, locked)));
  const full = notes.length >= MAX_OVERVIEW_NOTES;
  const { find, results } = noteFinder({
    locked: locked || full, placeholder: "Add a note", exclude: path.id,
    taken: (note) => notes.some((x) => x.id === note.id),
    onPick: (picked) => {
      changed({ notes: notes.concat([{ ...entryFor(picked, filePath), state: "here" }]), stale: Boolean(card.made) });
      redraw(".itin-card-find");
    },
  });

  const state = overviewState(card);
  const text = state === "empty" ? null : h("div", { class: "itin-overview-text" },
    ...card.text.split("\n").filter((l) => l.trim()).map((l) => h("p", {}, l)));
  const chip = state === "stale"
    ? h("span", { class: "sty-chip sty-chip--honey" }, "Notes changed since this was written")
    : null;
  const write = locked || !notes.length ? null : h("button", {
    class: "sty-btn " + (state === "ready" ? "sty-btn--ghost" : "sty-btn--secondary"), type: "button",
    onclick: async (ev) => {
      const button = ev.currentTarget;
      button.disabled = true;
      button.textContent = "Writing…";
      problem.textContent = "";
      try {
        const r = await api.post("/api/itineraria/overview", { notes: notes.map((n) => n.id) });
        changed({ text: r.text, made: r.made, stale: false });
        redraw(".itin-overview-write");
      } catch (err) {
        problem.textContent = failText(err);
        button.disabled = false;
        button.textContent = state === "empty" ? "Write an overview" : "Write it again";
      }
    },
  }, state === "empty" ? "Write an overview" : "Write it again");
  if (write) write.classList.add("itin-overview-write");

  return h("div", { class: "itin-card-body" },
    text, chip,
    notes.length ? h("p", { class: "itin-card-label" }, "Written from") : h("p", { class: "itin-card-hint" }, "Add the notes to sum up."),
    list,
    find, results,
    full ? h("p", { class: "itin-card-hint" }, `An overview takes up to ${MAX_OVERVIEW_NOTES} notes.`) : null,
    write, problem);
}
