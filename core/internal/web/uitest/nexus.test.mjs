// Unit tests for the Nexus graph's pure functions: the force layout
// (initLayout, stepLayout), fitView, and the topic grouping (findTopics,
// topicName) in views/nexus.js. Run with `node --test`.
import test from "node:test";
import assert from "node:assert/strict";
import { initLayout, stepLayout, mulberry32, fitView, findTopics, topicName, orderTopics, shade } from "../ui/static/js/views/nexus.js";

const DT = 1 / 60;
const run = (state, steps = 300) => {
  for (let i = 0; i < steps; i++) stepLayout(state, DT);
  return state;
};
const dist = (s, a, b) => {
  const A = s.nodes[a];
  const B = s.nodes[b];
  return Math.hypot(A.x - B.x, A.y - B.y);
};
const allFinite = (s) => s.nodes.every((n) => [n.x, n.y, n.vx, n.vy].every(Number.isFinite));

test("stepLayout handles 0 and 1 nodes", () => {
  const none = stepLayout(initLayout(0, []), DT);
  assert.equal(none.nodes.length, 0);
  const one = stepLayout(initLayout(1, [], 9), DT);
  assert.equal(one.nodes.length, 1);
  assert.ok(allFinite(one));
  for (let i = 0; i < 60; i++) stepLayout(one, DT);
  assert.ok(allFinite(one));
});

test("stepLayout keeps every number finite, even from a stacked start", () => {
  const s = initLayout(2, [{ a: 0, b: 1, score: 0.5 }], 4);
  s.nodes[0].x = 50;
  s.nodes[0].y = 50;
  s.nodes[1].x = 50; // two nodes exactly on top of each other
  s.nodes[1].y = 50;
  run(s, 120);
  assert.ok(allFinite(s), "a stacked start must not produce NaN");
  assert.notEqual(dist(s, 0, 1), 0, "stacked nodes get pushed apart");
});

test("a seeded start is deterministic", () => {
  const edges = [{ a: 0, b: 1, score: 0.7 }, { a: 1, b: 2, score: 0.2 }];
  const a = run(initLayout(6, edges, 42), 200);
  const b = run(initLayout(6, edges, 42), 200);
  const other = run(initLayout(6, edges, 43), 200);
  assert.deepEqual(
    b.nodes.map((n) => [n.x, n.y]),
    a.nodes.map((n) => [n.x, n.y]),
  );
  assert.notDeepEqual(
    other.nodes.map((n) => [n.x, n.y]),
    a.nodes.map((n) => [n.x, n.y]),
  );
  assert.equal(mulberry32(7)(), mulberry32(7)());
});

test("connected nodes settle closer than unconnected ones", () => {
  // Twelve pairs, each joined by an edge; nobody else is related to anybody.
  const edges = [];
  for (let i = 0; i < 12; i++) edges.push({ a: 2 * i, b: 2 * i + 1, score: 0.8 });
  const s = run(initLayout(24, edges, 3), 600);
  assert.ok(allFinite(s));
  let conn = 0;
  let un = 0;
  for (let a = 0; a < 24; a++) {
    for (let b = a + 1; b < 24; b++) {
      const d = dist(s, a, b);
      if (edges.some((e) => (e.a === a && e.b === b) || (e.a === b && e.b === a))) conn += d;
      else un += d;
    }
  }
  const pairs = 12;
  const avgConn = conn / pairs;
  const avgUn = un / (276 - pairs);
  assert.ok(avgConn < avgUn, `connected ${avgConn.toFixed(1)} should sit closer than unconnected ${avgUn.toFixed(1)}`);
});

test("a fixed node stays where it is while the rest settle around it", () => {
  const s = initLayout(8, [{ a: 0, b: 1, score: 0.9 }], 5);
  s.nodes[3].fixed = true;
  s.nodes[3].x = 500;
  s.nodes[3].y = -200;
  run(s, 200);
  assert.equal(s.nodes[3].x, 500);
  assert.equal(s.nodes[3].y, -200);
  assert.ok(allFinite(s));
});

test("2000 nodes take one step in a sensible time", () => {
  const edges = [];
  for (let i = 0; i < 2000; i++) edges.push({ a: i, b: (i + 1) % 2000, score: 0.5 }); // a ring: every node in the grid path
  const s = initLayout(2000, edges, 1);
  const t0 = performance.now();
  stepLayout(s, DT);
  const ms = performance.now() - t0;
  assert.ok(allFinite(s));
  assert.ok(ms < 100, `one step of 2000 nodes took ${ms.toFixed(1)} ms`);
});

