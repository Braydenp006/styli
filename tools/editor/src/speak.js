// Speaking into a note: where the person was when they tapped Speak, and putting what they said there once it has been
// written up. The place is kept through whatever is typed meanwhile. What goes in is one step to undo.
import { StateEffect, StateField } from "@codemirror/state";
import { syntaxTree } from "@codemirror/language";

const setSpot = StateEffect.define();
// The place in the text, or null when nobody is speaking into the note.
export const spot = StateField.define({
  create: () => null,
  update(at, tr) {
    for (const e of tr.effects) if (e.is(setSpot)) return e.value;
    return at === null ? null : tr.changes.mapPos(at, 1);
  },
});

const TOTAL = /^\n\n\*\*Total: [^\n]*\*\*(?=\n|$)/;
const HIDDEN = /^<!-- styli:(speakers|cards)/m; // the app's own lines at a note's end
const ITEM = /^(\s*(?:>\s?)*)([-*+]|(\d+)([.)]))(\s+)(\[[ xX]\]\s*)?/;

const cells = (line) => line.trim().replace(/^\||\|$/g, "").split("|").map((c) => c.trim().toLowerCase()).join("|");

function up(state, pos, side, name) {
  let n = syntaxTree(state).resolveInner(pos, side);
  while (n && n.name !== name) n = n.parent;
  return n;
}
const around = (state, pos, name) => up(state, pos, -1, name) || up(state, pos, 1, name);

// Where the words of a note end, before the app's own lines.
function endOf(text) {
  const m = HIDDEN.exec(text);
  return (m ? text.slice(0, m.index) : text).trimEnd().length;
}

// The table at pos, or the one the note ends with when pos is at its end: from its head to its last row, or to the total under it.
function tableAt(state, pos) {
  const text = state.doc.toString();
  let t = around(state, pos, "Table");
  const end = endOf(text);
  if (!t && pos >= end) {
    const total = text.slice(0, end).lastIndexOf("\n\n**Total: ");
    t = around(state, end, "Table") || (total >= 0 && TOTAL.exec(text.slice(total, end))?.[0].length === end - total ? around(state, total, "Table") : null);
  }
  if (!t) return null;
  const from = state.doc.lineAt(t.from).from;
  return { from, to: t.to + (TOTAL.exec(text.slice(t.to))?.[0].length || 0), head: state.doc.lineAt(t.from).text };
}

const itemAt = (state, pos) => (ITEM.test(state.doc.lineAt(pos).text) ? around(state, pos, "ListItem") : null);
const isEmpty = (state) => /^#?\s*$/.test(state.doc.toString());

// speakHere(view) remembers the cursor and says what is there, for the core: { head, list, empty }. A note opened and
// not tapped in has its cursor at the very start: speaking then goes at the end.
export function speakHere(view) {
  const { state } = view;
  const at = state.selection.main.head || endOf(state.doc.toString());
  view.dispatch({ effects: setSpot.of(at) });
  const head = tableAt(state, at)?.head || "";
  return { head, list: !head && !!itemAt(state, at), empty: isEmpty(state) };
}

// putSpoken(view, add, place, addRows) puts add ({ text, rows, items } from the core) where the person spoke, and says
// where it ends. addRows(block, rows) is the core's: the table with the rows in and its total worked out again.
export function putSpoken(view, add, place, addRows) {
  const { state } = view;
  const at = Math.min(state.field(spot) ?? (state.selection.main.head || endOf(state.doc.toString())), state.doc.length);
  const change = rowsIn(state, at, add, place, addRows) || itemsIn(state, at, add) || textIn(state, at, add.text.trim());
  const end = change.from + change.insert.length;
  view.dispatch({ changes: change, effects: setSpot.of(null), selection: { anchor: end - (change.after || 0) }, scrollIntoView: true, userEvent: "input.speak" });
}

function rowsIn(state, at, add, place, addRows) {
  const t = add.rows?.length && tableAt(state, at);
  if (!t || cells(t.head) !== cells(place?.head || "")) return null; // the table went, or has other columns now
  return { from: t.from, to: t.to, insert: addRows(state.sliceDoc(t.from, t.to), add.rows) };
}

function itemsIn(state, at, add) {
  const item = add.items?.length && itemAt(state, at);
  if (!item) return null;
  const l = state.doc.lineAt(at);
  const m = ITEM.exec(l.text);
  const bare = m[0].length >= l.text.trimEnd().length; // an item with nothing in it yet is filled in, not left behind
  const first = Number(m[3] || 0) + (bare ? 0 : 1);
  const lines = add.items.map((x, i) => m[1] + (m[3] ? first + i + m[4] : m[2]) + " " + (m[6] ? "[ ] " : "") + x).join("\n");
  if (bare) return { from: l.from, to: l.to, insert: lines };
  const to = state.doc.lineAt(state.doc.sliceString(item.from, item.to).trimEnd().length + item.from).to;
  return { from: to, to, insert: "\n" + lines };
}

function textIn(state, at, text) {
  if (isEmpty(state)) return { from: 0, to: state.doc.length, insert: text + "\n" };
  const l = state.doc.lineAt(at);
  // One plain line goes into the line the person is in; anything else, on lines of its own.
  if (l.text.trim() && !around(state, at, "Table") && !/\n|^([-*+#>|]|\d+[.)]) ?/.test(text)) {
    const pre = /(^|\s)$/.test(state.sliceDoc(l.from, at)) ? "" : " ";
    const post = /^(\s|$|[.,;:!?)])/.test(state.sliceDoc(at, l.to)) ? "" : " ";
    return { from: at, to: at, insert: pre + text + post };
  }
  const t = tableAt(state, at);
  const pos = t && at <= t.to ? t.to : l.text.trim() ? l.to : at;
  const before = state.sliceDoc(0, pos), after = state.sliceDoc(pos);
  const pre = !before.trim() ? "" : "\n".repeat(Math.max(0, 2 - /\n*$/.exec(before)[0].length));
  const post = !after.trim() ? (after ? "" : "\n") : "\n".repeat(Math.max(0, 2 - /^\n*/.exec(after)[0].length));
  return { from: pos, to: pos, insert: pre + text + post, after: post.length };
}
