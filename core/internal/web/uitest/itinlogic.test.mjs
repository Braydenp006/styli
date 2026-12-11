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

// ---- the board (Arrange) ----
import {
  cardBody, stopPlace, cardPlace, placeCard, retieCard, newCardId, textReadsAsMarkup, isNotebookLink, MAX_PLACE,
  piecePart, parseArea, areaText, cropStyle, overviewState,
} from "../ui/static/js/itinlogic.js";

test("saveBody sends the board only when the path has one", () => {
  const path = { title: "T", description: "", entries: [], board: null };
  assert.equal("board" in saveBody(path, "v1"), false);
  path.board = [];
  assert.deepEqual(saveBody(path, "v1").board, []);
});

test("saveBody leaves the screen's note state out of a card", () => {
  const card = {
    id: "c1", kind: "group", on: "n1", x: 10, y: -20, text: "Energy", stale: true,
    items: [{ done: 1, text: "a" }],
    notes: [{ title: "One", path: "a.md", id: "n2", state: "here", comment: "" }],
  };
  assert.deepEqual(cardBody(card), {
    id: "c1", kind: "group", on: "n1", x: 10, y: -20, text: "Energy",
    items: [{ done: true, text: "a" }],
    notes: [{ title: "One", path: "a.md", id: "n2" }],
  });
  assert.deepEqual(cardBody({ id: "c2", kind: "sticky", x: 0, y: 0 }), {
    id: "c2", kind: "sticky", on: "", x: 0, y: 0, text: "", items: [], notes: [],
  });
});

test("a tied card is placed from its stop and follows it when the path is reordered", () => {
  const card = { id: "c", on: "b", x: 5, y: 100 };
  assert.deepEqual(cardPlace(card, ["a", "b"]), { x: stopPlace(1).x + 5, y: 100 });
  assert.deepEqual(cardPlace(card, ["b", "a"]), { x: 5, y: 100 });
  assert.deepEqual(cardPlace({ id: "c", on: "", x: -40, y: 7 }, ["a"]), { x: -40, y: 7 });
});

test("placeCard saves an offset from the stop, rounded and kept in range", () => {
  const stops = ["a", "b"];
  const moved = placeCard({ id: "c", on: "b", x: 0, y: 0 }, { x: stopPlace(1).x + 30.6, y: -12.2 }, stops);
  assert.deepEqual(moved, { id: "c", on: "b", x: 31, y: -12 });
  const far = placeCard({ id: "c", on: "", x: 0, y: 0 }, { x: 5e9, y: -5e9 }, stops);
  assert.deepEqual([far.x, far.y], [MAX_PLACE, -MAX_PLACE]);
});

test("a card whose stop left the path is untied when it moves", () => {
  assert.deepEqual(placeCard({ id: "c", on: "gone", x: 1, y: 2 }, { x: 50, y: 60 }, ["a"]), { id: "c", on: "", x: 50, y: 60 });
});

test("retieCard keeps the card where it is on screen", () => {
  const stops = ["a", "b", "c"];
  const card = { id: "c1", on: "a", x: 10, y: 150 };
  const tied = retieCard(card, "c", stops);
  assert.equal(tied.on, "c");
  assert.deepEqual(cardPlace(tied, stops), cardPlace(card, stops));
  const loose = retieCard(card, "", stops);
  assert.deepEqual([loose.on, loose.x, loose.y], ["", 10, 150]);
});

test("newCardId makes names the server takes", () => {
  for (const r of [() => 0, () => 0.999999, Math.random]) assert.match(newCardId(r), /^c[a-z0-9]{8}$/);
});

test("textReadsAsMarkup catches lines that would read back as something else", () => {
  for (const t of ["- [ ] buy milk", "x\n- [x] done", "- [Energy](Energy.md)", "2. [Stop](a.md)", "<!-- styli:board -->", "- sticky <!-- styli:card=c1 at=0,0 -->"]) {
    assert.equal(textReadsAsMarkup(t), true, t);
  }
  for (const t of ["", "- buy milk", "Remember [this]", "1. first", "Read chapter 3 (pages 4-9)"]) {
    assert.equal(textReadsAsMarkup(t), false, t);
  }
});

test("isNotebookLink knows a handwritten notebook by its .ink folder", () => {
  assert.equal(isNotebookLink("../Biology/Cells.ink"), true);
  assert.equal(isNotebookLink("Lab%20notes.ink/"), true);
  assert.equal(isNotebookLink("Cells.md"), false);
  assert.equal(isNotebookLink("links.inkwell.md"), false);
  assert.equal(isNotebookLink(""), false);
});

