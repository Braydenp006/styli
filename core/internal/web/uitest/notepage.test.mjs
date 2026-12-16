import { test } from "node:test";
import assert from "node:assert/strict";

const { parseRoute, href } = await import("../ui/static/js/router.js");

// A search hit inside a notebook opens it at the page the words are on.
test("a note's page is in its address", () => {
  assert.equal(href.note("a b", 3), "#/note/a%20b/page/3");
  assert.equal(href.note("x"), "#/note/x");
  assert.equal(href.note("x", 0), "#/note/x");
  assert.deepEqual(parseRoute("#/note/a%20b/page/3"), { name: "note", id: "a b", page: 3 });
  assert.deepEqual(parseRoute("#/note/x"), { name: "note", id: "x" });
  assert.equal(parseRoute("#/note/x/page/0").name, "notfound");
  assert.equal(parseRoute("#/note/x/page/two").name, "notfound");
});
