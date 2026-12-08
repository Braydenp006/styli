// Writes the dense sample and the web's own answers for it, as test data for the Go port (core/internal/nexusmap).
// Run from the repo root: node core/internal/nexusmap/testdata/gen.mjs "$PWD"
import { readFileSync, writeFileSync } from "node:fs";
const R = process.argv[2];
const { findTopics, orderTopics, keepTones } = await import(R + "/core/internal/web/ui/static/js/views/nexus.js");
const raw = JSON.parse(readFileSync(R + "/.playwright-mcp/dense.json", "utf8"));
const index = new Map(raw.nodes.map((n, i) => [n.id, i]));
const edges = raw.edges.map((e) => ({ a: index.get(e.a), b: index.get(e.b), score: Math.min(Math.max(Number(e.score) || 0, 0), 1) }))
  .filter((e) => e.a != null && e.b != null && e.a !== e.b);
const n = raw.nodes.length;
const topics = findTopics(n, edges, 1);
const order = orderTopics(topics, edges);
const saved = Array.from({ length: n }, (_, i) => (i % 3 === 0 ? (i % 7) / 6 : null)); // made-up saved tones
const tones = keepTones(topics, saved, order);
writeFileSync(R + "/core/internal/nexusmap/testdata/dense.json", JSON.stringify({ count: n, edges }));
writeFileSync(R + "/core/internal/nexusmap/testdata/dense-web.json", JSON.stringify({ topics, order, saved, tones }));
console.log("notes", n, "edges", edges.length, "topics", order.length);
