// Line icons on a 24 grid, 1.5 stroke, rounded caps and joins: the same shapes
// the tablet app draws (StyIcons.kt), so the two look like one app.
const NS = "http://www.w3.org/2000/svg";

// Each icon is a list of SVG path strings (circles are drawn with arcs).
const circle = (cx, cy, r) => `M${cx - r} ${cy}a${r} ${r} 0 1 0 ${2 * r} 0a${r} ${r} 0 1 0 ${-2 * r} 0`;
const PATHS = {
  library: ["M7 4h10a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2z", "M9 4v16", "M12 8h4"],
  nexus: ["M7 16l5-9 5 9z", circle(12, 6, 2.5), circle(6, 17, 2.5), circle(18, 17, 2.5)],
  itinerarium: ["M7 18C18 18 6 11 17 6", circle(6, 18, 2), circle(18, 6, 2)],
  newnote: ["M14 4H6v16h12v-9", "M9 9h3", "M9 13h6", "M20 4l-7 7 -.5 1.5 1.5-.5 7-7z"],
  trash: ["M4 7h16", "M9 7V4h6v3", "M6 7l1 13h10l1-13"],
  settings: ["M4 6h16", "M4 12h16", "M4 18h16", circle(9, 6, 2.5), circle(15, 12, 2.5), circle(8, 18, 2.5)],
  atrium: ["M4 20V9l8-5 8 5v11z", "M9 20v-6h6v6"], // a house with a door: the machine that holds the notes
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
  menu: ["M5 9h14", "M5 15h14"],
  panel: ["M4 5h16v14H4z", "M10 5v14"],
  select: [circle(12, 12, 8), "M8.5 12.5l2.5 2.5 4.5-5"],
  history: ["M4 12a8 8 0 1 0 2.5-5.8", "M4 4v4h4", "M12 8v4l3 2"],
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

// A filled folder: a darker back with a tab and a front in the colour itself,
// like the tablet's folder tiles. The colour is any CSS colour.
export function folderIcon(color, w = 64, h = 48) {
  const svg = document.createElementNS(NS, "svg");
  for (const [k, v] of Object.entries({ viewBox: "0 0 100 76", width: String(w), height: String(h), "aria-hidden": "true", focusable: "false", class: "sty-folder-icon" })) svg.setAttribute(k, v);
  const part = (x, y, wd, ht, fill) => {
    const r = document.createElementNS(NS, "rect");
    for (const [k, v] of Object.entries({ x, y, width: wd, height: ht, rx: 7, fill })) r.setAttribute(k, String(v));
    svg.append(r);
  };
  const back = `color-mix(in srgb, ${color} 72%, black)`;
  part(0, 0, 42, 23, back);
  part(0, 9, 100, 67, back);
  part(0, 23, 100, 53, color);
  return svg;
}
