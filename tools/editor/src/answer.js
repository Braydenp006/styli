// The answer to a sum, shown in grey when "=" is typed after it: "12*7.5=" shows 90. It is only shown: the note
// changes when the person takes it, with Tab or a tap. The sum's * become × then: Markdown reads the * of two sums
// in one paragraph as italics, and hides them ("12*7.5=90" would look like "127.5=90"). Sums are read by hand here (nothing is run as code), with the
// functions the charts know (apple/StyliKit ExprParser.swift, android ExprParser.kt).
import { EditorView, ViewPlugin, Decoration, WidgetType, keymap } from "@codemirror/view";
import { EditorState, Prec } from "@codemirror/state";
import { inCode } from "./extras.js";

const FUNCTIONS = {
  sin: Math.sin, cos: Math.cos, tan: Math.tan, asin: Math.asin, acos: Math.acos, atan: Math.atan, sinh: Math.sinh,
  cosh: Math.cosh, tanh: Math.tanh, sqrt: Math.sqrt, abs: Math.abs, ln: Math.log, log: Math.log10, log2: Math.log2,
  exp: Math.exp, floor: Math.floor, ceil: Math.ceil, round: Math.round, sign: Math.sign,
};
const CONSTANTS = { pi: Math.PI, e: Math.E };
const OPERATORS = { "×": "*", x: "*", X: "*", "÷": "/", "−": "-", "–": "-" };
const TOKEN = /([$€£]?(?:\d{1,3}(?:,\d{3})+(?!\d)(?:\.\d+)?|\d+(?:\.\d+)?|\.\d+))|(log2|[a-wyzA-WYZ][a-zA-Z]*)|([-+*/^()%×÷−–xX])/y;
const LIST = /^\s*(?:>\s?)*\s*(?:(?:[-*+]|\d+[.)])\s+(?:\[[ xX]\]\s+)?)?/; // "- [ ] 3*4=" is a list item, not a minus
const MAX = 200; // a longer line is prose, and only its end is read

// tokens reads text into [{ v, at, end }], or null at the first thing no sum holds.
function tokens(text) {
  const out = [];
  for (let i = 0; i < text.length;) {
    if (/\s/.test(text[i])) { i++; continue; }
    TOKEN.lastIndex = i;
    const m = TOKEN.exec(text);
    if (!m) return null;
    const v = m[1] ? Number(m[1].replace(/[$€£,]/g, "")) : m[2] ? m[2].toLowerCase() : OPERATORS[m[3]] || m[3];
    out.push({ v, at: i, end: i = TOKEN.lastIndex });
  }
  return out;
}

// sum is the value of text, or null when it is not a sum: words, a bracket left open, or only a number.
function sum(text) {
  const t = tokens(text);
  if (!t) return null;
  let i = 0, worked = false;
  const is = (v) => t[i]?.v === v;
  const bad = () => { throw new SyntaxError("not a sum"); };
  const add = () => {
    let l = times();
    while (is("+") || is("-")) { const plus = t[i++].v === "+"; const r = times(); l = plus ? l + r : l - r; worked = true; }
    return l;
  };
  const times = () => {
    let l = unary();
    for (;;) {
      if (is("*")) { i++; l *= unary(); }
      else if (is("/")) { i++; l /= unary(); }
      else if (i > 0 && t[i] && t[i].at === t[i - 1].end && (is("(") || t[i - 1].v === ")" || t[i].v in CONSTANTS || t[i].v in FUNCTIONS) && !is(")") && !is("+") && !is("-")) l *= power(); // "2(3+4)", "2pi"
      else return l;
      worked = true;
    }
  };
  const unary = () => {
    if (!is("-")) return power();
    if (t[i + 1]?.at !== t[i].end) bad(); // "- 3" is a dash, not a minus sign
    i++;
    return -unary();
  };
  const power = () => { // to the right, and tighter than a minus in front: -2^2 is -4
    let l = atom();
    while (is("%")) { i++; l /= 100; worked = true; }
    if (is("^")) { i++; l **= unary(); worked = true; }
    return l;
  };
  const atom = () => {
    const v = t[i++]?.v;
    if (typeof v === "number") return v;
    if (Object.hasOwn(CONSTANTS, v ?? "")) return CONSTANTS[v];
    const f = Object.hasOwn(FUNCTIONS, v ?? "") ? FUNCTIONS[v] : null;
    if (f ? !is("(") : v !== "(") bad();
    if (f) { i++; worked = true; }
    const n = add();
    if (!is(")")) bad();
    i++;
    return f ? f(n) : n;
  };
  try {
    const n = add();
    return i === t.length && worked && Number.isFinite(n) ? n : null;
  } catch {
    return null;
  }
}

