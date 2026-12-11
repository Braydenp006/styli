// Tests for Document view's tables, pictures and maths: where they are found and what is
// drawn, on a plain editor state (no browser needed). Run with: npm test (needs `npm ci` first).
import test from "node:test";
import assert from "node:assert/strict";
import { EditorState, EditorSelection } from "@codemirror/state";
import { markdown, markdownLanguage } from "@codemirror/lang-markdown";
import { inlineMath, blockMath } from "../src/mathscan.js";
import { blocks, findBlocks, inlineMathIn, splitRow, alignments, pictureSource } from "../src/extras.js";

const stateOf = (doc, cursor = doc.length) =>
  EditorState.create({ doc, selection: EditorSelection.cursor(cursor), extensions: [markdown({ base: markdownLanguage }), blocks] });
const texs = (line) => inlineMath(line).map((m) => (m.display ? "$$" : "$") + m.tex);

// The same cases as the Go renderer's tests (core/internal/mdrender/mdrender_test.go), so
// Document view and Read view agree on what is maths.
test("inline maths follows Pandoc's rules, as Read view does", () => {
  assert.deepEqual(texs("area $\\pi r^2$ here"), ["$\\pi r^2"]);
  assert.deepEqual(texs("costs $5 and $10."), []);
  assert.deepEqual(texs("$ x$ and $x $"), []);
  assert.deepEqual(texs("a \\$5 and $y$"), ["$y"]);
  assert.deepEqual(texs("display $$x^2$$ inline"), ["$$x^2"]);
  assert.deepEqual(texs("$a\\$b$"), ["$a\\$b"]);
  assert.deepEqual(texs("$$ x $$"), ["$$ x "]);
  assert.deepEqual(texs("$x$5 then $y$"), ["$x$5 then $y"]); // a closing $ followed by a digit does not close, so it runs on
});

test("inline maths must close on its line, within the length cap", () => {
  assert.deepEqual(texs("$a"), []);
  assert.deepEqual(texs("$" + "a".repeat(1200) + "$"), []);
});

test("display blocks need a closing line before a blank line", () => {
  const lines = (s) => blockMath(s.split("\n")).map((b) => [b.first, b.last, b.tex]);
  assert.deepEqual(lines("$$\n\\begin{aligned}\na &= b\n\\end{aligned}\n$$\n\nafter"), [[0, 4, "\\begin{aligned}\na &= b\n\\end{aligned}"]]);
  assert.deepEqual(lines("$$ a +\nb $$"), [[0, 1, "a +\nb"]]);
  assert.deepEqual(lines("> $$\n> q\n> $$"), [[0, 2, "q"]]);
  assert.deepEqual(lines("before\n\n$$\nnever closed\n\n# Heading"), []);
  assert.deepEqual(lines("$$x$$"), []); // one line: inline display maths, not a block
});

test("table rows split at unescaped pipes, outer pipes optional", () => {
  const cells = (t) => splitRow(t).map(([a, b]) => t.slice(a, b));
  assert.deepEqual(cells("| a | b |"), ["a", "b"]);
  assert.deepEqual(cells("a | b"), ["a", "b"]);
  assert.deepEqual(cells("| a \\| b | |"), ["a \\| b", ""]);
  assert.deepEqual(alignments("|:--|:-:|--:|---|"), ["left", "center", "right", ""]);
});

test("tables and maths blocks are found, but not inside code", () => {
  const doc = "# T\n\n| a | b |\n|---|--:|\n| **1** | $x^2$ |\n| 3 |\n\n$$\nz | y\n$$\n\n```\n| no | table |\n|---|---|\n$$\nno\n$$\n```\n";
  const items = findBlocks(stateOf(doc));
  assert.deepEqual(items.map((i) => i.kind), ["table", "math"]);
  const t = items[0].spec;
  assert.deepEqual(t.aligns, ["", "right"]);
  assert.deepEqual(t.head, [[{ t: "text", s: "a" }], [{ t: "text", s: "b" }]]);
  assert.deepEqual(t.rows[0], [[{ t: "strong", kids: [{ t: "text", s: "1" }] }], [{ t: "math", tex: "x^2", display: false }]]);
  assert.deepEqual(t.rows[1], [[{ t: "text", s: "3" }], []]); // a short row gets empty cells
  assert.equal(items[1].tex, "z | y");
});

test("a table or block is drawn unless the cursor is in it", () => {
  const doc = "intro\n\n| a |\n|---|\n| 1 |\n\n$$\nx\n$$\n";
  const drawn = (s) => { const out = []; s.field(blocks).deco.between(0, s.doc.length, (f, t) => { out.push(s.sliceDoc(f, t).split("\n")[0]); }); return out; };
  assert.deepEqual(drawn(stateOf(doc, 0)), ["| a |", "$$"]);
  assert.deepEqual(drawn(stateOf(doc, doc.indexOf("| 1"))), ["$$"]);
  assert.deepEqual(drawn(stateOf(doc, doc.indexOf("x"))), ["| a |"]);
});

test("inline maths skips code and the lines of a maths block", () => {
  const doc = "a $x$ and `$y$` here\n\n$$\n$z$\n$$\n";
  const s = stateOf(doc, 0);
  assert.deepEqual(inlineMathIn(s, 0, doc.length).map((m) => m.tex), ["x"]);
});

test("pictures load from the note and this app, never from the web", () => {
  const base = "https://atrium.local:8443/notes/1";
  assert.ok(pictureSource("data:image/png;base64,AAAA", base).url);
  assert.equal(pictureSource("data:text/html,<b>", base).why, "missing");
  assert.equal(pictureSource("https://example.com/a.png", base).why, "web");
  assert.equal(pictureSource("/api/notes/1/files/0", base).url, "https://atrium.local:8443/api/notes/1/files/0");
  assert.equal(pictureSource("javascript:alert(1)", base).why, "missing");
});
