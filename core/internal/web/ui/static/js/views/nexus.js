// The Nexus tab: every note a dot, every AI-found relation a line, laid out
// by a small force simulation that settles in about two seconds and then
// rests. The physics and the topic grouping are pure functions at the top
// (initLayout, stepLayout, fitView, findTopics, topicName), covered by
// uitest/nexus.test.mjs; everything below is the canvas around them: hover,
// drag, pan, zoom, keyboard, a list for screen readers.
import { calm } from "../a11y.js";
import { api, ApiError } from "../api.js";
import { h, setChildren } from "../dom.js";
import { href } from "../router.js";
import { icon, pathIcon } from "../icons.js";
import { nexusPalette, stopVars, FADES, nexusFade } from "../nexuspalette.js";
import { tweenView, focusView, FOCUS_MS, LABEL_MS } from "../nexuscamera.js";
import { drawChart, speckField, CHART_RINGS } from "../nexussky.js";
import { leanTarget, stepLean } from "../nexuslean.js";
import { coverText } from "../folders.js";
import { emptyPage } from "../artcards.js";
import { mulberry32, initLayout, stepLayout, fitView, findTopics, settleSome, settleSteps } from "../nexuslayout.js";
import { topicsOff } from "../topicsoff.js";
import { startPathDialog } from "./pathstart.js";
import { createPathsPanel } from "./nexuspaths.js";
import { createNoteCards } from "./notecards.js";
import { roman, routeOf } from "../pathlogic.js";
import { here } from "../pathhere.js";
import { relativeTime, fullDate } from "../time.js";
import { tourNexus } from "../tour.js";

export { mulberry32, initLayout, stepLayout, fitView, findTopics };

const SEL_MS = 220; // the picked note grows to SEL_GROW times its size over this long
const SEL_GROW = 1.8; // and at least 1.5 times full size on a dense map, where the dots are drawn small
const HOVER_OUT_MS = 250; // a highlight stays this long after the mouse leaves, so a sweep across notes does not flicker
const PLACE_STEPS = 150; // how long new notes settle into a saved map, in 1/60 s steps
const FADE_MS = 400; // and then fade in over this long
const DRAG_REACH = 160; // a dragged note goes at most about this far (map units) from where it was picked up
const ARRANGE_FROM = 400; // maps this big settle out of sight (in a worker), then fade in
const LEAN_UP_TO = 600; // the lean is off on bigger maps: it redraws everything, and is lost among the dots

