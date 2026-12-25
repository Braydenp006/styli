// The first-run tour (docs/TOUR.md), as the apps' TourOverlay. Each step shows the real screen, filled with the atrium's
// sample (GET /api/tour/sample: a small library, its trash, two recordings and a large made-up Nexus map): while a step
// shows it, api.js answers the screens' reads from it, so they draw the sample and never the vault, and nothing is
// written. The tour's layer covers the screen, so it takes no clicks; it dims all but the part a step explains, rings it
// in honey and draws a hand-drawn trail to it from the caption.

import { calm } from "./a11y.js";
import { api, answerFromTour } from "./api.js";
import { h } from "./dom.js";

const DONE = "styli.tour.done";

const SVG = "http://www.w3.org/2000/svg";

const MESH_TEXT = "Styli works on its own. Link your phone, tablet and computer through an atrium at home to keep every note in step, hand heavy AI jobs to the strongest machine, and keep backups, with no cloud in between.";

// A point's target is a CSS selector; a point whose target isn't on the page is left out. A point with a third part asks
// the person to open that section from the rail themselves (the tour goes on when they do), so they learn the way round.
const open = (tab, text) => [`.sty-tab[data-tab='${tab}']`, text, tab];
const AI_TEXT = "An AI you run yourself, on your atrium or on your phone or tablet, reads your handwriting into Markdown, turns sketches into diagrams, links related notes and writes up your recordings. Your notes never go to anyone else's server.";
// The steps drawn as a chart on a plain page, with no spotlight.
const CHART_STEPS = new Set(["mesh", "ai"]);

const STEPS = [
  { id: "welcome", route: "#/", sample: false, title: "Welcome to Styli", points: [
    [null, "A short tour of your notes, the Nexus, Audire and Trash. It uses sample notes, so nothing of yours changes."],
  ] },
  { id: "tabularium", route: "#/", sample: true, title: "Your Tabularium", points: [
    ["main .fv-tools .sty-search", "Every notebook, Markdown note and PDF lives here. Search them by name."],
    [".ftree", "Folders keep related notes together, with folders inside them as deep as you like."],
    [".fv-list, .fv-grid", "Your notes, newest first. Open one to read or write in it."],
    ["main .sty-btn--primary", "Make a new note here."],
    [".fv-quick", "Tap Quick note to jot something down fast, or hold it to open today's daily note."],
    open("nexus", "Now open Nexus to see how your notes link together."),
  ] },
  { id: "nexus", route: "#/nexus", sample: true, light: true, title: "Your Nexus", points: [
    [null, "As you write, Styli links related notes and gathers them into topics, until your notes form a map of what you know. This one is made up; yours grows with your notes."],
  ] },
  { id: "nexus-views", route: "#/nexus", sample: true, title: "Clusters and the list", points: [
    [".nexus-tools .sty-search", "Search for a note or a folder to find it on the map."],
    [".nexus-cluster", "Pick one cluster to see that topic on its own, or all of them."],
    [".nexus-list-btn", "List shows the same notes as a list, grouped by topic."],
  ] },
  { id: "paths", route: "#/nexus", sample: true, title: "Paths", points: [
    [".nexus-paths-btn", "A path is a route through your notes: a course, a project, a reading list. On the map it runs stop by stop, each one numbered."],
    open("audire", "Next, open Audire for your recordings."),
  ] },
  { id: "audire", route: "#/audire", sample: true, title: "Audire", points: [
    [".audire-record", "Record a meeting or a voice note. Styli writes the transcript and fills out a note from it."],
    [".audire-list", "Each recording keeps its audio and its transcript, with who said what."],
    open("trash", "Open Trash to see where deleted notes go."),
  ] },
  { id: "trash", route: "#/trash", sample: true, title: "Trash", points: [
    [".trash-list", "Deleted notes wait here first, so nothing is lost by accident. Restore them, or delete them for good from this device or everywhere."],
    open("settings", "Last, open Settings: your other devices."),
  ] },
  { id: "mesh", route: "#/settings", sample: false, title: "Beyond one device", points: [[null, MESH_TEXT]] },
  { id: "ai", route: "#/settings", sample: false, title: "What your AI does", points: [[null, AI_TEXT]] },
  { id: "pair", route: "#/settings", sample: false, title: "Link your first device", points: [
    [null, "Pick one device as your atrium, an always-on computer or tablet at home, then pair the others with four magic words over your Wi-Fi or VPN. Replay this tour any time from Settings, About."],
  ] },
];

