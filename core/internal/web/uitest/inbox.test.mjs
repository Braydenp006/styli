// Unit tests for where the New note dialog puts a note when the folder field
// is left empty. Run with `node --test` (Node 22.7 or newer).
import test from "node:test";
import assert from "node:assert/strict";
import { newNoteFolder } from "../ui/static/js/folders.js";

test("newNoteFolder sends an empty folder to the Inbox when the AI filer is on", () => {
  assert.equal(newNoteFolder("", true), "Inbox");
});

test("newNoteFolder leaves an empty folder at the top level when the filer is off or unknown", () => {
  assert.equal(newNoteFolder("", false), "");
  assert.equal(newNoteFolder("", undefined), "");
});

test("newNoteFolder keeps a typed folder as it is", () => {
  assert.equal(newNoteFolder("Maths", true), "Maths");
  assert.equal(newNoteFolder("Maths/Algebra", false), "Maths/Algebra");
});
