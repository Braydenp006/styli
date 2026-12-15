// Interactive first-run tour for Styli (Web & Desktop).
//
// Visual design:
//   - Natural curved honey dotted trail drawn dash-by-dash (cubic Bézier S-curve,
//     never a straight line) from the tour card to the referenced UI element.
//   - Honey highlight ring around elements where a trail doesn't make sense.
//   - Live ephemeral previews (100% in-memory, never writes to the vault):
//       1. Tabularium filled-out preview (folders + notes)
//       2. Nexus empty -> staggered node-by-node pop-in -> topics & example Path
//       3. Audire sample recordings & speakers
//       4. Trash fake trashed items with restore hint
//   - General, future-proof wording so it won't go stale as Phase 7 lands.
import { h, setChildren } from "./dom.js";
import { api } from "./api.js";

const STORAGE_KEY = "styli.tour.done";
const reducedMotion = () => window.matchMedia("(prefers-reduced-motion: reduce)").matches;

// Sample Nexus graph used purely for the animated tour preview.
const DEMO_NODES = [
  { id: "idea", label: "Idea spark", topic: "Design", color: "#E09A2B", x: 0.18, y: 0.34, onPath: true },
  { id: "mood", label: "Visual notes", topic: "Design", color: "#E09A2B", x: 0.28, y: 0.68, onPath: false },
  { id: "arch", label: "Architecture sketch", topic: "Engineering", color: "#4F7FC4", x: 0.45, y: 0.28, onPath: true },
  { id: "proto", label: "Prototype notes", topic: "Engineering", color: "#4F7FC4", x: 0.60, y: 0.54, onPath: true },
  { id: "tests", label: "Offline tests", topic: "Engineering", color: "#4F7FC4", x: 0.52, y: 0.78, onPath: false },
  { id: "book", label: "Design book", topic: "Reading", color: "#5E9E73", x: 0.80, y: 0.30, onPath: false },
  { id: "paper", label: "Ink research", topic: "Reading", color: "#5E9E73", x: 0.84, y: 0.62, onPath: false },
  { id: "launch", label: "Launch checklist", topic: "Design", color: "#E09A2B", x: 0.74, y: 0.78, onPath: true },
];
const DEMO_EDGES = [
  [0, 1], [0, 2], [2, 3], [3, 4], [2, 5], [5, 6], [3, 7], [1, 4], [6, 7],
];
const DEMO_PATH_IDX = [0, 2, 3, 7];

const STEPS = [
  {
    id: "welcome",
    title: "Welcome to Styli",
    body: "Handwrite on a tablet or type anywhere, record meetings, and explore how your ideas connect. Take a quick interactive tour to see how everything looks filled out.",
    emphasis: "none",
    preview: "none",
    isIntro: true,
  },
  {
    id: "tabularium",
    hash: "#/",
    title: "Your Tabularium",
    body: "All your folders, typed Markdown notes, handwritten notebooks, and imported files live here as plain files on your device. Quick notes let you jot something down in a second and file it later.",
    emphasis: "trail",
    target: ".sty-nav a[href='#/'], .fv-head, .folder-tree",
    preview: "tabularium",
  },
  {
    id: "nexus-grow",
    hash: "#/nexus",
    title: "Watch your Nexus come alive",
    body: "As you write, Styli connects related notes into an interactive map. Notes cluster naturally into topics so you can zoom out and spot patterns across everything you know.",
    emphasis: "trail",
    target: ".sty-nav a[href='#/nexus']",
    preview: "nexus-grow",
  },
  {
    id: "nexus-path",
    hash: "#/nexus",
    title: "Topics and Paths",
    body: "Group your map by topic or trace a Path through related notes — like a reading order or project sequence — complete with sticky notes and to-dos right on each stop.",
    emphasis: "ring",
    target: ".tour-stage",
    preview: "nexus-path",
  },
  {
    id: "audire",
    hash: "#/audire",
    title: "Audire: meetings and voice notes",
    body: "Record meetings, lectures, or quick thoughts. Transcription runs on your device, separates speakers, and can fill out your notes with timestamped links back to the audio.",
    emphasis: "trail",
    target: ".sty-nav a[href='#/audire'], .audire-record",
    preview: "audire",
  },
  {
    id: "trash",
    hash: "#/trash",
    title: "Safe deletes with Trash",
    body: "Nothing is lost by accident. Deleted notes and notebooks land in Trash first — whether removed from this device or everywhere — so you can bring them back whenever you need.",
    emphasis: "ring",
    target: ".tour-stage",
    preview: "trash",
  },
  {
    id: "ai-mesh",
    hash: "#/settings",
    title: "Beyond one device: your Styli mesh",
    body: "That's the core app — and Styli works great on its own, with optional on-device AI for handwriting, audio, and note linking. Link your Phone, Tablet, and Laptop through an Atrium to unlock private syncing, offloading heavier AI jobs to a stronger machine, and automatic backups without any third-party cloud.",
    emphasis: "trail",
    target: ".sty-nav a[href='#/settings']",
    preview: "mesh",
  },
  {
    id: "first-link",
    hash: "#/settings",
    title: "Link your first device",
    body: "Pick one device to act as your Atrium (a desktop, server, or always-on tablet), then pair your other devices with a short code over Wi-Fi, LAN, or VPN. Want to link your first device now? You can replay this tour anytime from Settings → About.",
    emphasis: "ring",
    target: ".tour-stage",
    preview: "first-link",
    isPairing: true,
  },
];