let active = false;
let step = 0;
let sub = 0;
let sample = null; // the atrium's sample, as the screens' reads are answered from it
let shim = false; // the screens are reading the sample
let layer = null;
let ticker = 0;
let drawnFor = ""; // the point the trail was last drawn in for
let lastHole = null; // kept while the next part is not on screen yet, so the spotlight never blinks off

/** What the Nexus shows for the tour now: its map building itself, or the sample path (by note ids); null for nothing. */
export function tourNexus() {
  if (!active || !shim || !sample) return null;
  const id = STEPS[step].id;
  if (id === "nexus") return { reveal: true };
  if (id === "paths") return { path: sample.path.map((i) => sample.nexus.nodes[i].id) };
  return null;
}

/** The first start, on an empty notes folder: offer the tour once. */
export async function maybeOfferTour() {
  if (active || localStorage.getItem(DONE) === "1") return;
  try {
    const res = await api.get("/api/notes?limit=1");
    if (Array.isArray(res?.notes) && res.notes.length === 0) startTour({ fromIntro: true });
  } catch { /* offline or signed out: not now */ }
}

/** Starts the tour: at the welcome, or (Settings, About, Replay tour) at its first step. */
export async function startTour({ fromIntro = false } = {}) {
  if (active) return;
  try {
    sample = await api.get("/api/tour/sample");
  } catch {
    return; // shortcut: an atrium too old to have the sample shows no tour; it is the same build as this page, so only a stale tab
  }
  active = true;
  layer = h("div", { class: "tour-layer", role: "dialog", "aria-modal": "true", "aria-labelledby": "tour-title" });
  layer.addEventListener("click", (e) => { // a click on the section a point asks for opens it, and the tour goes on
    const [sel, , tab] = points()[sub];
    const r = tab && find(sel)?.getBoundingClientRect();
    if (r && e.clientX >= r.left && e.clientX <= r.right && e.clientY >= r.top && e.clientY <= r.bottom) go(step + 1);
  });
  document.body.append(layer);
  document.addEventListener("keydown", onKey, true);
  ticker = setInterval(place, 250); // the screens load and lay out under the tour: follow them
  window.addEventListener("resize", place);
  go(fromIntro ? 0 : 1);
}

function end(next = "#/") {
  active = false;
  localStorage.setItem(DONE, "1");
  clearInterval(ticker);
  window.removeEventListener("resize", place);
  document.removeEventListener("keydown", onKey, true);
  layer?.remove();
  layer = null;
  setShim(false);
  location.hash = next;
  if (next === "#/") import("./startcard.js").then((m) => m.startCard()); // not over the pairing just asked for
}

function setShim(on) {
  if (on === shim) {
    document.dispatchEvent(new CustomEvent("styli:tour", { detail: { reload: false } }));
    return;
  }
  shim = on;
  answerFromTour(on ? answer : null);
  document.dispatchEvent(new CustomEvent("styli:tour", { detail: { reload: true } }));
}

function go(i, atEnd = false) {
  step = i;
  sub = 0;
  lastHole = null;
  const st = STEPS[i];
  setShim(st.sample);
  if (location.hash !== st.route) location.hash = st.route;
  window.scrollTo(0, 0);
  document.querySelectorAll(".page, .folderview, .audire-page, .trash-view").forEach((el) => { el.scrollTop = 0; });
  // The card changes once the new screen has drawn the parts it points at (or after a moment, for a part that is not
  // there), so it doesn't flash a stand-in first.
  const until = performance.now() + 700;
  const wanted = st.points.filter(([sel, , tab]) => sel && !tab);
  const ready = () => {
    if (!layer || step !== i) return;
    if (performance.now() < until && wanted.length && !wanted.some(([sel]) => find(sel))) { requestAnimationFrame(ready); return; }
    if (atEnd) {
      const pts = points();
      let lastNonTap = pts.length - 1;
      while (lastNonTap > 0 && pts[lastNonTap][2]) lastNonTap--;
      sub = lastNonTap;
    }
    render();
  };
  ready();
}

