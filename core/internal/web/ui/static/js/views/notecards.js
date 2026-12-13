// A note's sticky notes and to-dos (DESIGN.md, "Sticky notes and to-dos"), as one section that any screen can hold:
// the Nexus card, a path stop's card and the note's side panel. The cards belong to the note, so each place shows the
// same ones. Every change is one card sent to the server on its own (POST /api/notes/{id}/cards), so a card changed
// here never undoes text typed in the note, and two places changing different cards never undo each other. A removal
// offers Undo, which puts the card back where it was.
import { api, ApiError } from "../api.js";
import { h, setChildren } from "../dom.js";
import { icon } from "../icons.js";
import { showToast } from "../toast.js";
import { cardsChanged, onCardsChanged, openCount } from "../cardlogic.js";

// createNoteCards(noteId) gives { element, load() }. The section loads itself once it is made.
export function createNoteCards(noteId, { heading = "Sticky notes and to-dos" } = {}) {
  const problem = h("p", { class: "cards-problem", role: "alert" });
  const list = h("div", { class: "cards-list" });
  const addSticky = h("button", { class: "sty-btn sty-btn--ghost", type: "button", onclick: () => add("sticky") }, icon("plus", 16), "Add a sticky note");
  const addTodo = h("button", { class: "sty-btn sty-btn--ghost", type: "button", onclick: () => add("todo") }, icon("plus", 16), "Add a to-do");
  const tools = h("div", { class: "cards-tools" }, addSticky, addTodo);
  const element = h("section", { class: "cards", "aria-label": heading },
    h("h3", { class: "cards-heading" }, heading), list, tools, problem);

  let cards = [];
  let readonly = false;
  let seq = 0;
  let chain = Promise.resolve(); // one change at a time, in the order they were made
  let focusAfter = null; // { id, part } to focus once drawn

  const url = `/api/notes/${encodeURIComponent(noteId)}/cards`;

  async function load() {
    const mine = ++seq;
    try {
      const r = await api.get(url);
      if (mine !== seq) return;
      took(r);
    } catch (err) {
      if (mine !== seq) return;
      list.textContent = "";
      tools.hidden = true;
      problem.textContent = err instanceof ApiError ? err.message : "Couldn't load the sticky notes and to-dos.";
    }
  }

  function took(r) {
    cards = Array.isArray(r?.cards) ? r.cards : [];
    readonly = Boolean(r?.readonly);
    problem.textContent = readonly ? "This note was changed on two devices. Settle it in the editor first." : "";
    tools.hidden = readonly;
    draw();
  }

  // One change: a card to put ({ card, at }) or one to take away ({ remove }). Resolves to the answer, or null.
  function send(body) {
    seq++; // a load still in flight would draw the cards from before this change
    const run = chain.then(async () => {
      try {
        const r = await api.post(url, body);
        took(r);
        cardsChanged(noteId, openCount(cards), element);
        return r;
      } catch (err) {
        problem.textContent = err instanceof ApiError ? err.message : "Couldn't save that change.";
        return null;
      }
    });
    chain = run;
    return run;
  }

  async function add(kind) {
    const r = await send({ card: { kind, text: "", items: [] } });
    const made = r?.cards?.[r.cards.length - 1];
    if (made) {
      focusAfter = { id: made.id, part: kind === "todo" ? "title" : "text" };
      draw();
    }
  }

  function put(card) {
    return send({ card: { id: card.id, kind: card.kind, text: card.text, items: card.items || [], extra: card.extra || undefined } });
  }

  async function remove(card) {
    const at = cards.findIndex((c) => c.id === card.id);
    const r = await send({ remove: card.id });
    if (!r) return;
    showToast(card.kind === "todo" ? "To-do removed." : "Sticky note removed.", {
      actionLabel: "Undo",
      onAction: () => send({ card: { id: card.id, kind: card.kind, text: card.text, items: card.items || [], extra: card.extra || undefined }, at }),
    });
  }

  function draw() {
    if (!cards.length) {
      setChildren(list, readonly ? null : h("p", { class: "cards-empty" }, "None yet."));
      return;
    }
    setChildren(list, ...cards.map((c) => (c.kind === "todo" ? todoCard(c) : c.kind === "sticky" ? stickyCard(c) : otherCard(c))));
    if (focusAfter) {
      const { id, part } = focusAfter;
      focusAfter = null;
      list.querySelector(`[data-card="${CSS.escape(id)}"] [data-part="${part}"]`)?.focus();
    }
  }

  function removeBtn(card, what) {
    return h("button", {
      class: "sty-icon-btn cards-remove", type: "button", "aria-label": `Remove this ${what}`, disabled: readonly,
      onclick: () => remove(card),
    }, icon("close", 16));
  }

  function stickyCard(card) {
    const box = h("textarea", {
      class: "sty-input", rows: 3, "data-part": "text", "aria-label": "Sticky note", disabled: readonly,
      onchange: () => { card.text = box.value; put(card); },
    }, card.text || "");
    return h("div", { class: "cards-card cards-card--sticky", "data-card": card.id },
      h("div", { class: "cards-card-head" }, h("span", { class: "cards-kind" }, "Sticky note"), removeBtn(card, "sticky note")),
      box);
  }

  function todoCard(card) {
    const items = card.items || [];
    const title = h("input", {
      class: "sty-input", type: "text", "data-part": "title", placeholder: "Title (optional)", "aria-label": "To-do title",
      value: card.text || "", disabled: readonly,
      onchange: () => { card.text = title.value; put(card); },
    });
    const rows = items.map((it, k) => {
      const tick = h("input", {
        type: "checkbox", checked: it.done, disabled: readonly, "aria-label": `Done: ${it.text}`,
        onchange: () => { card.items = items.map((x, j) => (j === k ? { ...x, done: tick.checked } : x)); put(card); },
      });
      const text = h("input", {
        class: "sty-input", type: "text", value: it.text, disabled: readonly, "aria-label": "To-do item",
        onchange: () => {
          const t = text.value.trim();
          card.items = t ? items.map((x, j) => (j === k ? { ...x, text: t } : x)) : items.filter((_, j) => j !== k);
          put(card);
        },
      });
      return h("li", { class: it.done ? "is-done" : "" }, tick, text);
    });
    const next = h("input", {
      class: "sty-input", type: "text", "data-part": "item", placeholder: "Add an item", "aria-label": "Add an item", disabled: readonly,
      onkeydown: (e) => {
        if (e.key !== "Enter") return;
        e.preventDefault();
        const t = next.value.trim();
        if (!t) return;
        card.items = items.concat([{ done: false, text: t }]);
        focusAfter = { id: card.id, part: "item" };
        put(card);
      },
    });
    return h("div", { class: "cards-card cards-card--todo", "data-card": card.id },
      h("div", { class: "cards-card-head" }, h("span", { class: "cards-kind" }, "To-do"), removeBtn(card, "to-do")),
      title,
      h("ul", { class: "cards-items" }, ...rows),
      readonly ? null : next);
  }

  // A kind this version does not know: shown as written, kept, and only removable.
  function otherCard(card) {
    return h("div", { class: "cards-card", "data-card": card.id },
      h("div", { class: "cards-card-head" }, h("span", { class: "cards-kind" }, card.kind), removeBtn(card, "card")),
      card.text ? h("p", { class: "cards-other" }, card.text) : null);
  }

  // Another place changed this note's cards: show them again.
  const stop = onCardsChanged(noteId, () => { if (element.isConnected) load(); else stop(); }, element);

  load();
  return { element, load };
}