let active = false;
let stepIdx = 0;
let rootEl = null;
let svgEl = null;
let ringEl = null;
let stageEl = null;
let cardEl = null;
let nexusAnim = null;
let resizeTimer = null;

export function isTourActive() { return active; }

/** Auto-offer the tour once on first run if the vault is empty. */
export async function maybeOfferTour() {
  if (active || localStorage.getItem(STORAGE_KEY) === "1") return;
  try {
    const res = await api.get("/api/notes?limit=1");
    if (res && Array.isArray(res.notes) && res.notes.length === 0) {
      startTour({ fromIntro: true });
    }
  } catch { /* ignore if offline or signed out */ }
}

/** Launch the interactive tour (from intro or from Settings -> About -> Replay tour). */
export function startTour({ fromIntro = false } = {}) {
  if (active) endTour(false);
  active = true;
  stepIdx = fromIntro ? 0 : 1;
  mount();
  renderStep();
}

function endTour(markDone = true) {
  active = false;
  stopNexusAnim();
  if (markDone) {
    try { localStorage.setItem(STORAGE_KEY, "1"); } catch {}
  }
  window.removeEventListener("resize", onResize);
  window.removeEventListener("keydown", onKeyDown);
  rootEl?.remove();
  rootEl = svgEl = ringEl = stageEl = cardEl = null;
}

function mount() {
  svgEl = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svgEl.setAttribute("class", "tour-svg");
  svgEl.setAttribute("aria-hidden", "true");
  ringEl = h("div", { class: "tour-ring", hidden: true, "aria-hidden": "true" });
  stageEl = h("div", { class: "tour-stage", hidden: true });
  cardEl = h("div", { class: "tour-card", role: "dialog", "aria-modal": "true", "aria-labelledby": "tour-title" });
  rootEl = h("div", { class: "tour-overlay" }, svgEl, ringEl, stageEl, cardEl);
  document.body.append(rootEl);
  window.addEventListener("resize", onResize);
  window.addEventListener("keydown", onKeyDown);
}

function onKeyDown(e) {
  if (!active) return;
  if (e.key === "Escape") endTour(true);
  else if (e.key === "ArrowRight" && !STEPS[stepIdx].isIntro) nextStep();
  else if (e.key === "ArrowLeft" && stepIdx > 1) prevStep();
}

function onResize() {
  clearTimeout(resizeTimer);
  resizeTimer = setTimeout(() => { if (active) positionEmphasis(); }, 60);
}

function nextStep() {
  if (stepIdx >= STEPS.length - 1) { endTour(true); return; }
  stepIdx++;
  renderStep();
}

function prevStep() {
  if (stepIdx > 1) { stepIdx--; renderStep(); }
}

