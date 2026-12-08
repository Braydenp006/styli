// On a big map, groups that are only joined by a few links settle as separate islands: the hubs and knots of the
// generated dense sample do not overlap one another, and the band does not run through them. Run with `node --test`.
import test from "node:test";
import assert from "node:assert/strict";
import { denseGraph } from "./fixtures/densegraph.mjs";
import { initLayout, stepLayout, findTopics } from "../ui/static/js/views/nexus.js";

export function settledDense(steps = 900) {
  const { nodes, edges } = denseGraph(1);
  const to = new Map(nodes.map((nd, i) => [nd.id, i]));
  const ix = edges.map((e) => ({ a: to.get(e.a), b: to.get(e.b), score: e.score }));
  const state = initLayout(nodes.length, ix, 1, findTopics(nodes, ix, 1));
  for (let i = 0; i < steps; i++) stepLayout(state, 1 / 60);
  const groups = new Map();
  nodes.forEach((nd, i) => (groups.get(nd.folder) || groups.set(nd.folder, []).get(nd.folder)).push(state.nodes[i]));
  return groups;
}

// A group's centre and the radius that holds 90 % of it.
function disc(pts) {
  const x = pts.reduce((s, p) => s + p.x, 0) / pts.length;
  const y = pts.reduce((s, p) => s + p.y, 0) / pts.length;
  const ds = pts.map((p) => Math.hypot(p.x - x, p.y - y)).sort((a, b) => a - b);
  return { x, y, r: ds[Math.floor(ds.length * 0.9)] };
}

test("the dense sample settles into separate islands", () => {
  const groups = settledDense();
  const band = groups.get("Band");
  const islands = [...groups].filter(([name]) => name !== "Band").map(([name, pts]) => ({ name, ...disc(pts) }));
  for (let a = 0; a < islands.length; a++) {
    for (let b = a + 1; b < islands.length; b++) {
      const A = islands[a];
      const B = islands[b];
      const d = Math.hypot(A.x - B.x, A.y - B.y);
      assert.ok(d > A.r + B.r, `${A.name} and ${B.name} overlap: ${d.toFixed(0)} < ${(A.r + B.r).toFixed(0)}`);
    }
    const I = islands[a];
    const nearest = Math.min(...band.map((p) => Math.hypot(p.x - I.x, p.y - I.y)));
    assert.ok(nearest > I.r, `the band runs through ${I.name}: ${nearest.toFixed(0)} < ${I.r.toFixed(0)}`);
  }
});
