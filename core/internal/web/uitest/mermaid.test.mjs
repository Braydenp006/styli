// Unit tests for mermaid.js: which blocks count as diagrams, the colours and settings handed to Mermaid, the error
// line, and how renderDiagrams swaps a block for its picture or keeps the code when it can't. Mermaid itself and the
// page are stood in for by small fakes. Run with `node --test`.
import test from "node:test";
import assert from "node:assert/strict";
import { mermaidBlocks, mermaidTheme, mermaidConfig, diagramError, renderDiagrams, loadMermaid, MERMAID_SRC } from "../ui/static/js/mermaid.js";

// A tiny stand-in for the DOM: just what mermaid.js touches.
class El {
  constructor(tag, doc) { this.tag = tag; this.ownerDocument = doc; this.children = []; this.parentElement = null; this.className = ""; this.attrs = {}; this.text = ""; this.html = null; }
  get classList() { return { contains: (c) => this.className.split(/\s+/).includes(c) }; }
  setAttribute(k, v) { this.attrs[k] = v; }
  append(...kids) { for (const k of kids) { k.parentElement = this; this.children.push(k); } }
  get textContent() { return this.text + this.children.map((c) => c.textContent).join(""); }
  set textContent(t) { this.text = t; this.children = []; }
  set innerHTML(h) { this.html = h; }
  get innerHTML() { return this.html; }
  get nextElementSibling() { const s = this.parentElement.children; return s[s.indexOf(this) + 1] || null; }
  replaceWith(n) { const s = this.parentElement.children; n.parentElement = this.parentElement; s[s.indexOf(this)] = n; this.parentElement = null; }
  after(n) { const s = this.parentElement.children; n.parentElement = this.parentElement; s.splice(s.indexOf(this) + 1, 0, n); }
  remove() { const s = this.parentElement.children; s.splice(s.indexOf(this), 1); this.parentElement = null; }
  *walk() { for (const c of this.children) { yield c; yield* c.walk(); } }
  querySelectorAll(sel) {
    assert.equal(sel, "pre > code.language-mermaid");
    return [...this.walk()].filter((e) => e.tag === "code" && e.classList.contains("language-mermaid") && e.parentElement.tag === "pre");
  }
}
const doc = { createElement: (t) => new El(t, doc) };
function block(lang, src) {
  const pre = new El("pre", doc);
  const code = new El("code", doc);
  if (lang) code.className = `language-${lang}`;
  code.text = src;
  pre.append(code);
  return pre;
}
function page(...kids) { const root = new El("div", doc); root.append(...kids); return root; }
const win = { document: { documentElement: {} }, getComputedStyle: () => ({ getPropertyValue: (n) => ({ "--ink": " #111111", "--honey": "#C8902E" })[n] || "" }), matchMedia: () => ({ matches: false }) };
function fakeMermaid(fail = {}) {
  const calls = { init: [], render: [] };
  return {
    calls,
    initialize: (c) => calls.init.push(c),
    render: async (id, src) => {
      calls.render.push([id, src]);
      if (fail[src]) throw new Error(fail[src]);
      return { svg: `<svg id="${id}">${src}</svg>` };
    },
  };
}

test("only ```mermaid code blocks are diagrams", () => {
  const p = new El("p", doc);
  const inline = new El("code", doc);
  inline.className = "language-mermaid";
  p.append(inline); // inline code, not a block
  const root = page(block("mermaid", "graph LR; A-->B"), block("go", "x := 1"), block("", "plain"), p);
  assert.equal(mermaidBlocks(root).length, 1);
  assert.equal(mermaidBlocks(root)[0].textContent, "graph LR; A-->B");
});

