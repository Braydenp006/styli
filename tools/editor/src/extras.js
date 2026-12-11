// Document view extras: tables, pictures and maths drawn in place, as Read view draws them.
// Like the rest of Document view this only changes how the text looks, never the text: put the
// cursor in a table, a picture or a formula (click it, or move onto it with the keys) and its
// Markdown shows again for editing.
//
// Tables and display maths blocks cover whole lines, and CodeMirror only takes decorations
// like that from a state field, so they live in `blocks` below. Inline maths and pictures sit
// inside a line and are drawn by Document view's plugin (doc.js) with the helpers here.
import { StateField } from "@codemirror/state";
import { Decoration, EditorView, WidgetType } from "@codemirror/view";
import { syntaxTree } from "@codemirror/language";
import { inlineMath, blockMath } from "./mathscan.js";

// Where nothing is maths, links or pictures: code, raw HTML and comments.
const CODE = new Set(["FencedCode", "CodeBlock", "InlineCode", "CodeText", "HTMLBlock", "CommentBlock", "HTMLTag", "Comment", "URL", "Autolink"]);
// Syntax marks that are not shown inside a drawn table.
const MARKS = new Set(["EmphasisMark", "StrikethroughMark", "CodeMark", "LinkMark", "QuoteMark", "ListMark", "HeaderMark", "TableDelimiter"]);

export function inCode(state, pos) {
  for (let n = syntaxTree(state).resolveInner(pos, 1); n; n = n.parent) if (CODE.has(n.name)) return true;
  return false;
}

const touching = (state, from, to) => state.selection.ranges.some((r) => r.from <= to && r.to >= from);

// ---- maths ----

// The same options as Read view (renderMath in the web UI's rendermd.js). KaTeX is the page's
// own copy (window.katex); if it is missing, or a formula is broken, the TeX itself shows.
function typeset(el, tex, display) {
  const k = globalThis.katex;
  if (k) {
    try {
      k.render(tex, el, { displayMode: display, throwOnError: false, trust: false, strict: "ignore", maxExpand: 1000, maxSize: 10 });
      return;
    } catch {
      // fall through to the source
    }
  }
  el.textContent = display ? "$$" + tex + "$$" : "$" + tex + "$";
  el.classList.add("cm-math-source");
}

// A click on a drawn thing puts the cursor at its start, which shows its Markdown again.
function editOnClick(el, view) {
  el.addEventListener("mousedown", (e) => {
    if (e.button !== 0) return;
    e.preventDefault();
    const pos = view.posAtDOM(el);
    view.dispatch({ selection: { anchor: pos } });
    view.focus();
  });
}

export class MathWidget extends WidgetType {
  constructor(tex, display) { super(); this.tex = tex; this.display = display; }
  eq(o) { return o instanceof MathWidget && o.tex === this.tex && o.display === this.display; }
  toDOM(view) {
    const el = document.createElement("span");
    el.className = this.display ? "cm-math cm-math-display" : "cm-math";
    typeset(el, this.tex, this.display);
    editOnClick(el, view);
    return el;
  }
  ignoreEvent() { return false; }
}

class BlockMathWidget extends WidgetType {
  constructor(tex) { super(); this.tex = tex; }
  eq(o) { return o instanceof BlockMathWidget && o.tex === this.tex; }
  toDOM(view) {
    const el = document.createElement("div");
    el.className = "cm-math-block";
    typeset(el, this.tex, true);
    editOnClick(el, view);
    return el;
  }
  ignoreEvent() { return false; }
}

// inlineMathIn lists the inline maths in the lines between from and to, as absolute ranges,
// leaving out code and the display blocks (whose lines are TeX, not text).
export function inlineMathIn(state, from, to) {
  const out = [];
  const blocks = state.field(blocks_, false)?.items || []; // TeX lines, and tables (drawn by their own widget)
  for (let pos = from; pos <= to;) {
    const line = state.doc.lineAt(pos);
    if (!blocks.some((b) => b.from <= line.from && b.to >= line.to)) {
      for (const m of inlineMath(line.text)) {
        const a = line.from + m.from, b = line.from + m.to;
        if (!inCode(state, a) && !inCode(state, b - 1)) out.push({ from: a, to: b, tex: m.tex, display: m.display });
      }
    }
    pos = line.to + 1;
  }
  return out;
}

