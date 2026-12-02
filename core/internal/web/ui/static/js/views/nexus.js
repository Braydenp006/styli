// The Nexus tab: every note a dot, every AI-found relation a line, laid out
// by a small force simulation that settles in about two seconds and then
// rests. The physics and the topic grouping are pure functions at the top
// (initLayout, stepLayout, fitView, findTopics, topicName), covered by
// uitest/nexus.test.mjs; everything below is the canvas around them: hover,
// drag, pan, zoom, keyboard, a list for screen readers.
import { api, ApiError } from "../api.js";
import { h, setChildren } from "../dom.js";
import { href } from "../router.js";
import { nexusPalette, stopVars } from "../nexuspalette.js";

// ---- the force layout: pure, deterministic, unit-tested ----

// Tuned so a seeded graph settles within about two seconds at 60 steps a second.
const REPULSION = 2e6; // how hard nodes push each other apart
const REPEL_CUT = 300; // nodes farther apart than this ignore each other
const SPRING = 20; // edge stiffness, scaled by the score
const REST = 60; // how far apart two related notes try to sit
const CENTRE = 0.4; // a weak pull so the graph drifts back on screen
const DAMPING = 0.86; // the share of velocity kept per 1/60 s
const MAX_SPEED = 600; // px/s, so a bad start cannot fling nodes away
const GRID_FROM = 600; // above this many nodes repulsion goes through a grid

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

// state = { nodes: [{ x, y, vx, vy, fixed }], edges: [{ a, b, score, rest }] }
// where a and b are indices into nodes. Same count, edges and seed give the
// same start, so the whole layout is deterministic.
export function initLayout(count, edges, seed = 1) {
  const rand = mulberry32(seed);
  const nodes = [];
  for (let i = 0; i < count; i++) {
    // A golden-angle spiral: even coverage without clumps.
    const r = 14 * Math.sqrt(i + 0.5);
    const a = i * 2.39996 + (rand() - 0.5) * 0.6;
    nodes.push({ x: r * Math.cos(a), y: r * Math.sin(a), vx: 0, vy: 0, fixed: false });
  }
  const es = Array.isArray(edges) ? edges : [];
  return {
    nodes,
    edges: es.map((e) => {
      const score = Math.min(Math.max(Number(e?.score) || 0, 0), 1);
      return { a: e.a, b: e.b, score, rest: REST * (1.25 - 0.5 * score) };
    }),
  };
}

// One step of the simulation: repulsion between all nodes, springs along
// edges, a weak pull to the centre, damping. Mutates positions in place and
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
    for (let i = 0; i < n; i++) {
      const k = Math.floor(nodes[i].x / cell) + ":" + Math.floor(nodes[i].y / cell);
      const bucket = grid.get(k);
      if (bucket) bucket.push(i);
      else grid.set(k, [i]);
    }
    for (let i = 0; i < n; i++) {
      const cx = Math.floor(nodes[i].x / cell);
      const cy = Math.floor(nodes[i].y / cell);
      for (let gx = cx - 1; gx <= cx + 1; gx++) {
        for (let gy = cy - 1; gy <= cy + 1; gy++) {
          const bucket = grid.get(gx + ":" + gy);
          if (!bucket) continue;
          for (const j of bucket) if (j !== i) push(i, j);
        }
      }
    }
  }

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

  const damp = Math.pow(DAMPING, dt * 60);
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
    nd.x += vx * dt;
    nd.y += vy * dt;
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
  return out;
}

