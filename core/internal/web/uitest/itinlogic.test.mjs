// Unit tests for the itinerary screens' pure helpers in itinlogic.js: moving and
// removing entries, relative links, the saved body, the state wording and the
// Markdown of a new path. Run with `node --test`.
import test from "node:test";
import assert from "node:assert/strict";
import {
  moveEntry,
  dropIndex,
  removeEntry,
  relativePath,
  entryFor,
  saveBody,
  stateText,
  newPathFile,
  newPathText,
} from "../ui/static/js/itinlogic.js";

const entries = ["a", "b", "c", "d"];

test("moveEntry moves an entry forward", () => {
  assert.deepEqual(moveEntry(entries, 0, 2), ["b", "c", "a", "d"]);
});

test("moveEntry moves an entry backward", () => {
  assert.deepEqual(moveEntry(entries, 3, 1), ["a", "d", "b", "c"]);
});

test("moveEntry leaves the array alone for the same index or an out-of-range index", () => {
  assert.deepEqual(moveEntry(entries, 2, 2), entries);
  assert.deepEqual(moveEntry(entries, -1, 1), entries);
  assert.deepEqual(moveEntry(entries, 4, 1), entries);
  assert.deepEqual(moveEntry(entries, 0, 9), entries);
});

test("moveEntry does not mutate its input", () => {
  const input = ["a", "b", "c"];
  const moved = moveEntry(input, 0, 2);
  assert.deepEqual(input, ["a", "b", "c"]);
  assert.notEqual(moved, input);
  const same = moveEntry(input, 1, 1);
  assert.notEqual(same, input);
});

test("removeEntry drops an entry and copies when out of range", () => {
  assert.deepEqual(removeEntry(entries, 1), ["a", "c", "d"]);
  assert.deepEqual(removeEntry(entries, 3), ["a", "b", "c"]);
  const out = removeEntry(entries, 4);
  assert.deepEqual(out, entries);
  assert.notEqual(out, entries);
  assert.deepEqual(removeEntry(entries, -1), entries);
});

test("relativePath links one vault file to another", () => {
  assert.equal(relativePath("Itineraria/p.md", "ideas/a.md"), "../ideas/a.md");
  assert.equal(relativePath("ideas/p.md", "ideas/a.md"), "a.md");
  assert.equal(relativePath("ideas/p.md", "ideas/sub/a.md"), "sub/a.md");
  assert.equal(relativePath("p.md", "ideas/a.md"), "ideas/a.md");
  assert.equal(relativePath("a/b/p.md", "a/c/x.md"), "../c/x.md");
});

test("entryFor builds an entry with a comment and a link from the path file", () => {
  const note = { title: "Ideas", path: "ideas/a.md", id: "n1" };
  assert.deepEqual(entryFor(note, "Itineraria/p.md"), {
    title: "Ideas",
    path: "../ideas/a.md",
    id: "n1",
    comment: "",
  });
});

test("saveBody drops the state and keeps the order and the base", () => {
  const path = {
    title: "My path",
    description: "a walk",
    entries: [
      { title: "One", path: "a.md", id: "n1", comment: "first", state: "here" },
      { title: "Two", path: "b.md", id: "n2", comment: "", state: "missing" },
    ],
  };
  const body = saveBody(path, "v42");
  assert.deepEqual(body, {
    title: "My path",
    description: "a walk",
    entries: [
      { title: "One", path: "a.md", id: "n1", comment: "first" },
      { title: "Two", path: "b.md", id: "n2", comment: "" },
    ],
    base: "v42",
  });
  assert.equal("state" in body.entries[0], false);
});

test("stateText words the four states and nothing else", () => {
  assert.equal(stateText("here"), "");
  assert.equal(stateText("not_here"), "Not on this device");
  assert.equal(stateText("trash"), "This note is in the trash");
  assert.equal(stateText("missing"), "Can't find this note");
  assert.equal(stateText("something-else"), "");
  assert.equal(stateText(undefined), "");
});

test("newPathFile names the file under Itineraria", () => {
  assert.equal(newPathFile("My path"), "Itineraria/My path.md");
  assert.equal(newPathFile("a/b"), "Itineraria/a b.md");
});

test("newPathText writes the marker and the title", () => {
  assert.equal(newPathText("My path"), "<!-- styli:itinerarium -->\n# My path\n");
});

test("dropIndex says where a dragged entry lands, before or after the one it is over", () => {
  assert.equal(dropIndex(0, 2, false), 1);
  assert.equal(dropIndex(0, 2, true), 2);
  assert.equal(dropIndex(3, 1, false), 1);
  assert.equal(dropIndex(3, 1, true), 2);
  assert.equal(dropIndex(2, 2, false), 2);
  assert.equal(dropIndex(2, 2, true), 2);
  assert.equal(dropIndex(1, 0, false), 0);
  assert.equal(dropIndex(0, 0, true), 0);
});