// Topic colours that stay put: each topic takes the tone (place along the palette) most of its notes had last time
// (saved[i], null for none; ties go to the lower tone), so adding notes, which can renumber the topics, does not
// repaint the map. A topic none of whose notes had a tone takes fallback[t].
export function keepTones(topics, saved, fallback) {
  const votes = fallback.map(() => new Map());
  topics.forEach((t, i) => {
    if (t < 0 || saved[i] == null || !votes[t]) return;
    const k = Math.round(saved[i] * 1000) / 1000;
    votes[t].set(k, (votes[t].get(k) || 0) + 1);
  });
  return fallback.map((x, t) => {
    let best = x;
    let most = 0;
    for (const [tone, n] of votes[t]) if (n > most || (n === most && tone < best)) [best, most] = [tone, n];
    return best;
  });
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

const NO_EDGES = "No related notes found yet. Turn on Find related notes in Settings, AI, and give it a few minutes.";
// A device that can't reach its atrium shows the map it kept (GET /api/nexus "saved": when the atrium sent it), or,
// with none kept yet, an empty chart ("away", and "synced": when this device last synced).
const savedNote = (when) => `Saved map from ${relativeTime(when)}. The atrium can't be reached, so new links show once it's back.`;
const awayNote = (synced) => synced
  ? `Last synced with the atrium ${relativeTime(synced)}. The atrium can't be reached, so the map shows once it's back.`
  : "No map from the atrium yet. The atrium can't be reached, so the map shows once it's back.";

const DOT = (deg) => 6 + Math.min(deg, 12) * 0.5; // 6 to 12 px by how connected a note is
const shortTitle = (t) => (t.length > 22 ? t.slice(0, 21) + "…" : t);

const HUB_LINKS = 5; // a node this linked always shows its title once zoomed in
const REVEAL_GAP = 0.45; // the tour's reveal: seconds between one constellation starting and the next, round the chart
const REVEAL_END = 3.4; // and how long the last one takes, its name included
const clamp01 = (v) => Math.min(1, Math.max(0, v));
const HUB_ZOOM = 1.5;
const TIP_TOPICS = 3; // how many of the AI's reasons the tooltip lists
const TOPIC_CUT = 60; // how much of each reason fits in the tooltip

let built = null;

export function view() {
  if (!built) built = create();
  return built.element;
}

// The Nexus as a page of the workspace: its element, and show(route), which selects the path in
// #/nexus/path/<id> (or opens the Paths panel for the old #/itinerarium).
export const page = {
  get element() { return view(); },
  show(route) {
    view();
    document.title = "Nexus — Styli";
    built.show(route);
  },
};

function create() {
  const status = h("p", { class: "list-status", role: "status", "aria-live": "polite" }, "Loading…");
  const canvas = h("canvas", { class: "nexus-canvas", "tabindex": "0", "aria-label": "Graph of your notes" });
  const tip = h("div", { class: "nexus-tip", hidden: true });
  const legend = h("div", { class: "nexus-legend" });
  const label = h("div", { class: "nexus-label", "aria-live": "polite" }, h("span"));
  const card = h("aside", { class: "nexus-card", hidden: true, "aria-label": "Note preview" });
  const stopFloat = h("div", { class: "nexus-stop-float", hidden: true, "aria-hidden": "true" });
  const said = h("p", { class: "sr-only", role: "status" }); // the picked note, for a screen reader
  const arranging = h("p", { class: "nexus-arranging", hidden: true, role: "status" });
  const stage = h("div", { class: "nexus-stage" }, canvas, said, arranging, label, tip, legend, card, stopFloat);
  const list = h("div", { class: "nexus-list", hidden: true });
  const msg = h("div", { class: "nexus-msg" });
  const listBtn = h("button", { class: "sty-btn sty-btn--secondary nexus-list-btn", type: "button", "aria-pressed": "false" }, icon("bullets", 16), "List");
  const pathsBtn = h("button", { class: "sty-btn sty-btn--secondary nexus-paths-btn", type: "button", "aria-pressed": "false" }, icon("route", 16), "Paths");
  const resetBtn = h("button", { class: "sty-icon-btn", type: "button", "aria-label": "Reset view", title: "Reset view" }, icon("restore", 18));
  const find = h("input", { type: "search", placeholder: "Search notes or folders", "aria-label": "Search notes or folders", autocomplete: "off", spellcheck: "false" });
  const cluster = h("select", { class: "sty-input nexus-cluster", "aria-label": "Cluster" }, h("option", { value: "" }, "All clusters (9)"));
  const tools = h("div", { class: "nexus-tools" }, h("label", { class: "sty-search" }, icon("search", 18), find), cluster, pathsBtn, listBtn, resetBtn);
  const panel = createPathsPanel({
    selected: (p, opts) => pathSelected(p, opts),
    focusStop: (i) => focusStop(i),
    adding: (on) => setAdding(on),
    urlChanged: (id) => pathUrl(id),
    onMap: (entry) => stopNode(entry) >= 0,
    close: () => closePaths(),
    leaveStop: () => closeCard(),
  });
  const body = h("div", { class: "nexus-body" }, panel.element, stage);
  const element = h("section", { class: "nexus-view", "aria-labelledby": "nexus-title" },
    h("header", { class: "nexus-head" },
      h("h1", { class: "view-title", id: "nexus-title" }, "Nexus"),
      status,
      tools),
    msg, body, list);

  const ctx = canvas.getContext("2d");
  let seq = 0;
  let meta = []; // what the API said about each node, same order as the layout
  let edgeMeta = []; // the AI's reason for each edge, same order as the layout
  let adj = []; // neighbour indices per node
  let seeds = []; // the { a, b, score } list, to rebuild the layout on reset
  let topics = []; // a topic index per node, -1 for no topic
  let tones = []; // where along the palette each topic's colour sits, 0..1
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
  let lastT = 0;
  let settleStart = 0;
  let settled = false;
  let intersecting = false;
  let colors = null;
  let focus = -1; // the note the camera is on, with its card open
  let cam = null; // { from, to, start } while the camera eases to a view
  let members = []; // the nodes of each topic
  let names = []; // the AI's name of each topic, "" while it has none
  let icons = []; // each topic's icon from the atrium, as SVG path data
  const openGroups = new Set(); // the topics open in the list, by index
  let nameTries = 0;
  let labelTopic = -1;
  let cardSeq = 0;
  const covers = new Map(); // note id -> how its cover is drawn, for the card
  const specks = speckField(7, 260, 1500);
  let lean = []; // each note's { x, y } lean away from the mouse, in screen pixels
  let mouse = null; // { x, y } on the stage while the mouse is over the map
  let leanAt = 0; // the time of the last lean frame, while one is running
  let drawQueued = false; // one draw per screen frame, however many events asked for one
  let hoverTimer = 0;
  let selAt = 0; // when the selected note was picked: it grows over SEL_MS
  let arranging_ = false; // a big map is settling out of sight, or new notes are being placed
  let hidden = null; // the new notes, not drawn while they are placed
  let fading = null; // the new notes, fading in since fadeAt
  let fadeAt = 0;
  let touched = false; // the user has dragged, panned or zoomed since the map was laid out
  let fitDue = false; // it settled while off screen: fit it when it shows
  let starReveal = null; // the tour's reveal while it runs: { from, turn (per topic), born (per note), centre (per topic), end }
  let sel = null; // the selected path: { path, at: a node per stop or -1, route, on: Set of its nodes, stopAt: Map node -> stop }
  let found = null; // the notes the search and the cluster picked leave in front, or null for all
  let adding = false; // tap-to-add: a tap on a note adds it to the selected path
  let nodeOf = new Map(); // note id -> node index
  let pendingPath = null; // a path asked for by the address before the map loaded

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
      display: read("--font-display") || "serif",
      bg: parseColor(read("--bg")),
      surface: parseColor(read("--surface")),
    };
    const [r, g, b] = colors.bg;
    colors.dark = 0.299 * r + 0.587 * g + 0.114 * b < 128;
    // Topic colours: shaded along the chosen palette's tokens in topic order; a node with no topic stays neutral ink.
    const stops = stopVars(nexusPalette()).map((name) => parseColor(read(name)));
    colors.topic = tones.map((x) => shade(stops, x));
    return colors;
  }

  function draw() {
    const w = stage.clientWidth;
    const hh = stage.clientHeight;
    if (!w || !hh) return;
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
    drawChart(g, w, hh, chartOf(c, w, hh));
    if (!state) return; // while the map loads: its own chart, with nothing on it yet
    g.save();
    g.beginPath();
    g.roundRect(13, 13, w - 26, hh - 26, Math.min(48, Math.min(w, hh) / 3)); // inside the chart's rounded inner frame (nexussky.js): notes never draw over the border
    g.clip();
    g.translate(w / 2 + panX, hh / 2 + panY);
    g.scale(zoom, zoom);
    const dx = (i) => (lean[i] ? lean[i].x / zoom : 0); // the lean is in screen pixels
    const dy = (i) => (lean[i] ? lean[i].y / zoom : 0);
    // The tour's reveal, after the old star charts: the constellations come out one by one round the chart. In each, the
    // brightest stars flare in first, then the rest; then its lines are traced star to star, and its name shows in Roman
    // capitals for a moment.
    let R = starReveal;
    const rt = R ? (performance.now() - R.from) / 1000 : -1;
    if (R && rt > R.end) { starReveal = null; R = null; } else if (R) requestDraw();
    const V = (i) => (R ? clamp01((rt - R.born[i]) / 0.35) : 1);
    const flare = (v) => (v <= 0 ? 0 : v >= 1 ? 1 : Math.min(1, v * 3) * (1 + 0.8 * Math.sin(Math.PI * v)));
    const drift = (i) => 1 + 0.15 * (1 - V(i)) ** 3; // a star drifts in a little from further out
    const X = (i) => (R && topics[i] >= 0 ? R.centre[topics[i]][0] + (state.nodes[i].x - R.centre[topics[i]][0]) * drift(i) : state.nodes[i].x) + dx(i);
    const Y = (i) => (R && topics[i] >= 0 ? R.centre[topics[i]][1] + (state.nodes[i].y - R.centre[topics[i]][1]) * drift(i) : state.nodes[i].y) + dy(i);
    // A dense map: smaller dots and fainter links, so the links weave together instead of turning into a blot.
    // What is wholly off screen is left out: the edges of the screen on the map, and a little more for a dot's own size.
    const x0 = (-w / 2 - panX - 40) / zoom, x1 = (w / 2 - panX + 40) / zoom, y0 = (-hh / 2 - panY - 40) / zoom, y1 = (hh / 2 - panY + 40) / zoom;
    const off = (i) => { const x = X(i), y = Y(i); return x < x0 || x > x1 || y < y0 || y > y1; };
    const many = Math.min(1, Math.max(0, (meta.length - 150) / 850)); // 0 up to 150 notes, 1 from 1,000
    const dotScale = 1 - 0.55 * many;
    const near = hoverNode >= 0 ? new Set([hoverNode, ...adj[hoverNode]]) : found ?? (sel && sel.on.size ? sel.on : null);
    const pathFade = !(hoverNode >= 0) && !found && Boolean(sel && sel.on.size); // a selected path: the rest fades (Settings, Nexus)
    const offPath = FADES[nexusFade()];
    const faded = pathFade ? offPath : 0.22;

    g.lineWidth = 1 / zoom;
    g.lineCap = "round";
    // Links of one colour and (rounded) strength go in one path: a few strokes a frame instead of one per link.
    const fadeK = fading ? Math.min(1, (performance.now() - fadeAt) / FADE_MS) : 1;
    if (fading && fadeK >= 1) fading = null;
    else if (fading) requestDraw();
    const batches = new Map();
    const lit = [];
    const traced = (e) => (R ? clamp01((rt - Math.max(R.born[e.a], R.born[e.b]) - 0.25) / 0.45) : 1); // how much of the line is drawn
    for (let i = 0; i < state.edges.length; i++) {
      const e = state.edges[i];
      if (hidden && (hidden.has(e.a) || hidden.has(e.b))) continue; // a new note still being placed
      const ax = X(e.a), bx = X(e.b);
      if ((ax < x0 && bx < x0) || (ax > x1 && bx > x1)) continue;
      const ay = Y(e.a), by = Y(e.b);
      if ((ay < y0 && by < y0) || (ay > y1 && by > y1)) continue;
      let alpha = (0.12 + 0.68 * e.score) * (1 - 0.6 * many) * (fading && (fading.has(e.a) || fading.has(e.b)) ? fadeK : 1);
      if (alpha <= 0 || traced(e) <= 0) continue;
      if (pathFade) {
        if (!(sel.on.has(e.a) && sel.on.has(e.b))) alpha *= offPath;
      } else if (near === found && near) {
        if (!(found.has(e.a) && found.has(e.b))) alpha = 0.05;
      } else if (near) {
        if (e.a === hoverNode || e.b === hoverNode) { lit.push([i, 0.85]); continue; }
        alpha = 0.05;
      } else if (i === hoverEdge) {
        lit.push([i, 1]);
        continue;
      }
      const key = Math.round(alpha * 20) / 20;
      (batches.get(key) || batches.set(key, []).get(key)).push(e);
    }
    const line = (e, part = 1) => { // traced from the star that came out first towards the other
      let a = e.a;
      let b = e.b;
      if (R && R.born[b] < R.born[a]) [a, b] = [b, a];
      g.moveTo(X(a), Y(a));
      g.lineTo(X(a) + (X(b) - X(a)) * part, Y(a) + (Y(b) - Y(a)) * part);
    };
    for (const [alpha, list] of batches) {
      g.strokeStyle = rgba(c.ink, alpha);
      g.beginPath();
      for (const e of list) line(e, traced(e));
      g.stroke();
    }
    for (const [i, alpha] of lit) {
      g.strokeStyle = rgba(c.honeyText, alpha);
      g.beginPath();
      line(state.edges[i]);
      g.stroke();
    }

    // Dots of one colour and fade go in one path too; outlines (hover, selection) are drawn one by one on top.
    const fills = new Map();
    const rings = [];
    const arriving = []; // new notes, in their own pass as they fade in
    for (let i = 0; i < state.nodes.length; i++) {
      if (hidden && hidden.has(i)) continue;
      if (fading && fading.has(i)) {
        arriving.push(i);
        continue;
      }
      const key = 2 * topics[i] + (near && !near.has(i) ? 1 : 0); // odd: faded
      const list = fills.get(key) || fills.set(key, []).get(key); // made for one off screen too, so the colours keep their order as the map moves
      if (off(i)) continue;
      list.push(i);
      if ((near && near.has(i) && !pathFade && (near !== found || find.value.trim())) || i === selected || (pathFade && hereNode(i))) rings.push(i);
    }
    // The picked note grows (eased) and gets a ring, so it is plain which one it is.
    const grown = calm() ? 1 : Math.min(1, (performance.now() - selAt) / SEL_MS);
    const selScale = dotScale + (Math.max(SEL_GROW * dotScale, 1.5) - dotScale) * (1 - (1 - grown) ** 3); // at least full size on a dense map
    if (selected >= 0 && grown < 1) requestDraw();
    const size = (i) => (DOT(adj[i].length) * (i === selected ? selScale : dotScale)) / zoom;
    const dot = (i) => [X(i), Y(i), size(i) * flare(V(i)), meta[i].kind === "notebook"];
    for (const [key, list] of fills) {
      if (!list.length) continue;
      g.globalAlpha = key & 1 ? faded : 1;
      g.fillStyle = rgba(nodeColour(c, list[0]), 1);
      g.beginPath();
      for (const i of list) addShape(g, ...dot(i));
      g.fill();
    }
    for (const i of arriving) {
      g.globalAlpha = fadeK * (near && !near.has(i) ? faded : 1);
      g.fillStyle = rgba(nodeColour(c, i), 1);
      g.beginPath();
      addShape(g, ...dot(i));
      g.fill();
    }
    g.globalAlpha = 1;
    if (sel && sel.route.length) drawRoute(g, c, dx, dy);
    g.lineWidth = 2 / zoom;
    for (const i of rings) {
      g.strokeStyle = rgba(c.honeyText, near && i !== hoverNode && i !== selected ? 0.55 : 1);
      shape(g, ...dot(i));
      g.stroke();
    }
    g.globalAlpha = 1;

    // The reveal: each constellation's name above it while it comes out, as on a star chart.
    if (R) {
      g.font = `${15 / zoom}px ${c.display}`;
      g.textAlign = "center";
      g.textBaseline = "bottom";
      members.forEach((m, t) => {
        if (!m || m.length < 2) return;
        const a = clamp01((rt - R.turn[t] - 0.9) / 0.3) * clamp01((R.turn[t] + 2.9 - rt) / 0.5);
        if (a <= 0) return;
        const [cx, cy] = R.centre[t];
        const reach = m.reduce((r, i) => Math.max(r, Math.hypot(state.nodes[i].x - cx, state.nodes[i].y - cy)), 0);
        g.fillStyle = rgba(c.topic[t], a);
        // The sample's notes sit in folders named for their topics: the name most of this one's notes share.
        const by = new Map();
        for (const i of m) by.set(meta[i].folder, (by.get(meta[i].folder) || 0) + 1);
        const name = [...by].sort((p, q) => q[1] - p[1])[0][0] || topicLabel(t);
        g.fillText(name.toUpperCase().split("").join("\u200A"), cx, cy - reach - 12 / zoom); // spaced out, as carved
      });
    }

    // Titles on the canvas only for the node picked with the keyboard (its
    // folder beside it, muted) and for hubs once zoomed in past HUB_ZOOM.
    // Everything else shows its title in the hover tooltip instead.
    g.font = `500 ${12 / zoom}px ${c.font}`;
    g.textAlign = "left";
    g.textBaseline = "middle";
    const hubs = zoom > HUB_ZOOM;
    if (sel) drawNumerals(g, c, dx, dy, size);
    for (let i = 0; i < state.nodes.length; i++) {
      const isSel = i === selected;
      if (!isSel && !(hubs && adj[i].length >= HUB_LINKS)) continue;
      const nd = state.nodes[i];
      const title = shortTitle(meta[i].title);
      const x = nd.x + dx(i) + size(i) + 4 / zoom;
      const y = nd.y + dy(i);
      g.fillStyle = rgba(c.ink, 1);
      g.fillText(title, x, y);
      if (isSel && meta[i].folder) {
        g.fillStyle = rgba(c.muted, 1);
        g.fillText(meta[i].folder, x + g.measureText(title).width + 6 / zoom, y);
      }
    }
    g.restore();
    place();
  }

  // ---- a selected path: the route through its stops, and their numbers ----

  // A honey line through the stops in order: solid where two stops have a link between them, dashed where they don't.
  function drawRoute(g, c, dx, dy) {
    g.save();
    g.strokeStyle = rgba(c.honeyText, 0.9);
    g.lineWidth = 2.5 / zoom;
    g.lineCap = "round";
    for (const dashed of [false, true]) {
      g.setLineDash(dashed ? [6 / zoom, 6 / zoom] : []);
      g.beginPath();
      for (const leg of sel.route) {
        if (leg.linked === dashed) continue;
        const a = state.nodes[leg.a];
        const b = state.nodes[leg.b];
        g.moveTo(a.x + dx(leg.a), a.y + dy(leg.a));
        g.lineTo(b.x + dx(leg.b), b.y + dy(leg.b));
      }
      g.stroke();
    }
    g.restore();
  }

  // Each stop's Roman numeral above its note, in the display font. A note on the path twice shows both.
  function drawNumerals(g, c, dx, dy, size) {
    g.save();
    g.font = `400 ${15 / zoom}px ${c.display}`;
    g.textAlign = "center";
    g.textBaseline = "bottom";
    const marks = new Map();
    sel.at.forEach((node, k) => {
      if (node < 0) return;
      (marks.get(node) || marks.set(node, []).get(node)).push(roman(k + 1));
    });
    for (const [node, list] of marks) {
      const nd = state.nodes[node];
      const x = nd.x + dx(node);
      const y = nd.y + dy(node) - size(node) - 3 / zoom;
      const text = list.join(", ");
      g.lineWidth = 3 / zoom;
      g.strokeStyle = rgba(c.surface, 0.9);
      g.strokeText(text, x, y);
      g.fillStyle = rgba(c.honeyText, 1);
      g.fillText(text, x, y);
    }
    g.restore();
  }

  // The stop this device is at on the selected path, ringed on the map.
  function hereNode(i) {
    if (!sel) return false;
    const at = here().at(sel.path.id);
    return Boolean(at) && meta[i]?.id === at;
  }

  // Where a stop's note is on the map, or -1.
  function stopNode(entry) {
    if (!entry?.id || entry.state === "missing" || entry.state === "trash") return -1;
    const i = nodeOf.get(entry.id);
    return i == null ? -1 : i;
  }

  // The panel picked a path (or changed it, or cleared it): work out its nodes and route, and fit it when asked.
  function pathSelected(p, { fit = false } = {}) {
    if (!p) {
      const had = Boolean(sel);
      sel = null;
      canvas.setAttribute("aria-label", meta.length ? ariaLabel() : "No notes yet");
      if (had && focus >= 0) unfocus();
      else if (had && !touched) moveTo(fitView(boundsOf(), stage.clientWidth, stage.clientHeight, 24));
      requestDraw();
      return;
    }
    const linked = (a, b) => adj[a].includes(b);
    const r = routeOf(p.entries, (id) => nodeOf.get(id), linked);
    const on = new Set(r.at.filter((i) => i >= 0));
    const stopAt = new Map();
    r.at.forEach((node, k) => { if (node >= 0 && !stopAt.has(node)) stopAt.set(node, k); });
    sel = { path: p, at: r.at, route: r.route, on, stopAt };
    canvas.setAttribute("aria-label", `${ariaLabel()} The path ${p.title || "Untitled"} is selected: ${on.size} of its stops are on the map.`);
    if (fit && on.size && state) {
      focus = -1;
      selected = -1;
      card.classList.remove("is-on");
      card.hidden = true;
      moveTo(fitView(pathBounds(), stage.clientWidth, stage.clientHeight, 48));
    }
    if (focus >= 0) showCard(focus); // the card shows whether it is a stop now
    requestDraw();
  }

  // The selected path's notes, with room round them.
  function pathBounds(ids = sel.on) {
    let x0 = Infinity;
    let y0 = Infinity;
    let x1 = -Infinity;
    let y1 = -Infinity;
    for (const i of ids) {
      const nd = state.nodes[i];
      x0 = Math.min(x0, nd.x);
      y0 = Math.min(y0, nd.y);
      x1 = Math.max(x1, nd.x);
      y1 = Math.max(y1, nd.y);
    }
    const pad = 60;
    return { x0: x0 - pad, y0: y0 - pad, x1: x1 + pad, y1: y1 + pad };
  }

  // Stop k of the selected path: its note in front with its card, or, when it has no spot on the map, its card alone.
  function focusStop(k) {
    if (!sel || !sel.path.entries[k]) return;
    if (!list.hidden) listBtn.click();
    const node = sel.at[k];
    if (node >= 0) {
      requestAnimationFrame(() => focusNode(node, k));
      return;
    }
    focus = -1;
    selected = -1;
    showStopCard(k, -1);
  }

  function setAdding(on) {
    adding = on;
    canvas.classList.toggle("is-adding", on);
    if (on && focus >= 0) unfocus();
  }

  // The address follows the selected path, without a new step in the history.
  function pathUrl(id) {
    if (!/^#\/(nexus|itinerarium)\b/.test(location.hash)) return;
    const to = id ? href.nexusPath(id) : href.nexus();
    if (location.hash !== to) history.replaceState(null, "", to);
  }

  function openPaths() {
    if (!panel.element.hidden) return;
    if (!list.hidden) listBtn.click();
    panel.element.hidden = false;
    pathsBtn.setAttribute("aria-pressed", "true");
    body.classList.add("has-paths");
    if (!panel.path()) panel.showList();
  }

  function closePaths() {
    panel.setAdding(false);
    panel.element.hidden = true;
    pathsBtn.setAttribute("aria-pressed", "false");
    body.classList.remove("has-paths");
    if (sel) {
      pathSelected(null);
      pathUrl(null);
    }
    panel.showList(); // clears the path, so it opens on the list next time
    panel.element.hidden = true;
  }

  // From the address: #/nexus/path/<id> selects that path; the old #/itinerarium opens the panel on its list.
  function show(route) {
    if (route?.path) {
      openPaths();
      if (panel.path()?.id === route.path) return;
      if (!state) { pendingPath = route.path; return; }
      panel.open(route.path, { fit: true });
    } else if (route?.paths) {
      openPaths();
    }
  }

  // ---- the sky: a soft gradient, faint stars, a glow behind each topic ----

  function chartOf(c, w, hh) {
    const rings = [];
    // Past a dozen topics the rings pile up into clutter: then only the ring of the note in focus.
    const crowded = members.filter((m) => m && m.length >= 2).length > 12;
    const only = focus >= 0 ? topics[focus] : hoverNode >= 0 ? topics[hoverNode] : -1;
    const rt = starReveal ? (performance.now() - starReveal.from) / 1000 : -1; // the tour's reveal: a ring once its constellation is out
    members.forEach((m, t) => {
      if (m.length < 2 || (crowded && t !== only) || (starReveal && rt < starReveal.turn[t] + 1.2)) return;
      const cx = m.reduce((sum, i) => sum + state.nodes[i].x, 0) / m.length;
      const cy = m.reduce((sum, i) => sum + state.nodes[i].y, 0) / m.length;
      const reach = Math.max(...m.map((i) => Math.hypot(state.nodes[i].x - cx, state.nodes[i].y - cy)));
      rings.push({ x: w / 2 + panX + cx * zoom, y: hh / 2 + panY + cy * zoom, r: (reach + 28) * zoom, color: c.topic[t] });
    });
    // Light: warm parchment. Dark: the same chart reversed, pale lines on deep ink.
    return { paper: paperOf(c), line: c.ink, dark: c.dark, cx: w / 2 + panX, cy: hh / 2 + panY, scale: (state ? zoom * plateR() : Math.min(w, hh) * 0.41) / CHART_RINGS[CHART_RINGS.length - 1], specks, rings, font: c.display };
  }

  const paperOf = (c) => (c.dark ? mix(c.bg, [0, 0, 0], 0.25) : mix(c.bg, [214, 196, 160], 0.35));

  function requestDraw() {
    if (drawQueued) return;
    drawQueued = true;
    requestAnimationFrame(() => {
      drawQueued = false;
      draw();
    });
  }

  // A highlight shows at once and moves at once from note to note; only clearing it waits a moment, so sweeping
  // across the gaps between notes does not flash.
  function setHover(i, ei, e) {
    clearTimeout(hoverTimer);
    hoverTimer = 0;
    if (i < 0 && ei < 0 && (hoverNode >= 0 || hoverEdge >= 0)) {
      hoverTimer = setTimeout(() => {
        hoverTimer = 0;
        if (drag || panDrag) return;
        hoverNode = -1;
        hoverEdge = -1;
        hideTip();
        requestDraw();
      }, HOVER_OUT_MS);
      return;
    }
    if (e && (i >= 0 || ei >= 0)) showTip(e, i, ei); // the tip follows the mouse
    if (i === hoverNode && ei === hoverEdge) return;
    hoverNode = i;
    hoverEdge = ei;
    requestDraw();
  }

  function dropHover() {
    clearTimeout(hoverTimer);
    hoverTimer = 0;
  }

  // A settle out of the way of the page: in a worker, as soon as the data is in, even before the Nexus is opened.
  // A whole map (fresh null) is hidden meanwhile ("Arranging…") and fades in. With a saved layout only the new notes
  // (fresh) settle while the rest stay pinned; the map shows at once and the new notes fade in when placed. Without
  // a worker it runs here, in slices of about 12 ms.
  let worker = null;
  function arrange(fresh = null) {
    const mine = seq;
    arranging_ = true;
    settled = false;
    hidden = fresh;
    if (!fresh) {
      arranging.textContent = `Arranging ${meta.length.toLocaleString()} notes…`;
      arranging.hidden = false;
      canvas.classList.add("is-arranging");
    }
    const total = fresh ? PLACE_STEPS : settleSteps(meta.length);
    const done = () => {
      arranging_ = false;
      settled = true;
      for (const nd of state.nodes) nd.fixed = false;
      arranging.hidden = true;
      canvas.classList.remove("is-arranging");
      hidden = null;
      if (fresh) {
        fading = fresh;
        fadeAt = performance.now();
      }
      saveLayout();
      if (!onScreen()) {
        if (!fresh) fitDue = true; // fitted and drawn when it comes on screen
        return;
      }
      if (!fresh) fit();
      draw();
    };
    const here = () => {
      let k = 0;
      const slice = () => {
        if (mine !== seq) return;
        const t0 = performance.now();
        while (k < total && performance.now() - t0 < 12) settleSome(state, k, ++k, total);
        if (k < total) setTimeout(slice, 0); // a timer, not a frame: it goes on while the tab is closed
        else done();
      };
      slice();
    };
    try {
      worker = worker || new Worker(new URL("../nexusworker.js", import.meta.url), { type: "module" });
    } catch {
      return here();
    }
    worker.onmessage = ({ data }) => {
      if (data.id !== mine || !state) return;
      state.nodes.forEach((nd, i) => {
        nd.x = data.xy[2 * i];
        nd.y = data.xy[2 * i + 1];
        nd.vx = 0;
        nd.vy = 0;
      });
      done();
    };
    worker.onerror = () => {
      worker = null;
      if (mine === seq) here();
    };
    const start = fresh ? Float64Array.from(state.nodes.flatMap((nd) => [nd.x, nd.y])) : null;
    const fixed = fresh ? Uint8Array.from(state.nodes, (nd) => (nd.fixed ? 1 : 0)) : null;
    worker.postMessage({ id: mine, count: meta.length, seeds, topics, start, fixed, steps: total });
  }

  // Where the map settled each note goes to the atrium, so the next visit opens settled. Once a second at most.
  let saveTimer = 0;
  function saveLayout() {
    clearTimeout(saveTimer);
    saveTimer = setTimeout(() => {
      if (!state || arranging_) return;
      const positions = {};
      meta.forEach((m, i) => { positions[m.id] = [state.nodes[i].x, state.nodes[i].y, topics[i] >= 0 ? tones[topics[i]] : -1]; });
      api.put("/api/nexus/layout", { positions }).catch(() => {}); // not saved: the map is laid out again next time
    }, 1000);
  }

  // Saved spots back on the map. A new note starts beside the saved notes it links to. Gives the new notes, or null
  // when too much is new (or nothing was saved) and the whole map should settle afresh.
  function placeSaved() {
    const fresh = new Set();
    meta.forEach((m, i) => { if (!m.at) fresh.add(i); });
    if (fresh.size === meta.length || fresh.size > Math.max(5, meta.length * 0.2)) return null;
    const rand = mulberry32(1);
    meta.forEach((m, i) => {
      const nd = state.nodes[i];
      if (m.at) {
        [nd.x, nd.y] = m.at;
        nd.fixed = true;
        return;
      }
      const near = adj[i].filter((j) => meta[j].at);
      if (!near.length) return; // no saved neighbour: its start from initLayout
      nd.x = near.reduce((sum, j) => sum + meta[j].at[0], 0) / near.length + (rand() - 0.5) * 60;
      nd.y = near.reduce((sum, j) => sum + meta[j].at[1], 0) / near.length + (rand() - 0.5) * 60;
    });
    return fresh;
  }

  // ---- the lean: notes near the mouse move a little away from it, and ease back ----

  function leanFrame(t) {
    const dt = leanAt ? Math.min((t - leanAt) / 1000, 0.05) : 1 / 60;
    leanAt = t;
    const w = stage.clientWidth;
    const hh = stage.clientHeight;
    const quiet = !mouse || drag || panDrag || cam || calm();
    let moving = false;
    for (let i = 0; i < meta.length; i++) {
      const nd = state.nodes[i];
      const target = quiet || i === focus ? { x: 0, y: 0 } : leanTarget(w / 2 + panX + nd.x * zoom, hh / 2 + panY + nd.y * zoom, mouse.x, mouse.y);
      const off = lean[i] || (lean[i] = { x: 0, y: 0 });
      if (!target.x && !target.y && !off.x && !off.y) continue;
      stepLean(off, target, dt);
      if (Math.abs(off.x - target.x) + Math.abs(off.y - target.y) < 0.05 && !target.x && !target.y) off.x = off.y = 0;
      else moving = true;
    }
    draw();
    if (moving) requestAnimationFrame(leanFrame);
    else leanAt = 0;
  }

  function stirLean() {
    if (!leanAt && state && !calm() && meta.length <= LEAN_UP_TO) {
      leanAt = performance.now();
      requestAnimationFrame(leanFrame);
    }
  }

  // ---- the focused note: the camera, the topic label and the card ----

  // Where a world point is on the stage, in pixels.
  const screen = (x, y) => ({ x: stage.clientWidth / 2 + panX + x * zoom, y: stage.clientHeight / 2 + panY + y * zoom });
  const wideStage = () => stage.clientWidth >= 720;

  // Keeps the label above the focused note's topic and the card beside the note while the camera moves.
  function place() {
    if (focus < 0) return;
    const t = topics[focus];
    if (t >= 0 && members[t]) {
      const m = members[t];
      const cx = m.reduce((sum, i) => sum + state.nodes[i].x, 0) / m.length;
      const top = Math.min(...m.map((i) => state.nodes[i].y));
      const p = screen(cx, top);
      label.style.transform = `translate(${Math.round(p.x)}px, ${Math.round(Math.max(p.y - 44, 8))}px) translate(-50%, 0)`;
    } else {
      const p = screen(state.nodes[focus].x, state.nodes[focus].y);
      label.style.transform = `translate(${Math.round(p.x)}px, ${Math.round(Math.max(p.y - 56, 8))}px) translate(-50%, 0)`;
    }
    if (!stopFloat.hidden) placeStopFloat(focus);
  }

  function moveTo(v) {
    if (calm()) {
      cam = null;
      zoom = v.scale;
      panX = v.x;
      panY = v.y;
      draw();
      return;
    }
    cam = { from: { scale: zoom, x: panX, y: panY }, to: v, start: performance.now() };
    requestAnimationFrame(camFrame);
  }

  function camFrame(t) {
    if (!cam) return;
    const v = tweenView(cam.from, cam.to, (t - cam.start) / FOCUS_MS);
    zoom = v.scale;
    panX = v.x;
    panY = v.y;
    draw();
    if (t - cam.start < FOCUS_MS) requestAnimationFrame(camFrame);
    else cam = null;
  }

  // The view that has note i in front, with room for the card (beside it when wide, below it when narrow).
  function viewOn(i) {
    const w = stage.clientWidth;
    // The card is docked on the right (340 px with its margin), so the note sits in the middle of what is left.
    const v = focusView(state.nodes[i], Math.min(Math.max(zoom, 1.6), 3), wideStage() ? 170 : 0);
    if (!wideStage()) v.y -= stage.clientHeight * 0.2;
    return v;
  }

  function focusNode(i, stop = -1) {
    if (!state || i < 0 || i >= meta.length) return;
    focus = i;
    if (selected !== i) selAt = performance.now();
    selected = i;
    hoverNode = -1;
    hoverEdge = -1;
    hideTip();
    moveTo(viewOn(i));
    showLabel(topics[i]);
    showCard(i, stop);
  }

  function unfocus() {
    if (focus < 0) return;
    focus = -1;
    selected = -1;
    stopFloat.hidden = true;
    panel.hideStop();
    labelTopic = -1;
    label.classList.remove("is-on");
    card.classList.remove("is-on");
    cardSeq++;
    setTimeout(() => { if (focus < 0) card.hidden = true; }, calm() ? 0 : LABEL_MS);
    moveTo(sel && sel.on.size ? fitView(pathBounds(), stage.clientWidth, stage.clientHeight, 48) : fitView(boundsOf(), stage.clientWidth, stage.clientHeight, 24));
  }

  const topicLabel = (t) => names[t] || topicName(topicTexts(members[t] || []), t);

  // The topic's name fades out and the new one in when the focus crosses into another topic.
  function showLabel(t) {
    const text = t >= 0 ? topicLabel(t) : "";
    const span = label.firstChild;
    if (t === labelTopic && span.textContent === text) return;
    labelTopic = t;
    const swap = () => {
      if (labelTopic !== t) return;
      span.textContent = text;
      label.classList.toggle("is-on", text !== "");
    };
    if (label.classList.contains("is-on") && !calm()) {
      label.classList.remove("is-on");
      setTimeout(swap, LABEL_MS);
    } else {
      swap();
    }
  }

  function showCard(i, stop = -1) {
    if (sel && (stop >= 0 || sel.stopAt.has(i))) return showStopCard(stop >= 0 ? stop : sel.stopAt.get(i), i);
    stopFloat.hidden = true; // an ordinary note: no stop in the panel, no cover floating on the map
    panel.hideStop();
    const mine = ++cardSeq;
    const nd = meta[i];
    const links = new Set(adj[i]).size;
    said.textContent = `${nd.title}, picked. ${links} linked ${links === 1 ? "note" : "notes"}.`;
    const cover = h("div", { class: "sty-cover-page nexus-card-cover", "aria-hidden": "true" });
    const near = [...new Set(adj[i])].slice(0, 6);
    const reasonOf = (j) => {
      const k = seeds.findIndex((e) => (e.a === i && e.b === j) || (e.a === j && e.b === i));
      return k >= 0 ? edgeMeta[k].reason.trim() : "";
    };
    setChildren(card,
      h("button", { class: "sty-icon-btn nexus-card-close", type: "button", "aria-label": "Close the preview", onclick: closeCard }, icon("close", 18)),
      h("h2", { class: "nexus-card-title" }, nd.title),
      nd.folder && nd.folder !== "." ? h("p", { class: "nexus-card-muted" }, nd.folder) : null,
      cover,
      near.length ? h("div", { class: "nexus-card-near" },
        h("h3", {}, "Related here"),
        h("ul", {}, near.map((j) => {
          const why = reasonOf(j);
          return h("li", {},
            h("button", { class: "nexus-card-link", type: "button", onclick: () => focusNode(j) }, meta[j].title),
            why ? h("span", { class: "nexus-card-muted" }, why.length > TOPIC_CUT ? why.slice(0, TOPIC_CUT) + "…" : why) : null);
        }))) : null,
      createNoteCards(nd.id).element,
      sel && !sel.path.conflict
        ? h("button", { class: "sty-btn sty-btn--secondary nexus-card-go", type: "button", onclick: () => addToPath(nd) }, "Add to this path")
        : h("button", { class: "sty-btn sty-btn--secondary nexus-card-go", type: "button", onclick: () => startPathDialog(nd) }, "Start a path from here"),
      h("a", { class: "sty-btn sty-btn--primary nexus-card-go", href: href.note(nd.id) }, "Go to this note"));
    reveal(mine);
    fillCover(cover, nd, mine);
  }

  // The card slides in, unless it is on screen already.
  function reveal(mine) {
    const shown = !card.hidden;
    card.hidden = false;
    if (shown) card.classList.add("is-on");
    else requestAnimationFrame(() => { if (cardSeq === mine) card.classList.add("is-on"); });
    place();
  }

  function fillCover(cover, nd, mine) {
    coverOf(nd).then((cv) => {
      if (cardSeq !== mine) return;
      if (cv.picture != null) {
        setChildren(cover, h("img", { src: `/api/notes/${encodeURIComponent(nd.id)}/pages/${cv.picture}`, alt: "" })); // on paper, like every cover
      } else {
        cover.textContent = cv.text || (nd.kind === "notebook" ? "" : "No text yet.");
      }
    }).catch(() => {});
  }

  async function addToPath(nd) {
    if (await panel.addNote({ id: nd.id, title: nd.title })) showCard(focus); // it is a stop now
  }

  // Stop k of the selected path, on its note i (or -1 when it has no spot on the map): the paths panel shows the stop
  // on its own, and the note's cover floats beside it on the map.
  function showStopCard(k, i) {
    const mine = ++cardSeq;
    const entry = sel.path.entries[k];
    const nd = i >= 0 ? meta[i] : { id: entry.id, title: entry.title, folder: "", kind: "note" };
    const onDevice = entry.state === "here";
    card.classList.remove("is-on");
    card.hidden = true;
    panel.showStop(k, { folder: nd.folder || "", onDevice, cards: onDevice ? createNoteCards(entry.id).element : null });
    if (!onDevice || i < 0) {
      stopFloat.hidden = true;
      return;
    }
    const cover = h("div", { class: "sty-cover-page nexus-stop-cover", "aria-hidden": "true" });
    setChildren(stopFloat, cover);
    stopFloat.hidden = false;
    placeStopFloat(i);
    fillCover(cover, nd, mine);
  }

  // The stop's cover, just beside its note, kept there while the camera moves.
  function placeStopFloat(i) {
    const p = screen(state.nodes[i].x, state.nodes[i].y);
    stopFloat.style.transform = `translate(${Math.round(p.x + 18)}px, ${Math.round(Math.max(p.y - 130, 8))}px)`;
  }

  // The card's X: the map comes back round the note, or round the path.
  function closeCard() {
    stopFloat.hidden = true;
    if (focus >= 0) {
      unfocus();
      return;
    }
    panel.hideStop();
    cardSeq++;
    card.classList.remove("is-on");
    setTimeout(() => { if (focus < 0) card.hidden = true; }, calm() ? 0 : LABEL_MS);
  }

  // A note's cover as the Tabularium shows it: a notebook's cover page (or its first page when it has none), drawn by
  // the atrium; a typed note's first lines.
  async function coverOf(nd) {
    if (covers.has(nd.id)) return covers.get(nd.id);
    const note = await api.get("/api/notes/" + encodeURIComponent(nd.id) + "?cover=1");
    const files = Array.isArray(note?.files) ? note.files : [];
    let cv;
    if (note?.notebook) {
      const own = files.find((f) => f.name === "cover.stylog");
      const first = files.filter((f) => /^page-.*\.stylog$/.test(f.name)).sort((a, b) => (a.name < b.name ? -1 : 1))[0];
      cv = { picture: (own || first)?.index ?? null };
    } else {
      cv = { picture: null, text: coverText(note?.text || "") };
    }
    covers.set(nd.id, cv);
    return cv;
  }

  // The AI's names for the topics; while some have none yet, asked again a few times, slowly.
  async function askNames() {
    const mine = seq;
    const asked = members.map((m) => (m.length >= 2 ? m.map((i) => meta[i].id) : []));
    if (!asked.some((ids) => ids.length)) return;
    let res;
    try {
      res = await api.post("/api/nexus/topics", { topics: asked });
    } catch {
      return; // no AI queue here: the word names stay
    }
    if (mine !== seq) return;
    names = Array.isArray(res?.names) ? res.names.map((n) => (typeof n === "string" ? n : "")) : [];
    icons = Array.isArray(res?.icons) ? res.icons.map((d) => (typeof d === "string" ? d : "")) : [];
    drawLegend();
    drawList();
    if (focus >= 0) {
      labelTopic = -2; // the name may have changed: show it again
      showLabel(topics[focus]);
    }
    if (asked.some((ids, t) => ids.length && !names[t]) && ++nameTries < 6) {
      setTimeout(() => { if (mine === seq && document.contains(canvas)) askNames(); }, 20000);
    }
  }

  const nodeColour = (c, i) => {
    const t = topics[i];
    return t >= 0 ? c.topic[t] : c.ink;
  };

  // Typed notes are round; notebooks are rounded squares.
  function shape(g, x, y, r, square) {
    g.beginPath();
    addShape(g, x, y, r, square);
  }

  // A dot (a circle, or a rounded square for a notebook) added to the current path.
  function addShape(g, x, y, r, square) {
    if (!square) {
      g.moveTo(x + r, y);
      g.arc(x, y, r, 0, 7);
      return;
    }
    const s = r * 1.2;
    const k = s * 0.4;
    g.moveTo(x - s + k, y - s);
    g.arcTo(x + s, y - s, x + s, y + s, k);
    g.arcTo(x + s, y + s, x - s, y + s, k);
    g.arcTo(x - s, y + s, x - s, y - s, k);
    g.arcTo(x - s, y - s, x + s, y - s, k);
    g.closePath();
  }

  // ---- the loop: settle, cooling down, then draw only when something changes ----

  function onScreen() {
    return intersecting && !document.hidden && document.contains(canvas);
  }

  function stopLoop() {
    if (raf) cancelAnimationFrame(raf);
    raf = 0;
  }

  function start() {
    if (!state || !onScreen()) return;
    stopLoop();
    if (arranging_) return; // it shows itself when done
    if (settled) {
      if (fitDue) fit();
      fitDue = false;
      return draw();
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
    // The layout cools: it moves freely at first, then ever less, and glides to a stop (an ease out) instead of
    // freezing mid-move. A big map gets longer, up to about five seconds.
    const elapsed = (t - settleStart) / 1000;
    const p = Math.min(elapsed / (2.4 + Math.min(2.6, meta.length / 600)), 1);
    state.heat = (1 - p) ** 2;
    stepLayout(state, dt);
    if (focus >= 0 && !touched) { // the picked note stays in front while the map settles around it
      if (cam) cam.to = viewOn(focus);
      else fit();
    }
    draw();
    let fast = 0;
    for (const nd of state.nodes) {
      const v = nd.vx * nd.vx + nd.vy * nd.vy;
      if (v > fast) fast = v;
    }
    if (!drag && ((elapsed > 0.8 && fast < 40) || p >= 1)) {
      settled = true;
      state.heat = 1;
      saveLayout();
      if (touched) return; // the view is the user's now: leave it where they put it
      if (focus >= 0) moveTo(viewOn(focus)); // the note moved while settling: follow it
      else moveTo(fitView(boundsOf(), stage.clientWidth, stage.clientHeight, 24)); // ease to fill about 85% of the canvas
      return;
    }
    raf = requestAnimationFrame(frame);
  }

  // A fresh layout settles: all at once with reduced motion, out of sight for a big map, else on screen.
  function settleFresh(useSaved = false) {
    stopLoop();
    touched = false;
    settled = false;
    hidden = null;
    fading = null;
    const fresh = useSaved ? placeSaved() : null;
    if (fresh && !fresh.size) { // nothing new: the saved map as it was
      for (const nd of state.nodes) nd.fixed = false;
      settled = true;
      if (meta.some((m, i) => topics[i] >= 0 && m.tone == null)) saveLayout(); // saved before colours were: keep them now
      if (onScreen()) {
        fit();
        draw();
      } else {
        fitDue = true;
      }
    } else if (fresh) {
      arrange(fresh);
    } else if (calm()) {
      settleAll();
      fit();
      draw();
    } else if (meta.length >= ARRANGE_FROM) {
      arrange();
    } else {
      start();
    }
  }

  // The whole layout in one go, for prefers-reduced-motion.
  function settleAll() {
    for (let i = 0; i < 240; i++) stepLayout(state, 1 / 60);
    settled = true;
    saveLayout();
  }

  // The first-run tour (tour.js): its made-up map builds itself topic by topic, or shows the sample path.
  function applyTour() {
    const t = tourNexus();
    starReveal = t?.reveal && !calm() && state ? planReveal() : null;
    if (t?.path) pathSelected({ id: "tour", title: "Sample path", entries: t.path.map((id) => ({ id, state: "" })) });
    else if (sel?.path?.id === "tour") pathSelected(null);
    requestDraw();
  }
  // After the tour the sample map goes at once, not when the real one has come.
  document.addEventListener("styli:tour", (e) => { if (e.detail?.reload) { stage.hidden = true; load(); } else applyTour(); });

  // The order of the reveal: each topic's turn as they lie round the chart from the top, clockwise (a sweep across the
  // sky), and when each note comes out after it: the best-linked first, as a constellation's brightest stars.
  function planReveal() {
    const centre = members.map((m) => (m && m.length ? [m.reduce((s, i) => s + state.nodes[i].x, 0) / m.length, m.reduce((s, i) => s + state.nodes[i].y, 0) / m.length] : [0, 0]));
    const angle = centre.map(([x, y]) => { const a = Math.atan2(x, -y); return a < 0 ? a + 2 * Math.PI : a; });
    const turn = new Array(angle.length);
    angle.map((_, t) => t).sort((p, q) => angle[p] - angle[q]).forEach((t, k) => { turn[t] = 0.6 + k * REVEAL_GAP; });
    const most = members.map((m) => (m || []).reduce((top, i) => Math.max(top, adj[i].length), 1));
    const born = state.nodes.map((_, i) => {
      const t = topics[i];
      return (t >= 0 ? turn[t] + 0.5 * (1 - adj[i].length / most[t]) : 0.6 + members.length * REVEAL_GAP) + (0.15 * ((i * 7919) % 101)) / 101;
    });
    return { from: performance.now(), turn, born, centre, end: 0.6 + members.length * REVEAL_GAP + REVEAL_END };
  }

  // ---- loading ----

  async function load() {
    const mine = ++seq;
    if ((!state || stage.hidden) && list.hidden) {
      tools.hidden = false;
      tools.inert = true; // the real search and buttons, in their places, for when there is a map
      stage.hidden = false;
      canvas.classList.toggle("is-skeleton", !state);
      draw();
    }
    status.textContent = "Loading…";
    setChildren(msg);
    try {
      const res = await api.get("/api/nexus");
      if (mine !== seq) return;
      const nodes = Array.isArray(res?.nodes) ? res.nodes : [];
      const edges = Array.isArray(res?.edges) ? res.edges : [];
      const index = new Map();
      const newMeta = [];
      for (const nd of nodes) {
        if (!nd || nd.id == null || index.has(nd.id)) continue;
        index.set(nd.id, newMeta.length);
        const at = Number.isFinite(nd.x) && Number.isFinite(nd.y) ? [nd.x, nd.y] : null; // where it settled last time
        const tone = Number.isFinite(nd.tone) ? nd.tone : null; // and its topic's colour then
        newMeta.push({ id: String(nd.id), title: nd.title || "Untitled", folder: nd.folder || "", kind: nd.kind === "notebook" ? "notebook" : "note", at, tone });
      }
      const newAdj = newMeta.map(() => []);
      const newSeeds = [];
      const newEdgeMeta = [];
      for (const e of edges) {
        const a = index.get(e?.a);
        const b = index.get(e?.b);
        if (a == null || b == null || a === b) continue;
        const score = Math.min(Math.max(Number(e.score) || 0, 0), 1);
        newSeeds.push({ a, b, score });
        newEdgeMeta.push({ reason: String(e.reason || "") });
        newAdj[a].push(b);
        newAdj[b].push(a);
      }
      // The map on screen is still drawn while the topics are worked out, so nothing it is drawn from changes yet.
      const found_ = await topicsOff(newMeta, newSeeds);
      if (mine !== seq) return;
      tools.inert = false;
      canvas.classList.remove("is-skeleton");
      meta = newMeta;
      adj = newAdj;
      seeds = newSeeds;
      edgeMeta = newEdgeMeta;
      nodeOf = index;
      topics = found_;
      members = [];
      topics.forEach((t, i) => { if (t >= 0) (members[t] || (members[t] = [])).push(i); });
      tones = keepTones(topics, meta.map((m) => m.tone), orderTopics(topics, seeds));
      names = [];
      icons = [];
      openGroups.clear();
      nameTries = 0;
      colors = null; // new topics: work their colours out again
      state = initLayout(meta.length, seeds, 1, topics);
      lean = [];
      hoverNode = -1;
      hoverEdge = -1;
      selected = -1;
      focus = -1;
      labelTopic = -1;
      cam = null;
      label.classList.remove("is-on");
      card.hidden = true;
      card.classList.remove("is-on");
      covers.clear();
      hideTip();
      askNames();
      const empty = !meta.length;
      const away = res?.away === true;
      found = null;
      find.value = "";
      cluster.value = "";
      element.classList.toggle("is-empty", empty && !away); // the drawn page has the whole screen
      tools.hidden = empty;
      stage.hidden = (empty && !away) || !list.hidden; // an empty map while the atrium is away still shows the chart
      canvas.setAttribute("aria-label", empty ? "No notes yet" : ariaLabel());
      status.textContent = empty ? "" : `${meta.length} ${meta.length === 1 ? "note" : "notes"}, ${edgeMeta.length} ${edgeMeta.length === 1 ? "link" : "links"}`;
      const when = (v) => (typeof v === "string" && v ? v : "");
      const saved = when(res?.saved) ? h("p", { class: "nexus-note nexus-saved", title: fullDate(res.saved), hidden: !list.hidden }, savedNote(res.saved))
        : away ? h("p", { class: "nexus-note nexus-saved", title: when(res.synced) ? fullDate(res.synced) : "", hidden: !list.hidden }, awayNote(when(res.synced))) : null;
      if (saved) setTimeout(() => saved.remove(), 8000); // it goes 8 seconds after the Nexus opens
      setChildren(msg, saved, empty ? (away ? null : emptyPage("nexus")) : edgeMeta.length ? null : h("p", { class: "nexus-note", title: NO_EDGES }, NO_EDGES));
      drawList();
      drawLegend();
      settleFresh(true);
      fit();
      applyTour();
      if (pendingPath) {
        const id = pendingPath;
        pendingPath = null;
        panel.open(id, { fit: true });
      } else if (panel.path()) {
        pathSelected(panel.path(), { fit: false }); // the map is new: find the stops on it again
      }
    } catch (err) {
      if (mine !== seq) return;
      canvas.classList.remove("is-skeleton");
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
      topicLabel(k))));
  }

  // The list: one folding group per topic, biggest first, each with its icon, name and count, then the notes with no
  // link. A note's row shows it on the map, with its card, as picking it there does.
  function drawList() {
    drawClusters();
    const keep = (ids) => (found ? ids.filter((i) => found.has(i)) : ids);
    const row = (i) => h("li", {},
      h("button", { class: "nexus-row", type: "button", onclick: () => showOnMap(i) }, meta[i].title,
        meta[i].folder ? h("span", { class: "nexus-row-folder" }, meta[i].folder) : null));
    const group = (key, label, glyph, ids) => h("details", {
      class: "nexus-group", open: openGroups.has(key) || !!find.value.trim(),
      ontoggle: (e) => { if (e.target.open) openGroups.add(key); else openGroups.delete(key); },
    }, h("summary", {}, glyph, h("span", { class: "nexus-group-name" }, label), h("span", { class: "nexus-group-count" }, String(ids.length))),
    h("ul", {}, ids.map(row)));
    const groups = members.map((m, t) => [t, keep(m || [])]).filter(([, m]) => m.length).sort((a, b) => b[1].length - a[1].length || a[0] - b[0]);
    const loose = keep(meta.map((_, i) => i).filter((i) => topics[i] < 0));
    setChildren(list,
      !groups.length && !loose.length ? h("p", { class: "list-empty" }, "No notes match.") : null,
      groups.map(([t, m]) => group(t, topicLabel(t), icons[t] ? pathIcon(icons[t]) : icon("nexus"), m)),
      loose.length ? group(-1, "Not linked yet", icon("more"), loose) : null);
  }

  // The clusters to choose from, biggest first, by the names the list has.
  function drawClusters() {
    const was = cluster.value;
    const sorted = members.map((m, t) => [t, m?.length || 0]).filter(([, n]) => n > 1).sort((a, b) => b[1] - a[1]);
    cluster.hidden = !sorted.length;
    setChildren(cluster, h("option", { value: "" }, `All clusters (${sorted.length})`), sorted.map(([t, n]) => h("option", { value: String(t), selected: String(t) === was }, `${topicLabel(t)} (${n})`)));
  }

  // Puts what the search and the chosen cluster leave in front and steps the rest back; a cluster is also brought nearer.
  function pickOut({ move = false } = {}) {
    const q = find.value.trim().toLowerCase();
    const t = cluster.value === "" ? -1 : Number(cluster.value);
    found = !q && t < 0 ? null : new Set(meta.map((_, i) => i).filter((i) => (t < 0 || topics[i] === t) && (!q || `${meta[i].title}\n${meta[i].folder}`.toLowerCase().includes(q))));
    if (move && !stage.hidden) {
      if (focus >= 0) closeCard();
      const over = found?.size ? fitView(pathBounds(found), stage.clientWidth, stage.clientHeight, 48) : fitView(boundsOf(), stage.clientWidth, stage.clientHeight, 24);
      moveTo(over);
    }
    draw();
    drawList();
  }

  function showOnMap(i) {
    if (!list.hidden) listBtn.click();
    requestAnimationFrame(() => focusNode(i)); // after the map is shown, so it fits the note into the stage's real size
  }

  // ---- where things are on screen ----

  // The plate's outer ring, round the map's centre: just outside the farthest note, so a small map gets a small plate.
  function plateR() {
    let far = 40; // one or two notes still get a plate of a sensible size
    if (state) for (const nd of state.nodes) far = Math.max(far, Math.hypot(nd.x, nd.y));
    return far * 1.08;
  }

  // The notes and the plate's outer ring: a fit shows the whole ring, with room left for its rim.
  function boundsOf() {
    const r = plateR();
    let x0 = -r;
    let y0 = -r;
    let x1 = r;
    let y1 = r;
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

  // The whole map in view, or, with a note picked, that note in front: picking a note always wins.
  function fit() {
    const v = focus >= 0 ? viewOn(focus)
      : sel && sel.on.size ? fitView(pathBounds(), stage.clientWidth, stage.clientHeight, 48)
        : fitView(boundsOf(), stage.clientWidth, stage.clientHeight, 24);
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
    cam = null; // a hand on the map stops the camera
    const i = nodeAt(toWorld(e));
    if (i >= 0) drag = { i, moved: 0, x: e.clientX, y: e.clientY, from: { x: state.nodes[i].x, y: state.nodes[i].y } };
    else panDrag = { x: e.clientX, y: e.clientY, px: panX, py: panY };
    hideTip();
    e.preventDefault();
  });

  canvas.addEventListener("pointermove", (e) => {
    if (!state) return;
    if (e.pointerType === "mouse") {
      const r = canvas.getBoundingClientRect();
      mouse = { x: e.clientX - r.left, y: e.clientY - r.top };
      stirLean();
    }
    const p = toWorld(e);
    if (drag) {
      drag.moved += Math.abs(e.clientX - drag.x) + Math.abs(e.clientY - drag.y);
      drag.x = e.clientX;
      drag.y = e.clientY;
      if (drag.moved < 6) return; // a click jitters a pixel or two: the map stays still until it is really a drag
      touched = true;
      // On a leash: it follows the mouse near where it was picked up, then ever more stiffly, never past DRAG_REACH.
      const nd = state.nodes[drag.i];
      const ox = p.x - drag.from.x;
      const oy = p.y - drag.from.y;
      const len = Math.hypot(ox, oy);
      const k = len ? (DRAG_REACH * Math.tanh(len / DRAG_REACH)) / len : 0;
      nd.x = drag.from.x + ox * k;
      nd.y = drag.from.y + oy * k;
      nd.vx = 0;
      nd.vy = 0;
      nd.fixed = true;
      dropHover();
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
      touched = true;
      panX = panDrag.px + (e.clientX - panDrag.x);
      panY = panDrag.py + (e.clientY - panDrag.y);
      requestDraw();
      return;
    }
    const i = nodeAt(p);
    canvas.style.cursor = i >= 0 ? "pointer" : "grab";
    setHover(i, i < 0 ? edgeAt(p) : -1, e);
  });

  canvas.addEventListener("pointerup", (e) => {
    if (drag) {
      const tap = drag.moved < 6;
      const i = drag.i;
      drag = null;
      if (tap) {
        state.nodes[i].fixed = false; // a tap is a click, not a pin
        if (adding) panel.addNote({ id: meta[i].id, title: meta[i].title }); // tap-to-add: in the order tapped
        else focusNode(i); // the card has "Go to this note"
      } // a real drop leaves it pinned where it landed, until Reset view
    }
    if (panDrag && Math.abs(e.clientX - panDrag.x) + Math.abs(e.clientY - panDrag.y) < 6) unfocus(); // a tap on the sky
    panDrag = null;
    canvas.style.cursor = "grab";
  });

  canvas.addEventListener("pointercancel", () => {
    drag = null;
    panDrag = null;
  });

  canvas.addEventListener("pointerleave", () => {
    mouse = null; // the leaning notes ease back
    if (drag || panDrag) return;
    setHover(-1, -1, null);
  });

  canvas.addEventListener("wheel", (e) => {
    e.preventDefault();
    if (!state) return;
    cam = null;
    const r = canvas.getBoundingClientRect();
    const sx = e.clientX - r.left - r.width / 2;
    const sy = e.clientY - r.top - r.height / 2;
    const wx = (sx - panX) / zoom;
    const wy = (sy - panY) / zoom;
    touched = true;
    zoom = Math.max(0.15, Math.min(4, zoom * Math.exp(-e.deltaY * 0.0015)));
    panX = sx - wx * zoom;
    panY = sy - wy * zoom;
    requestDraw();
  }, { passive: false });

  // ---- keyboard: arrows walk the graph, Enter opens, Escape clears ----

  canvas.addEventListener("keydown", (e) => {
    if (!state || !state.nodes.length) return;
    const dir = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }[e.key];
    if (dir) {
      e.preventDefault();
      selectDir(dir[0], dir[1]);
    } else if ((e.key === "Enter" || e.key === " ") && selected >= 0 && adding) {
      e.preventDefault();
      panel.addNote({ id: meta[selected].id, title: meta[selected].title });
    } else if ((e.key === "Enter" || e.key === " ") && selected >= 0) {
      e.preventDefault();
      location.hash = href.note(meta[selected].id);
    } else if (e.key === "Escape" && adding) {
      panel.setAdding(false);
    } else if (e.key === "Escape" && focus >= 0) {
      unfocus();
    } else if (e.key === "Escape" && selected >= 0) {
      selected = -1;
      draw();
    } else if (e.key === "Escape" && sel) {
      panel.clear();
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
    if (best >= 0) focusNode(best);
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

  // Esc in the panel (outside a box being typed in) stops tap-to-add, or clears the path.
  panel.element.addEventListener("keydown", (e) => {
    if (e.key !== "Escape" || e.target.closest("input, textarea")) return;
    if (panel.adding()) panel.setAdding(false);
    else if (sel) panel.clear();
  });

  pathsBtn.addEventListener("click", () => {
    if (panel.element.hidden) openPaths();
    else closePaths();
  });

  listBtn.addEventListener("click", () => {
    const showList = list.hidden;
    if (showList && !panel.element.hidden) closePaths(); // the paths are drawn on the map
    list.hidden = !showList;
    stage.hidden = showList || !meta.length;
    body.hidden = showList; // the list takes the map's place, not the room under it
    msg.querySelector(".nexus-saved")?.toggleAttribute("hidden", showList); // only with the map
    listBtn.setAttribute("aria-pressed", String(showList));
  });

  find.addEventListener("input", () => pickOut());
  find.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && find.value) { find.value = ""; pickOut(); }
    if (e.key === "Enter" && found?.size) { e.preventDefault(); showOnMap([...found].sort((a, b) => adj[b].length - adj[a].length)[0]); } // the best linked match
  });
  cluster.addEventListener("change", () => pickOut({ move: true }));

  resetBtn.addEventListener("click", () => {
    if (!state) return;
    find.value = "";
    cluster.value = "";
    found = null;
    drawList();
    state = initLayout(meta.length, seeds, 1, topics);
    lean = [];
    hoverNode = -1;
    hoverEdge = -1;
    selected = -1;
    focus = -1;
    labelTopic = -1;
    cam = null;
    label.classList.remove("is-on");
    card.hidden = true;
    hideTip();
    fit();
    settleFresh();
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
    if (!state) return draw();
    requestAnimationFrame(() => {
      if (focus >= 0) {
        const v = viewOn(focus);
        zoom = v.scale;
        panX = v.x;
        panY = v.y;
      } else {
        fit();
      }
      draw();
    });
  }).observe(stage);

  load();
  return { element, show };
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

// a and b ([r, g, b, ...]) mixed: t of b into a.
function mix(a, b, t) {
  return [0, 1, 2].map((k) => a[k] + (b[k] - a[k]) * t);
}