function renderStep() {
  stopNexusAnim();
  const s = STEPS[stepIdx];
  if (s.hash && location.hash !== s.hash) {
    location.hash = s.hash;
  }
  renderPreview(s.preview);
  renderCard(s);
  // Wait a frame for layout / hash route change so target bounding rect is accurate.
  requestAnimationFrame(() => requestAnimationFrame(() => { if (active) positionEmphasis(); }));
}

function renderCard(s) {
  const dots = h("div", { class: "tour-dots", "aria-hidden": "true" },
    ...STEPS.slice(1).map((_, i) => h("span", { class: "tour-dot" + (i + 1 === stepIdx ? " is-active" : "") })));
  const actions = s.isIntro
    ? h("div", { class: "tour-actions" },
        h("button", { class: "sty-btn sty-btn--ghost", type: "button", onclick: () => endTour(true) }, "Skip"),
        h("button", { class: "sty-btn sty-btn--primary", type: "button", onclick: () => { stepIdx = 1; renderStep(); } }, "Take a tour"))
    : s.isPairing
      ? h("div", { class: "tour-actions" },
          h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: prevStep }, "Back"),
          h("span", { class: "grow" }),
          h("button", { class: "sty-btn sty-btn--ghost", type: "button", onclick: () => { endTour(true); location.hash = "#/"; } }, "Do it later"),
          h("button", { class: "sty-btn sty-btn--primary", type: "button", onclick: () => { endTour(true); location.hash = "#/settings/pair"; } }, "Pair my first device"))
      : h("div", { class: "tour-actions" },
          h("button", { class: "sty-btn sty-btn--ghost", type: "button", onclick: () => endTour(true) }, "Skip"),
          h("span", { class: "grow" }),
          stepIdx > 1 ? h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: prevStep }, "Back") : null,
          h("button", { class: "sty-btn sty-btn--primary", type: "button", onclick: nextStep }, "Next"));

  setChildren(cardEl,
    h("div", { class: "tour-card-top" }, h("span", { class: "tour-badge" }, "Tour"), dots),
    h("h2", { id: "tour-title", class: "tour-title" }, s.title),
    h("p", { class: "tour-body" }, s.body),
    actions);
}

