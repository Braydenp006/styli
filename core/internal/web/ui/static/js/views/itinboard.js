// The board of a path (its Arrange view): the stops on a track, in path order,
// and the cards placed around them. A card tied to a stop is drawn with a line
// to it and keeps its place relative to that stop. Every change edits
// path.board in place and calls save(), which saves the whole path.
import { api } from "../api.js";
import { h, setChildren } from "../dom.js";
import { icon } from "../icons.js";
import { href } from "../router.js";
import { showToast } from "../toast.js";
import { noteFinder, overviewBody, pieceBody } from "./itinparts.js";
import { here } from "../itinhere.js";
import { END, quizNotes, scores, scoreText } from "../itinquiz.js";
import {
  cardPlace, entryFor, isNotebookLink, newCardId, placeCard, retieCard, roman, stateText, stopPlace, textReadsAsMarkup,
} from "../itinlogic.js";

const PAD = 48; // room around everything on the board
const STOP_W = 200; // keep in step with .itin-stop in app.css
const STOP_H = 72; // where a tie line meets a stop: the middle of its title bar
const CARD_W = 240; // keep in step with .itin-card in app.css
const NUDGE = 16; // an arrow key moves a card this far; with Shift, four times
const KINDS = {
  sticky: "Sticky note", todo: "To-do list", group: "Group of notes", piece: "Piece of a note", overview: "Overview",
};
const SVG = "http://www.w3.org/2000/svg";

const darkNow = () => matchMedia("(prefers-color-scheme: dark)").matches;

