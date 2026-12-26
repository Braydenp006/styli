// Line icons on a 24 grid, 1.5 stroke, rounded caps and joins: the same shapes
// the tablet app draws (StyIcons.kt), so the two look like one app.
const NS = "http://www.w3.org/2000/svg";

// Each icon is a list of SVG path strings (circles are drawn with arcs).
const circle = (cx, cy, r) => `M${cx - r} ${cy}a${r} ${r} 0 1 0 ${2 * r} 0a${r} ${r} 0 1 0 ${-2 * r} 0`;
const PATHS = {
  library: ["M3 20h18", "M5 20V5h3v15", "M9.5 20V7h3v13", "M14 8.2l3-.7 3 12-3 .7z"], // books on a shelf
  nexus: ["M7 16l5-9 5 9z", circle(12, 6, 2.5), circle(6, 17, 2.5), circle(18, 17, 2.5)],
  route: ["M7 18C18 18 6 11 17 6", circle(6, 18, 2), circle(18, 6, 2)],
  audire: ["M3 10v4", "M6 7.5v9", "M9 9v6", "M12 4.5v15", "M15 8v8", "M18 6.5v11", "M21 9.5v5"], // sound waves
  mic: ["M12 2.5l3.5 2v7.5L12 15l-3.5-3V4.5z", "M5 10.5c0 4 3 7.5 7 7.5s7-3.5 7-7.5", "M12 18v3.5"], // its head is a cell of honeycomb
  newnote: ["M14 4H6v16h12v-9", "M9 9h3", "M9 13h6", "M20 4l-7 7 -.5 1.5 1.5-.5 7-7z"],
  trash: ["M4 7h16", "M9 7V4h6v3", "M6 7l1 13h10l1-13", "M10 11v6", "M14 11v6"],
  settings: ["M4 6h16", "M4 12h16", "M4 18h16", circle(9, 6, 2.5), circle(15, 12, 2.5), circle(8, 18, 2.5)],
  atrium: ["M3 9l9-5 9 5z", "M5.5 9v9", "M9.8 9v9", "M14.2 9v9", "M18.5 9v9", "M3 20.5h18"], // a temple front: the machine that holds the notes
  plus: ["M12 5v14", "M5 12h14"],
  pin: ["M10 3h4a1 1 0 0 1 1 1v6l3 3H6l3-3V4a1 1 0 0 1 1-1z", "M12 13v8"],
  chevron: ["M9 6l6 6-6 6"], // points right; rotate it for other ways
  search: [circle(11, 11, 6), "M20 20l-4.5-4.5"],
  more: [circle(5, 12, .6), circle(12, 12, .6), circle(19, 12, .6)],
  check: ["M5 12.5l4.5 4.5L19 7.5"],
  back: ["M15 6l-6 6 6 6"],
  edit: ["M4 20h4L19 9l-4-4L4 16z", "M13.5 6.5l4 4"],
  eye: ["M2 12s4-7 10-7 10 7 10 7-4 7-10 7S2 12 2 12z", circle(12, 12, 3)],
  folder: ["M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"],
  move: ["M5 12h14", "M13 6l6 6-6 6"],
  rename: ["M4 20h4L19 9l-4-4L4 16z"],
  restore: ["M4 12a8 8 0 1 0 2.5-5.8", "M4 4v4h4"],
  close: ["M6 6l12 12", "M18 6L6 18"],
  download: ["M12 4v11", "M7 10l5 5 5-5", "M5 20h14"],
  bullets: [circle(5, 7, .7), circle(5, 12, .7), circle(5, 17, .7), "M10 7h10", "M10 12h10", "M10 17h10"],
  numbers: ["M10 7h10", "M10 12h10", "M10 17h10", "M4.5 5.5l1.5-.8v4.6", "M4 13.5h2.5l-2.5 3h2.5"],
  tasks: ["M4 5h5v5H4z", "M5 7.5l1.2 1.2 2-2.4", "M4 14h5v5H4z", "M12 7.5h8", "M12 16.5h8"],
  quote: ["M5 7v10", "M10 8h9", "M10 12h9", "M10 16h6"],
  link: ["M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1", "M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1"],
  table: ["M4 5h16v14H4z", "M4 10h16", "M4 15h16", "M10 5v14"],
  rule: ["M4 12h16", "M8 7h8", "M8 17h8"],
  undo: ["M9 7L4 12l5 5", "M4 12h10a5 5 0 0 1 0 10h-3"],
  redo: ["M15 7l5 5-5 5", "M20 12H10a5 5 0 0 0 0 10h3"],
  menu: ["M5 9h14", "M5 15h14"],
  panel: ["M4 5h16v14H4z", "M10 5v14"],
  select: [circle(12, 12, 8), "M8.5 12.5l2.5 2.5 4.5-5"],
  history: ["M4 12a8 8 0 1 0 2.5-5.8", "M4 4v4h4", "M12 8v4l3 2"],
  grip: [circle(9, 6, 1.2), circle(15, 6, 1.2), circle(9, 12, 1.2), circle(15, 12, 1.2), circle(9, 18, 1.2), circle(15, 18, 1.2)], // two columns of dots: drag to reorder
};