// ---- pictures ----

// pictureSource says what a picture's address may load, by the same rule as the page: pictures
// in the note itself (data: images) and this app's own files load; pictures from the web do
// not, on purpose (see the design doc), so they are not even asked for.
export function pictureSource(src, base = globalThis.location?.href) {
  const s = src.trim();
  if (/^data:image\/(png|gif|jpeg|webp)[;,]/i.test(s)) return { url: s };
  if (/^data:/i.test(s) || !s) return { why: "missing" };
  let u, home;
  try { u = new URL(s, base); home = new URL(base); } catch { return { why: "missing" }; }
  if (u.origin === home.origin && u.protocol === home.protocol) return { url: u.href };
  return { why: /^https?:$/.test(u.protocol) ? "web" : "missing" };
}

function picture(src, alt) {
  const p = pictureSource(src);
  const missing = (why) => {
    const s = document.createElement("span");
    s.className = "cm-img-missing";
    s.textContent = (alt || "Picture") + (why === "web" ? " (pictures from the web don't load)" : " (picture not found)");
    return s;
  };
  if (!p.url) return missing(p.why);
  const img = document.createElement("img");
  img.className = "cm-img";
  img.alt = alt;
  img.src = p.url;
  img.addEventListener("error", () => img.replaceWith(missing("missing")), { once: true });
  return img;
}

export class ImageWidget extends WidgetType {
  constructor(src, alt) { super(); this.src = src; this.alt = alt; }
  eq(o) { return o instanceof ImageWidget && o.src === this.src && o.alt === this.alt; }
  toDOM(view) {
    const el = document.createElement("span");
    el.className = "cm-img-wrap";
    el.append(picture(this.src, this.alt));
    editOnClick(el, view);
    return el;
  }
  ignoreEvent() { return false; }
}

// imageParts reads an Image node: its address and its words, or null for one that has no
// address of its own (a reference picture such as ![a][ref]).
export function imageParts(state, node) {
  const url = node.getChild("URL");
  if (!url) return null;
  const marks = node.getChildren("LinkMark");
  const altFrom = marks[0]?.to ?? node.from, altTo = marks[1]?.from ?? altFrom;
  let src = state.sliceDoc(url.from, url.to);
  if (src.startsWith("<") && src.endsWith(">")) src = src.slice(1, -1);
  return { src, alt: state.sliceDoc(altFrom, altTo) };
}

// ---- tables ----

// splitRow gives the cells of one table line as [from, to] offsets of each cell's text, by
// GitHub's rules: cells are split at every | that is not escaped as \|, and the outer pipes are
// optional.
export function splitRow(text) {
  const cuts = [];
  for (let i = 0; i < text.length; i++) {
    if (text[i] === "\\") { i++; continue; }
    if (text[i] === "|") cuts.push(i);
  }
  const lead = text.match(/^\s*/)[0].length;
  const trail = text.length - text.trimEnd().length;
  let starts = [lead - 1, ...cuts];
  let ends = [...cuts, text.length - trail];
  if (cuts[0] === lead) { starts = starts.slice(1); ends = ends.slice(1); } // leading pipe
  if (cuts.length && cuts[cuts.length - 1] === text.length - trail - 1) { starts.pop(); ends.pop(); } // trailing pipe
  return starts.map((s, k) => {
    let a = s + 1, b = ends[k];
    while (a < b && /\s/.test(text[a])) a++;
    while (b > a && /\s/.test(text[b - 1])) b--;
    return [a, b];
  });
}

export function alignments(text) {
  return splitRow(text).map(([a, b]) => {
    const c = text.slice(a, b);
    const l = c.startsWith(":"), r = c.endsWith(":");
    return l && r ? "center" : r ? "right" : l ? "left" : "";
  });
}

const kids = (node) => { const a = []; for (let c = node?.firstChild; c; c = c.nextSibling) a.push(c); return a; };