test("fitView fills about 85% of the canvas, centred, capped at 6x", () => {
  // a wide graph: the width is the binding side
  const wide = fitView({ x0: 0, y0: 380, x1: 800, y1: 420 }, 400, 400, 20);
  assert.equal(wide.scale, 0.85 * (400 - 40) / 800);
  assert.ok(Math.abs(wide.x - (-400 * wide.scale)) < 1e-9); // bounds centred on the canvas
  assert.ok(Math.abs(wide.y - (-400 * wide.scale)) < 1e-9);
  // a tall graph: the height binds instead
  const tall = fitView({ x0: -50, y0: 0, x1: 50, y1: 900 }, 400, 400, 20);
  assert.equal(tall.scale, 0.85 * 360 / 900);
  assert.ok(Math.abs(tall.y - (-450 * tall.scale)) < 1e-9);
  assert.equal(Math.abs(tall.x), 0); // already centred horizontally
});

test("fitView never zooms in past 6x for a tiny graph, and centres a single node", () => {
  const one = fitView({ x0: 100, y0: 50, x1: 100, y1: 50 }, 400, 300, 20);
  assert.equal(one.scale, 6);
  assert.equal(one.x, -600);
  assert.equal(one.y, -300);
  const tiny = fitView({ x0: 0, y0: 0, x1: 10, y1: 10 }, 400, 300, 20);
  assert.equal(tiny.scale, 6);
});

test("fitView stays put on an empty or nonsense graph", () => {
  assert.deepEqual(fitView(null, 400, 300, 20), { scale: 1, x: 0, y: 0 });
  assert.deepEqual(fitView({ x0: Infinity, y0: Infinity, x1: -Infinity, y1: -Infinity }, 400, 300, 20), { scale: 1, x: 0, y: 0 });
  assert.deepEqual(fitView({ x0: 0, y0: 0, x1: 100, y1: 100 }, 0, 0, 20), { scale: 1, x: 0, y: 0 });
  assert.ok(fitView({ x0: 0, y0: 0, x1: 100, y1: 100 }, 400, 300, 20).scale > 0);
});

test("findTopics splits two clear clusters", () => {
  const nodes = [{}, {}, {}, {}, {}, {}];
  const edges = [
    { a: 0, b: 1, score: 0.9 }, { a: 1, b: 2, score: 0.8 }, { a: 0, b: 2, score: 0.7 },
    { a: 3, b: 4, score: 0.9 }, { a: 4, b: 5, score: 0.8 }, { a: 3, b: 5, score: 0.7 },
  ];
  const t = findTopics(nodes, edges, 1);
  assert.equal(t.length, 6);
  assert.equal(t[0], t[1]);
  assert.equal(t[1], t[2]);
  assert.equal(t[3], t[4]);
  assert.equal(t[4], t[5]);
  assert.notEqual(t[0], t[3]);
  assert.ok(t.every((x) => x >= 0), "every linked node belongs to a topic");
});

test("findTopics leaves an edgeless node with no topic; a single pair is a topic", () => {
  const t = findTopics([{}, {}, {}, {}], [{ a: 0, b: 1, score: 0.5 }], 1);
  assert.equal(t[0], t[1]);
  assert.ok(t[0] >= 0, "a pair on its own is still a topic");
  assert.equal(t[2], -1);
  assert.equal(t[3], -1);
});

test("findTopics is deterministic for the same seed", () => {
  const nodes = Array.from({ length: 30 }, () => ({}));
  const edges = [];
  for (let i = 0; i < 30; i++) edges.push({ a: i, b: (i + 1) % 30, score: (i % 5) / 5 });
  edges.push({ a: 5, b: 18, score: 0.4 });
  assert.deepEqual(findTopics(nodes, edges, 7), findTopics(nodes, edges, 7));
});

test("findTopics handles the empty graph", () => {
  assert.deepEqual(findTopics([], [], 1), []);
  assert.deepEqual(findTopics([{}, {}], [], 3), [-1, -1]);
});

test("topicName picks the most common long word, ignoring short and common words", () => {
  assert.equal(topicName(["Rome: the forum of Rome", "Roman roads out of Rome", "the long roads"], 0), "Rome");
  assert.equal(topicName(["the cat and dog"], 1), "Topic 2"); // nothing of four letters or more survives
  assert.equal(topicName([], 4), "Topic 5");
});

