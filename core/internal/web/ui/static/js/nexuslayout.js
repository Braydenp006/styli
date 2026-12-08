// The Nexus force layout and topic grouping: pure, deterministic, no DOM, so it runs in the page, in the
// layout worker (nexusworker.js) and in the tests alike.

import { repelQuad } from "./nexusquad.js";
import { mergeSmallTopics } from "./nexustopics.js";

// Tuned so a seeded graph settles within about two seconds at 60 steps a second.
const REPULSION = 2e6; // how hard nodes push each other apart
const REPEL_CUT = 300; // nodes farther apart than this ignore each other
const SPRING = 20; // edge stiffness, scaled by the score
const REST = 60; // how far apart two related notes try to sit
const CENTRE = 0.4; // a weak pull so the graph drifts back on screen
const DAMPING = 0.86; // the share of velocity kept per 1/60 s
const MAX_SPEED = 600; // px/s, so a bad start cannot fling nodes away
const GRID_FROM = 600; // above this many nodes repulsion goes through a grid
const TOPIC_PULL = 1.2; // how hard a note is held toward its topic's centre
const TOPIC_SPACE = 420; // topics closer than this push each other apart
const TOPIC_PUSH = 3; // how hard, scaled by how much closer they are
const FAR_PUSH = 800; // a gentle push between all notes at any distance (strength / d), so loosely linked groups drift apart into islands
const FAR_THETA = 0.8; // Barnes-Hut: a cell this small for its distance counts as one point

// A tiny seeded PRNG, so the same graph always starts the same way.
export function mulberry32(seed) {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) | 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

// state = { nodes: [{ x, y, vx, vy, fixed }], edges: [{ a, b, score, rest }], topics }
// where a and b are indices into nodes. Same count, edges and seed give the
// same start, so the whole layout is deterministic. When topics is an array
// of one topic index per node (-1 for none), each topic's notes start in a
// tight spiral around that topic's own centre, so a cluster reads as one
// island from the first frame.
export function initLayout(count, edges, seed = 1, topics = null) {
  const rand = mulberry32(seed);
  const tp = Array.isArray(topics) && topics.length === count ? topics.slice() : null;
  const member = new Map(); // how many members of a topic we have already placed
  const nodes = [];
  for (let i = 0; i < count; i++) {
    const k = tp ? tp[i] : -1;
    // The spiral position is the one this node would get as the m-th member.
    const m = k >= 0 ? member.get(k) || 0 : i;
    if (k >= 0) member.set(k, m + 1);
    let cx = 0;
    let cy = 0;
    if (k >= 0) {
      // Topic centres sit on a wider golden-angle spiral of their own.
      const cr = 160 * Math.sqrt(k + 0.5);
      const ca = k * 2.39996;
      cx = cr * Math.cos(ca);
      cy = cr * Math.sin(ca);
    }
    // A golden-angle spiral: even coverage without clumps.
    const r = 14 * Math.sqrt(m + 0.5);
    const a = m * 2.39996 + (rand() - 0.5) * 0.6;
    nodes.push({ x: cx + r * Math.cos(a), y: cy + r * Math.sin(a), vx: 0, vy: 0, fixed: false });
  }
  const es = Array.isArray(edges) ? edges : [];
  return {
    nodes,
    edges: es.map((e) => {
      const score = Math.min(Math.max(Number(e?.score) || 0, 0), 1);
      return { a: e.a, b: e.b, score, rest: REST * (1.25 - 0.5 * score) };
    }),
    topics: tp,
  };
}