function renderPreview(kind) {
  stageEl.hidden = kind === "none";
  if (kind === "none") { setChildren(stageEl); return; }

  if (kind === "tabularium") {
    setChildren(stageEl,
      h("div", { class: "tour-preview-head" }, h("span", { class: "tour-preview-tag" }, "Example Tabularium")),
      h("div", { class: "tour-demo-grid" },
        demoFolder("Work", "4 notes"),
        demoFolder("Reading", "3 notes"),
        demoFolder("Ideas", "6 notes"),
        demoNote("Weekly plan", "Markdown", "Mon: finish outline\nTue: sync tablet…"),
        demoNote("Project sketch", "Notebook", "3 handwritten pages")));
    return;
  }

  if (kind === "nexus-grow" || kind === "nexus-path") {
    const canvas = h("canvas", { class: "tour-nexus-canvas", "aria-label": "Animated example Nexus map" });
    const stopCard = kind === "nexus-path"
      ? h("div", { class: "tour-stop-card" },
          h("div", { class: "tour-stop-kicker" }, "Path: Launch plan · Stop 3 of 4"),
          h("strong", {}, "Prototype notes"),
          h("div", { class: "tour-sticky" }, "Sticky note: Check offline conflict handling before Friday."),
          h("div", { class: "tour-todo" }, "☐ Run final sync test on tablet"))
      : null;
    setChildren(stageEl,
      h("div", { class: "tour-preview-head" },
        h("span", { class: "tour-preview-tag" }, kind === "nexus-path" ? "Example Topics & Path" : "Example Nexus map"),
        h("span", { class: "hint" }, "Sample preview — your vault stays untouched")),
      canvas,
      stopCard);
    startNexusAnim(canvas, kind === "nexus-path");
    return;
  }

  if (kind === "audire") {
    setChildren(stageEl,
      h("div", { class: "tour-preview-head" }, h("span", { class: "tour-preview-tag" }, "Example Audire recordings")),
      h("div", { class: "tour-demo-list" },
        demoRecording("Team standup", "04:18", "Filled out", "You, Dana · 3 action items extracted"),
        demoRecording("Design review", "12:40", "Transcribed", "You, Person 1, Person 2")));
    return;
  }

  if (kind === "trash") {
    setChildren(stageEl,
      h("div", { class: "tour-preview-head" }, h("span", { class: "tour-preview-tag" }, "Example Trash")),
      h("div", { class: "tour-demo-list" },
        demoTrash("Old draft.md", "28 days left", "Deleted from everywhere"),
        demoTrash("Scratch pad.ink", "14 days left", "Deleted from this device")));
    return;
  }

  if (kind === "mesh") {
    const canvas = h("canvas", { class: "tour-nexus-canvas tour-mesh-canvas", "aria-label": "Roman-style Styli mesh diagram connecting Phone, Tablet, and Laptop through your Atrium" });
    setChildren(stageEl,
      h("div", { class: "tour-preview-head" },
        h("span", { class: "tour-preview-tag" }, "Your Styli mesh"),
        h("span", { class: "hint" }, "Great standalone · even better linked")),
      canvas,
      h("div", { class: "hint" }, "No third-party cloud: your devices sync, offload heavier AI, and back up directly over Wi-Fi, LAN, or VPN."));
    startMeshAnim(canvas);
    return;
  }

  if (kind === "first-link") {
    setChildren(stageEl,
      h("div", { class: "tour-preview-head" },
        h("span", { class: "tour-preview-tag" }, "How to set up your mesh"),
        h("span", { class: "hint" }, "Takes under a minute")),
      h("div", { class: "tour-roman-steps" },
        romanStep("I", "Choose your Atrium", "Open Settings on your desktop, server, or always-on tablet to host your home vault."),
        romanStep("II", "Pair your devices", "Tap Pair a device, enter the short code, and confirm the matching emoji."),
        romanStep("III", "Sync, offload AI & back up", "Notes flow between Phone, Tablet, and Laptop automatically — on your own network.")));
  }
}

const demoFolder = (name, sub) => h("div", { class: "tour-demo-item" },
  h("span", { class: "tour-demo-dot", style: "background: var(--honey)" }),
  h("div", {}, h("strong", {}, name), h("div", { class: "hint" }, sub)));

const demoNote = (title, kind, snippet) => h("div", { class: "tour-demo-item tour-demo-note" },
  h("div", { class: "tour-demo-kicker" }, kind),
  h("strong", {}, title),
  h("div", { class: "hint" }, snippet));

const demoRecording = (title, len, state, sub) => h("div", { class: "tour-demo-row" },
  h("div", { class: "grow" }, h("strong", {}, title), h("div", { class: "hint" }, sub)),
  h("span", { class: "sty-chip" }, state),
  h("span", { class: "hint" }, len));

const demoTrash = (title, left, why) => h("div", { class: "tour-demo-row" },
  h("div", { class: "grow" }, h("strong", {}, title), h("div", { class: "hint" }, `${why} · ${left}`)),
  h("span", { class: "sty-btn sty-btn--secondary", style: "pointer-events:none;min-height:30px;padding:0 10px" }, "Restore"));

const romanStep = (num, title, desc) => h("div", { class: "tour-roman-step" },
  h("span", { class: "tour-roman-num" }, num),
  h("div", {}, h("strong", {}, title), h("div", { class: "hint" }, desc)));

// ---- Curved honey dotted trail & honey highlight ring ----

