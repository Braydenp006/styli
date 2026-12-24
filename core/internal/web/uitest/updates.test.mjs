import test from "node:test";
import assert from "node:assert/strict";

const { progress } = await import("../ui/static/js/updates.js");

test("the update says how far it is", () => {
  assert.deepEqual(progress({ phase: "downloading", done: 5242880, size: 20971520 }), { text: "Downloading, 5.0 of 20.0 MB", part: 0.25 });
  assert.deepEqual(progress({ phase: "downloading", done: 0, size: 0 }), { text: "Downloading…", part: 0 });
  assert.equal(progress({ phase: "installing" }).part, 1);
  assert.match(progress({ phase: "restarting" }).text, /opening the new version/);
});
