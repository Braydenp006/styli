// Unit tests for the side panel's pure functions in sidepanel.js: when the
// panel counts as open, and how saved versions become list rows. Run with
// `node --test`.
import test from "node:test";
import assert from "node:assert/strict";
import { panelOpen, versionRows } from "../ui/static/js/views/sidepanel.js";

test("panelOpen is true only when the stored value is exactly open", () => {
  assert.equal(panelOpen({ getItem: () => "open" }), true);
  assert.equal(panelOpen({ getItem: () => "closed" }), false);
  assert.equal(panelOpen({ getItem: () => null }), false);
  assert.equal(panelOpen({ getItem: () => "OPEN" }), false);
});

test("panelOpen is false when storage throws or is missing", () => {
  assert.equal(panelOpen({ getItem: () => { throw new Error("denied"); } }), false);
  assert.equal(panelOpen(undefined), false);
  assert.equal(panelOpen(null), false);
});

test("versionRows is empty when there are no versions", () => {
  assert.deepEqual(versionRows(null, "a"), []);
  assert.deepEqual(versionRows(undefined, "a"), []);
  assert.deepEqual(versionRows({}, "a"), []);
  assert.deepEqual(versionRows({ versions: [] }, "a"), []);
});

test("versionRows links each version into the note's history", () => {
  const rows = versionRows({ versions: [{ id: "v1", time: "2025-01-01T10:00:00Z" }] }, "a b");
  assert.equal(rows.length, 1);
  assert.equal(rows[0].time, "2025-01-01T10:00:00Z");
  assert.ok(rows[0].href.startsWith("#/note/a%20b/history"), `href was ${rows[0].href}`);
});