test("the theme comes from Styli's tokens, with fallbacks for missing ones", () => {
  const t = mermaidTheme((n) => ({ "--ink": " #111111 ", "--font-mono": '"JetBrains Mono", monospace' })[n], false);
  assert.equal(t.primaryTextColor, "#111111");
  assert.equal(t.textColor, "#111111");
  assert.equal(t.fontFamily, '"JetBrains Mono", monospace');
  assert.equal(t.primaryBorderColor, "#C8902E"); // honey fallback, light
  assert.equal(t.darkMode, false);
  const d = mermaidTheme(() => "", true);
  assert.equal(d.darkMode, true);
  assert.equal(d.primaryTextColor, "#F3ECDF");
  assert.equal(d.background, "#24201B");
  for (const [k, v] of Object.entries(d)) if (k.endsWith("Color")) assert.match(v, /^#[0-9A-F]{6}$/i, k);
});

test("Mermaid runs in strict mode with its size caps, and never draws its own error picture", () => {
  const c = mermaidConfig(mermaidTheme(() => "", false));
  assert.equal(c.securityLevel, "strict");
  assert.equal(c.startOnLoad, false);
  assert.equal(c.theme, "base");
  assert.equal(c.suppressErrorRendering, true);
  assert.ok(c.maxTextSize > 0 && c.maxEdges > 0);
  for (const k of ["securityLevel", "maxTextSize", "maxEdges", "themeCSS", "fontFamily"]) assert.ok(c.secure.includes(k), k);
});

test("the error line keeps the first line of Mermaid's message, short", () => {
  assert.equal(diagramError(new Error("Parse error on line 2:\n...A-->\n---^")), "This diagram couldn't be drawn: Parse error on line 2:");
  assert.equal(diagramError(null), "This diagram couldn't be drawn.");
  assert.equal(diagramError({ str: "Lexical error" }), "This diagram couldn't be drawn: Lexical error");
  const long = diagramError(new Error("x".repeat(500)));
  assert.ok(long.length < 260 && long.endsWith("…"));
});

test("each diagram's block is replaced by Mermaid's picture, in order", async () => {
  const m = fakeMermaid();
  const first = block("mermaid", "graph LR; A-->B");
  const other = block("js", "1");
  const root = page(first, other, block("mermaid", "pie\n\"a\": 1"));
  await renderDiagrams(root, { load: async () => m, win });
  assert.equal(m.calls.init.length, 1);
  assert.equal(m.calls.init[0].securityLevel, "strict");
  assert.equal(m.calls.init[0].themeVariables.primaryTextColor, "#111111");
  assert.deepEqual(m.calls.render.map((r) => r[1]), ["graph LR; A-->B", "pie\n\"a\": 1"]);
  const [fig1, js, fig2] = root.children;
  assert.equal(fig1.tag, "figure");
  assert.equal(fig1.className, "mermaid-diagram");
  assert.match(fig1.innerHTML, /^<svg id="styli-mermaid-\d+">graph LR; A-->B<\/svg>$/);
  assert.equal(js, other); // other code blocks are untouched
  assert.equal(fig2.tag, "figure");
  assert.notEqual(m.calls.render[0][0], m.calls.render[1][0]); // every picture gets its own id
});

test("a broken diagram keeps its code, with one line saying why, and the others still draw", async () => {
  const m = fakeMermaid({ "graph LR; A-->": "Parse error on line 1:\nmore" });
  const bad = block("mermaid", "graph LR; A-->");
  const root = page(bad, block("mermaid", "graph TD; X-->Y"));
  await renderDiagrams(root, { load: async () => m, win });
  const [pre, err, fig] = root.children;
  assert.equal(pre, bad);
  assert.equal(err.tag, "p");
  assert.equal(err.className, "diagram-error");
  assert.equal(err.textContent, "This diagram couldn't be drawn: Parse error on line 1:");
  assert.equal(fig.tag, "figure");
});

test("if Mermaid can't load, every diagram keeps its code with the reason", async () => {
  const root = page(block("mermaid", "graph LR; A-->B"), block("mermaid", "graph LR; C-->D"));
  await renderDiagrams(root, { load: async () => { throw new Error("the diagram library did not load"); }, win });
  assert.deepEqual(root.children.map((c) => c.tag), ["pre", "p", "pre", "p"]);
  assert.equal(root.children[1].textContent, "This diagram couldn't be drawn: the diagram library did not load");
});

test("a note with no diagram never loads Mermaid", async () => {
  let loaded = false;
  await renderDiagrams(page(block("js", "1")), { load: async () => { loaded = true; }, win });
  assert.equal(loaded, false);
});

test("Mermaid is fetched once from the atrium, and a failed fetch is tried again later", async () => {
  const added = [];
  const fdoc = { createElement: () => ({}), head: { append: (s) => added.push(s) } };
  const fwin = {};
  const a = loadMermaid(fdoc, fwin);
  const b = loadMermaid(fdoc, fwin);
  assert.equal(added.length, 1);
  assert.equal(added[0].src, MERMAID_SRC);
  assert.ok(MERMAID_SRC.startsWith("/static/vendor/"));
  added[0].onerror();
  await assert.rejects(a);
  await assert.rejects(b);
  const c = loadMermaid(fdoc, fwin);
  assert.equal(added.length, 2);
  fwin.mermaid = { ok: true };
  added[1].onload();
  assert.deepEqual(await c, { ok: true });
  assert.deepEqual(await loadMermaid(fdoc, fwin), { ok: true }); // already there: no new fetch
  assert.equal(added.length, 2);
});