test("orderTopics puts linked topics next to each other along the palette", () => {
  // Four topics: 0 links strongly to 2, 2 to 3, and 1 only weakly to 3.
  const topics = [0, 0, 1, 1, 2, 2, 3, 3];
  const edges = [
    { a: 0, b: 4, score: 0.9 }, // topic 0 - topic 2
    { a: 5, b: 6, score: 0.8 }, // topic 2 - topic 3
    { a: 7, b: 2, score: 0.3 }, // topic 3 - topic 1
    { a: 0, b: 1, score: 1 }, // inside topic 0: ignored
  ];
  const pos = orderTopics(topics, edges);
  assert.deepEqual(pos, [0, 1, 1 / 3, 2 / 3]); // chain 0, 2, 3, 1
});

test("orderTopics handles no topics, one topic, and unlinked topics", () => {
  assert.deepEqual(orderTopics([], []), []);
  assert.deepEqual(orderTopics([-1, -1], []), []);
  assert.deepEqual(orderTopics([0, 0, -1], [{ a: 0, b: 1, score: 1 }]), [0]);
  const pos = orderTopics([0, 1, 2], [{ a: 9, b: 0 }]); // out-of-range edge is skipped
  assert.deepEqual(pos, [0, 0.5, 1]); // no links: plain number order
});

test("shade blends between neighbouring stops", () => {
  const stops = [[0, 0, 0, 1], [100, 200, 0, 1], [200, 0, 100, 1]];
  assert.deepEqual(shade(stops, 0), [0, 0, 0, 1]);
  assert.deepEqual(shade(stops, 1), [200, 0, 100, 1]);
  assert.deepEqual(shade(stops, 0.25), [50, 100, 0, 1]);
  assert.deepEqual(shade(stops, 0.75), [150, 100, 50, 1]);
  assert.deepEqual(shade(stops, 2), [200, 0, 100, 1]); // clamped
  assert.deepEqual(shade([[1, 2, 3, 1]], 0.5), [1, 2, 3, 1]); // one stop
});

test("a cooled layout (heat 0) stands still, and half heat moves less than full", () => {
  const edges = [{ a: 0, b: 1, score: 0.9 }, { a: 1, b: 2, score: 0.5 }];
  const step = (heat) => {
    const s = initLayout(3, edges, 1);
    const before = s.nodes.map((p) => [p.x, p.y]);
    s.heat = heat;
    stepLayout(s, 1 / 60);
    return s.nodes.reduce((m, p, i) => m + Math.hypot(p.x - before[i][0], p.y - before[i][1]), 0);
  };
  assert.equal(step(0), 0);
  assert.ok(step(0.5) < step(1) && step(0.5) > 0);
});

test("a cooled settle in pieces ends the same as in one go, and hot again for later drags", async () => {
  const { settleSome, settleSteps } = await import("../ui/static/js/nexuslayout.js");
  const edges = [{ a: 0, b: 1, score: 1 }, { a: 1, b: 2, score: 0.5 }, { a: 3, b: 4, score: 0.8 }];
  const total = settleSteps(5);
  const one = initLayout(5, edges, 1);
  settleSome(one, 0, total, total);
  const two = initLayout(5, edges, 1);
  for (let k = 0; k < total; k++) settleSome(two, k, k + 1, total);
  assert.deepEqual(two.nodes.map((n) => [n.x, n.y]), one.nodes.map((n) => [n.x, n.y]));
  assert.equal(one.heat, 1);
});

test("with a saved layout only the new notes move: pinned ones stay exactly where they were", async () => {
  const { settleSome } = await import("../ui/static/js/nexuslayout.js");
  const edges = [{ a: 0, b: 1, score: 1 }, { a: 1, b: 2, score: 1 }, { a: 2, b: 3, score: 1 }];
  const state = initLayout(4, edges, 1);
  state.nodes.forEach((nd, i) => { nd.fixed = i < 3; });
  const before = state.nodes.map((nd) => [nd.x, nd.y]);
  settleSome(state, 0, 150, 150);
  for (let i = 0; i < 3; i++) assert.deepEqual([state.nodes[i].x, state.nodes[i].y], before[i]);
  assert.notDeepEqual([state.nodes[3].x, state.nodes[3].y], before[3]);
});

test("keepTones: a topic keeps the colour most of its notes had, a new topic takes its fallback", async () => {
  const { keepTones } = await import("../ui/static/js/views/nexus.js");
  // topic 0 was mostly 0.75, topic 1 is all new, a note with no topic is ignored
  const topics = [0, 0, 0, 1, 1, -1];
  const saved = [0.75, 0.75, 0.25, null, null, 0.5];
  assert.deepEqual(keepTones(topics, saved, [0, 1]), [0.75, 1]);
  // a tie goes to the lower tone
  assert.deepEqual(keepTones([0, 0], [0.6, 0.4], [0]), [0.4]);
});
