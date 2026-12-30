import assert from "node:assert/strict";
import { test } from "node:test";
import { BRANCHES } from "../ui/static/js/startcard.js";
import { MINI, spotAt } from "../ui/static/js/tour.js";

test("a line drawn near a note joins it, and only a note that is there", () => {
  assert.equal(spotAt(74, 214, 3), 0);
  assert.equal(spotAt(180, 100, 3), 1);
  assert.equal(spotAt(120, 150, 3), -1);
  assert.equal(spotAt(270, 190, 2), -1);
});

test("every row of Where to next has a mini tour of its own", () => {
  assert.deepEqual(BRANCHES.map(([id]) => id).sort(), Object.keys(MINI).sort());
});
