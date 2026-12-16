// Unit tests for the text a summing up note is made of. Run with `node --test`
// (Node 22.7 or newer).
import test from "node:test";
import assert from "node:assert/strict";
import { fileName, summaryName, summaryMarkdown, noteLink } from "../ui/static/js/sumup.js";

test("summaryName puts the name in the note's title", () => {
  assert.equal(summaryName("Week 1"), "Summary of Week 1");
});

test("summaryMarkdown makes one paragraph a sentence and ends with where it came from", () => {
  assert.equal(
    summaryMarkdown("Week 1", "From [Week 1](Week%201.md)", " One.\n\nTwo. \n"),
    "# Summary of Week 1\n\nOne.\n\nTwo.\n\nFrom [Week 1](Week%201.md)\n",
  );
});

test("noteLink is the file name, with its spaces escaped", () => {
  assert.equal(noteLink("Maths/Week 1.md"), "Week%201.md");
  assert.equal(noteLink("Top.md"), "Top.md");
});

test("fileName makes a title safe as a file name", () => {
  assert.equal(fileName("Week 1: intro"), "Week 1- intro");
  assert.equal(fileName("A/B?"), "A-B-");
  assert.equal(fileName("Notes. "), "Notes");
  assert.equal(fileName("..."), "Untitled");
});
