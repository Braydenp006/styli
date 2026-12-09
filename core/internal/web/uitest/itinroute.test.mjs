// Unit tests for the Itinerarium routes: the address of the list and of one
// path, in both directions. Run with `node --test`.
import test from "node:test";
import assert from "node:assert/strict";
import { parseRoute, href } from "../ui/static/js/router.js";

test("the itinerarium list has no id", () => {
  assert.deepEqual(parseRoute("#/itinerarium"), { name: "itinerarium" });
});

test("one segment after the itinerarium is a path id", () => {
  assert.deepEqual(parseRoute("#/itinerarium/abc"), { name: "itinerarium", id: "abc" });
});

test("an escaped slash in the id decodes to a slash", () => {
  assert.deepEqual(parseRoute("#/itinerarium/a%2Fb"), { name: "itinerarium", id: "a/b" });
});

test("two segments after the itinerarium are not a route", () => {
  assert.deepEqual(parseRoute("#/itinerarium/a/b"), { name: "notfound" });
});

test("the other names keep their own rules", () => {
  assert.deepEqual(parseRoute("#/trash"), { name: "trash" });
  assert.deepEqual(parseRoute("#/nexus/x"), { name: "notfound" });
});

test("a path's address escapes its id", () => {
  assert.equal(href.itinerariumPath("a/b"), "#/itinerarium/a%2Fb");
});
