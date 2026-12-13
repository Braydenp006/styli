// Unit tests for the address of a path in the Nexus, in both directions, and for the
// old Itinerarium addresses, which open the Nexus. Run with `node --test`.
import test from "node:test";
import assert from "node:assert/strict";
import { parseRoute, href } from "../ui/static/js/router.js";

test("a path in the Nexus has its own address", () => {
  assert.deepEqual(parseRoute("#/nexus/path/abc"), { name: "nexus", path: "abc" });
  assert.deepEqual(parseRoute("#/nexus/path/a%2Fb"), { name: "nexus", path: "a/b" });
});

test("anything else after the Nexus is not a route", () => {
  assert.deepEqual(parseRoute("#/nexus/x"), { name: "notfound" });
  assert.deepEqual(parseRoute("#/nexus/path"), { name: "notfound" });
  assert.deepEqual(parseRoute("#/nexus/path/a/b"), { name: "notfound" });
});

test("the old Itinerarium addresses open the Nexus", () => {
  assert.deepEqual(parseRoute("#/itinerarium"), { name: "nexus", paths: true });
  assert.deepEqual(parseRoute("#/itinerarium/abc"), { name: "nexus", path: "abc" });
  assert.deepEqual(parseRoute("#/itinerarium/a/b"), { name: "notfound" });
});

test("a path's address escapes its id", () => {
  assert.equal(href.nexusPath("a/b"), "#/nexus/path/a%2Fb");
  assert.deepEqual(parseRoute(href.nexusPath("a/b")), { name: "nexus", path: "a/b" });
});
