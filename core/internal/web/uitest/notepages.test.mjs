import { test } from "node:test";
import assert from "node:assert/strict";

const { notePages } = await import("../ui/static/js/notepages.js");

const note = (id) => ({ id, title: id });
const ids = (notes) => notes.map((n) => n.id);

// A folder with fewer notes than a page: one request, nothing to wait for.
test("a short answer is the whole folder, and first is not asked", async () => {
  const asked = [];
  const firstArg = [];
  const out = await notePages(async (limit, offset) => {
    asked.push([limit, offset]);
    return [note("a"), note("b")];
  }, 10, 100, (notes) => { firstArg.push(notes); return true; });
  assert.deepEqual(asked, [[10, 0]]);
  assert.deepEqual(firstArg, []);
  assert.deepEqual(ids(out), ["a", "b"]);
});

// Exactly one full page and then an empty one: the empty answer is the stop.
test("one full page then an empty one is two requests", async () => {
  const asked = [];
  const pages = [[note("a"), note("b")], []];
  let firstCalls = 0;
  const out = await notePages(async (limit, offset) => {
    asked.push(offset);
    return pages[asked.length - 1];
  }, 2, 100, () => { firstCalls++; return true; });
  assert.deepEqual(asked, [0, 2]);
  assert.equal(firstCalls, 1);
  assert.deepEqual(ids(out), ["a", "b"]);
});

// Three answers, asked in order, and first sees the first page only.
test("pages are asked in order and first sees the first page", async () => {
  const asked = [];
  const pages = [[note("a"), note("b")], [note("c"), note("d")], [note("e")]];
  const firstArg = [];
  const out = await notePages(async (limit, offset) => {
    asked.push([limit, offset]);
    return pages[asked.length - 1];
  }, 2, 100, (notes) => { firstArg.push(ids(notes)); return true; });
  assert.deepEqual(asked, [[2, 0], [2, 2], [2, 4]]);
  assert.deepEqual(firstArg, [["a", "b"]]);
  assert.deepEqual(ids(out), ["a", "b", "c", "d", "e"]);
});

// max stops it even while the answers are still full.
test("max is reached and no further page is asked", async () => {
  const asked = [];
  const out = await notePages(async (limit, offset) => {
    asked.push(offset);
    return offset === 0 ? [note("a"), note("b")] : [note("c"), note("d")];
  }, 2, 4, () => true);
  assert.deepEqual(asked, [0, 2]);
  assert.deepEqual(ids(out), ["a", "b", "c", "d"]);
});

// A note can move between two answers: it is kept once, from the first.
test("the same id in two answers is kept once", async () => {
  const pages = [[note("a"), note("b")], [note("b")]];
  let n = 0;
  const out = await notePages(async () => pages[n++], 2, 100, () => true);
  assert.deepEqual(ids(out), ["a", "b"]);
});

// first saying no stops the whole thing: null, after that one request.
test("first returning false stops with null", async () => {
  const asked = [];
  const out = await notePages(async (limit, offset) => {
    asked.push(offset);
    return [note("a"), note("b")];
  }, 2, 100, () => false);
  assert.equal(out, null);
  assert.deepEqual(asked, [0]);
});

// A failed request is not swallowed.
test("an error from get is thrown on", async () => {
  await assert.rejects(notePages(async () => { throw new Error("offline"); }, 2, 100, () => true), /offline/);
});