// The first element a selector names that is on screen now (a page may keep hidden copies).
function find(sel) {
  return [...document.querySelectorAll(sel)].find((e) => e.getClientRects().length && e.getBoundingClientRect().width > 0) || null;
}

function points() {
  const st = STEPS[step];
  const shown = st.points.filter(([sel]) => !sel || find(sel));
  return shown.length ? shown : [[null, st.points[0][1]]];
}

function next() {
  if (sub < points().length - 1) { sub++; render(); return; }
  if (step === STEPS.length - 1) { end("#/settings/pair"); return; }
  go(step + 1);
}

function back() {
  if (sub > 0) { sub--; render(); return; }
  if (step > 0) go(step - 1, true);
}

function onKey(e) {
  if (!active) return;
  if (e.key === "Escape") { e.preventDefault(); end(); return; }
  if (!layer.contains(e.target)) { e.stopPropagation(); if (e.key !== "Tab") e.preventDefault(); } // the screens under the tour take no keys
}

// ---- drawing ----

function render() {
  if (!layer) return;
  const st = STEPS[step];
  const pts = points();
  sub = Math.min(sub, pts.length - 1);
  const [, text] = pts[sub];
  const last = step === STEPS.length - 1;
  const count = STEPS.length - 1; // the welcome is not counted
  const skip = h("button", { class: "sty-btn sty-btn--ghost tour-skip", type: "button", onclick: () => end() }, step === 0 ? "Not now" : last ? "Do it later" : "Skip");
  const prev = step > 0 ? h("button", { class: "sty-btn sty-btn--ghost", type: "button", onclick: back }, "Back") : null;
  const goBtn = pts[sub][2] ? null : h("button", { class: "sty-btn sty-btn--primary", type: "button", onclick: next }, step === 0 ? "Take the tour" : last ? "Pair a device" : "Next");
  const card = h("div", { class: "tour-card" },
    step > 0 ? h("div", { class: "tour-count" }, `${roman(step)} of ${roman(count)}`) : null,
    h("h2", { class: "tour-title", id: "tour-title" }, st.title),
    h("p", { class: "tour-body" }, text),
    h("div", { class: "tour-actions" },
      ...(step > 0 ? STEPS.slice(1).map((_, k) => h("span", { class: "tour-dot" + (k + 1 === step ? " is-on" : k + 1 < step ? " is-done" : "") })) : []),
      skip, prev, goBtn));
  const svg = document.createElementNS(SVG, "svg");
  svg.setAttribute("class", "tour-svg");
  svg.setAttribute("aria-hidden", "true");
  layer.classList.toggle("is-light", Boolean(st.light));
  layer.replaceChildren(...(st.id === "mesh" ? [meshPage()] : st.id === "ai" ? [aiPage()] : [svg]), card);
  (goBtn || prev || skip).focus({ preventScroll: true });
  place();
}

