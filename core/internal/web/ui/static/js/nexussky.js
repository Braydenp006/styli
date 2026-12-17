// Engraved star chart: paper, graticule, ink specks, dotted topic rings, double-rule frame.

export const CHART_RINGS = [240, 480, 720, 960, 1200];

export const DOTTED_RING = 2;

function mulberry32(seed) {
  let a = seed >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

const ROMAN = ["I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X", "XI", "XII", "XIII", "XIV", "XV", "XVI",
  "XVII", "XVIII", "XIX", "XX", "XXI", "XXII", "XXIII", "XXIV"];

// The rim of the plate, outside the outer circle, in map units (it zooms with the map): a degree scale, a band of
// alternating blocks every 5 degrees, the 24 hours in Roman numerals, and a double rule round it all.
export const RIM = { ticks: 18, blocks: 26, hours: 62, rule: 66 };

// Fine meridians every 15 degrees between the first circle and the rim, the degree scale and the rim's circles.
function rim(g, cx, cy, outer, scale, line, dark, font) {
  const at = (r, a) => [cx + Math.cos(a) * r, cy + Math.sin(a) * r];
  const ring = (r) => {
    g.moveTo(cx + r, cy);
    g.arc(cx, cy, r, 0, Math.PI * 2);
  };
  const inner = CHART_RINGS[0] * scale;
  g.strokeStyle = rgba(line, dark ? 0.08 : 0.11);
  g.beginPath();
  for (let i = 0; i < 24; i++) {
    if (i % 2 === 0) continue; // the 12 spokes already cover every other one
    const a = (i * Math.PI) / 12;
    g.moveTo(...at(inner, a));
    g.lineTo(...at(outer, a));
  }
  g.stroke();

  const k = (u) => outer + u * scale;
  g.strokeStyle = rgba(line, dark ? 0.3 : 0.42);
  g.beginPath();
  ring(k(RIM.ticks));
  ring(k(RIM.blocks));
  ring(k(RIM.hours));
  ring(k(RIM.rule));
  if (scale * 6 > 1.5) { // a degree scale too fine to see is left out
    for (let d = 0; d < 360; d++) {
      const a = (d * Math.PI) / 180;
      const len = d % 10 === 0 ? RIM.ticks : d % 5 === 0 ? 10 : 5;
      g.moveTo(...at(outer, a));
      g.lineTo(...at(k(len), a));
    }
  }
  for (let i = 0; i < 24; i++) { // the hour band's divisions, halfway between numerals
    const a = ((i + 0.5) * Math.PI) / 12;
    g.moveTo(...at(k(RIM.blocks), a));
    g.lineTo(...at(k(RIM.hours), a));
  }
  g.stroke();

  g.fillStyle = rgba(line, dark ? 0.22 : 0.3);
  g.beginPath();
  for (let i = 0; i < 72; i += 2) {
    const a0 = (i * Math.PI) / 36;
    const a1 = ((i + 1) * Math.PI) / 36;
    g.moveTo(...at(k(RIM.ticks), a0));
    g.arc(cx, cy, k(RIM.blocks), a0, a1);
    g.arc(cx, cy, k(RIM.ticks), a1, a0, true);
  }
  g.fill();

  const size = 24 * scale;
  if (size < 5) return; // numerals too small to read are left out
  g.fillStyle = rgba(line, dark ? 0.5 : 0.62);
  g.font = `${size}px ${font}`;
  g.textAlign = "center";
  g.textBaseline = "middle";
  const mid = k((RIM.blocks + RIM.hours) / 2);
  for (let i = 0; i < 24; i++) {
    const a = (i * Math.PI) / 12 - Math.PI / 2; // I at the top, running clockwise
    g.save();
    g.translate(...at(mid, a));
    g.rotate(a + Math.PI / 2);
    g.fillText(ROMAN[i], 0, 0);
    g.restore();
  }
}

// The ecliptic: an off-centre circle in a double rule with a tick every 10 degrees, as on an old hemisphere plate.
function ecliptic(g, cx, cy, outer, line, dark) {
  const ex = cx + outer * 0.2;
  const ey = cy - outer * 0.08;
  const r = outer * 0.8;
  const gap = Math.max(1.5, outer * 0.004);
  g.strokeStyle = rgba(line, dark ? 0.16 : 0.22);
  g.beginPath();
  g.moveTo(ex + r, ey);
  g.arc(ex, ey, r, 0, Math.PI * 2);
  g.moveTo(ex + r + gap, ey);
  g.arc(ex, ey, r + gap, 0, Math.PI * 2);
  for (let d = 0; d < 360; d += 10) {
    const a = (d * Math.PI) / 180;
    g.moveTo(ex + Math.cos(a) * r, ey + Math.sin(a) * r);
    g.lineTo(ex + Math.cos(a) * (r + gap), ey + Math.sin(a) * (r + gap));
  }
  g.stroke();
}

function rgba(c, a) {
  return `rgba(${c[0]}, ${c[1]}, ${c[2]}, ${a})`;
}

export function speckField(seed, count, spread) {
  const rand = mulberry32(seed);
  const n = count > 0 ? count : 0;
  const reach = spread > 0 ? spread : 0;
  const out = [];
  for (let i = 0; i < n; i++) {
    const radius = reach * Math.sqrt(rand());
    const angle = rand() * 2 * Math.PI;
    out.push({
      x: Math.cos(angle) * radius,
      y: Math.sin(angle) * radius,
      r: 0.5 + rand() * 1.1,
      a: 0.18 + rand() * 0.37,
    });
  }
  return out;
}

export function drawChart(g, w, h, o) {
  if (!(w > 0) || !(h > 0)) return;
  const opts = o || {};
  const paper = opts.paper;
  const line = opts.line;
  const dark = !!opts.dark;
  const cx = opts.cx === undefined ? 0 : opts.cx;
  const cy = opts.cy === undefined ? 0 : opts.cy;
  const scale = opts.scale === undefined ? 0 : opts.scale;
  const specks = opts.specks || [];
  const rings = opts.rings || [];

  // The plate's corners: rounded like the iPhone's own frame, so the chart's square edges do not look alien on it.
  const r = Math.min(48, Math.min(w, h) / 3);
  g.fillStyle = rgba(paper, 1);
  g.beginPath();
  g.roundRect(0, 0, w, h, r);
  g.fill();

  // The chart stays inside its frame, as on a printed plate.
  g.save();
  g.beginPath();
  g.roundRect(12, 12, w - 24, h - 24, r);
  g.clip();
  g.strokeStyle = rgba(line, dark ? 0.14 : 0.2);
  g.lineWidth = 1;
  for (let i = 0; i < CHART_RINGS.length; i++) {
    if (i === DOTTED_RING) {
      g.setLineDash([1, 5]);
      g.lineCap = "round";
    }
    g.beginPath();
    g.arc(cx, cy, CHART_RINGS[i] * scale, 0, Math.PI * 2);
    g.stroke();
    if (i === DOTTED_RING) g.setLineDash([]);
  }

  const outer = CHART_RINGS[CHART_RINGS.length - 1] * scale;
  g.beginPath();
  for (let i = 0; i < 12; i++) {
    const angle = (i * Math.PI) / 6;
    g.moveTo(cx, cy);
    g.lineTo(cx + Math.cos(angle) * outer, cy + Math.sin(angle) * outer);
  }
  g.stroke();
  rim(g, cx, cy, outer, scale, line, dark, opts.font || "serif");
  ecliptic(g, cx, cy, outer, line, dark);

  // Specks share one path per (rounded) brightness: a handful of fills, not one per speck.
  const levels = new Map();
  for (const s of specks) {
    const x = cx + s.x * scale;
    const y = cy + s.y * scale;
    if (x < -4 || x > w + 4 || y < -4 || y > h + 4) continue;
    const a = Math.round(s.a * (dark ? 0.8 : 1) * 10) / 10;
    (levels.get(a) || levels.set(a, []).get(a)).push(x, y, s.r);
  }
  for (const [a, pts] of levels) {
    g.fillStyle = rgba(line, a);
    g.beginPath();
    for (let k = 0; k < pts.length; k += 3) {
      g.moveTo(pts[k] + pts[k + 2], pts[k + 1]);
      g.arc(pts[k], pts[k + 1], pts[k + 2], 0, Math.PI * 2);
    }
    g.fill();
  }

  g.lineWidth = 1;
  g.setLineDash([2, 4]);
  for (const ring of rings) {
    if (!(ring.r > 0)) continue;
    g.strokeStyle = rgba(ring.color || line, dark ? 0.45 : 0.55);
    g.beginPath();
    g.arc(ring.x, ring.y, ring.r, 0, Math.PI * 2);
    g.stroke();
  }
  g.setLineDash([]);
  g.restore();

  g.strokeStyle = rgba(line, 0.5);
  g.lineWidth = 1.5;
  g.beginPath();
  g.roundRect(8, 8, w - 16, h - 16, r);
  g.stroke();
  g.lineWidth = 0.75;
  g.beginPath();
  g.roundRect(12, 12, w - 24, h - 24, r);
  g.stroke();
}