test("saveBody keeps what a piece and an overview need, and settings a newer Styli wrote", () => {
  const piece = {
    id: "p", kind: "piece", x: 0, y: 0, extra: "size=wide",
    notes: [{ title: "Bio", path: "bio.styli", id: "n1", part: "page:0002.ink", area: "0.1,0.2,0.5,0.3", state: "here" }],
  };
  assert.deepEqual(cardBody(piece).notes, [{ title: "Bio", path: "bio.styli", id: "n1", part: "page:0002.ink", area: "0.1,0.2,0.5,0.3" }]);
  assert.equal(cardBody(piece).extra, "size=wide");
  const overview = { id: "o", kind: "overview", x: 0, y: 0, text: "Short.", made: "0123456789abcdef", stale: true, notes: [] };
  assert.equal(cardBody(overview).made, "0123456789abcdef");
  assert.equal("stale" in cardBody(overview), false);
});

test("piecePart reads what a piece shows", () => {
  assert.deepEqual(piecePart("heading:Krebs cycle"), { kind: "heading", value: "Krebs cycle" });
  assert.deepEqual(piecePart("heading:Ratio: 2:1"), { kind: "heading", value: "Ratio: 2:1" });
  assert.deepEqual(piecePart("page:0002.ink"), { kind: "page", value: "0002.ink" });
  assert.deepEqual(piecePart(""), { kind: "", value: "" });
  assert.deepEqual(piecePart("chapter:3"), { kind: "", value: "" });
});

test("parseArea takes only a box on the page", () => {
  assert.deepEqual(parseArea("0.1,0.2,0.5,0.3"), { x: 0.1, y: 0.2, w: 0.5, h: 0.3 });
  assert.equal(parseArea(""), null);
  assert.equal(parseArea("0.1,0.2,0.5"), null);
  assert.equal(parseArea("0.6,0,0.5,0.3"), null); // runs off the right
  assert.equal(parseArea("0.1,0.2,0,0.3"), null); // no width
  assert.equal(parseArea("a,b,c,d"), null);
});

test("areaText turns a drag into a box, in any direction, inside the page", () => {
  assert.equal(areaText({ x: 0.6, y: 0.5 }, { x: 0.1, y: 0.2 }), "0.1,0.2,0.5,0.3");
  assert.equal(areaText({ x: -0.2, y: 0.5 }, { x: 0.3, y: 1.4 }), "0,0.5,0.3,0.5");
  assert.equal(areaText({ x: 0.2, y: 0.2 }, { x: 0.21, y: 0.6 }), null); // too thin to read
  // Rounding never leaves a box that ends past the page.
  for (let i = 0; i < 2000; i++) {
    const t = areaText({ x: Math.random(), y: Math.random() }, { x: Math.random(), y: Math.random() });
    if (!t) continue;
    assert.ok(parseArea(t), t);
  }
});

test("cropStyle shows just the box", () => {
  const s = cropStyle({ x: 0.25, y: 0.5, w: 0.5, h: 0.25 }, 1000, 1400);
  assert.equal(s.aspect, "500 / 350");
  assert.equal(s.left, "-50%");
  assert.equal(s.top, "-200%");
  assert.equal(s.width, "200%");
  assert.equal(s.height, "400%");
});

test("overviewState says whether an overview is written and still fits its notes", () => {
  assert.equal(overviewState({ text: "", made: "" }), "empty");
  assert.equal(overviewState({ text: "A.", made: "0123456789abcdef" }), "ready");
  assert.equal(overviewState({ text: "A.", made: "0123456789abcdef", stale: true }), "stale");
});

import { roman } from "../ui/static/js/itinlogic.js";

test("roman writes the board's stop numbers", () => {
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

test("saveBody sends the ending only when the path has one as an object", () => {
  const path = { title: "T", description: "", entries: [] };
  assert.equal("ending" in saveBody(path, "v1"), false);
  path.ending = null;
  assert.equal("ending" in saveBody(path, "v1"), false);
  path.ending = { text: "Wrap.", made: "ab", skip: ["x"], stale: true };
  assert.deepEqual(saveBody(path, "v1").ending, { text: "Wrap.", made: "ab", skip: ["x"] });
  path.ending = { text: "" }; // removes it
  assert.deepEqual(saveBody(path, "v1").ending, { text: "" });
});