// One step of the simulation: repulsion between all nodes, springs along
// edges, the topic grouping forces (a pull to each topic's centre and a push
// between topics that sit too close), a weak pull to the centre, damping.
// Mutates positions in place and
// returns the state, so it can be chained. For big graphs the exact O(n*n)
// repulsion is too slow, so above GRID_FROM nodes it goes through a uniform
// grid: each node is pushed only by the nodes in nearby cells (about a 3x3
// block), which caps a step at roughly O(n) — 2000 nodes stay well inside a
// frame. Anything tied down (fixed) does not move, but still pulls on others.
export function stepLayout(state, dt) {
  const nodes = state.nodes;
  const n = nodes.length;
  if (!n) return state;
  dt = Math.min(Math.max(dt, 0), 0.05);
  if (dt <= 0) return state;
  const fx = new Float64Array(n);
  const fy = new Float64Array(n);

  const push = (i, j) => {
    const a = nodes[i];
    const b = nodes[j];
    let dx = a.x - b.x;
    let dy = a.y - b.y;
    let d2 = dx * dx + dy * dy;
    if (d2 > REPEL_CUT * REPEL_CUT) return;
    if (d2 < 1) {
      // Stacked nodes: nudge apart a deterministic amount instead of dividing by zero.
      dx = i - j || 0.5;
      dy = (((i * 7) % 5) - 2) || 0.5;
      d2 = dx * dx + dy * dy;
    }
    const d = Math.sqrt(d2);
    const f = REPULSION / (d2 * d); // force per unit of direction
    dx /= d;
    dy /= d;
    fx[i] += dx * f;
    fy[i] += dy * f;
    fx[j] -= dx * f;
    fy[j] -= dy * f;
  };

  if (n <= GRID_FROM) {
    for (let i = 0; i < n; i++) for (let j = i + 1; j < n; j++) push(i, j);
  } else {
    const cell = REPEL_CUT;
    const grid = new Map();
    const key = (gx, gy) => gx * 1e6 + gy; // a number, not a string: cheaper to hash on every step
    for (let i = 0; i < n; i++) {
      const k = key(Math.floor(nodes[i].x / cell), Math.floor(nodes[i].y / cell));
      const bucket = grid.get(k);
      if (bucket) bucket.push(i);
      else grid.set(k, [i]);
    }
    for (let i = 0; i < n; i++) {
      const cx = Math.floor(nodes[i].x / cell);
      const cy = Math.floor(nodes[i].y / cell);
      for (let gx = cx - 1; gx <= cx + 1; gx++) {
        for (let gy = cy - 1; gy <= cy + 1; gy++) {
          const bucket = grid.get(key(gx, gy));
          if (!bucket) continue;
          for (const j of bucket) if (j > i) push(i, j); // push moves both, so each pair once, as in the exact loop
        }
      }
    }
  }

  repelQuad(nodes, FAR_PUSH, FAR_THETA, fx, fy);

  for (const e of state.edges) {
    if (!(e.a >= 0 && e.a < n && e.b >= 0 && e.b < n) || e.a === e.b) continue;
    const a = nodes[e.a];
    const b = nodes[e.b];
    const dx = b.x - a.x;
    const dy = b.y - a.y;
    const d = Math.max(Math.hypot(dx, dy), 0.01);
    const f = SPRING * (0.5 + 0.5 * e.score) * (d - e.rest); // a strong score is a stiffer spring
    const ux = (dx / d) * f;
    const uy = (dy / d) * f;
    fx[e.a] += ux;
    fy[e.a] += uy;
    fx[e.b] -= ux;
    fy[e.b] -= uy;
  }

  const tp = state.topics;
  if (Array.isArray(tp) && tp.length === n) {
    // Each topic's centroid, over its members (fixed ones included: they
    // still say where the cluster is, they just never move).
    const sx = new Map();
    const sy = new Map();
    const cnt = new Map();
    for (let i = 0; i < n; i++) {
      const k = tp[i];
      if (!(k >= 0)) continue;
      sx.set(k, (sx.get(k) || 0) + nodes[i].x);
      sy.set(k, (sy.get(k) || 0) + nodes[i].y);
      cnt.set(k, (cnt.get(k) || 0) + 1);
    }
    const keys = [...cnt.keys()].sort((a, b) => a - b);
    const cx = new Map();
    const cy = new Map();
    for (const k of keys) {
      cx.set(k, sx.get(k) / cnt.get(k));
      cy.set(k, sy.get(k) / cnt.get(k));
    }

    // Hold each note near its own topic's centre, so a cluster stays one blob.
    for (let i = 0; i < n; i++) {
      const k = tp[i];
      if (!(k >= 0)) continue;
      fx[i] += TOPIC_PULL * (cx.get(k) - nodes[i].x);
      fy[i] += TOPIC_PULL * (cy.get(k) - nodes[i].y);
    }

    // And shove apart any two topics whose centres drifted too close together.
    const tfx = new Map(keys.map((k) => [k, 0]));
    const tfy = new Map(keys.map((k) => [k, 0]));
    for (let a = 0; a < keys.length; a++) {
      for (let b = a + 1; b < keys.length; b++) {
        const ka = keys[a];
        const kb = keys[b];
        let dx = cx.get(kb) - cx.get(ka);
        let dy = cy.get(kb) - cy.get(ka);
        let d = Math.hypot(dx, dy);
        if (d >= TOPIC_SPACE) continue;
        if (d < 1) {
          // Coincident centres: push along a fixed direction instead of dividing by zero.
          dx = 1;
          dy = 0;
          d = 1;
        } else {
          dx /= d;
          dy /= d;
        }
        const m = TOPIC_PUSH * (TOPIC_SPACE - d);
        tfx.set(ka, tfx.get(ka) - dx * m);
        tfy.set(ka, tfy.get(ka) - dy * m);
        tfx.set(kb, tfx.get(kb) + dx * m);
        tfy.set(kb, tfy.get(kb) + dy * m);
      }
    }
    // Each topic's push, added up above, goes to each of its notes: topics² + notes, not topics² × notes.
    for (let i = 0; i < n; i++) {
      const k = tp[i];
      if (!(k >= 0)) continue;
      fx[i] += tfx.get(k);
      fy[i] += tfy.get(k);
    }
  }

  const damp = Math.pow(DAMPING, dt * 60);
  const heat = state.heat ?? 1; // 1 moves freely; the view lowers it to 0 so the layout glides to a stop
  for (let i = 0; i < n; i++) {
    const nd = nodes[i];
    if (nd.fixed) {
      nd.vx = 0;
      nd.vy = 0;
      continue;
    }
    let vx = (nd.vx + (fx[i] - CENTRE * nd.x) * dt) * damp;
    let vy = (nd.vy + (fy[i] - CENTRE * nd.y) * dt) * damp;
    const speed = Math.hypot(vx, vy);
    if (speed > MAX_SPEED) {
      vx = (vx / speed) * MAX_SPEED;
      vy = (vy / speed) * MAX_SPEED;
    }
    nd.vx = vx;
    nd.vy = vy;
    nd.x += vx * dt * heat;
    nd.y += vy * dt * heat;
  }
  return state;
}

