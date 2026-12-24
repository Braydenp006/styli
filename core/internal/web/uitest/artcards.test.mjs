import test from "node:test";
import assert from "node:assert/strict";
import { easedAt, milestone } from "../ui/static/js/artcards.js";

test("a milestone shows once, when the count first reaches it here", () => {
  let kept = null, r = milestone(100, kept);
  assert.equal(r.show, undefined);
  kept = r.kept;
  assert.equal(milestone(112, kept).show, undefined);
  r = milestone(113, kept);
  assert.equal(r.show, "milestone113");
  assert.equal(milestone(114, r.kept).show, undefined);
  r = milestone(1000, r.kept);
  assert.equal(r.show, "milestone1000");
  assert.equal(milestone(1001, r.kept).show, undefined);
});

test("a library already past a milestone when first counted is not congratulated", () => {
  const { kept, show } = milestone(400, null);
  assert.equal(show, undefined);
  assert.equal(milestone(401, kept).show, undefined);
  assert.equal(milestone(1000, kept).show, "milestone1000");
  assert.equal(milestone(0, null).kept, null); // nothing read yet
});

test("the pen's easing starts, middles and ends where the drawing does", () => {
  for (const [p, t] of [[0, 0], [0.5, 0.5], [1, 1]]) assert.ok(Math.abs(easedAt(p) - t) < 1e-9);
});