// Where each topic sits along the palette, so linked topics get neighbouring
// shades. Topics are chained greedily: start at topic 0 (the biggest), then keep
// taking the unplaced topic most linked to the last one placed (ties: most
// linked to any placed topic, then the lower number). Returns pos[t] in 0..1.
export function orderTopics(topics, edges) {
  const count = topics.length ? Math.max(-1, ...topics) + 1 : 0;
  if (count <= 1) return count ? [0] : [];
  const w = Array.from({ length: count }, () => new Array(count).fill(0));
  for (const e of Array.isArray(edges) ? edges : []) {
    const ta = topics[e?.a];
    const tb = topics[e?.b];
    if (ta == null || tb == null || ta < 0 || tb < 0 || ta === tb) continue;
    const score = Math.max(Number(e.score) || 0, 0.05);
    w[ta][tb] += score;
    w[tb][ta] += score;
  }
  const chain = [0];
  const placed = new Set(chain);
  while (chain.length < count) {
    const last = chain[chain.length - 1];
    let best = -1;
    let bestKey = null;
    for (let t = 0; t < count; t++) {
      if (placed.has(t)) continue;
      const key = [w[last][t], chain.reduce((sum, p) => sum + w[p][t], 0)];
      if (!bestKey || key[0] > bestKey[0] || (key[0] === bestKey[0] && key[1] > bestKey[1])) { best = t; bestKey = key; }
    }
    chain.push(best);
    placed.add(best);
  }
  const pos = new Array(count);
  chain.forEach((t, k) => { pos[t] = k / (count - 1); });
  return pos;
}

// The colour at x (0..1) along a list of [r, g, b, a] stops, shaded straight between them.
export function shade(stops, x) {
  if (!stops.length) return [0, 0, 0, 1];
  const f = Math.min(Math.max(x, 0), 1) * (stops.length - 1);
  const i = Math.min(Math.floor(f), stops.length - 2);
  if (i < 0) return stops[0];
  const t = f - i;
  return stops[i].map((v, k) => Math.round((v + (stops[i + 1][k] - v) * t) * 1000) / 1000);
}

// What a topic is called: the most common word of at least four letters among
// the titles and reasons of its nodes, ignoring the everyday English words
// that would name every topic the same. Ties go to the word seen first; with
// nothing left to count, "Topic N".
const STOP_WORDS = new Set(("the and that this with from have has had are was were will would could should " +
  "they them their there here about into over after before under again each other more most some " +
  "such only then when what which while whose your yours note notes also because been being does " +
  "doing done very just like made make many much near need next same than upon well where whether").split(" "));

export function topicName(texts, index = 0) {
  const counts = new Map();
  let seen = 0;
  for (const text of Array.isArray(texts) ? texts : []) {
    for (const w of String(text || "").toLowerCase().split(/[^a-z0-9]+/)) {
      if (w.length < 4 || STOP_WORDS.has(w)) continue;
      if (!counts.has(w)) counts.set(w, { n: 0, first: seen++ });
      counts.get(w).n++;
    }
  }
  let best = null;
  for (const [w, c] of counts) {
    if (!best || c.n > best.c.n || (c.n === best.c.n && c.first < best.c.first)) best = { w, c };
  }
  return best ? best.w[0].toUpperCase() + best.w.slice(1) : `Topic ${index + 1}`;
}

// ---- the view ----

const NO_NOTES = "No notes yet.";
const NO_EDGES = "No related notes found yet. Turn on Find related notes in Settings, AI, and give it a few minutes.";
const calm = () => window.matchMedia("(prefers-reduced-motion: reduce)").matches;
const DOT = (deg) => 6 + Math.min(deg, 12) * 0.5; // 6 to 12 px by how connected a note is
const shortTitle = (t) => (t.length > 22 ? t.slice(0, 21) + "…" : t);

const HUB_LINKS = 5; // a node this linked always shows its title once zoomed in
const HUB_ZOOM = 1.5;
const TIP_TOPICS = 3; // how many of the AI's reasons the tooltip lists
const TOPIC_CUT = 60; // how much of each reason fits in the tooltip

let built = null;

export function view() {
  if (!built) built = create();
  return built.element;
}

