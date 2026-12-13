// Unit tests for a note's sticky notes and to-dos in cardlogic.js: the open count and
// splitting a note's text from its cards block, as the core does. Run with `node --test`.
import test from "node:test";
import assert from "node:assert/strict";
import { openCount, openText, splitCards, joinCards, CARDS_MARKER } from "../ui/static/js/cardlogic.js";

test("openCount counts the to-do items not ticked", () => {
  const cards = [
    { kind: "sticky", text: "x", items: [] },
    { kind: "todo", text: "", items: [{ done: false, text: "a" }, { done: true, text: "b" }, { done: false, text: "c" }] },
  ];
  assert.equal(openCount(cards), 2);
  assert.equal(openCount(undefined), 0);
  assert.equal(openText(0), "");
  assert.equal(openText(1), "1 to-do");
  assert.equal(openText(2), "2 to-dos");
});

test("splitCards keeps the note's text and takes the block from its marker on", () => {
  const md = "# Note\n\nText.\n\n" + CARDS_MARKER + "\n- sticky <!-- styli:card=AB12 -->\n  hi\n\n";
  const [body, block] = splitCards(md);
  assert.equal(body, "# Note\n\nText.\n");
  assert.equal(block, CARDS_MARKER + "\n- sticky <!-- styli:card=AB12 -->\n  hi");
  assert.equal(joinCards(body, block), "# Note\n\nText.\n\n" + block + "\n");
});

test("a note with no block is left as it is", () => {
  assert.deepEqual(splitCards("# Note\n"), ["# Note\n", ""]);
  assert.equal(joinCards("# Note\n", ""), "# Note\n");
  assert.equal(joinCards("", CARDS_MARKER), CARDS_MARKER + "\n");
});

test("a marker inside a code block is only text", () => {
  const md = "```\n" + CARDS_MARKER + "\n```\n";
  assert.deepEqual(splitCards(md), [md, ""]);
});