// Made once per path view: the covers it has fetched stay cached across draws.
// `quiz(i)` starts a quiz at stop index i, or on the whole path with END;
// `showEnding()` goes to the ending in Read.
export function createBoard({ save, quiz, showEnding }) {
  const covers = new Map(); // note ID -> picture address, "" when it has none
  let current = null; // what the board was last asked to draw

  // Draws the board for `path`. `filePath` is the path's own file, for the
  // links of notes added to a group.
  function draw({ path, filePath, locked }) {
    const stops = path.entries;
    const stopIds = stops.map((e) => e.id);
    const cards = path.board || [];

    // Board places can be negative (a card above or left of the first stop),
    // so everything is drawn shifted to keep it on the canvas.
    const places = cards.map((c) => cardPlace(c, stopIds));
    const minX = Math.min(0, ...places.map((p) => p.x));
    const minY = Math.min(0, ...places.map((p) => p.y));
    const shift = { x: PAD - minX, y: PAD - minY };
    // Finis, the ending, sits on the track after the last stop.
    const maxX = Math.max(stopPlace(stops.length).x + STOP_W, ...places.map((p) => p.x + CARD_W));
    const maxY = Math.max(STOP_H * 3, ...places.map((p) => p.y + 200));

    const lines = document.createElementNS(SVG, "svg");
    lines.setAttribute("class", "itin-board-lines");
    lines.setAttribute("aria-hidden", "true");
    const canvas = h("div", { class: "itin-board-canvas" }, lines);
    canvas.style.width = `${shift.x + maxX + 600}px`; // room to drag a card further out
    canvas.style.height = `${shift.y + maxY + 400}px`;

    // The track behind the stops.
    if (stops.length) {
      const y = shift.y + STOP_H / 2;
      const x1 = shift.x + STOP_W / 2, x2 = shift.x + stopPlace(stops.length).x + STOP_W / 2;
      // A line scored into the wax: the light lower edge first, then the groove over it.
      lines.append(line(x1, y + 1.5, x2, y + 1.5, "itin-track-edge"));
      lines.append(line(x1, y, x2, y, "itin-track"));
    }
    stops.forEach((entry, i) => canvas.append(stopBox(entry, i, shift, path)));
    if (stops.length) canvas.append(finisBox(path, shift));

    const ties = new Map(); // card ID -> its line, moved while the card is dragged
    cards.forEach((card, i) => {
      const at = places[i];
      const el = cardBox(card, i, { path, filePath, locked, stopIds, stops });
      el.style.left = `${shift.x + at.x}px`;
      el.style.top = `${shift.y + at.y}px`;
      const s = card.on ? stopIds.indexOf(card.on) : -1;
      if (s >= 0) {
        const tie = line(0, 0, 0, 0, "itin-tie");
        ties.set(card.id, tie);
        placeTie(tie, s, at, shift);
        lines.append(tie);
      }
      if (!locked) attachMove(el, card, { stopIds, shift, tie: ties.get(card.id) });
      canvas.append(el);
    });

    const scroller = h("div", { class: "itin-board" }, canvas);
    const element = h("div", { class: "itin-board-wrap" },
      locked ? null : h("div", { class: "itin-board-tools" },
        ...Object.entries(KINDS).map(([kind, label]) => h("button", {
          class: "sty-btn sty-btn--secondary", type: "button",
          onclick: (ev) => addCard(ev.currentTarget, kind, { path, stopIds, scroller, shift }),
        }, icon("plus", 16), addLabel(label)))),
      stops.length ? null : h("p", { class: "itin-empty" }, "Add notes to the path in Read to put stops on the board."),
      scroller);

    return element;
  }

  // Draws the board again in place of the one `from` is on, keeping where it
  // was scrolled to, and puts focus on `selector` in card `focus`.
  function rerender(from, focus, selector = ".itin-card-grip") {
    const wrap = from?.closest?.(".itin-board-wrap") || document.querySelector(".itin-board-wrap");
    if (!wrap || !current) return;
    const next = draw(current);
    const a = wrap.querySelector(".itin-board");
    const b = next.querySelector(".itin-board");
    wrap.replaceWith(next);
    b.scrollLeft = a.scrollLeft;
    b.scrollTop = a.scrollTop;
    if (focus) next.querySelector(`.itin-card[data-card="${CSS.escape(focus)}"] ${selector}`)?.focus();
  }

  // A stop: its number and title, linked to the note when it is here, and a
  // handwritten note's cover. The stop this device last opened says so.
  function stopBox(entry, i, shift, path) {
    const pathId = path.id;
    const at = stopPlace(i);
    const canQuiz = Boolean(quizNotes(path.entries, i).focus);
    const last = canQuiz ? scores().last(pathId, entry.id) : null;
    const onDevice = entry.state === "here";
    const atStop = here().at(pathId) === entry.id;
    const text = stateText(entry.state);
    const cover = onDevice && isNotebookLink(entry.path) ? h("div", { class: "itin-stop-cover" }) : null;
    const box = h("div", { class: "itin-stop" + (atStop ? " is-here" : ""), "data-stop": entry.id },
      h("div", { class: "itin-stop-head" },
        // The numeral is for the eye; a screen reader hears "Stop 2" instead of "I I".
        h("span", { class: "itin-entry-number", "aria-hidden": "true" }, roman(i + 1)),
        h("span", { class: "sr-only" }, `Stop ${i + 1}`),
        onDevice
          ? h("a", { class: "itin-entry-title", href: href.note(entry.id), onclick: () => here().set(pathId, entry.id) }, entry.title)
          : h("span", { class: "itin-entry-title" }, entry.title)),
      atStop ? h("span", { class: "sty-chip itin-here" }, "You are here") : null,
      text ? h("span", { class: "sty-chip" + (entry.state === "missing" ? " sty-chip--danger" : "") }, text) : null,
      cover,
      canQuiz ? h("button", {
        class: "sty-btn sty-btn--ghost itin-stop-quiz", type: "button", "aria-label": `Quiz me up to ${entry.title}`,
        title: last ? scoreText(last) : null, onclick: () => quiz(i),
      }, "Quiz me") : null);
    box.style.left = `${shift.x + at.x}px`;
    box.style.top = `${shift.y + at.y}px`;
    if (cover) fillCover(cover, entry.id);
    return box;
  }

  // Finis: the path's end, after the last stop. It shows the start of the
  // ending, if there is one, and offers a quiz on the whole path.
  function finisBox(path, shift) {
    const at = stopPlace(path.entries.length);
    const text = path.ending?.text || "";
    const first = text.split("\n").find((l) => l.trim()) || "";
    const last = scores().last(path.id, END);
    const canQuiz = quizNotes(path.entries, END).notes.length > 0;
    const box = h("div", { class: "itin-stop itin-finis", "data-stop": "finis" },
      h("div", { class: "itin-stop-head" },
        h("span", { class: "itin-entry-number" }, "Finis"),
        h("span", { class: "itin-finis-text" }, first || "No ending yet")),
      h("button", { class: "sty-btn sty-btn--ghost itin-stop-quiz", type: "button", onclick: () => showEnding() },
        first ? "Read the ending" : "Write the ending"),
      canQuiz ? h("button", {
        class: "sty-btn sty-btn--ghost itin-stop-quiz", type: "button", "aria-label": "Quiz me on the whole path",
        onclick: () => quiz(END),
      }, "Quiz me") : null,
      last ? h("span", { class: "sty-chip itin-score" }, scoreText(last)) : null);
    box.style.left = `${shift.x + at.x}px`;
    box.style.top = `${shift.y + at.y}px`;
    return box;
  }

  // A notebook's cover, or else its first page, as the atrium draws it.
  async function fillCover(box, id) {
    if (!covers.has(id)) {
      const url = "/api/notes/" + encodeURIComponent(id);
      try {
        const { pages = [], cover = -1 } = await api.get(url + "/pages");
        const p = cover >= 0 ? { index: cover } : pages.find((x) => !x.error);
        covers.set(id, p ? `${url}/pages/${p.index}` : "");
      } catch {
        return; // no cover this time; the title still says which note it is
      }
    }
    const src = covers.get(id);
    if (src) setChildren(box, h("img", { src: src + (darkNow() ? "?dark=1" : ""), alt: "", loading: "lazy" }));
  }

  // One card: a handle to move it, what kind it is, what it is tied to, its
  // body and a delete button.
  function cardBox(card, i, { path, filePath, locked, stopIds, stops }) {
    const kind = KINDS[card.kind];
    const label = kind || "Card";
    // Every edit changes `card` itself, which is the object in path.board, then saves.
    const changed = (patch) => { Object.assign(card, patch); save(); };
    const tie = h("select", {
      class: "sty-input itin-card-tie", "aria-label": `${label}: tied to`, disabled: locked,
      onchange: () => { changed(retieCard(card, tie.value, stopIds)); rerender(tie, card.id, ".itin-card-tie"); },
    },
    h("option", { value: "" }, "Not tied to a stop"),
    ...stops.map((e, s) => h("option", { value: e.id, selected: e.id === card.on }, `Tied to ${s + 1}. ${e.title}`)));
    if (card.on && !stopIds.includes(card.on)) tie.value = "";

    let bodyEl;
    if (card.kind === "sticky") bodyEl = stickyBody(card, locked, changed);
    else if (card.kind === "todo") bodyEl = todoBody(card, locked, changed);
    else if (card.kind === "group") bodyEl = groupBody(card, locked, changed, { path, filePath });
    else if (card.kind === "piece" || card.kind === "overview") {
      const redraw = (selector) => rerender(null, card.id, selector);
      bodyEl = (card.kind === "piece" ? pieceBody : overviewBody)(card, { locked, changed, redraw, path, filePath });
    }
    else bodyEl = h("p", { class: "itin-card-other" }, "A newer version of Styli made this card. It is kept as it is.");

    return h("div", { class: "itin-card itin-card--" + (kind ? card.kind : "other"), "data-card": card.id },
      h("div", { class: "itin-card-head" },
        h("button", {
          class: "itin-card-grip", type: "button", disabled: locked,
          "aria-label": `Move this ${label.toLowerCase()}. Use the arrow keys.`, title: "Drag to move",
        }, icon("grip", 18)),
        h("span", { class: "itin-card-kind" }, label),
        h("button", {
          class: "sty-btn sty-btn--ghost itin-card-delete", type: "button", disabled: locked,
          "aria-label": `Delete this ${label.toLowerCase()}`,
          onclick: (ev) => remove(ev.currentTarget, path, i),
        }, icon("close", 16))),
      tie,
      bodyEl);
  }

  function stickyBody(card, locked, changed) {
    const problem = h("p", { class: "itin-card-problem", role: "alert" });
    const box = h("textarea", {
      class: "sty-input", rows: 4, "aria-label": "Sticky note", disabled: locked,
      onchange: () => {
        if (textReadsAsMarkup(box.value)) {
          problem.textContent = "A line here reads like a link or a to-do item. Reword it, or use a to-do list.";
          return;
        }
        problem.textContent = "";
        changed({ text: box.value });
      },
    }, card.text || "");
    return h("div", { class: "itin-card-body" }, box, problem);
  }

  function todoBody(card, locked, changed) {
    const problem = h("p", { class: "itin-card-problem", role: "alert" });
    const commit = (patch) => { problem.textContent = ""; changed(patch); };
    const title = h("input", {
      class: "sty-input", type: "text", placeholder: "Title", "aria-label": "To-do list title", disabled: locked,
      value: card.text || "",
      onchange: () => {
        if (textReadsAsMarkup(title.value)) { problem.textContent = "This title reads like a link or a to-do item. Reword it."; return; }
        commit({ text: title.value.trim() });
      },
    });
    const list = h("ul", { class: "itin-card-items" }, ...(card.items || []).map((it, n) => {
      const text = h("input", {
        class: "sty-input", type: "text", value: it.text, "aria-label": "To-do item", disabled: locked,
        onchange: () => {
          const t = text.value.trim();
          const items = card.items.slice();
          if (t) items[n] = { ...it, text: t };
          else items.splice(n, 1); // emptied: gone
          commit({ items });
          if (!t) rerender(list, card.id, ".itin-card-add");
        },
      });
      return h("li", {},
        h("input", {
          type: "checkbox", checked: it.done, "aria-label": `Done: ${it.text}`, disabled: locked,
          onchange: (ev) => { const items = card.items.slice(); items[n] = { ...it, done: ev.target.checked }; commit({ items }); },
        }),
        text,
        h("button", {
          class: "sty-btn sty-btn--ghost", type: "button", "aria-label": `Remove ${it.text}`, disabled: locked,
          onclick: () => { commit({ items: card.items.filter((_, k) => k !== n) }); rerender(list, card.id, ".itin-card-add"); },
        }, icon("close", 14)));
    }));
    const add = h("input", {
      class: "sty-input itin-card-add", type: "text", placeholder: "Add an item", "aria-label": "Add an item", disabled: locked,
      onkeydown: (ev) => {
        if (ev.key !== "Enter") return;
        const t = add.value.trim();
        if (!t) return;
        commit({ items: (card.items || []).concat([{ done: false, text: t }]) });
        rerender(add, card.id, ".itin-card-add");
      },
    });
    return h("div", { class: "itin-card-body" }, title, list, add, problem);
  }

  function groupBody(card, locked, changed, { path, filePath }) {
    const problem = h("p", { class: "itin-card-problem", role: "alert" });
    const name = h("input", {
      class: "sty-input", type: "text", placeholder: "Name", "aria-label": "Group name", disabled: locked,
      value: card.text || "",
      onchange: () => {
        if (textReadsAsMarkup(name.value)) { problem.textContent = "This name reads like a link or a to-do item. Reword it."; return; }
        problem.textContent = "";
        changed({ text: name.value.trim() });
      },
    });
    const notes = h("ul", { class: "itin-card-notes" }, ...(card.notes || []).map((n, k) => {
      const onDevice = n.state === "here";
      const text = stateText(n.state);
      return h("li", {},
        onDevice
          ? h("a", { href: href.note(n.id), title: n.path }, icon("link", 14), n.title)
          : h("span", { title: n.path }, n.title),
        text ? h("span", { class: "sty-chip sty-chip--honey" }, text) : null,
        h("button", {
          class: "sty-btn sty-btn--ghost", type: "button", "aria-label": `Take ${n.title} out of this group`, disabled: locked,
          onclick: () => { changed({ notes: card.notes.filter((_, j) => j !== k) }); rerender(notes, card.id, ".itin-card-find"); },
        }, icon("close", 14)));
    }));
    const { find, results } = noteFinder({
      locked, placeholder: "Add a note", exclude: path.id,
      taken: (note) => (card.notes || []).some((x) => x.id === note.id),
      onPick: (note) => {
        changed({ notes: (card.notes || []).concat([{ ...entryFor(note, filePath), state: "here" }]) });
        rerender(null, card.id, ".itin-card-find");
      },
    });
    return h("div", { class: "itin-card-body" }, name, notes, find, results, problem);
  }

  // Deleting asks nothing; Undo on the message puts the card back, if this
  // path is still the one open.
  function remove(button, path, i) {
    const [gone] = path.board.splice(i, 1);
    save();
    rerender(button);
    showToast("Card deleted.", {
      actionLabel: "Undo",
      onAction: () => {
        if (current?.path !== path) return;
        path.board.splice(Math.min(i, path.board.length), 0, gone);
        save();
        rerender(null, gone.id);
      },
    });
  }

  function addCard(button, kind, { path, stopIds, scroller, shift }) {
    // Tied to the stop nearest the middle of what is on screen, under it.
    const mid = scroller.scrollLeft + scroller.clientWidth / 2 - shift.x;
    const s = stopIds.length ? Math.max(0, Math.min(stopIds.length - 1, Math.round((mid - STOP_W / 2) / stopPlace(1).x))) : -1;
    const on = s >= 0 ? stopIds[s] : "";
    const below = (path.board || []).filter((c) => c.on === on).length;
    const card = { id: newCardId(), kind, on, x: 0, y: 140 + below * 32, text: "", items: [], notes: [] };
    if (!on) Object.assign(card, { x: mid, y: 140 + below * 32 });
    path.board = (path.board || []).concat([card]);
    save();
    rerender(button, card.id, card.kind === "sticky" ? "textarea" : "input[type=text], input[type=search]");
  }

  // Dragging a card by its handle, or nudging it with the arrow keys. The
  // place is saved when the drag ends, or a moment after the last key.
  function attachMove(el, card, { stopIds, shift, tie }) {
    const grip = el.querySelector(".itin-card-grip");
    let start = null; // pointer and place when the drag began
    let at = cardPlace(card, stopIds);
    let timer = null;

    const show = () => {
      el.style.left = `${shift.x + at.x}px`;
      el.style.top = `${shift.y + at.y}px`;
      if (tie) placeTie(tie, stopIds.indexOf(card.on), at, shift);
    };
    const commit = () => {
      Object.assign(card, placeCard(card, at, stopIds));
      save();
      rerender(el, card.id); // the canvas may need to grow, and an untied card loses a stale tie
    };

    grip.addEventListener("pointerdown", (e) => {
      if (e.button !== 0) return;
      e.preventDefault();
      grip.setPointerCapture(e.pointerId);
      start = { x: e.clientX, y: e.clientY, at: { ...at } };
      el.classList.add("is-moving");
    });
    grip.addEventListener("pointermove", (e) => {
      if (!start) return;
      at = { x: start.at.x + e.clientX - start.x, y: start.at.y + e.clientY - start.y };
      show();
    });
    const end = (e) => {
      if (!start) return;
      const moved = at.x !== start.at.x || at.y !== start.at.y;
      start = null;
      el.classList.remove("is-moving");
      if (grip.hasPointerCapture?.(e.pointerId)) grip.releasePointerCapture(e.pointerId);
      if (moved) commit();
    };
    grip.addEventListener("pointerup", end);
    grip.addEventListener("pointercancel", end);

    grip.addEventListener("keydown", (e) => {
      const step = e.shiftKey ? NUDGE * 4 : NUDGE;
      const d = { ArrowLeft: [-step, 0], ArrowRight: [step, 0], ArrowUp: [0, -step], ArrowDown: [0, step] }[e.key];
      if (!d) return;
      e.preventDefault();
      at = { x: at.x + d[0], y: at.y + d[1] };
      show();
      clearTimeout(timer);
      timer = setTimeout(commit, 500);
    });
  }

  return {
    draw(args) {
      current = args;
      return draw(args);
    },
    // Draws the board again where it is, for a new score.
    refresh() { rerender(null); },
  };
}

// "Add a sticky note", "Add an overview".
function addLabel(label) {
  const word = label.charAt(0).toLowerCase() + label.slice(1);
  return (/^[aeiou]/.test(word) ? "Add an " : "Add a ") + word;
}

function line(x1, y1, x2, y2, cls) {
  const l = document.createElementNS(SVG, "line");
  l.setAttribute("class", cls);
  l.setAttribute("x1", x1); l.setAttribute("y1", y1); l.setAttribute("x2", x2); l.setAttribute("y2", y2);
  return l;
}

// The tie from stop `s` to a card at `at`: from the middle of the stop's title
// bar to the card's top middle.
function placeTie(tie, s, at, shift) {
  if (s < 0) return;
  const stop = stopPlace(s);
  tie.setAttribute("x1", shift.x + stop.x + STOP_W / 2);
  tie.setAttribute("y1", shift.y + stop.y + STOP_H / 2);
  tie.setAttribute("x2", shift.x + at.x + CARD_W / 2);
  tie.setAttribute("y2", shift.y + at.y);
}