function positionEmphasis() {
  const s = STEPS[stepIdx];
  while (svgEl.firstChild) svgEl.removeChild(svgEl.firstChild);
  ringEl.hidden = true;
  if (s.emphasis === "none" || !s.target) return;

  const target = document.querySelector(s.target);
  if (!target) return;
  const tr = target.getBoundingClientRect();
  if (tr.width === 0 && tr.height === 0) return;

  if (s.emphasis === "ring") {
    ringEl.hidden = false;
    ringEl.style.left = `${tr.left - 6}px`;
    ringEl.style.top = `${tr.top - 6}px`;
    ringEl.style.width = `${tr.width + 12}px`;
    ringEl.style.height = `${tr.height + 12}px`;
    return;
  }

  // Natural curved cubic Bézier dotted trail from card edge to target center.
  const cr = cardEl.getBoundingClientRect();
  const tx = tr.left + tr.width / 2;
  const ty = tr.top + tr.height / 2;
  // Pick the card edge closest to target.
  const sx = tx < cr.left ? cr.left : (tx > cr.right ? cr.right : cr.left + cr.width / 2);
  const sy = ty < cr.top ? cr.top : (ty > cr.bottom ? cr.bottom : cr.top + cr.height / 2);

  const dx = tx - sx;
  const dy = ty - sy;
  const dist = Math.hypot(dx, dy);
  if (dist < 24) {
    // Too close for a trail — fall back to honey highlight ring.
    ringEl.hidden = false;
    ringEl.style.left = `${tr.left - 6}px`;
    ringEl.style.top = `${tr.top - 6}px`;
    ringEl.style.width = `${tr.width + 12}px`;
    ringEl.style.height = `${tr.height + 12}px`;
    return;
  }
  // Perpendicular normal for a graceful, hand-drawn S-curve (never a straight line).
  const nx = -dy / dist;
  const ny = dx / dist;
  const bend1 = Math.min(90, dist * 0.28);
  const bend2 = -Math.min(55, dist * 0.16);
  const c1x = sx + dx * 0.32 + nx * bend1;
  const c1y = sy + dy * 0.32 + ny * bend1;
  const c2x = sx + dx * 0.72 + nx * bend2;
  const c2y = sy + dy * 0.72 + ny * bend2;
  const d = `M ${sx.toFixed(1)} ${sy.toFixed(1)} C ${c1x.toFixed(1)} ${c1y.toFixed(1)}, ${c2x.toFixed(1)} ${c2y.toFixed(1)}, ${tx.toFixed(1)} ${ty.toFixed(1)}`;

  const ns = "http://www.w3.org/2000/svg";
  const maskId = `tour-mask-${Date.now()}`;
  const defs = document.createElementNS(ns, "defs");
  const mask = document.createElementNS(ns, "mask");
  mask.setAttribute("id", maskId);
  const reveal = document.createElementNS(ns, "path");
  reveal.setAttribute("d", d);
  reveal.setAttribute("fill", "none");
  reveal.setAttribute("stroke", "white");
  reveal.setAttribute("stroke-width", "8");
  reveal.setAttribute("stroke-linecap", "round");
  mask.append(reveal);
  defs.append(mask);

  const trail = document.createElementNS(ns, "path");
  trail.setAttribute("d", d);
  trail.setAttribute("class", "tour-trail-path");
  trail.setAttribute("mask", `url(#${maskId})`);

  const tip = document.createElementNS(ns, "circle");
  tip.setAttribute("cx", tx.toFixed(1));
  tip.setAttribute("cy", ty.toFixed(1));
  tip.setAttribute("r", "5.5");
  tip.setAttribute("class", "tour-trail-tip");

  svgEl.append(defs, trail, tip);
  const len = Math.ceil(reveal.getTotalLength());
  if (!reducedMotion()) {
    reveal.style.strokeDasharray = `${len}`;
    reveal.style.strokeDashoffset = `${len}`;
    reveal.getBoundingClientRect(); // force layout before starting transition
    reveal.style.transition = "stroke-dashoffset 520ms cubic-bezier(0.22, 0.9, 0.3, 1)";
    reveal.style.strokeDashoffset = "0";
  }
}

// ---- Staggered animated Nexus preview ----

function stopNexusAnim() {
  if (nexusAnim) cancelAnimationFrame(nexusAnim);
  nexusAnim = null;
}