// Where a graph should sit on the canvas: zoom and pan that fill about 85%
// of it, centred on the bounds, never zooming in past 6x for a tiny graph.
// Pure, so the tests cover it; x and y are the pan offsets the draw transform
// adds to the middle of the canvas.
export function fitView(bounds, width, height, padding) {
  const ok = bounds && width > 0 && height > 0 &&
    [bounds.x0, bounds.y0, bounds.x1, bounds.y1].every(Number.isFinite);
  if (!ok) return { scale: 1, x: 0, y: 0 };
  const availW = Math.max(width - 2 * padding, 1);
  const availH = Math.max(height - 2 * padding, 1);
  const bw = Math.max(bounds.x1 - bounds.x0, 1);
  const bh = Math.max(bounds.y1 - bounds.y0, 1);
  const scale = Math.max(Math.min(0.85 * Math.min(availW / bw, availH / bh), 6), 0.15);
  return {
    scale,
    x: (-(bounds.x0 + bounds.x1) / 2) * scale,
    y: (-(bounds.y0 + bounds.y1) / 2) * scale,
  };
}

// ---- topics: label propagation over the AI's edges ----

// Groups the nodes into topics. Every node starts as its own topic, then for
// up to 30 rounds each linked node takes the best-weighted label among its
// neighbours (the edge score is the weight, ties go to the smallest label).
// The visiting order of each round comes from the seed, so the same nodes,
// edges and seed always give the same answer. A node without any edge
// belongs to no topic (-1 and the neutral colour); a topic of a single pair
// is allowed. Topics are numbered by size, then by their smallest node id,
// so the same graph keeps the same colours between reloads.
export function findTopics(nodes, edges, seed = 1) {
  const n = Array.isArray(nodes) ? nodes.length : typeof nodes === "number" ? nodes : 0;
  const adj = Array.from({ length: n }, () => []);
  for (const e of Array.isArray(edges) ? edges : []) {
    const a = e?.a;
    const b = e?.b;
    if (!(a >= 0 && a < n && b >= 0 && b < n) || a === b) continue;
    const score = Math.min(Math.max(Number(e?.score) || 0, 0), 1);
    const w = Math.max(score, 0.05); // even a zero-score edge still links a little
    adj[a].push([b, w]);
    adj[b].push([a, w]);
  }
  const labels = Array.from({ length: n }, (_, i) => i);
  for (let round = 0; round < 30; round++) {
    const order = Array.from({ length: n }, (_, i) => i);
    const rand = mulberry32((seed + round * 7919) >>> 0);
    for (let i = order.length - 1; i > 0; i--) {
      const j = Math.floor(rand() * (i + 1));
      [order[i], order[j]] = [order[j], order[i]];
    }
    let changed = false;
    for (const i of order) {
      if (!adj[i].length) continue;
      const counts = new Map();
      for (const [j, w] of adj[i]) counts.set(labels[j], (counts.get(labels[j]) || 0) + w);
      let best = -1;
      let bestW = -1;
      for (const [l, w] of counts) if (w > bestW || (w === bestW && l < best)) { best = l; bestW = w; }
      if (best >= 0 && best !== labels[i]) { labels[i] = best; changed = true; }
    }
    if (!changed) break;
  }
  const groups = new Map();
  for (let i = 0; i < n; i++) {
    if (!adj[i].length) continue; // no edge: no topic
    if (!groups.has(labels[i])) groups.set(labels[i], []);
    groups.get(labels[i]).push(i); // in ascending i, so [0] is the smallest node id
  }
  const topics = [...groups.values()].sort((x, y) => y.length - x.length || x[0] - y[0]);
  const out = new Array(n).fill(-1);
  topics.forEach((members, k) => { for (const i of members) out[i] = k; });
  // Propagation splits big groups into many small topics; those join the neighbour they link to most.
  return mergeSmallTopics(out, edges, Math.max(3, Math.round(n / 100)));
}

// How many 1/60 s steps a first settle takes: 2.4 s, plus up to 2.6 s more for a big map.
export const settleSteps = (count) => Math.round(60 * (2.4 + Math.min(2.6, count / 600)));

// Steps from..to of a cooled settle: free at first, ever stiller, standing still at the end.
export function settleSome(state, from, to, total) {
  for (let k = from; k < to; k++) {
    state.heat = (1 - k / total) ** 2;
    stepLayout(state, 1 / 60);
  }
  if (to >= total) state.heat = 1; // settled: a later drag moves freely again
}
