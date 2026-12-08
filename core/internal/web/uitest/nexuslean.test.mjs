// The Nexus lean: notes near the mouse move away from it a little and ease back. Run with `node --test`.
import test from "node:test";
import assert from "node:assert/strict";
import { leanTarget, stepLean, LEAN_RADIUS, LEAN_MAX } from "../ui/static/js/nexuslean.js";

test("a note leans away from the mouse, more when closer, never past the max", () => {
  const near = leanTarget(110, 100, 100, 100);
  const far = leanTarget(160, 100, 100, 100);
  assert.ok(near.x > far.x && far.x > 0, `${near.x} ${far.x}`);
  assert.equal(near.y, 0);
  assert.ok(near.x <= LEAN_MAX);
  const left = leanTarget(90, 100, 100, 100);
  assert.ok(left.x < 0);
});

test("no lean past the radius, with no mouse, and no NaN under the mouse", () => {
  assert.deepEqual(leanTarget(100 + LEAN_RADIUS, 100, 100, 100), { x: 0, y: 0 });
  assert.deepEqual(leanTarget(1, 1, null, null), { x: 0, y: 0 });
  const under = leanTarget(5, 5, 5, 5);
  assert.ok(Number.isFinite(under.x) && Number.isFinite(under.y) && Math.hypot(under.x, under.y) === LEAN_MAX);
});

test("stepLean eases towards the target without overshooting, and back to rest", () => {
  const off = { x: 0, y: 0 };
  let last = 0;
  for (let i = 0; i < 120; i++) {
    stepLean(off, { x: 6, y: 0 }, 1 / 60);
    assert.ok(off.x >= last && off.x <= 6);
    last = off.x;
  }
  assert.ok(off.x > 5.9);
  for (let i = 0; i < 240; i++) stepLean(off, { x: 0, y: 0 }, 1 / 60);
  assert.ok(Math.abs(off.x) < 0.01);
  assert.deepEqual(stepLean({ x: 1, y: 1 }, { x: 0, y: 0 }, 0), { x: 1, y: 1 });
});
