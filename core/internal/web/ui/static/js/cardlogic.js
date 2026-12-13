// Small helpers for a note's sticky notes and to-dos, kept apart from the DOM so they can be tested with `node --test`.

// How many to-do items are not ticked yet.
export function openCount(cards) {
  let n = 0;
  for (const c of cards || []) {
    if (c.kind !== "todo") continue;
    for (const it of c.items || []) if (!it.done) n++;
  }
  return n;
}

// "2 to-dos" for a cover or a card; "" for none.
export function openText(n) {
  if (!n) return "";
  return `${n} ${n === 1 ? "to-do" : "to-dos"}`;
}

// The same cards are shown in several places at once (a stop's card and the note's side panel): a change in one tells
// the others. The event carries the note's ID, its open to-do count and the element that made the change.
const EVENT = "styli:cards-changed";

export function cardsChanged(noteId, open, sender = null) {
  if (typeof document === "undefined") return;
  document.dispatchEvent(new CustomEvent(EVENT, { detail: { id: noteId, open, sender } }));
}

// Calls fn(detail) when the cards of noteId changed somewhere other than `self` (an element, or null to hear every
// change). Gives a function that stops listening.
export function onCardsChanged(noteId, fn, self = null) {
  if (typeof document === "undefined") return () => {};
  const listener = (e) => {
    if (noteId != null && e.detail?.id !== noteId) return;
    if (self && e.detail?.sender === self) return;
    fn(e.detail);
  };
  document.addEventListener(EVENT, listener);
  return () => document.removeEventListener(EVENT, listener);
}

// The hidden line a typed note's cards block starts with (notecards.Marker in the core).
export const CARDS_MARKER = "<!-- styli:cards -->";
const FENCE = /^ {0,3}(`{3,}|~{3,})/;

// A note's Markdown as [its own text, its cards block], as the core's notecards.Split: the block is the marker line and
// everything after it, trimmed, or "" when there is none. A marker inside a code block is only text.
export function splitCards(md) {
  const lines = String(md ?? "").split("\n");
  let fence = "";
  for (let i = 0; i < lines.length; i++) {
    const m = FENCE.exec(lines[i]);
    if (m) {
      if (!fence) fence = m[1][0];
      else if (m[1].startsWith(fence)) fence = "";
      continue;
    }
    if (!fence && lines[i].trim() === CARDS_MARKER) {
      return [lines.slice(0, i).join("\n"), lines.slice(i).join("\n").replace(/[ \t\r\n]+$/, "")];
    }
  }
  return [String(md ?? ""), ""];
}

// The text and the block back together, as the core's notecards.Join.
export function joinCards(body, block) {
  if (!String(block ?? "").trim()) return body;
  const b = String(body).replace(/[ \t\r\n]+$/, "");
  return b === "" ? block + "\n" : b + "\n\n" + block + "\n";
}