// answerTo is what follows the "=" that ends text, and where its sum starts ("Total: 12*7.5=" gives { text: "90",
// start: 7 }), or null. The longest sum that ends there counts, and only a whole one: "y + 3*4=" has a part nobody can work out, so it has no answer.
export function answerTo(text) {
  const m = /^(.*[^=<>!:~\s])(\s*)=(\s?)$/s.exec(text);
  if (!m) return null;
  let left = m[1].slice(LIST.exec(m[1])[0].length);
  if (left.length > MAX) left = left.slice(-MAX).replace(/^\S*/, "");
  const skipped = m[1].length - left.length;
  for (let i = 0; i < left.length; i++) {
    if (!/[-\d.(a-zA-Z$€£−–]/.test(left[i]) || (i > 0 && !/[\s:;,=|$"'“‘]/.test(left[i - 1]))) continue;
    if (/[-+*/^×÷−–%]$/.test(left.slice(0, i).trimEnd())) continue; // the end of a longer sum that could not be read
    const n = sum(left.slice(i));
    if (n !== null) return { text: (m[2] && !m[3] ? " " : "") + String(Number(n.toPrecision(12)) || 0), start: skipped + i };
  }
  return null;
}

// answerAt is the answer to show at the cursor, or null: none in code, or with text right after the cursor.
export function answerAt(state) {
  const r = state.selection.main;
  if (!r.empty || state.selection.ranges.length > 1) return null;
  const line = state.doc.lineAt(r.head);
  const before = line.text.slice(0, r.head - line.from);
  if (!/=\s?$/.test(before) || /^[^\s|$)]/.test(line.text.slice(before.length))) return null;
  const a = answerTo(before);
  return !a || inCode(state, r.head) || inCode(state, r.head - 1) ? null : { pos: r.head, from: line.from + a.start, text: a.text };
}

function take(view) {
  const a = answerAt(view.state);
  if (!a || view.state.readOnly) return false;
  const written = view.state.sliceDoc(a.from, a.pos).replaceAll("*", "×") + a.text;
  view.dispatch({ changes: { from: a.from, to: a.pos, insert: written }, selection: { anchor: a.pos + a.text.length }, userEvent: "input.complete" });
  return true;
}

class Answer extends WidgetType {
  constructor(text) { super(); this.text = text; }
  eq(o) { return o instanceof Answer && o.text === this.text; }
  toDOM(view) {
    const s = document.createElement("span");
    s.className = "cm-answer";
    s.textContent = this.text;
    s.setAttribute("role", "button");
    s.setAttribute("aria-label", "Insert " + this.text.trim());
    s.addEventListener("mousedown", (e) => { e.preventDefault(); take(view); }); // keeps the focus, and the phone's keyboard
    s.addEventListener("click", () => take(view)); // a screen reader's tap sends only this; after a mousedown there is nothing left to take
    return s;
  }
  ignoreEvent() { return true; }
}

const shown = (state) => {
  const a = answerAt(state);
  return a ? Decoration.set([Decoration.widget({ widget: new Answer(a.text), side: 1 }).range(a.pos)]) : Decoration.none;
};

export const answers = [
  ViewPlugin.fromClass(class {
    constructor(view) { this.decorations = shown(view.state); }
    update(u) { if (u.docChanged || u.selectionSet) this.decorations = shown(u.state); }
  }, { decorations: (v) => v.decorations }),
  Prec.highest(keymap.of([{ key: "Tab", run: take }])), // before vim and the Tab that indents; without an answer they get it
  EditorState.transactionExtender.of((tr) => { // said aloud to a screen reader as "=" is typed
    const a = tr.docChanged && tr.isUserEvent("input.type") ? answerAt(tr.state) : null;
    return a ? { effects: EditorView.announce.of(a.text.trim() + ". Press Tab to insert it.") } : null;
  }),
];