function startNexusAnim(canvas, showPath) {
  const start = performance.now();
  const calm = reducedMotion();

  function frame(now) {
    if (!canvas.isConnected) return;
    const dpr = window.devicePixelRatio || 1;
    const w = canvas.clientWidth || 520;
    const hPx = canvas.clientHeight || 240;
    if (canvas.width !== Math.round(w * dpr) || canvas.height !== Math.round(hPx * dpr)) {
      canvas.width = Math.round(w * dpr);
      canvas.height = Math.round(hPx * dpr);
    }
    const ctx = canvas.getContext("2d");
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, w, hPx);

    const elapsed = calm ? 10000 : (now - start);
    const ink = getComputedStyle(document.documentElement).getPropertyValue("--ink").trim() || "#231E18";
    const muted = getComputedStyle(document.documentElement).getPropertyValue("--ink-muted").trim() || "#6E655B";
    const honey = getComputedStyle(document.documentElement).getPropertyValue("--honey").trim() || "#E09A2B";

    // Staggered node appearance (170ms per node, smooth ease-out pop-in).
    const progressOf = (i) => {
      if (showPath || calm) return 1;
      const t = (elapsed - i * 170) / 280;
      if (t <= 0) return 0;
      if (t >= 1) return 1;
      return 1 - Math.pow(1 - t, 3);
    };

    // Draw edges once both endpoints have started appearing.
    for (const [a, b] of DEMO_EDGES) {
      const pa = progressOf(a);
      const pb = progressOf(b);
      const alpha = Math.min(pa, pb);
      if (alpha <= 0) continue;
      const na = DEMO_NODES[a], nb = DEMO_NODES[b];
      ctx.save();
      ctx.globalAlpha = showPath ? 0.16 : alpha * 0.32;
      ctx.strokeStyle = muted;
      ctx.lineWidth = 1.5;
      ctx.beginPath();
      ctx.moveTo(na.x * w, na.y * hPx);
      ctx.lineTo(nb.x * w, nb.y * hPx);
      ctx.stroke();
      ctx.restore();
    }

    // In Path mode, draw the animated honey route across DEMO_PATH_IDX.
    if (showPath) {
      const pathProg = calm ? 1 : Math.min(1, elapsed / 750);
      const segs = DEMO_PATH_IDX.length - 1;
      ctx.save();
      ctx.strokeStyle = honey;
      ctx.lineWidth = 3;
      ctx.setLineDash([6, 5]);
      ctx.lineCap = "round";
      for (let i = 0; i < segs; i++) {
        const segT = Math.max(0, Math.min(1, pathProg * segs - i));
        if (segT <= 0) continue;
        const from = DEMO_NODES[DEMO_PATH_IDX[i]];
        const to = DEMO_NODES[DEMO_PATH_IDX[i + 1]];
        ctx.beginPath();
        ctx.moveTo(from.x * w, from.y * hPx);
        ctx.lineTo(from.x * w + (to.x - from.x) * w * segT, from.y * hPx + (to.y - from.y) * hPx * segT);
        ctx.stroke();
      }
      ctx.restore();
    }

    // Draw nodes and labels.
    ctx.font = "500 12px system-ui, -apple-system, sans-serif";
    ctx.textAlign = "center";
    DEMO_NODES.forEach((n, i) => {
      const p = progressOf(i);
      if (p <= 0) return;
      const x = n.x * w;
      const y = n.y * hPx;
      const faded = showPath && !n.onPath;
      ctx.save();
      ctx.globalAlpha = faded ? 0.28 : p;
      ctx.fillStyle = n.color;
      ctx.beginPath();
      ctx.arc(x, y, (n.onPath && showPath ? 9 : 7) * (0.4 + 0.6 * p), 0, Math.PI * 2);
      ctx.fill();
      if (showPath && n.onPath) {
        ctx.strokeStyle = honey;
        ctx.lineWidth = 2;
        ctx.beginPath();
        ctx.arc(x, y, 13, 0, Math.PI * 2);
        ctx.stroke();
      }
      ctx.fillStyle = ink;
      ctx.fillText(n.label, x, y + 22);
      ctx.restore();
    });

    if (!calm && elapsed < 2200) {
      nexusAnim = requestAnimationFrame(frame);
    }
  }
  nexusAnim = requestAnimationFrame(frame);
}

// ---- Roman / Nexus-style animated Styli mesh chart ----