// Puts the spotlight, ring, trail and caption where the part this point explains is now.
function place() {
  if (!layer) return;
  const st = STEPS[step];
  const [sel, , isTab] = points()[sub];
  const card = layer.querySelector(".tour-card");
  const svg = layer.querySelector(".tour-svg");
  const W = window.innerWidth, H = window.innerHeight;
  const el = sel && find(sel);
  const targetEl = (isTab && el?.querySelector("svg")) || el;
  let r = targetEl?.getBoundingClientRect();
  if (r && (r.width === 0 || r.bottom < 0 || r.top > H)) r = null;
  const pad = isTab ? 8 : 6;
  const found = r && { x: r.left - pad, y: r.top - pad, w: r.width + pad * 2, h: Math.min(r.height + pad * 2, H * 0.6) };
  if (found) lastHole = found;
  const hole = found || (sel && !CHART_STEPS.has(st.id) ? lastHole : null);
  const top = hole && hole.y + hole.h / 2 > H * 0.55;
  card.classList.toggle("at-middle", step === 0 || (!hole && !CHART_STEPS.has(st.id) && st.id !== "nexus"));
  card.classList.toggle("at-top", Boolean(top));
  card.classList.toggle("at-bottom", !top && !(step === 0 || (!hole && !CHART_STEPS.has(st.id) && st.id !== "nexus")));
  if (!svg) return;
  const rr = (x, y, w, hh, rad = 14) => `M${x + rad} ${y}H${x + w - rad}Q${x + w} ${y} ${x + w} ${y + rad}V${y + hh - rad}Q${x + w} ${y + hh} ${x + w - rad} ${y + hh}H${x + rad}Q${x} ${y + hh} ${x} ${y + hh - rad}V${y + rad}Q${x} ${y} ${x + rad} ${y}Z`;
  const rCorner = isTab ? 10 : 14;
  const cutout = !hole ? "" : rr(hole.x, hole.y, hole.w, hole.h, rCorner);
  const parts = [`<path class="tour-dim" fill-rule="evenodd" d="M0 0H${W}V${H}H0Z${cutout}"/>`];
  if (hole) {
    const c = card.getBoundingClientRect();
    const from = { x: Math.min(Math.max(hole.x + hole.w / 2, c.left + 40), c.right - 40), y: top ? c.bottom + 6 : c.top - 6 };
    const to = { x: hole.x + hole.w / 2, y: top ? hole.y - 6 : hole.y + hole.h + 6 };
    const key = `${step}-${sub}`;
    const fresh = drawnFor !== key && !calm();
    drawnFor = key;
    parts.push(`<path class="tour-ring" d="${rr(hole.x, hole.y, hole.w, hole.h, rCorner)}"/>`);
    parts.push(`<path class="tour-trail${fresh ? " is-drawing" : ""}" pathLength="1" d="${handTrail(from, to)}"/>`);
    if (!fresh) { // keep a trail that is still drawing in as it is
      const old = svg.querySelector(".tour-trail");
      if (old?.classList.contains("is-drawing")) parts[2] = parts[2].replace('class="tour-trail"', 'class="tour-trail is-drawing" style="animation-delay:-1s"');
    }
  }
  svg.innerHTML = parts.join("");
}

// A trail that looks drawn by hand: a gentle curve with a slight, steady wobble, as the mesh chart.
function handTrail(from, to) {
  const dx = to.x - from.x, dy = to.y - from.y;
  const len = Math.max(Math.hypot(dx, dy), 1);
  const nx = -dy / len, ny = dx / len;
  const bow = Math.min(len * 0.18, 40) * (dx >= 0 ? 1 : -1);
  const c = { x: (from.x + to.x) / 2 + nx * bow, y: (from.y + to.y) / 2 + ny * bow };
  const steps = Math.max(Math.round(len / 6), 8);
  let d = "";
  for (let k = 0; k <= steps; k++) {
    const t = k / steps, u = 1 - t;
    const x = u * u * from.x + 2 * u * t * c.x + t * t * to.x;
    const y = u * u * from.y + 2 * u * t * c.y + t * t * to.y;
    const w = (Math.sin(k * 0.9) * 0.6 + Math.sin(k * 0.37) * 0.5) * Math.sin(Math.PI * t); // none at the ends
    d += `${k ? "L" : "M"}${(x + nx * w).toFixed(1)} ${(y + ny * w).toFixed(1)}`;
  }
  return d;
}

