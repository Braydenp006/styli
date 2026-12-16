// Unit tests for the pure helpers of paths in the Nexus (pathlogic.js): moving and
// removing stops, relative links, the saved body, the state wording, the Markdown
// of a new path, the overview's stops and the route on the map. Run with `node --test`.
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
  roman,
  routeOf,
  overviewNotes,
  skippedTitles,
  suggestedStepText,
  stopCount,
  offMapText,
} from "../ui/static/js/pathlogic.js";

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

test("newPathFile names the file under Paths", () => {
  assert.equal(newPathFile("My path"), "Paths/My path.md");
  assert.equal(newPathFile("a/b"), "Paths/a b.md");
});

test("newPathText writes the marker and the title", () => {
  assert.equal(newPathText("My path"), "<!-- styli:path -->\n# My path\n");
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

test("roman writes the stop numbers on the map", () => {
  assert.equal(roman(1), "I");
  assert.equal(roman(4), "IV");
  assert.equal(roman(9), "IX");
  assert.equal(roman(14), "XIV");
  assert.equal(roman(40), "XL");
  assert.equal(roman(1994), "MCMXCIV");
  assert.equal(roman(3999), "MMMCMXCIX");
});

test("roman falls back to digits outside 1 to 3999", () => {
  assert.equal(roman(0), "0");
  assert.equal(roman(4000), "4000");
  assert.equal(roman(2.5), "2.5");
});

test("saveBody sends the overview only when the path has one as an object", () => {
  const path = { title: "T", description: "", entries: [] };
  assert.equal("overview" in saveBody(path, "v1"), false);
  path.overview = null;
  assert.equal("overview" in saveBody(path, "v1"), false);
  path.overview = { text: "Sums up.", made: "ab", skip: ["x"], stale: true };
  assert.deepEqual(saveBody(path, "v1").overview, { text: "Sums up.", made: "ab", skip: ["x"] });
  path.overview = { text: "" }; // removes it
  assert.deepEqual(saveBody(path, "v1").overview, { text: "" });
});

test("overviewNotes takes the stops still about, in order", () => {
  const entries = [
    { id: "a", state: "here" }, { id: "", state: "missing" }, { id: "b", state: "trash" },
    { id: "c", state: "not_here" }, { id: "d", state: "missing" },
  ];
  assert.deepEqual(overviewNotes(entries), ["a", "c"]);
});

test("skippedTitles names the stops an overview left out, in path order", () => {
  const entries = [{ id: "a", title: "A" }, { id: "b", title: "B" }, { id: "c", title: "C" }];
  assert.deepEqual(skippedTitles(entries, ["c", "a"]), ["A", "C"]);
  assert.deepEqual(skippedTitles(entries, undefined), []);
});

test("routeOf finds each stop on the map and joins them in order, skipping the ones with no spot", () => {
  const where = { a: 0, b: 1, c: 2 };
  const entries = [
    { id: "a", state: "here" }, { id: "x", state: "not_here" }, { id: "b", state: "here" },
    { id: "c", state: "trash" }, { id: "c", state: "here" }, { id: "c", state: "here" },
  ];
  const linked = (p, q) => (p === 0 && q === 1) || (p === 1 && q === 0);
  const r = routeOf(entries, (id) => where[id], linked);
  assert.deepEqual(r.at, [0, -1, 1, -1, 2, 2]);
  assert.deepEqual(r.route, [{ a: 0, b: 1, linked: true }, { a: 1, b: 2, linked: false }]);
});

test("suggestedStepText puts the note after the title", () => {
  assert.equal(suggestedStepText({ title: "Cells", note: "Start here" }), "Cells — Start here");
  assert.equal(suggestedStepText({ title: "Cells", note: "  " }), "Cells");
});

test("stopCount and offMapText word the panel", () => {
  assert.equal(stopCount(1), "1 stop");
  assert.equal(stopCount(3), "3 stops");
  assert.equal(offMapText({ state: "not_here" }), "Not on the map: this note isn't on this device.");
  assert.equal(offMapText({ state: "here" }), "Not on the map yet.");
});

test("parentsOf, childrenOf, toggleParent and routeOf handle forks and rejoins", async () => {
  const { parentsOf, childrenOf, toggleParent, routeOf, saveBody } = await import("../ui/static/js/pathlogic.js");
  const entries = [
    { id: "n1", title: "Intro", path: "Intro.md", comment: "" },
    { id: "n2", title: "Track A", path: "A.md", comment: "", from: ["n1"] },
    { id: "n3", title: "Track B", path: "B.md", comment: "", from: ["n1"] },
    { id: "n4", title: "Wrap", path: "Wrap.md", comment: "", from: ["n2", "n3"] },
  ];
  assert.deepEqual(parentsOf(entries, 0), []);
  assert.deepEqual(childrenOf(entries, 0), [1, 2]);
  assert.deepEqual(parentsOf(entries, 3), [1, 2]);
  assert.deepEqual(childrenOf(entries, 3), []);

  const idx = { n1: 10, n2: 20, n3: 30, n4: 40 };
  const { route } = routeOf(entries, (id) => idx[id], (a, b) => a === 10 && b === 20);
  assert.deepEqual(route, [
    { a: 10, b: 20, linked: true },
    { a: 10, b: 30, linked: false },
    { a: 20, b: 40, linked: false },
    { a: 30, b: 40, linked: false },
  ]);

  // Toggling n1 onto stop 2 (linear parent is n2) adds n1 beside n2; removing n2 leaves [n1].
  const linear = [
    { id: "n1", title: "A", path: "A.md", comment: "" },
    { id: "n2", title: "B", path: "B.md", comment: "" },
    { id: "n3", title: "C", path: "C.md", comment: "" },
  ];
  assert.deepEqual(toggleParent(linear, 2, "n1"), ["n2", "n1"]);
  linear[2].from = ["n2", "n1"];
  assert.deepEqual(toggleParent(linear, 2, "n2"), ["n1"]);

  const body = saveBody({ title: "P", description: "", entries }, "v1");
  assert.deepEqual(body.entries[3].from, ["n2", "n3"]);
  assert.equal("from" in body.entries[0], false);
});
