import test from "node:test";
import assert from "node:assert/strict";
import { CHART_RINGS, DOTTED_RING, speckField, drawChart } from "../ui/static/js/nexussky.js";

const PAPER = [244, 239, 227];
const LINE = [38, 34, 28];

function fakeContext() {
  const calls = [];
  return {
    calls,
    lineWidth: 1,
    lineCap: "butt",
    fillStyle: "",
    strokeStyle: "",
    fillRect(x, y, w, h) {
      calls.push(["fillRect", x, y, w, h]);
    },
    strokeRect(x, y, w, h) {
      calls.push(["strokeRect", x, y, w, h]);
    },
    restore() { calls.push(["restore"]); },
    rect(x, y, w, h) { calls.push(["rect", x, y, w, h]); },
    roundRect(x, y, w, h, r) { calls.push(["roundRect", x, y, w, h, r]); },
    clip() { calls.push(["clip"]); },
    beginPath() {
      calls.push(["beginPath"]);
    },
    arc(x, y, r, a0, a1) {
      calls.push(["arc", x, y, r, a0, a1]);
    },
    moveTo(x, y) {
      calls.push(["moveTo", x, y]);
    },
    lineTo(x, y) {
      calls.push(["lineTo", x, y]);
    },
    stroke() {
      calls.push(["stroke"]);
    },
    fill() {
      calls.push(["fill"]);
    },
    save() { calls.push(["save"]); },
    translate(x, y) { calls.push(["translate", x, y]); },
    rotate(a) { calls.push(["rotate", a]); },
    fillText(t, x, y) { calls.push(["fillText", t, x, y]); },
    setLineDash(d) {
      calls.push(["setLineDash", d.slice()]);
    },
  };
}

const count = (calls, name) => calls.filter((c) => c[0] === name).length;

const base = (extra) => ({
  paper: PAPER,
  line: LINE,
  dark: false,
  cx: 50,
  cy: 50,
  scale: 1,
  ...extra,
});

test("speckField is deterministic per seed and varies across seeds", () => {
  const a = speckField(7, 40, 900);
  const b = speckField(7, 40, 900);
  const c = speckField(8, 40, 900);
  assert.deepEqual(a, b);
  assert.notDeepEqual(a, c);
  assert.equal(a.length, 40);
  for (const s of a) {
    assert.ok(Math.hypot(s.x, s.y) <= 900 + 1e-9);
    assert.ok(s.r >= 0.5 && s.r <= 1.6);
    assert.ok(s.a >= 0.18 && s.a <= 0.55);
  }
});

test("drawChart fills once, strokes the graticule, the rim and the ecliptic, and double rules the frame", () => {
  const g = fakeContext();
  drawChart(g, 200, 120, base());
  // the rounded paper, the clip and the two frame rules
  assert.equal(count(g.calls, "roundRect"), 4);
  // the five circles, then the spokes, meridians, rim and ecliptic each in one path, and the two frame rules
  assert.equal(count(g.calls, "stroke"), CHART_RINGS.length + 4 + 2);
  assert.equal(count(g.calls, "fill"), 2); // the paper and the rim's dark blocks; the specks are another fill, not passed here
  // the rim: 36 dark blocks, each an outer and an inner arc
  assert.ok(count(g.calls, "arc") >= CHART_RINGS.length + 4 + 72 + 2);
  const dashes = g.calls.filter((c) => c[0] === "setLineDash").map((c) => c[1]);
  assert.ok(dashes.some((d) => d.length === 2 && d[0] === 1 && d[1] === 5));
  assert.deepEqual(dashes[dashes.length - 1], []);
});

test("a speck inside the rect fills one arc, one far outside fills none", () => {
  const plain = fakeContext();
  drawChart(plain, 100, 100, base());
  const inside = fakeContext();
  drawChart(inside, 100, 100, base({ specks: [{ x: 0, y: 0, r: 1, a: 0.4 }] }));
  assert.equal(count(inside.calls, "fill"), count(plain.calls, "fill") + 1);

  const outside = fakeContext();
  drawChart(outside, 100, 100, base({ specks: [{ x: 1000, y: 0, r: 1, a: 0.4 }] }));
  assert.equal(count(outside.calls, "fill"), count(plain.calls, "fill"));
});

test("the 24 hour numerals show only when big enough to read", () => {
  const near = fakeContext();
  drawChart(near, 200, 120, base({ scale: 1 }));
  assert.equal(count(near.calls, "fillText"), 24);
  assert.deepEqual(near.calls.find((c) => c[0] === "fillText").slice(0, 2), ["fillText", "I"]);
  const far = fakeContext();
  drawChart(far, 200, 120, base({ scale: 0.1 }));
  assert.equal(count(far.calls, "fillText"), 0);
});

test("a ring adds one stroked arc", () => {
  const plain = fakeContext();
  drawChart(plain, 200, 120, base());
  const withRing = fakeContext();
  drawChart(withRing, 200, 120, base({ rings: [{ x: 40, y: 40, r: 12, color: [200, 60, 40] }] }));
  assert.equal(count(withRing.calls, "arc"), count(plain.calls, "arc") + 1);
  assert.equal(count(withRing.calls, "stroke"), count(plain.calls, "stroke") + 1);
});

test("nothing is drawn for a zero width", () => {
  const g = fakeContext();
  drawChart(g, 0, 100, base());
  assert.deepEqual(g.calls, []);
});
