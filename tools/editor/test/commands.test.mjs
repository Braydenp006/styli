// Tests for the formatting commands, on a plain editor state (no browser needed).
// Run with: npm test (needs `npm ci` first).
import test from "node:test";
import assert from "node:assert/strict";
import { EditorState } from "@codemirror/state";
import { history } from "@codemirror/commands";
import { markdown, markdownLanguage } from "@codemirror/lang-markdown";
import * as cmd from "../src/commands.js";

// A stand-in for the editor view: it holds a state and applies what is dispatched.
function viewOf(doc, from = 0, to = from) {
  const v = {
    state: EditorState.create({ doc, selection: { anchor: from, head: to }, extensions: [history(), markdown({ base: markdownLanguage })] }),
    dispatch(tr) { v.state = (tr.state ? tr : v.state.update(tr)).state; },
    focus() {},
  };
  return v;
}
const text = (v) => v.state.doc.toString();

test("bold wraps the word under the cursor, and unwraps it again", () => {
  const v = viewOf("hello world", 2);
  cmd.wrap(v, "**");
  assert.equal(text(v), "**hello** world");
  cmd.wrap(v, "**");
  assert.equal(text(v), "hello world");
});

test("bold on a selection and on nothing", () => {
  const v = viewOf("a b c", 2, 3);
  cmd.wrap(v, "*");
  assert.equal(text(v), "a *b* c");
  const e = viewOf("", 0);
  cmd.wrap(e, "`");
  assert.equal(text(e), "``");
  assert.equal(e.state.selection.main.head, 1); // the cursor sits between the marks
});

test("headings set, change and remove the level", () => {
  const v = viewOf("Title", 0);
  cmd.heading(v, 2);
  assert.equal(text(v), "## Title");
  cmd.heading(v, 1);
  assert.equal(text(v), "# Title");
  cmd.heading(v, 1); // the same level again turns it back into a paragraph
  assert.equal(text(v), "Title");
  cmd.heading(v, 0);
  assert.equal(text(v), "Title");
});

test("lists turn on and off for every selected line, and switch kind", () => {
  const v = viewOf("a\nb\nc", 0, 5);
  cmd.list(v, "bullet");
  assert.equal(text(v), "- a\n- b\n- c");
  cmd.list(v, "number");
  assert.equal(text(v), "1. a\n2. b\n3. c");
  cmd.list(v, "number");
  assert.equal(text(v), "a\nb\nc");
  cmd.list(v, "task");
  assert.equal(text(v), "- [ ] a\n- [ ] b\n- [ ] c");
  cmd.list(v, "task");
  assert.equal(text(v), "a\nb\nc");
});

test("a list keeps its indent, and a quote toggles", () => {
  const v = viewOf("  x", 2);
  cmd.list(v, "bullet");
  assert.equal(text(v), "  - x");
  const q = viewOf("hi", 0);
  cmd.list(q, "quote");
  assert.equal(text(q), "> hi");
  cmd.list(q, "quote");
  assert.equal(text(q), "hi");
});

test("a link makes brackets and leaves the cursor in the address", () => {
  const v = viewOf("see docs", 4, 8);
  cmd.link(v);
  assert.equal(text(v), "see [docs]()");
  assert.equal(v.state.selection.main.head, text(v).length - 1);
});

test("blocks are inserted on their own lines", () => {
  const v = viewOf("para", 4);
  cmd.rule(v);
  assert.equal(text(v), "para\n\n---\n");
  const t = viewOf("", 0);
  cmd.table(t);
  assert.ok(text(t).includes("| Column 1 | Column 2 |\n| --- | --- |"));
});

test("stateAt says what is on at the cursor", () => {
  const v = viewOf("# Big\n\n**bold** and ~~gone~~\n\n- [ ] todo", 8);
  assert.equal(cmd.stateAt(v.state).bold, true);
  assert.equal(cmd.stateAt(viewOf("# Big", 2).state).heading, 1);
  assert.equal(cmd.stateAt(viewOf("- [ ] todo", 8).state).task, true);
  assert.equal(cmd.stateAt(viewOf("- item", 4).state).bullet, true);
  assert.equal(cmd.stateAt(viewOf("1. item", 4).state).number, true);
});

test("the bar's undo and redo take a step back and forward", () => {
  const v = viewOf("hello world", 2);
  cmd.run(v, "bold");
  assert.equal(text(v), "**hello** world");
  assert.equal(cmd.run(v, "undo"), true);
  assert.equal(text(v), "hello world");
  assert.equal(cmd.run(v, "redo"), true);
  assert.equal(text(v), "**hello** world");
});