// Step VII's chart (docs/TOUR.md, mockup A): the phone, tablet and computer, each joined to the atrium at home, drawn in
// like a pen sketch. Fixed markup, so it is built from a string.
function meshPage() {
  const ink = (d, at, extra = "") => `<path class="d" pathLength="1" style="animation-delay:${at}s" d="${d}" ${extra}/>`;
  const page = h("div", { class: "tour-mesh-page" });
  page.innerHTML = `<svg class="tour-mesh" viewBox="0 0 342 452" role="img" aria-label="A sketch: your phone, tablet and computer, each joined by a line to your atrium at home in the middle">
<defs><filter id="tour-wob" filterUnits="userSpaceOnUse" x="-30" y="-30" width="402" height="512"><feTurbulence type="fractalNoise" baseFrequency="0.018" numOctaves="1" seed="7"/><feDisplacementMap in="SourceGraphic" scale="2.2"/></filter></defs>
<g filter="url(#tour-wob)" fill="none" stroke-linecap="round" stroke-linejoin="round">
<g stroke="var(--ink)" stroke-width="2">${ink("M134 190 L171 164 L208 190 Z", 0)}${ink("M138 196 L204 196", 0)}${ink("M146 200 L146 230 M160 200 L160 230 M182 200 L182 230 M196 200 L196 230", 0.3)}${ink("M132 234 L210 234 M128 240 L214 240", 0.5)}</g>
<g stroke="var(--honey)" stroke-width="2.2">${ink("M100 104 Q 126 132 140 180", 0.9)}${ink("M232 114 Q 212 142 200 180", 1.1)}${ink("M171 310 Q 166 282 171 250", 1.3)}</g>
<g stroke="var(--ink)" stroke-width="2">
<rect class="d" pathLength="1" style="animation-delay:1.5s" x="44" y="40" width="54" height="94" rx="10"/>${ink("M62 50 L80 50", 1.7)}<circle class="d" pathLength="1" style="animation-delay:1.7s" cx="71" cy="122" r="3"/>
<rect class="d" pathLength="1" style="animation-delay:1.7s" x="236" y="30" width="86" height="114" rx="10"/>${ink("M252 70 q8 -10 16 0 t16 0 t16 0 M252 90 q8 -8 16 0 t16 0", 2)}${ink("M298 164 L332 120", 2.1)}
<rect class="d" pathLength="1" style="animation-delay:1.9s" x="122" y="314" width="98" height="62" rx="6"/>${ink("M106 378 L236 378 L228 390 L114 390 Z", 2.1)}</g></g>
<g class="f">
<text x="104" y="216" text-anchor="end" font-size="24" fill="var(--honey-text)">your atrium</text><text x="104" y="238" text-anchor="end" font-size="19" fill="var(--ink-muted)">at home</text>
<text x="71" y="162" text-anchor="middle" font-size="24" fill="var(--ink)">phone</text><text x="71" y="182" text-anchor="middle" font-size="19" fill="var(--ink-muted)">voice, reading</text>
<text x="279" y="186" text-anchor="middle" font-size="24" fill="var(--ink)">tablet</text><text x="279" y="206" text-anchor="middle" font-size="19" fill="var(--ink-muted)">ink, handwriting</text>
<text x="171" y="418" text-anchor="middle" font-size="24" fill="var(--ink)">computer</text><text x="171" y="440" text-anchor="middle" font-size="19" fill="var(--ink-muted)">typing, heavy AI jobs</text>
</g></svg>`;
  return page;
}

