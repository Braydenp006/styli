import assert from "node:assert/strict";
import { test } from "node:test";
import { spotAt } from "../ui/static/js/tour.js";

test("a line drawn near a note joins it, and only a note that is there", () => {
  assert.equal(spotAt(74, 214, 3), 0);
  assert.equal(spotAt(180, 100, 3), 1);
  assert.equal(spotAt(120, 150, 3), -1);
  assert.equal(spotAt(270, 190, 2), -1);
});