// inlineSpec describes the text between from and to (with its syntax nodes) as plain data the
// table widget draws: text, strong, em, s, code, link, img and math pieces.
function inlineSpec(state, from, to, nodes) {
  const text = state.sliceDoc(from, to);
  const codes = nodes.filter((n) => n.name === "InlineCode" || n.name === "Autolink" || n.name === "URL");
  const maths = inlineMath(text)
    .map((m) => ({ ...m, from: m.from + from, to: m.to + from }))
    .filter((m) => !codes.some((c) => c.from < m.to && c.to > m.from));
  return walk(state, from, to, nodes, maths);
}

function walk(state, from, to, nodes, maths) {
  const out = [];
  const text = (a, b) => { if (b > a) out.push({ t: "text", s: state.sliceDoc(a, b) }); };
  let pos = from;
  const ns = nodes.filter((n) => n.from >= from && n.to <= to);
  let i = 0;
  while (pos < to) {
    while (i < ns.length && ns[i].from < pos) i++;
    const m = maths.find((x) => x.from >= pos && x.from < to);
    const n = ns[i];
    if (m && (!n || m.from <= n.from)) {
      text(pos, m.from);
      out.push({ t: "math", tex: m.tex, display: m.display });
      pos = m.to;
      continue;
    }
    if (!n) break;
    text(pos, n.from);
    pos = n.to;
    const inside = maths.find((x) => x.from > n.from && x.from < n.to);
    if (inside) { text(n.from, inside.from); pos = inside.from; continue; } // maths that starts inside a mark wins over it
    out.push(...node(state, n, maths));
  }
  text(pos, to);
  return out;
}

function node(state, n, maths) {
  const name = n.name;
  if (MARKS.has(name)) return [];
  const inner = (tag) => [{ t: tag, kids: walk(state, n.from, n.to, kids(n), maths) }];
  if (name === "StrongEmphasis") return inner("strong");
  if (name === "Emphasis") return inner("em");
  if (name === "Strikethrough") return inner("s");
  if (name === "InlineCode") {
    const m = n.getChildren("CodeMark");
    return [{ t: "code", s: state.sliceDoc(m[0]?.to ?? n.from, m[1]?.from ?? n.to) }];
  }
  if (name === "Escape") return [{ t: "text", s: state.sliceDoc(n.from + 1, n.to) }];
  if (name === "Image") {
    const p = imageParts(state, n);
    return p ? [{ t: "img", src: p.src, alt: p.alt }] : [{ t: "text", s: state.sliceDoc(n.from, n.to) }];
  }
  if (name === "Link") {
    const m = n.getChildren("LinkMark");
    const a = m[0]?.to ?? n.from, b = m[1]?.from ?? n.to;
    return [{ t: "link", kids: walk(state, a, b, kids(n), maths) }];
  }
  return [{ t: "text", s: state.sliceDoc(n.from, n.to) }];
}

function drawSpec(spec, el) {
  for (const p of spec) {
    if (p.t === "text") el.append(p.s);
    else if (p.t === "math") { const s = document.createElement("span"); s.className = "cm-math"; typeset(s, p.tex, p.display); el.append(s); }
    else if (p.t === "code") { const c = document.createElement("code"); c.className = "cm-icode"; c.textContent = p.s; el.append(c); }
    else if (p.t === "img") el.append(picture(p.src, p.alt));
    else {
      const tag = { strong: "strong", em: "em", s: "s", link: "span" }[p.t];
      const e = document.createElement(tag);
      if (p.t === "link") e.className = "cm-link";
      drawSpec(p.kids, e);
      el.append(e);
    }
  }
}

class TableWidget extends WidgetType {
  constructor(table) { super(); this.table = table; this.key = JSON.stringify([table.aligns, table.head, table.rows]); }
  eq(o) { return o instanceof TableWidget && o.key === this.key; }
  toDOM(view) {
    const wrap = document.createElement("div");
    wrap.className = "cm-table-wrap";
    const t = document.createElement("table");
    t.className = "cm-table";
    const row = (cells, tag) => {
      const tr = document.createElement("tr");
      this.table.aligns.forEach((al, k) => {
        const c = document.createElement(tag);
        if (al) c.style.textAlign = al;
        drawSpec(cells[k] || [], c);
        tr.append(c);
      });
      return tr;
    };
    const thead = document.createElement("thead");
    thead.append(row(this.table.head, "th"));
    const tbody = document.createElement("tbody");
    for (const r of this.table.rows) tbody.append(row(r, "td"));
    t.append(thead, tbody);
    wrap.append(t);
    editOnClick(wrap, view);
    return wrap;
  }
  ignoreEvent() { return false; }
}

