// Unit tests for the topic grouping in the Nexus force layout: notes of one
// topic cling together, separate topics keep their distance, and the layout
// without topics is exactly what it always was. Run with `node --test`.
import test from "node:test";
import assert from "node:assert/strict";
import { initLayout, stepLayout } from "../ui/static/js/views/nexus.js";

const DT = 1 / 60;
const run = (state, steps) => {
  for (let i = 0; i < steps; i++) stepLayout(state, DT);
  return state;
};
const members = (state, k) => state.nodes.map((_, i) => i).filter((i) => state.topics[i] === k);
const centroid = (state, k) => {
  const ids = members(state, k);
  let x = 0;
  let y = 0;
  for (const i of ids) {
    x += state.nodes[i].x;
    y += state.nodes[i].y;
  }
  return { x: x / ids.length, y: y / ids.length };
};
const allFinite = (s) => s.nodes.every((n) => [n.x, n.y, n.vx, n.vy].every(Number.isFinite));

// Two clusters of five, each fully linked inside (a strong score) and joined
// by one weak edge between them.
const twoTopics = () => {
  const topics = [0, 0, 0, 0, 0, 1, 1, 1, 1, 1];
  const edges = [];
  for (let a = 0; a < 5; a++) {
    for (let b = a + 1; b < 5; b++) {
      edges.push({ a, b, score: 0.9 });
      edges.push({ a: a + 5, b: b + 5, score: 0.9 });
    }
  }
  edges.push({ a: 0, b: 5, score: 0.2 });
  return { topics, edges };
};

test("notes of a topic cluster tight while two topics keep their distance", () => {
  const { topics, edges } = twoTopics();
  const s = run(initLayout(10, edges, 1, topics), 600);
  assert.ok(allFinite(s));

  const c0 = centroid(s, 0);
  const c1 = centroid(s, 1);
  const between = Math.hypot(c0.x - c1.x, c0.y - c1.y);
  assert.ok(between > 0, "the two topic centres must not coincide");

  let widest = 0;
  for (const k of [0, 1]) {
    const c = k === 0 ? c0 : c1;
    for (const i of members(s, k)) {
      widest = Math.max(widest, Math.hypot(s.nodes[i].x - c.x, s.nodes[i].y - c.y));
    }
  }
  assert.ok(
    widest < 0.35 * between,
    `widest spread ${widest.toFixed(1)} should be well under 0.35 of the ${between.toFixed(1)} between topics`,
  );
});

test("without topics the start is unchanged by the new argument", () => {
  const { edges } = twoTopics();
  const plain = initLayout(10, edges, 7);
  const explicit = initLayout(10, edges, 7, null);
  assert.deepEqual(explicit.nodes, plain.nodes);
  assert.equal(plain.topics, null);
  assert.equal(explicit.topics, null);
  assert.deepEqual(run(initLayout(10, edges, 7), 200).nodes, run(initLayout(10, edges, 7, null), 200).nodes);
});

test("the same topics give the same positions twice", () => {
  const { topics, edges } = twoTopics();
  const a = run(initLayout(10, edges, 3, topics), 300);
  const b = run(initLayout(10, edges, 3, topics), 300);
  assert.deepEqual(
    b.nodes.map((n) => [n.x, n.y]),
    a.nodes.map((n) => [n.x, n.y]),
  );
});

test("a note without a topic is pulled nowhere special, and runs clean", () => {
  const { topics, edges } = twoTopics();
  const mixed = topics.slice();
  mixed[9] = -1; // one note in no topic at all
  const s = run(initLayout(10, edges, 2, mixed), 300);
  assert.ok(allFinite(s));
  assert.equal(s.topics[9], -1);
  // The topic it left keeps pulling on it only through their shared edge, so
  // the move stays small: no phantom centroid drags it around.
  const before = initLayout(10, edges, 2, mixed);
  assert.ok(Math.hypot(s.nodes[9].x - before.nodes[9].x, s.nodes[9].y - before.nodes[9].y) < 300);
});

test("a topics array of the wrong length is ignored", () => {
  const { topics, edges } = twoTopics();
  const plain = initLayout(10, edges, 5);
  for (const bad of [topics.slice(0, 4), topics.concat([0]), "nope", 3]) {
    const s = initLayout(10, edges, 5, bad);
    assert.equal(s.topics, null);
    assert.deepEqual(s.nodes, plain.nodes);
  }
});