// The AI step's chart: a carved tablet listing what the AI does, I to IV, each row coming in with a small honey sketch
// (as AiTablet in the apps).
function aiPage() {
  const d = (path, at) => `<path class="d" pathLength="1" style="animation-delay:${at}s" d="${path}"/>`;
  const rr = (x, y, w, hh, r, at) => `<rect class="d" pathLength="1" style="animation-delay:${at}s" x="${x}" y="${y}" width="${w}" height="${hh}" rx="${r}"/>`;
  const ci = (x, y, r, at) => `<circle class="d" pathLength="1" style="animation-delay:${at}s" cx="${x}" cy="${y}" r="${r}"/>`;
  const row = (k) => 0.9 + 0.7 * k;
  const rows = [["I", "Handwriting", "read into Markdown"], ["II", "Sketches", "turned into diagrams"],
    ["III", "Links", "found between your notes"], ["IV", "Recordings", "written up as notes"]];
  const texts = rows.map(([n, t, l], k) => {
    const y = 100 + k * 90;
    return `<g class="f" style="animation-delay:${row(k)}s"><text class="carved" x="70" y="${y + 9}" text-anchor="end" font-size="26" fill="var(--honey-text)">${n}</text>`
      + `<text class="carved" x="86" y="${y - 3}" font-size="22" fill="var(--ink)">${t}</text>`
      + `<text x="86" y="${y + 20}" font-size="19" fill="var(--ink-muted)">${l}</text></g>`;
  }).join("");
  const page = h("div", { class: "tour-mesh-page" });
  page.innerHTML = `<svg class="tour-mesh" viewBox="0 0 342 452" role="img" aria-label="A carved tablet: I, handwriting read into Markdown; II, sketches turned into diagrams; III, links found between your notes; IV, recordings written up as notes">
<defs><filter id="tour-wob2" filterUnits="userSpaceOnUse" x="-30" y="-30" width="402" height="512"><feTurbulence type="fractalNoise" baseFrequency="0.018" numOctaves="1" seed="9"/><feDisplacementMap in="SourceGraphic" scale="2.2"/></filter></defs>
<g filter="url(#tour-wob2)" fill="none" stroke-linecap="round" stroke-linejoin="round">
<g stroke="var(--ink)" stroke-width="2">${rr(14, 16, 314, 420, 14, 0)}${rr(24, 26, 294, 400, 8, 0.3)}</g>
<g stroke="var(--honey)" stroke-width="2.2">
${d("M262 98 q8 -8 16 0 t16 0 t16 0", row(0))}${d("M262 116 q8 -8 16 0 t16 0", row(0) + 0.15)}
${rr(258, 184, 26, 20, 3, row(1))}${rr(290, 210, 26, 20, 3, row(1) + 0.15)}${d("M284 196 L292 212", row(1) + 0.3)}
${ci(268, 296, 7, row(2))}${ci(308, 284, 7, row(2) + 0.15)}${d("M275 294 L301 286", row(2) + 0.3)}
${d("M262 384 L262 372", row(3))}${d("M274 390 L274 366", row(3) + 0.06)}${d("M286 384 L286 372", row(3) + 0.12)}${d("M298 394 L298 362", row(3) + 0.18)}${d("M310 384 L310 372", row(3) + 0.24)}
</g></g>${texts}</svg>`;
  return page;
}

function roman(n) {
  return ["", "I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X"][n] || String(n);
}

// ---- the sample, as the screens read it ----

let made = null; // the sample's notes, folders and trash in the shapes the atrium's API gives them

function answer(path) {
  if (!made) made = shapes(sample);
  const u = new URL(path, location.origin);
  const p = u.searchParams;
  switch (u.pathname) {
    case "/api/notes": {
      let list = made.notes;
      if (p.has("folder")) list = list.filter((n) => dirOf(n.path) === p.get("folder"));
      const q = (p.get("q") || "").toLowerCase();
      if (q) list = list.filter((n) => n.title.toLowerCase().includes(q));
      return { notes: list };
    }
    case "/api/folders": return { folders: made.folders };
    case "/api/trash": return p.has("count") ? { count: made.trash.length } : { trash: made.trash };
    case "/api/audire": return sample.audire;
    case "/api/nexus": return made.nexus;
    case "/api/nothere": return { notes: [] };
    case "/api/paths": return { paths: [] };
    case "/api/paths/suggested": return { suggested: [] };
    default: return undefined; // the atrium answers (its settings, a cover it doesn't have, and so on)
  }
}

function dirOf(path) { const i = path.lastIndexOf("/"); return i < 0 ? "" : path.slice(0, i); }

function shapes(s) {
  const now = Date.now();
  const notes = [];
  s.library.forEach((f) => f.notes.forEach((n) => {
    const ext = n.kind === "markdown" ? ".md" : n.kind === "pdf" ? ".pdf" : "";
    notes.push({ id: `tour-note-${notes.length}`, title: n.name, path: (f.folder ? f.folder + "/" : "") + n.name + ext, snippet: "",
      modified: new Date(now - notes.length * 3.6e6).toISOString(), conflict: false, notebook: n.kind === "ink" });
  }));
  const folders = s.library.map((f) => f.folder).filter(Boolean);
  const trash = s.trash.map((t, i) => ({ id: `tour-trash-${i}`, note_path: `${t.from}/${t.name}${t.kind === "markdown" ? ".md" : ""}`,
    folder: t.from, files: [], deleted_at: new Date(t.at).toISOString(), local_only: false }));
  // The apps' map names a link's ends by place; the atrium's API by note id.
  const nodes = s.nexus.nodes;
  const nexus = { nodes, edges: s.nexus.edges.map((e) => ({ ...e, a: nodes[e.a].id, b: nodes[e.b].id })) };
  return { notes, folders, trash, nexus };
}