// tableSpec reads a Table node into { aligns, head, rows }, each cell an inline spec. The number
// of columns is the header's; rows with fewer cells get empty ones and extra cells are dropped,
// as GitHub does.
export function tableSpec(state, table) {
  const lineRows = []; // [line, row node or null]
  for (let pos = table.from; pos <= table.to;) {
    const line = state.doc.lineAt(pos);
    const rowNode = kids(table).find((c) => (c.name === "TableHeader" || c.name === "TableRow") && c.from >= line.from && c.from <= line.to);
    lineRows.push([line, rowNode]);
    pos = line.to + 1;
  }
  if (lineRows.length < 2) return null;
  const prefix = (line) => /^(?:\s*>)*/.exec(line.text)[0].length; // a quote's > marks
  const cellsOf = ([line, rowNode]) => {
    const skip = prefix(line);
    const cells = splitRow(line.text.slice(skip));
    const inline = kids(rowNode).flatMap((c) => (c.name === "TableCell" ? kids(c) : []));
    return cells.map(([a, b]) => {
      const from = line.from + skip + a, to = line.from + skip + b;
      return inlineSpec(state, from, to, inline.filter((n) => n.from >= from && n.to <= to));
    });
  };
  const delim = lineRows[1][0];
  const aligns = alignments(delim.text.slice(prefix(delim)));
  const head = cellsOf(lineRows[0]);
  const width = head.length;
  const fit = (cells) => Array.from({ length: width }, (_, k) => cells[k] || []);
  return {
    aligns: Array.from({ length: width }, (_, k) => aligns[k] || ""),
    head: fit(head),
    rows: lineRows.slice(2).map((r) => fit(cellsOf(r))),
  };
}

// ---- the state field ----

// findBlocks lists the tables and display maths blocks in the parsed part of the note:
// [{ kind, from, to, ... }] with from and to on line boundaries.
export function findBlocks(state) {
  const items = [];
  const { doc } = state;
  const lines = [];
  for (let n = 1; n <= doc.lines; n++) lines.push(doc.line(n).text);
  const codeLine = (i) => {
    const l = doc.line(i + 1);
    return inCode(state, l.from + (l.text.length - l.text.trimStart().length));
  };
  for (const b of blockMath(lines, codeLine)) {
    items.push({ kind: "math", from: doc.line(b.first + 1).from, to: doc.line(b.last + 1).to, tex: b.tex });
  }
  syntaxTree(state).iterate({
    enter(n) {
      if (n.name !== "Table") return;
      const from = doc.lineAt(n.from).from, to = doc.lineAt(n.to).to;
      if (!items.some((m) => m.from <= to && m.to >= from)) { // inside maths, a | is TeX
        const spec = tableSpec(state, n.node);
        if (spec) items.push({ kind: "table", from, to, spec });
      }
      return false;
    },
  });
  return items.sort((a, b) => a.from - b.from);
}

function decorate(state, items) {
  const out = [];
  for (const it of items) {
    if (touching(state, it.from, it.to)) continue; // being edited: show the Markdown
    const widget = it.kind === "table" ? new TableWidget(it.spec) : new BlockMathWidget(it.tex);
    out.push(Decoration.replace({ widget, block: true }).range(it.from, it.to));
  }
  return Decoration.set(out, true);
}

const blocks_ = StateField.define({
  create(state) {
    const items = findBlocks(state);
    return { items, deco: decorate(state, items) };
  },
  update(v, tr) {
    const reparsed = syntaxTree(tr.startState) !== syntaxTree(tr.state);
    if (!tr.docChanged && !reparsed && !tr.selection) return v;
    const items = tr.docChanged || reparsed ? findBlocks(tr.state) : v.items;
    return { items, deco: decorate(tr.state, items) };
  },
  provide: (f) => EditorView.decorations.from(f, (v) => v.deco),
});

export const blocks = blocks_;
