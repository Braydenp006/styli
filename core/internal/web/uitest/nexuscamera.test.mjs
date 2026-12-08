// Unit tests for the Nexus camera maths in nexuscamera.js: the easing curve, a
// tween between two views and the view that focuses a world point. Run with
// `node --test`.
import test from "node:test";
import assert from "node:assert/strict";
import { easeInOut, tweenView, focusView, FOCUS_MS, LABEL_MS } from "../ui/static/js/nexuscamera.js";

const near = (actual, expected, msg) => assert.ok(Math.abs(actual - expected) < 1e-9, `${msg}: ${actual} != ${expected}`);

// A view { scale, x, y } draws world (wx, wy) at this screen point.
const screenX = (view, wx, width) => width / 2 + view.x + wx * view.scale;
const screenY = (view, wy, height) => height / 2 + view.y + wy * view.scale;

test("easeInOut starts at 0, is 0.5 at the halfway point and ends at 1", () => {
  assert.equal(easeInOut(0), 0);
  assert.equal(easeInOut(0.5), 0.5);
  assert.equal(easeInOut(1), 1);
});

test("easeInOut clamps t outside 0..1", () => {
  assert.equal(easeInOut(-0.5), 0);
  assert.equal(easeInOut(-100), 0);
  assert.equal(easeInOut(1.5), 1);
  assert.equal(easeInOut(100), 1);
});

test("easeInOut is increasing across the whole range", () => {
  let previous = easeInOut(0);
  for (let i = 1; i <= 100; i++) {
    const value = easeInOut(i / 100);
    assert.ok(value > previous, `not increasing at t=${i / 100}: ${value} <= ${previous}`);
    previous = value;
  }
  // and it eases in and out rather than running straight
  assert.ok(easeInOut(0.25) < 0.25);
  assert.ok(easeInOut(0.75) > 0.75);
});

test("the exported durations are the ones the Nexus uses", () => {
  assert.equal(FOCUS_MS, 650);
  assert.equal(LABEL_MS, 220);
});

test("tweenView gives exactly the ends of the tween, before it and after it", () => {
  const from = { scale: 0.5, x: 120, y: -80 };
  const to = { scale: 3, x: -400, y: 250 };
  assert.deepEqual(tweenView(from, to, 0), from);
  assert.deepEqual(tweenView(from, to, -1), from);
  assert.deepEqual(tweenView(from, to, 1), to);
  assert.deepEqual(tweenView(from, to, 2), to);
});

test("tweenView's midpoint scale is the geometric mean, and it keeps the centre point halfway", () => {
  const from = { scale: 0.5, x: 120, y: -80 };
  const to = { scale: 8, x: -400, y: 250 };
  const mid = tweenView(from, to, 0.5);
  near(mid.scale, Math.sqrt(0.5 * 8), "midpoint scale");

  const centreOf = (view) => ({ x: -view.x / view.scale, y: -view.y / view.scale });
  near(centreOf(mid).x, (centreOf(from).x + centreOf(to).x) / 2, "midpoint centre x");
  near(centreOf(mid).y, (centreOf(from).y + centreOf(to).y) / 2, "midpoint centre y");
});

test("tweenView pans straight at equal scale", () => {
  const from = { scale: 2, x: 100, y: 100 };
  const to = { scale: 2, x: -300, y: -500 };
  for (const t of [0.25, 0.5, 0.75]) {
    const view = tweenView(from, to, t);
    const e = easeInOut(t);
    near(view.scale, 2, `scale at t=${t}`);
    near(view.x, 100 + (-300 - 100) * e, `x at t=${t}`);
    near(view.y, 100 + (-500 - 100) * e, `y at t=${t}`);
  }
});

test("focusView puts the point at the screen centre", () => {
  const view = focusView({ x: 640, y: 480 }, 1.5);
  assert.deepEqual(view, { scale: 1.5, x: -640 * 1.5, y: -480 * 1.5 });
  near(screenX(view, 640, 800), 400, "screen x");
  near(screenY(view, 480, 600), 300, "screen y");
});

test("focusView puts the point offsetX pixels left of the centre and leaves y alone", () => {
  const view = focusView({ x: -35.5, y: 12 }, 0.75, 180);
  near(screenX(view, -35.5, 800), 400 - 180, "screen x");
  near(screenY(view, 12, 600), 300, "screen y");
  near(view.y, -12 * 0.75, "y");
});
