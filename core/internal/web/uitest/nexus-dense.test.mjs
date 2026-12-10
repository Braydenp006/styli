// Shape and speed tests for the generated dense graph: a big vault (about
// 1,500 notes, 4,000 links) must be deterministic, well formed, and still lay
// out faster than a frame. Run with `node --test`.
import test from "node:test";
import assert from "node:assert/strict";
import { denseGraph } from "./fixtures/densegraph.mjs";
import { initLayout, stepLayout, findTopics } from "../ui/static/js/views/nexus.js";

const DT = 1 / 60;

const index = (nodes) => {
  const byId = new Map();
  nodes.forEach((node, i) => byId.set(node.id, i));
  return byId;
};

test("denseGraph is deterministic and shaped like a vault", () => {
  const one = denseGraph(1);
  assert.deepEqual(one, denseGraph(1));
  assert.notDeepEqual(one, denseGraph(2));

  const { nodes, edges } = one;
  assert.ok(nodes.length >= 1400 && nodes.length <= 1600, `nodes: ${nodes.length}`);
  assert.ok(edges.length >= 3500 && edges.length <= 4500, `edges: ${edges.length}`);

  const ids = new Set(nodes.map((n) => n.id));
  assert.equal(ids.size, nodes.length, "every id is unique");
  const pairs = new Set();
  for (const edge of edges) {
    assert.ok(ids.has(edge.a) && ids.has(edge.b), `missing end: ${edge.a}-${edge.b}`);
    assert.notEqual(edge.a, edge.b, `self link: ${edge.a}`);
    const key = edge.a < edge.b ? `${edge.a}-${edge.b}` : `${edge.b}-${edge.a}`;
    assert.ok(!pairs.has(key), `duplicate pair: ${key}`);
    pairs.add(key);
  }
});

test("the dense graph lays out faster than a frame", () => {
  const { nodes, edges } = denseGraph(1);
  const n = nodes.length;
  const to = index(nodes);
  const indexed = edges.map((e) => ({ a: to.get(e.a), b: to.get(e.b), score: e.score }));

  const topics = findTopics(nodes, indexed, 1);
  const state = initLayout(n, indexed, 1, topics);

  const times = [];
  for (let i = 0; i < 30; i++) {
    const t0 = performance.now();
    stepLayout(state, DT);
    times.push(performance.now() - t0);
  }
  times.sort((x, y) => x - y);
  const median = times[Math.floor(times.length / 2)];
  // One frame here; shared CI machines are slower and noisier, so 4 frames there (still catches a step gone quadratic).
  const budget = process.env.CI ? 64 : 16;
  assert.ok(median < budget, `median step: ${median.toFixed(2)} ms (budget ${budget})`);

  for (let i = 0; i < 600; i++) stepLayout(state, DT);
  for (const node of state.nodes) {
    assert.ok(Number.isFinite(node.x) && Number.isFinite(node.y), "positions are finite");
    assert.ok(Math.abs(node.x) <= 20000 && Math.abs(node.y) <= 20000, `drifted: ${node.x}, ${node.y}`);
  }
});
