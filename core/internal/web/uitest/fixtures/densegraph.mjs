// A generated dense Nexus graph, shaped like a real vault: three hubs with
// hundreds of spokes, a long band of sequentially linked notes, a few tight
// knots, and a handful of bridges between groups. Deterministic per seed, so
// the same seed always gives the same vault. Used to time the layout on a
// graph much bigger than the samples in the hand-written tests.
import { mulberry32 } from "../../ui/static/js/views/nexus.js";

const HUB_SPOKES = [400, 150, 60]; // spokes hanging off each hub
const BAND = 700; // notes in the sequential band
const KNOTS = 5; // tight groups
const KNOT_SIZE = 30; // notes per knot
const BRIDGES = 20; // links between two different groups
const BAND_REACH = 25; // how far a band note reaches for its extra links

export function denseGraph(seed = 1) {
  const rand = mulberry32(seed);
  const nodes = [];
  const edges = [];
  const seen = new Set();

  // Scores sit in 0.3..0.95, like the API's related-note scores.
  const score = () => 0.3 + rand() * 0.65;

  // Undirected, no self links, no duplicate pairs: a pair that would repeat is
  // dropped, not retried.
  const add = (a, b) => {
    if (a === b) return;
    const lo = Math.min(a, b);
    const hi = Math.max(a, b);
    const key = `${lo}-${hi}`;
    if (seen.has(key)) return;
    seen.add(key);
    edges.push({ a: `d${lo}`, b: `d${hi}`, score: score(), reason: "Sample link." });
  };

  const group = (name, size) => {
    const idx = [];
    for (let i = 0; i < size; i++) {
      const id = nodes.length;
      nodes.push({ id: `d${id}`, title: `${name} note ${i}`, folder: name, kind: "note" });
      idx.push(id);
    }
    return idx;
  };

  // Hubs: index 0 of each group is the hub itself, the rest are its spokes.
  const hubs = HUB_SPOKES.map((spokes, h) => group(`Hub ${h + 1}`, spokes + 1));
  const band = group("Band", BAND);
  const knots = [];
  for (let k = 0; k < KNOTS; k++) knots.push(group(`Knot ${k + 1}`, KNOT_SIZE));

  for (const spokes of hubs) {
    for (let s = 1; s < spokes.length; s++) add(spokes[0], spokes[s]);
    // One spoke in ten also links another spoke of the same hub.
    for (let s = 1; s < spokes.length; s++) {
      if (s % 10) continue;
      let other = s;
      while (other === s) other = 1 + Math.floor(rand() * (spokes.length - 1));
      add(spokes[s], spokes[other]);
    }
  }

  // Band: a chain two wide, plus one or two short-range random links.
  for (let k = 0; k < band.length; k++) {
    if (k + 1 < band.length) add(band[k], band[k + 1]);
    if (k + 2 < band.length) add(band[k], band[k + 2]);
    const extra = rand() < 0.5 ? 1 : 2;
    for (let e = 0; e < extra; e++) {
      const step = (1 + Math.floor(rand() * BAND_REACH)) * (rand() < 0.5 ? -1 : 1);
      const j = k + step;
      if (j >= 0 && j < band.length) add(band[k], band[j]);
    }
  }

  // Knots: each note links four random others of its own knot.
  for (const knot of knots) {
    for (const i of knot) {
      for (let e = 0; e < 4; e++) {
        let j = i;
        while (j === i) j = knot[Math.floor(rand() * knot.length)];
        add(i, j);
      }
    }
  }

  // Bridges: one link between two different groups.
  const groups = [...hubs, band, ...knots];
  for (let b = 0; b < BRIDGES; b++) {
    let g1 = Math.floor(rand() * groups.length);
    let g2 = Math.floor(rand() * groups.length);
    while (g2 === g1) g2 = Math.floor(rand() * groups.length);
    const a = groups[g1][Math.floor(rand() * groups[g1].length)];
    const c = groups[g2][Math.floor(rand() * groups[g2].length)];
    add(a, c);
  }

  return { nodes, edges };
}
