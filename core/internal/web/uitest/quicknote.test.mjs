// Unit tests for quick notes: the name, the text and saving under a free name. Run with `node --test`.
import test from "node:test";
import assert from "node:assert/strict";
import { quickNoteName, quickNotePath, quickNoteText, isSaveKey, saveQuickNote, QUICK_NOTES_FOLDER } from "../ui/static/js/quicknote.js";
import { ApiError } from "../ui/static/js/api.js";

const at = new Date(2026, 11, 11, 14, 32, 59); // Dec 11 2026, 14:32 local time

test("a quick note is named by the minute it was made, with a dot for the colon", () => {
  assert.equal(quickNoteName(at), "Dec 11 14.32");
  assert.equal(quickNoteName(new Date(2027, 0, 3, 9, 5)), "Jan 3 09.05");
  assert.equal(quickNoteName(at, 2), "Dec 11 14.32 2");
});

test("a quick note lives in the top-level Quick notes folder", () => {
  assert.equal(QUICK_NOTES_FOLDER, "Quick notes");
  assert.equal(quickNotePath("Dec 11 14.32"), "Quick notes/Dec 11 14.32.md");
});

test("the text is kept as typed, trimmed at its ends, and empty when nothing was written", () => {
  assert.equal(quickNoteText("\n\n  buy flour\n- and eggs  \n\n"), "  buy flour\n- and eggs\n");
  assert.equal(quickNoteText("   \n \n"), "");
  assert.equal(quickNoteText(""), "");
});

test("Ctrl+Enter or Cmd+Enter saves, and Enter alone is a new line", () => {
  assert.equal(isSaveKey({ key: "Enter", ctrlKey: true }), true);
  assert.equal(isSaveKey({ key: "Enter", metaKey: true }), true);
  assert.equal(isSaveKey({ key: "Enter" }), false);
  assert.equal(isSaveKey({ key: "Enter", ctrlKey: true, shiftKey: true }), false);
});

test("saving takes the next free name when a note of the same minute is there", async () => {
  const taken = new Set(["Quick notes/Dec 11 14.32.md", "Quick notes/Dec 11 14.32 2.md"]);
  const posted = [];
  const post = async (body) => {
    posted.push(body);
    if (taken.has(body.path)) throw new ApiError(409, "exists", "Something with that name is already there.");
    return { id: "n1", path: body.path };
  };
  const got = await saveQuickNote("hello\n", { now: at, post });
  assert.equal(got.path, "Quick notes/Dec 11 14.32 3.md");
  assert.deepEqual(posted.map((b) => b.text), ["hello\n", "hello\n", "hello\n"]);
});

test("saving stops at any other error, so nothing is made twice", async () => {
  let calls = 0;
  const post = async () => { calls++; throw new ApiError(0, "", "The atrium could not be reached."); };
  await assert.rejects(saveQuickNote("x\n", { now: at, post }), /could not be reached/);
  assert.equal(calls, 1);
});