// icon("library", 24) -> an <svg> that takes the text colour of where it sits.
export function icon(name, size = 20) {
  const svg = document.createElementNS(NS, "svg");
  for (const [k, v] of Object.entries({ viewBox: "0 0 24 24", width: String(size), height: String(size), fill: "none", stroke: "currentColor",
    "stroke-width": "1.5", "stroke-linecap": "round", "stroke-linejoin": "round", "aria-hidden": "true", focusable: "false", class: "sty-icon" })) svg.setAttribute(k, v);
  for (const d of PATHS[name] || []) {
    const p = document.createElementNS(NS, "path");
    p.setAttribute("d", d);
    svg.append(p);
  }
  return svg;
}

// An icon from SVG path data on the 24 grid, drawn like the others: a Nexus topic's, which the atrium sends.
export function pathIcon(d, size = 20) {
  const svg = icon("", size);
  const p = document.createElementNS(NS, "path");
  p.setAttribute("d", d);
  svg.append(p);
  return svg;
}

// A filled folder: a darker back with a tab and a front in the colour itself,
// like the tablet's folder tiles. The colour is any CSS colour.
export function folderIcon(color, w = 64, h = 48) {
  const svg = document.createElementNS(NS, "svg");
  for (const [k, v] of Object.entries({ viewBox: "0 0 100 76", width: String(w), height: String(h), "aria-hidden": "true", focusable: "false", class: "sty-folder-icon" })) svg.setAttribute(k, v);
  // A bound portfolio (2026-12-15, option F): the cover in the folder's colour, a darker spine, and at tile size the
  // pages showing at the top and a tie.
  const dark = `color-mix(in srgb, ${color} 72%, black)`;
  const box = (x, y, wd, ht, rx, fill, extra = {}) => {
    const r = document.createElementNS(NS, "rect");
    for (const [k, v] of Object.entries({ x, y, width: wd, height: ht, rx, fill, ...extra })) r.setAttribute(k, String(v));
    svg.append(r);
  };
  if (w < 40) { // row size: the cover and its spine
    box(4, 6, 92, 68, 8, color);
    box(4, 6, 20, 68, 8, dark);
    return svg;
  }
  box(10, 2, 84, 66, 5, "var(--raise)", { stroke: "var(--border-strong)", "stroke-width": 1.5 });
  box(4, 8, 88, 66, 6, color);
  box(4, 8, 14, 66, 6, dark);
  box(80, 38.5, 12, 5, 2.5, dark); // the tie
  const tie = document.createElementNS(NS, "circle");
  for (const [k, v] of Object.entries({ cx: 80, cy: 41, r: 4, fill: "var(--surface)" })) tie.setAttribute(k, String(v));
  svg.append(tie);
  return svg;
}

// The pin mark: a small wax seal (honey-text wax, a honey ring), as the apps draw it after a pinned item's name. Its
// wavy rim is worked out once.
const SEAL_EDGE = (() => {
  let d = "";
  for (let k = 0; k <= 96; k++) {
    const a = (k / 96) * 2 * Math.PI;
    const r = 12 * (0.92 + 0.08 * Math.cos(a * 13));
    d += `${k ? "L" : "M"}${(12 + r * Math.sin(a)).toFixed(2)} ${(12 - r * Math.cos(a)).toFixed(2)}`;
  }
  return d + "Z";
})();
export function sealIcon(size = 16) {
  const svg = document.createElementNS(NS, "svg");
  for (const [k, v] of Object.entries({ viewBox: "0 0 24 24", width: String(size), height: String(size), role: "img", "aria-label": "Pinned", class: "sty-seal" })) svg.setAttribute(k, v);
  const edge = document.createElementNS(NS, "path");
  edge.setAttribute("d", SEAL_EDGE);
  edge.setAttribute("fill", "var(--honey-text)");
  const ring = document.createElementNS(NS, "circle");
  for (const [k, v] of Object.entries({ cx: 12, cy: 12, r: 7, fill: "none", stroke: "var(--honey)", "stroke-width": 1.2 })) ring.setAttribute(k, String(v));
  svg.append(edge, ring);
  return svg;
}