function create() {
  const status = h("p", { class: "list-status", role: "status", "aria-live": "polite" }, "Loading…");
  const canvas = h("canvas", { class: "nexus-canvas", "tabindex": "0", "aria-label": "Graph of your notes" });
  const tip = h("div", { class: "nexus-tip", hidden: true });
  const legend = h("div", { class: "nexus-legend" });
  const stage = h("div", { class: "nexus-stage" }, canvas, tip, legend);
  const list = h("ul", { class: "related-list nexus-list", hidden: true });
  const msg = h("div", { class: "nexus-msg" });
  const listBtn = h("button", { class: "sty-btn sty-btn--secondary", type: "button", "aria-pressed": "false" }, "Show as list");
  const resetBtn = h("button", { class: "sty-btn sty-btn--secondary", type: "button" }, "Reset view");
  const tools = h("div", { class: "nexus-tools" }, listBtn, resetBtn);
  const element = h("section", { class: "nexus-view", "aria-labelledby": "nexus-title" },
    h("header", { class: "nexus-head" },
      h("h1", { class: "view-title", id: "nexus-title" }, "Nexus"),
      status,
      tools),
    msg, stage, list);

  const ctx = canvas.getContext("2d");
  let seq = 0;
  let meta = []; // what the API said about each node, same order as the layout
  let edgeMeta = []; // the AI's reason for each edge, same order as the layout
  let adj = []; // neighbour indices per node
  let seeds = []; // the { a, b, score } list, to rebuild the layout on reset
  let topics = []; // a topic index per node, -1 for no topic
  let state = null;
  let zoom = 1;
  let panX = 0;
  let panY = 0;
  let hoverNode = -1;
  let hoverEdge = -1;
  let selected = -1; // the node picked with the keyboard
  let drag = null; // { i, moved, x, y } while a node is being dragged
  let panDrag = null; // { x, y, px, py } while the background is being dragged
  let raf = 0; // the settling loop
  let timer = 0; // the breathing loop at rest
  let lastT = 0;
  let settleStart = 0;
  let settled = false;
  let intersecting = false;
  let colors = null;

  // ---- colours, from the design tokens only, so both themes work ----

  function palette() {
    if (colors) return colors;
    const cs = getComputedStyle(stage);
    const read = (name) => cs.getPropertyValue(name).trim();
    colors = {
      ink: parseColor(read("--ink")),
      muted: parseColor(read("--ink-muted")),
      honeyText: parseColor(read("--honey-text")),
      font: read("--font-sans") || "sans-serif",
    };
    // Topic colours: shaded along the chosen palette's tokens in topic order; a node with no topic stays neutral ink.
    const stops = stopVars(nexusPalette()).map((name) => parseColor(read(name)));
    colors.topic = orderTopics(topics, seeds).map((x) => shade(stops, x));
    return colors;
  }

  function draw() {
    const w = stage.clientWidth;
    const hh = stage.clientHeight;
    if (!w || !hh || !state) return;
    const dpr = window.devicePixelRatio || 1;
    const pw = Math.round(w * dpr);
    const ph = Math.round(hh * dpr);
    if (canvas.width !== pw || canvas.height !== ph) {
      canvas.width = pw;
      canvas.height = ph;
    }
    const c = palette();
    const g = ctx;
    g.setTransform(dpr, 0, 0, dpr, 0, 0);
    g.clearRect(0, 0, w, hh);
    g.translate(w / 2 + panX, hh / 2 + panY);
    g.scale(zoom, zoom);
    const t = performance.now();
    const drift = settled && !calm(); // at rest the dots breathe a few pixels
    const dx = drift ? (i) => Math.sin(t * 0.0006 + i * 1.7) * 2.5 : () => 0;
    const dy = drift ? (i) => Math.cos(t * 0.0005 + i * 2.3) * 2.5 : () => 0;
    const near = hoverNode >= 0 ? new Set([hoverNode, ...adj[hoverNode]]) : null;

    g.lineWidth = 1 / zoom;
    g.lineCap = "round";
    for (let i = 0; i < state.edges.length; i++) {
      const e = state.edges[i];
      const a = state.nodes[e.a];
      const b = state.nodes[e.b];
      let alpha = 0.12 + 0.68 * e.score;
      let col = c.ink;
      if (near) {
        const on = e.a === hoverNode || e.b === hoverNode;
        alpha = on ? 0.85 : 0.05;
        if (on) col = c.honeyText;
      } else if (i === hoverEdge) {
        alpha = 1;
        col = c.honeyText;
      }
      g.strokeStyle = rgba(col, alpha);
      g.beginPath();
      g.moveTo(a.x + dx(e.a), a.y + dy(e.a));
      g.lineTo(b.x + dx(e.b), b.y + dy(e.b));
      g.stroke();
    }

    for (let i = 0; i < state.nodes.length; i++) {
      const nd = state.nodes[i];
      const x = nd.x + dx(i);
      const y = nd.y + dy(i);
      const r = DOT(adj[i].length) / zoom;
      const notebook = meta[i].kind === "notebook";
      const fade = near && !near.has(i);
      g.globalAlpha = fade ? 0.22 : 1;
      g.fillStyle = rgba(nodeColour(c, i), 1);
      shape(g, x, y, r, notebook);
      g.fill();
      if (near && near.has(i)) {
        g.lineWidth = 2 / zoom;
        g.strokeStyle = rgba(c.honeyText, i === hoverNode ? 1 : 0.55);
        shape(g, x, y, r, notebook);
        g.stroke();
      } else if (i === selected) {
        g.lineWidth = 2 / zoom;
        g.strokeStyle = rgba(c.honeyText, 1);
        shape(g, x, y, r, notebook);
        g.stroke();
      }
    }
    g.globalAlpha = 1;

    // Titles on the canvas only for the node picked with the keyboard (its
    // folder beside it, muted) and for hubs once zoomed in past HUB_ZOOM.
    // Everything else shows its title in the hover tooltip instead.
    g.font = `500 ${12 / zoom}px ${c.font}`;
    g.textAlign = "left";
    g.textBaseline = "middle";
    const hubs = zoom > HUB_ZOOM;
    for (let i = 0; i < state.nodes.length; i++) {
      const isSel = i === selected;
      if (!isSel && !(hubs && adj[i].length >= HUB_LINKS)) continue;
      const nd = state.nodes[i];
      const title = shortTitle(meta[i].title);
      const x = nd.x + dx(i) + (DOT(adj[i].length) + 4) / zoom;
      const y = nd.y + dy(i);
      g.fillStyle = rgba(c.ink, 1);
      g.fillText(title, x, y);
      if (isSel && meta[i].folder) {
        g.fillStyle = rgba(c.muted, 1);
        g.fillText(meta[i].folder, x + g.measureText(title).width + 6 / zoom, y);
      }
    }
  }

  const nodeColour = (c, i) => {
    const t = topics[i];
    return t >= 0 ? c.topic[t] : c.ink;
  };

  // Typed notes are round; notebooks are rounded squares.
  function shape(g, x, y, r, square) {
    if (!square) {
      g.beginPath();
      g.arc(x, y, r, 0, 7);
      return;
    }
    const s = r * 1.2;
    const k = s * 0.4;
    g.beginPath();
    g.moveTo(x - s + k, y - s);
    g.arcTo(x + s, y - s, x + s, y + s, k);
    g.arcTo(x + s, y + s, x - s, y + s, k);
    g.arcTo(x - s, y + s, x - s, y - s, k);
    g.arcTo(x - s, y - s, x + s, y - s, k);
    g.closePath();
  }

  // ---- the loops: settle in about two seconds, then breathe at rest ----

  function onScreen() {
    return intersecting && !document.hidden && document.contains(canvas);
  }

  function stopLoop() {
    if (raf) cancelAnimationFrame(raf);
    raf = 0;
    if (timer) clearTimeout(timer);
    timer = 0;
  }

  function start() {
    if (!state || !onScreen()) return;
    stopLoop();
    if (settled) {
      breathe();
      return;
    }
    lastT = 0;
    settleStart = performance.now();
    raf = requestAnimationFrame(frame);
  }

  function frame(t) {
    raf = 0;
    if (!onScreen()) return;
    const dt = lastT ? Math.min((t - lastT) / 1000, 0.05) : 1 / 60;
    lastT = t;
    stepLayout(state, dt);
    draw();
    let fast = 0;
    for (const nd of state.nodes) {
      const v = nd.vx * nd.vx + nd.vy * nd.vy;
      if (v > fast) fast = v;
    }
    const elapsed = (t - settleStart) / 1000;
    if ((elapsed > 0.8 && fast < 40) || elapsed > 2.4) {
      settled = true;
      fit(); // the bounds just settled: fill about 85% of the canvas
      draw();
      breathe();
      return;
    }
    raf = requestAnimationFrame(frame);
  }

  // At rest the dots drift a few pixels, slowly, and only while the Nexus is
  // on screen. With reduced motion there is no drift and no loop at all.
  function breathe() {
    if (calm()) return;
    const go = () => {
      timer = 0;
      if (!onScreen()) return;
      draw();
      timer = setTimeout(go, 90);
    };
    timer = setTimeout(go, 90);
  }

  function wake() {
    if (!state) return;
    settled = false;
    if (calm()) {
      settleAll();
      fit();
      stopLoop();
      draw();
    } else {
      start();
    }
  }

  // The whole layout in one go, for prefers-reduced-motion.
  function settleAll() {
    for (let i = 0; i < 240; i++) stepLayout(state, 1 / 60);
    settled = true;
  }

  // ---- loading ----

  async function load() {
    const mine = ++seq;
    status.textContent = "Loading…";
    setChildren(msg);
    try {
      const res = await api.get("/api/nexus");
      if (mine !== seq) return;
      const nodes = Array.isArray(res?.nodes) ? res.nodes : [];
      const edges = Array.isArray(res?.edges) ? res.edges : [];
      const index = new Map();
      meta = [];
      for (const nd of nodes) {
        if (!nd || nd.id == null || index.has(nd.id)) continue;
        index.set(nd.id, meta.length);
        meta.push({ id: String(nd.id), title: nd.title || "Untitled", folder: nd.folder || "", kind: nd.kind === "notebook" ? "notebook" : "note" });
      }
      adj = meta.map(() => []);
      seeds = [];
      edgeMeta = [];
      for (const e of edges) {
        const a = index.get(e?.a);
        const b = index.get(e?.b);
        if (a == null || b == null || a === b) continue;
        const score = Math.min(Math.max(Number(e.score) || 0, 0), 1);
        seeds.push({ a, b, score });
        edgeMeta.push({ reason: String(e.reason || "") });
        adj[a].push(b);
        adj[b].push(a);
      }
      topics = findTopics(meta, seeds, 1);
      colors = null; // new topics: work their colours out again
      state = initLayout(meta.length, seeds, 1);
      hoverNode = -1;
      hoverEdge = -1;
      selected = -1;
      hideTip();
      const empty = !meta.length;
      tools.hidden = empty;
      stage.hidden = empty || !list.hidden;
      canvas.setAttribute("aria-label", empty ? "No notes yet" : ariaLabel());
      status.textContent = empty ? "" : `${meta.length} ${meta.length === 1 ? "note" : "notes"}, ${edgeMeta.length} ${edgeMeta.length === 1 ? "link" : "links"}`;
      setChildren(msg, empty ? h("p", { class: "nexus-note" }, NO_NOTES) : edgeMeta.length ? null : h("p", { class: "nexus-note", title: NO_EDGES }, NO_EDGES));
      drawList();
      drawLegend();
      fit();
      if (calm()) {
        settleAll();
        fit();
        draw();
      } else {
        settled = false;
        start();
      }
    } catch (err) {
      if (mine !== seq) return;
      status.textContent = "";
      tools.hidden = true;
      stage.hidden = true;
      setChildren(msg, h("p", { class: "banner banner--danger", role: "alert" },
        err instanceof ApiError ? err.message : "Couldn't load the Nexus.",
        h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: load }, "Try again")));
    }
  }

  function ariaLabel() {
    const notes = meta.length;
    const links = edgeMeta.length;
    return `Graph of ${notes} ${notes === 1 ? "note" : "notes"} and ${links} ${links === 1 ? "link" : "links"}. Arrow keys move between notes, Enter opens the selected note, and the list view has every note.`;
  }

  // What a topic is called by: the titles of its nodes and the AI's reasons
  // on the edges at them.
  function topicTexts(members) {
    const inTopic = new Set(members);
    const texts = members.map((i) => meta[i].title);
    for (let k = 0; k < seeds.length; k++) {
      if (inTopic.has(seeds[k].a) || inTopic.has(seeds[k].b)) texts.push(edgeMeta[k].reason);
    }
    return texts;
  }

  // A small legend of the topics, only when there are few enough to name.
  function drawLegend() {
    const count = topics.length ? Math.max(...topics) + 1 : 0;
    if (count < 1 || count > 8) {
      setChildren(legend);
      return;
    }
    const members = [];
    topics.forEach((t, i) => {
      if (t < 0) return;
      (members[t] || (members[t] = [])).push(i);
    });
    setChildren(legend, members.map((m, k) => h("span", { class: "nexus-legend-item" },
      h("span", { class: "nexus-legend-dot", style: `background: ${rgba(palette().topic[k], 1)}` }),
      topicName(topicTexts(m), k))));
  }

  function drawList() {
    setChildren(list, meta.map((nd, i) => h("li", { class: "related-row" },
      h("a", { class: "related-title", href: href.note(nd.id) }, nd.title),
      nd.folder ? h("span", { class: "related-folder" }, nd.folder) : null,
      adj[i].length ? h("span", { class: "related-reason" },
        "Related: ",
        adj[i].flatMap((j, k) => [k ? ", " : "", h("a", { class: "nexus-list-link", href: href.note(meta[j].id) }, meta[j].title)])) : null)));
  }

  // ---- where things are on screen ----

  function boundsOf() {
    let x0 = Infinity;
    let y0 = Infinity;
    let x1 = -Infinity;
    let y1 = -Infinity;
    if (state) {
      for (const nd of state.nodes) {
        if (nd.x < x0) x0 = nd.x;
        if (nd.y < y0) y0 = nd.y;
        if (nd.x > x1) x1 = nd.x;
        if (nd.y > y1) y1 = nd.y;
      }
    }
    return { x0, y0, x1, y1 };
  }

  function fit() {
    const v = fitView(boundsOf(), stage.clientWidth, stage.clientHeight, 24);
    zoom = v.scale;
    panX = v.x;
    panY = v.y;
  }

  function toWorld(e) {
    const r = canvas.getBoundingClientRect();
    return { x: (e.clientX - r.left - r.width / 2 - panX) / zoom, y: (e.clientY - r.top - r.height / 2 - panY) / zoom };
  }

  function nodeAt(p) {
    for (let i = state.nodes.length - 1; i >= 0; i--) {
      const dx = p.x - state.nodes[i].x;
      const dy = p.y - state.nodes[i].y;
      const r = DOT(adj[i].length) / zoom + 4 / zoom;
      if (dx * dx + dy * dy <= r * r) return i;
    }
    return -1;
  }

  function edgeAt(p) {
    let best = -1;
    let bestD = 7 / zoom;
    for (let i = 0; i < state.edges.length; i++) {
      const e = state.edges[i];
      const a = state.nodes[e.a];
      const b = state.nodes[e.b];
      const vx = b.x - a.x;
      const vy = b.y - a.y;
      const len2 = vx * vx + vy * vy || 1;
      const t = Math.max(0, Math.min(1, ((p.x - a.x) * vx + (p.y - a.y) * vy) / len2));
      const qx = a.x + vx * t - p.x;
      const qy = a.y + vy * t - p.y;
      const d = Math.hypot(qx, qy);
      if (d <= bestD) {
        best = i;
        bestD = d;
      }
    }
    return best;
  }

  // ---- pointer: hover, drag a node, pan, zoom, tap to open ----

  canvas.addEventListener("pointerdown", (e) => {
    if (!state || !state.nodes.length) return;
    canvas.setPointerCapture(e.pointerId);
    const i = nodeAt(toWorld(e));
    if (i >= 0) drag = { i, moved: 0, x: e.clientX, y: e.clientY };
    else panDrag = { x: e.clientX, y: e.clientY, px: panX, py: panY };
    hideTip();
    e.preventDefault();
  });

  canvas.addEventListener("pointermove", (e) => {
    if (!state) return;
    const p = toWorld(e);
    if (drag) {
      const nd = state.nodes[drag.i];
      nd.x = p.x;
      nd.y = p.y;
      nd.vx = 0;
      nd.vy = 0;
      nd.fixed = true;
      drag.moved += Math.abs(e.clientX - drag.x) + Math.abs(e.clientY - drag.y);
      drag.x = e.clientX;
      drag.y = e.clientY;
      hoverNode = -1;
      hoverEdge = -1;
      canvas.style.cursor = "grabbing";
      if (settled) {
        settled = false;
        start();
      }
      return;
    }
    if (panDrag) {
      panX = panDrag.px + (e.clientX - panDrag.x);
      panY = panDrag.py + (e.clientY - panDrag.y);
      draw();
      return;
    }
    const i = nodeAt(p);
    if (i !== hoverNode) {
      hoverNode = i;
      hoverEdge = -1;
    }
    if (i < 0) hoverEdge = edgeAt(p);
    else hoverEdge = -1;
    canvas.style.cursor = i >= 0 ? "pointer" : "grab";
    showTip(e, i, hoverEdge);
    draw();
  });

  canvas.addEventListener("pointerup", (e) => {
    if (drag) {
      const tap = drag.moved < 6;
      const i = drag.i;
      drag = null;
      if (tap) {
        state.nodes[i].fixed = false; // a tap is a click, not a pin
        location.hash = href.note(meta[i].id);
        wake();
      } // a real drop leaves it pinned where it landed, until Reset view
    }
    panDrag = null;
    canvas.style.cursor = "grab";
  });

  canvas.addEventListener("pointercancel", () => {
    drag = null;
    panDrag = null;
  });

  canvas.addEventListener("pointerleave", () => {
    if (drag || panDrag) return;
    hoverNode = -1;
    hoverEdge = -1;
    hideTip();
    draw();
  });

  canvas.addEventListener("wheel", (e) => {
    e.preventDefault();
    if (!state) return;
    const r = canvas.getBoundingClientRect();
    const sx = e.clientX - r.left - r.width / 2;
    const sy = e.clientY - r.top - r.height / 2;
    const wx = (sx - panX) / zoom;
    const wy = (sy - panY) / zoom;
    zoom = Math.max(0.15, Math.min(4, zoom * Math.exp(-e.deltaY * 0.0015)));
    panX = sx - wx * zoom;
    panY = sy - wy * zoom;
    draw();
  }, { passive: false });

  // ---- keyboard: arrows walk the graph, Enter opens, Escape clears ----

  canvas.addEventListener("keydown", (e) => {
    if (!state || !state.nodes.length) return;
    const dir = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }[e.key];
    if (dir) {
      e.preventDefault();
      selectDir(dir[0], dir[1]);
    } else if ((e.key === "Enter" || e.key === " ") && selected >= 0) {
      e.preventDefault();
      location.hash = href.note(meta[selected].id);
    } else if (e.key === "Escape" && selected >= 0) {
      selected = -1;
      draw();
    }
  });

  // The nearest node along the pressed direction (closest to its ray, with
  // farther along a little better), or the nearest to the centre to start.
  function selectDir(dx, dy) {
    const from = selected >= 0 ? state.nodes[selected] : { x: -panX / zoom, y: -panY / zoom };
    let best = -1;
    let bestScore = Infinity;
    for (let i = 0; i < state.nodes.length; i++) {
      if (i === selected) continue;
      const vx = state.nodes[i].x - from.x;
      const vy = state.nodes[i].y - from.y;
      const along = vx * dx + vy * dy;
      if (along <= 0) continue;
      const score = Math.abs(vx * dy - vy * dx) - 0.35 * along;
      if (score < bestScore) {
        bestScore = score;
        best = i;
      }
    }
    if (best < 0 && selected < 0) {
      for (let i = 0; i < state.nodes.length; i++) {
        const d = (state.nodes[i].x - from.x) ** 2 + (state.nodes[i].y - from.y) ** 2;
        if (d < bestScore) {
          bestScore = d;
          best = i;
        }
      }
    }
    if (best >= 0) {
      selected = best;
      hoverNode = -1;
      hoverEdge = -1;
      hideTip();
      draw();
    }
  }

  // ---- the tooltip: a title, its folder, and the AI's reasons there ----

  function showTip(e, i, ei) {
    if (i >= 0) {
      const nd = meta[i];
      const reasons = [];
      const seen = new Set();
      for (let k = 0; k < seeds.length && reasons.length < TIP_TOPICS; k++) {
        if (seeds[k].a !== i && seeds[k].b !== i) continue;
        const r = edgeMeta[k].reason.trim();
        if (!r || seen.has(r)) continue;
        seen.add(r);
        reasons.push(r.length > TOPIC_CUT ? r.slice(0, TOPIC_CUT) + "…" : r);
      }
      setChildren(tip,
        h("strong", {}, nd.title),
        nd.folder ? h("span", { class: "nexus-tip-sub" }, `in ${nd.folder}`) : null,
        reasons.length ? h("ul", { class: "nexus-tip-topics" }, reasons.map((r) => h("li", {}, r))) : null);
    } else if (ei >= 0) {
      setChildren(tip, h("span", { class: "nexus-tip-sub" }, edgeMeta[ei].reason || "These notes are related."));
    } else {
      hideTip();
      return;
    }
    tip.hidden = false;
    const r = stage.getBoundingClientRect();
    const x = Math.max(8, Math.min(e.clientX - r.left + 12, r.width - tip.offsetWidth - 8));
    const y = Math.max(8, Math.min(e.clientY - r.top + 12, r.height - tip.offsetHeight - 8));
    tip.style.left = x + "px";
    tip.style.top = y + "px";
  }

  function hideTip() {
    tip.hidden = true;
  }

  // ---- the tools ----

  listBtn.addEventListener("click", () => {
    const showList = list.hidden;
    list.hidden = !showList;
    stage.hidden = showList || !meta.length;
    listBtn.setAttribute("aria-pressed", String(showList));
    listBtn.textContent = showList ? "Show as map" : "Show as list";
  });

  resetBtn.addEventListener("click", () => {
    if (!state) return;
    state = initLayout(meta.length, seeds, 1);
    hoverNode = -1;
    hoverEdge = -1;
    selected = -1;
    hideTip();
    fit();
    wake();
  });

  // ---- life cycle: only spend frames while the Nexus is on screen ----

  new IntersectionObserver((entries) => {
    intersecting = entries[entries.length - 1].isIntersecting;
    if (intersecting) start();
    else stopLoop();
  }).observe(stage);

  document.addEventListener("visibilitychange", () => {
    if (document.hidden) stopLoop();
    else start();
  });

  window.matchMedia("(prefers-color-scheme: dark)").addEventListener("change", () => {
    colors = null; // the tokens changed: reread them and redraw
    draw();
    drawLegend();
  });
  window.addEventListener("styli:nexus-palette", () => {
    colors = null;
    draw();
    drawLegend();
  });

  // The canvas fills the tab, so the window resizing resizes it: refit.
  new ResizeObserver(() => {
    if (!state) return;
    requestAnimationFrame(() => {
      fit();
      draw();
    });
  }).observe(stage);

  load();
  return { element };
}

// A token value as [r, g, b, a]: tokens are written as hex (#RGB, #RRGGBB,
// #RRGGBBAA), but computed style may hand back rgb() just as well.
function parseColor(s) {
  const hex = /^#([0-9a-f]{3,8})$/i.exec(s || "");
  if (hex) {
    let d = hex[1];
    if (d.length === 3 || d.length === 4) d = [...d].map((c) => c + c).join("");
    if (d.length === 6 || d.length === 8) {
      return [parseInt(d.slice(0, 2), 16), parseInt(d.slice(2, 4), 16), parseInt(d.slice(4, 6), 16), d.length === 8 ? parseInt(d.slice(6, 8), 16) / 255 : 1];
    }
  }
  const rgb = /rgba?\(([^)]+)\)/.exec(s || "");
  if (rgb) {
    const parts = rgb[1].split(/[,\s/]+/).filter(Boolean).map(Number);
    if (parts.length >= 3) return [parts[0], parts[1], parts[2], parts[3] == null ? 1 : parts[3]];
  }
  return [0, 0, 0, 1];
}

function rgba(c, a) {
  return `rgba(${c[0]},${c[1]},${c[2]},${(c[3] * a).toFixed(3)})`;
}
