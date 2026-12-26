// The formatting commands behind the toolbar and the shortcuts. They only
// insert or remove Markdown characters, the way you would by hand.
import { syntaxTree } from "@codemirror/language";
import { undo, redo } from "@codemirror/commands";
import { EditorSelection } from "@codemirror/state";

const linesOf = (state) => {
  const out = [];
  const seen = new Set();
  for (const r of state.selection.ranges) {
    for (let p = state.doc.lineAt(r.from).number; p <= state.doc.lineAt(r.to).number; p++) {
      if (!seen.has(p)) { seen.add(p); out.push(state.doc.line(p)); }
    }
  }
  return out;
};

// wrap puts a mark (**, *, ~~, `) round each selection, or takes it off if it is already there.
export function wrap(view, mark) {
  view.dispatch(view.state.changeByRange((r) => {
    let { from, to } = r;
    const n = mark.length;
    if (from === to) { // no selection: use the word under the cursor
      const w = view.state.wordAt(from);
      if (w) { from = w.from; to = w.to; }
    }
    const before = from - n < 0 ? "" : view.state.sliceDoc(from - n, from);
    const after = view.state.sliceDoc(to, to + n);
    if (before === mark && after === mark) {
      return { changes: [{ from: from - n, to: from }, { from: to, to: to + n }], range: EditorSelection.range(from - n, to - n) };
    }
    return { changes: [{ from, insert: mark }, { from: to, insert: mark }], range: from === to ? EditorSelection.cursor(from + n) : EditorSelection.range(from + n, to + n) };
  }));
  view.focus();
  return true;
}

export function link(view) {
  view.dispatch(view.state.changeByRange((r) => {
    const text = view.state.sliceDoc(r.from, r.to);
    const ins = `[${text}]()`;
    return { changes: { from: r.from, to: r.to, insert: ins }, range: EditorSelection.cursor(r.from + ins.length - 1) };
  }));
  view.focus();
  return true;
}

const HEAD = /^(#{1,6})\s+/;
export function heading(view, level) {
  const changes = [];
  for (const l of linesOf(view.state)) {
    const m = HEAD.exec(l.text);
    const same = m && m[1].length === level;
    const strip = m ? m[0].length : 0;
    changes.push({ from: l.from, to: l.from + strip, insert: level && !same ? "#".repeat(level) + " " : "" });
  }
  view.dispatch({ changes });
  view.focus();
  return true;
}

const LIST = { bullet: /^(\s*)[-*+]\s(?!\[[ xX]\])/, number: /^(\s*)\d+\.\s/, task: /^(\s*)[-*+]\s\[[ xX]\]\s/, quote: /^(\s*)>\s?/ };
const ANY_LIST = /^(\s*)([-*+]\s\[[ xX]\]\s|[-*+]\s|\d+\.\s)/;

export function list(view, kind) {
  const lines = linesOf(view.state);
  const on = lines.every((l) => LIST[kind].test(l.text)); // all lines already have it: take it off
  const changes = lines.map((l, i) => {
    const indent = /^\s*/.exec(l.text)[0];
    if (kind === "quote") {
      return on ? { from: l.from, to: l.from + LIST.quote.exec(l.text)[0].length, insert: "" } : { from: l.from, to: l.from, insert: "> " };
    }
    const cur = ANY_LIST.exec(l.text); // switching from another list: replace its marker
    const add = on ? "" : { bullet: "- ", number: `${i + 1}. `, task: "- [ ] " }[kind];
    return { from: l.from + indent.length, to: l.from + (cur ? cur[0].length : indent.length), insert: add };
  });
  view.dispatch({ changes });
  view.focus();
  return true;
}

export function insertBlock(view, text) {
  const { to } = view.state.selection.main;
  const l = view.state.doc.lineAt(to);
  const ins = (l.text.trim() ? "\n\n" : "\n") + text + "\n";
  view.dispatch({ changes: { from: l.to, insert: ins }, selection: { anchor: l.to + ins.length } });
  view.focus();
  return true;
}

export const rule = (v) => insertBlock(v, "---");
export const table = (v) => insertBlock(v, "| Column 1 | Column 2 |\n| --- | --- |\n|  |  |");
export const codeBlock = (v) => insertBlock(v, "```\n\n```");

const RUN = {
  undo: (v) => { const did = undo(v); v.focus(); return did; }, redo: (v) => { const did = redo(v); v.focus(); return did; },
  bold: (v) => wrap(v, "**"), italic: (v) => wrap(v, "*"), strike: (v) => wrap(v, "~~"), code: (v) => wrap(v, "`"),
  link, heading, bullet: (v) => list(v, "bullet"), number: (v) => list(v, "number"),
  task: (v) => list(v, "task"), quote: (v) => list(v, "quote"), rule, table, codeblock: codeBlock,
};

// run does a toolbar or menu command by name (arg: the heading's level). False for a name it does not know.
export const run = (view, name, arg) => RUN[name]?.(view, arg) ?? false;

// What is true at the cursor, for the toolbar's pressed buttons.
export function stateAt(state) {
  const head = state.selection.main.head;
  const l = state.doc.lineAt(head);
  const out = { heading: 0, bold: false, italic: false, strike: false, code: false, link: false, bullet: false, number: false, task: false, quote: false };
  const m = HEAD.exec(l.text);
  if (m) out.heading = m[1].length;
  out.task = LIST.task.test(l.text);
  out.bullet = !out.task && LIST.bullet.test(l.text);
  out.number = LIST.number.test(l.text);
  out.quote = LIST.quote.test(l.text);
  for (let n = syntaxTree(state).resolveInner(head, -1); n; n = n.parent) {
    if (n.name === "StrongEmphasis") out.bold = true;
    else if (n.name === "Emphasis") out.italic = true;
    else if (n.name === "Strikethrough") out.strike = true;
    else if (n.name === "InlineCode") out.code = true;
    else if (n.name === "Link") out.link = true;
  }
  return out;
}