function startMeshAnim(canvas) {
  const start = performance.now();
  const calm = reducedMotion();

  const devices = [
    { name: "TABLET", sub: "Ink & quick notes", angle: -Math.PI * 0.78, color: "#E09A2B" },
    { name: "LAPTOP", sub: "Heavy AI & vault", angle: -Math.PI * 0.22, color: "#4F7FC4" },
    { name: "PHONE", sub: "Voice & on-device AI", angle: Math.PI * 0.5, color: "#5E9E73" },
  ];

  function quadPoint(ax, ay, cx, cy, bx, by, t) {
    const u = 1 - t;
    return [u * u * ax + 2 * u * t * cx + t * t * bx, u * u * ay + 2 * u * t * cy + t * t * by];
  }

  function frame(now) {
    if (!canvas.isConnected) return;
    const dpr = window.devicePixelRatio || 1;
    const w = canvas.clientWidth || 520;
    const hPx = canvas.clientHeight || 245;
    if (canvas.width !== Math.round(w * dpr) || canvas.height !== Math.round(hPx * dpr)) {
      canvas.width = Math.round(w * dpr);
      canvas.height = Math.round(hPx * dpr);
    }
    const ctx = canvas.getContext("2d");
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, w, hPx);

    const cs = getComputedStyle(document.documentElement);
    const ink = cs.getPropertyValue("--ink").trim() || "#231E18";
    const muted = cs.getPropertyValue("--ink-muted").trim() || "#6E655B";
    const honey = cs.getPropertyValue("--honey").trim() || "#E09A2B";
    const surface = cs.getPropertyValue("--surface").trim() || "#FBF8F3";
    const displayFont = cs.getPropertyValue("--font-display").trim() || "Marcellus, Georgia, serif";
    const sansFont = cs.getPropertyValue("--font-sans").trim() || "system-ui, sans-serif";

    const cx = w * 0.5;
    const cy = hPx * 0.48;
    const rx = Math.min(w * 0.34, 175);
    const ry = Math.min(hPx * 0.36, 86);
    const elapsed = calm ? 4000 : (now - start);

    // 1. Concentric Roman astrolabe / compass rings & cardinal ticks
    ctx.save();
    ctx.strokeStyle = muted;
    ctx.globalAlpha = 0.16;
    ctx.lineWidth = 1;
    ctx.beginPath();
    ctx.ellipse(cx, cy, rx * 1.12, ry * 1.12, 0, 0, Math.PI * 2);
    ctx.stroke();

    ctx.setLineDash([3, 6]);
    ctx.beginPath();
    ctx.ellipse(cx, cy, rx * 0.62, ry * 0.62, 0, 0, Math.PI * 2);
    ctx.stroke();
    ctx.setLineDash([]);

    for (let i = 0; i < 8; i++) {
      const a = (i * Math.PI) / 4;
      const r1 = i % 2 === 0 ? 1.04 : 1.08;
      const r2 = 1.16;
      ctx.beginPath();
      ctx.moveTo(cx + Math.cos(a) * rx * r1, cy + Math.sin(a) * ry * r1);
      ctx.lineTo(cx + Math.cos(a) * rx * r2, cy + Math.sin(a) * ry * r2);
      ctx.stroke();
    }
    ctx.restore();

    const pts = devices.map((d) => ({
      ...d,
      x: cx + Math.cos(d.angle) * rx,
      y: cy + Math.sin(d.angle) * ry,
    }));

    // 2. Peer-to-peer curved Roman arcs around the triangle (Tablet <-> Laptop <-> Phone)
    const pairs = [[0, 1], [1, 2], [2, 0]];
    pairs.forEach(([i, j], idx) => {
      const a = pts[i], b = pts[j];
      const mx = (a.x + b.x) / 2;
      const my = (a.y + b.y) / 2;
      const ctrlX = cx + (mx - cx) * 1.38;
      const ctrlY = cy + (my - cy) * 1.38;

      ctx.save();
      ctx.strokeStyle = muted;
      ctx.globalAlpha = 0.24;
      ctx.lineWidth = 1.35;
      ctx.setLineDash([4, 6]);
      ctx.beginPath();
      ctx.moveTo(a.x, a.y);
      ctx.quadraticCurveTo(ctrlX, ctrlY, b.x, b.y);
      ctx.stroke();
      ctx.restore();

      const t = calm ? 0.5 : ((elapsed * 0.00028 + idx * 0.33) % 1);
      const [px, py] = quadPoint(a.x, a.y, ctrlX, ctrlY, b.x, b.y, t);
      ctx.save();
      ctx.fillStyle = honey;
      ctx.globalAlpha = 0.72;
      ctx.beginPath();
      ctx.arc(px, py, 3, 0, Math.PI * 2);
      ctx.fill();
      ctx.restore();
    });

    // 3. Curved honey spokes from each device to the central Atrium hub
    pts.forEach((p, idx) => {
      const mx = (cx + p.x) / 2;
      const my = (cy + p.y) / 2;
      const dx = p.x - cx, dy = p.y - cy;
      const ctrlX = mx - dy * 0.14;
      const ctrlY = my + dx * 0.14;

      ctx.save();
      ctx.strokeStyle = honey;
      ctx.globalAlpha = 0.42;
      ctx.lineWidth = 2;
      ctx.beginPath();
      ctx.moveTo(cx, cy);
      ctx.quadraticCurveTo(ctrlX, ctrlY, p.x, p.y);
      ctx.stroke();
      ctx.restore();

      // Bidirectional travelling pulse (device <-> Atrium)
      const phase = calm ? 0.45 : ((elapsed * 0.00042 + idx * 0.34) % 1);
      const t = phase < 0.5 ? phase * 2 : (1 - phase) * 2;
      const [px, py] = quadPoint(cx, cy, ctrlX, ctrlY, p.x, p.y, t);
      ctx.save();
      ctx.fillStyle = honey;
      ctx.globalAlpha = 0.25;
      ctx.beginPath();
      ctx.arc(px, py, 7, 0, Math.PI * 2);
      ctx.fill();
      ctx.globalAlpha = 1;
      ctx.beginPath();
      ctx.arc(px, py, 3.5, 0, Math.PI * 2);
      ctx.fill();
      ctx.restore();
    });

    // 4. Central Roman Atrium medallion
    ctx.save();
    ctx.fillStyle = surface;
    ctx.beginPath();
    ctx.arc(cx, cy, 32, 0, Math.PI * 2);
    ctx.fill();
    ctx.strokeStyle = honey;
    ctx.lineWidth = 2.2;
    ctx.stroke();
    ctx.globalAlpha = 0.35;
    ctx.lineWidth = 1;
    ctx.beginPath();
    ctx.arc(cx, cy, 37, 0, Math.PI * 2);
    ctx.stroke();
    ctx.globalAlpha = 1;
    ctx.fillStyle = ink;
    ctx.textAlign = "center";
    ctx.font = `600 11px ${displayFont}`;
    ctx.fillText("ATRIUM", cx, cy - 2);
    ctx.fillStyle = muted;
    ctx.font = `500 9px ${sansFont}`;
    ctx.fillText("SYNC · AI · BACKUP", cx, cy + 11);
    ctx.restore();

    // 5. Orbiting device medallions (Phone, Tablet, Laptop)
    pts.forEach((p) => {
      ctx.save();
      ctx.fillStyle = surface;
      ctx.beginPath();
      ctx.arc(p.x, p.y, 15, 0, Math.PI * 2);
      ctx.fill();
      ctx.strokeStyle = p.color;
      ctx.lineWidth = 2;
      ctx.stroke();
      ctx.fillStyle = p.color;
      ctx.beginPath();
      ctx.arc(p.x, p.y, 5, 0, Math.PI * 2);
      ctx.fill();

      const labelY = p.y > cy ? p.y + 27 : p.y - 23;
      ctx.fillStyle = ink;
      ctx.textAlign = "center";
      ctx.font = `600 11px ${displayFont}`;
      ctx.fillText(p.name, p.x, labelY);
      ctx.fillStyle = muted;
      ctx.font = `400 10px ${sansFont}`;
      ctx.fillText(p.sub, p.x, labelY + 12);
      ctx.restore();
    });

    if (!calm) {
      nexusAnim = requestAnimationFrame(frame);
    }
  }
  nexusAnim = requestAnimationFrame(frame);
}
