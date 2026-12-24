// The apps' drawn pages (ArtCards.swift, EmptyCards.swift, UpdateCardOverlay.swift): honey pages over the whole window
// for the 113 and 1,000 note milestones, a crash and an update, and the pages shown where there is nothing yet. Each
// drawing is an SVG that inks itself in stroke by stroke with CSS, so it stays sharp and keeps its place at any window
// size or display scaling.
import { api } from "./api.js";
import { h } from "./dom.js";

const NS = "http://www.w3.org/2000/svg";
const SPAN = 0.035; // the share of the drawing one stroke takes: short, so the pen runs
const svg = (tag, attrs = {}) => {
  const el = document.createElementNS(NS, tag);
  for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, v);
  return el;
};

/** When an ease in and out from 0 to 1 passes p. */
export const easedAt = (p) => 0.5 - Math.sin(Math.asin(1 - 2 * Math.min(1, Math.max(0, p))) / 3);

/** The drawing js/art/<name>.js, inked from its highest line down over [seconds]; [lettering] is set over it once drawn. */
async function drawing(name, seconds, lettering) {
  const { aspect, strokes } = await import(`./art/${name}.js`);
  const el = svg("svg", { class: "ink", viewBox: `0 0 1000 ${Math.round(1000 * aspect)}`, preserveAspectRatio: "xMidYMax meet", "aria-hidden": "true" });
  const travel = (1 - SPAN) / Math.max(strokes.length - 1, 1);
  const start = 0.16 * seconds, run = 0.84 * seconds;
  strokes.forEach((s, i) => {
    let d = "";
    for (let j = 0; j < s.length; j += 2) d += (j ? "L" : "M") + s[j] + " " + (s[j + 1] * aspect).toFixed(1);
    const p = svg("path", { d, pathLength: "1" });
    const from = easedAt(i * travel), to = easedAt(i * travel + SPAN);
    p.style.animationDelay = (start + from * run).toFixed(3) + "s";
    p.style.animationDuration = ((to - from) * run).toFixed(3) + "s";
    el.append(p);
  });
  if (lettering) {
    const t = svg("text", { x: 603, y: 565 * aspect - 10, "text-anchor": "middle" });
    lettering.forEach((line, i) => {
      const l = svg("tspan", { x: 603, dy: i ? 56 : 0 });
      l.textContent = line;
      t.append(l);
    });
    el.append(t);
  }
  return el;
}

/** The raised button drawn in ink lines (HoneyBlockButton.swift). */
const blockButton = (label, onclick) => h("button", { class: "block-btn", type: "button", onclick }, label);

/** The Update Now sign: a wobbly face with a facet down either side, on its own ground line (SketchSign). */
function signButton(label, onclick) {
  const el = svg("svg", { class: "ink", viewBox: "0 0 1000 319", "aria-hidden": "true" });
  const at = ([x, y]) => [x * 1000, y * 319];
  const edges = [];
  const edge = (a, b, seed) => {
    const [[ax, ay], [bx, by]] = [at(a), at(b)];
    const [dx, dy] = [bx - ax, by - ay], len = Math.hypot(dx, dy);
    edges.push([0, 1, 2, 3, 4].map((i) => {
      const off = i % 4 ? Math.sin(seed + i * 2.3) * 4 : 0; // drawn by hand: a hair off true
      return `${(ax + dx * i / 4 - dy / len * off).toFixed(1)} ${(ay + dy * i / 4 + dx / len * off).toFixed(1)}`;
    }));
  };
  const f = [[0.047, 0.04], [0.956, 0.04], [0.956, 0.86], [0.047, 0.86]];
  f.forEach((p, i) => edge(p, f[(i + 1) % 4], i * 3.1));
  edge([0.008, 0.13], f[0], 5); edge(f[3], [0.008, 0.95], 6.7); edge([0.008, 0.95], [0.008, 0.13], 8.1);
  edge([0.992, 0.13], f[1], 9.4); edge(f[2], [0.992, 0.95], 10.2); edge([0.992, 0.95], [0.992, 0.13], 12.6);
  edge([0.02, 0.95], [0.98, 0.95], 14.9);
  edges.forEach((e, i) => {
    const p = svg("path", { d: "M" + e.join("L"), pathLength: "1" });
    p.style.animationDelay = (0.1 + i * 0.055).toFixed(3) + "s";
    p.style.animationDuration = "0.24s";
    el.append(p);
  });
  return h("button", { class: "sign-btn", type: "button", onclick }, el, h("span", {}, label));
}

const home = () => { location.hash = "#/"; };
const MILESTONE = { line: "I appreciate it, thank you", button: "Keep Writing", link: "View All Notes", onLink: home };
const CARDS = {
  milestone113: { ...MILESTONE, art: "column", title: "You've written here 113 times, the same year Trajan's Column was built" },
  milestone1000: { ...MILESTONE, art: "golden", lettering: ["M", "1,000"], title: "You've written here 1,000 times, at the Golden Milestone" },
  crash: { art: "circus", title: "Something went wrong", line: "I'm sorry that happened", button: "Send Crash Report", link: "Restart App", onLink: home },
  update: { art: "colosseum", title: "Your current version of the app is out of date", button: "Update Now", link: "Update Later", sign: true },
};

let showing = null;

/** Shows one honey page over the window, unless one is up already, and says whether it did. [onButton] runs on its main button. */
export async function showArtCard(kind, onButton = () => {}) {
  if (showing) return false;
  const c = CARDS[kind];
  showing = kind;
  let art;
  try { art = await drawing(c.art, 2.6, c.lettering); } catch { art = null; } // the words stand without their drawing
  const close = () => {
    dlg.classList.add("is-leaving");
    const done = () => { if (dlg.open) dlg.close(); };
    dlg.addEventListener("animationend", (e) => { if (e.target === dlg) done(); });
    setTimeout(done, 400);
  };
  const press = (run) => () => { close(); run?.(); };
  const button = (c.sign ? signButton : blockButton)(c.button, press(onButton));
  const dlg = h("dialog", { class: "artcard", "data-kind": kind, "aria-labelledby": "artcard-title" },
    h("div", { class: "artcard-words" },
      h("h2", { id: "artcard-title", tabindex: "-1", autofocus: true }, c.title),
      c.line ? h("p", {}, c.line) : null,
      button,
      h("button", { class: "artcard-link", type: "button", onclick: press(c.onLink) }, c.link)),
    h("div", { class: "artcard-art" }, art));
  dlg.addEventListener("cancel", (e) => { e.preventDefault(); close(); });
  dlg.addEventListener("close", () => { dlg.remove(); showing = null; });
  document.body.append(dlg);
  dlg.showModal(); // the title has the focus, so it is read out and no button wears a focus ring before a key is pressed
  return true;
}

const KEY = "styli.milestones";

/**
 * Which milestone [notes] reaches, given what this device remembers ({ base, seen }), and what to remember now. A
 * milestone shows once, when the count first gets there on this device: a library already past it when it was first
 * counted (an import, a new device) is not congratulated for notes written elsewhere.
 */
export function milestone(notes, kept) {
  if (!(notes > 0)) return { kept };
  if (typeof kept?.base !== "number") return { kept: { base: notes, seen: [] } };
  const seen = Array.isArray(kept.seen) ? kept.seen : [];
  for (const at of [1000, 113]) {
    if (notes >= at && kept.base < at && !seen.includes(at)) return { kept: { base: kept.base, seen: [...seen, at] }, show: "milestone" + at };
  }
  return { kept };
}

/** Told the number of notes whenever it is read. */
export function countNotes(notes) {
  if (showing || document.querySelector("dialog[open]")) return; // it comes with the next count
  try {
    const { kept, show } = milestone(notes, JSON.parse(localStorage.getItem(KEY) || "null"));
    if (!kept) return;
    localStorage.setItem(KEY, JSON.stringify(kept)); // first: where nothing can be remembered, nothing shows twice
    if (show) showArtCard(show);
  } catch { /* storage blocked */ }
}

/** The desktop app's report of a crash in its last run, offered once. */
export async function offerCrashReport() {
  const { report } = await api.get("/api/window/crash").catch(() => ({}));
  if (!report) return;
  if (!await showArtCard("crash", () => sendCrashReport(report))) return; // another page is up: the next start offers it
  api.delete("/api/window/crash").catch(() => {});
}

// The mail program opens with the report in the message: nothing goes until the person sends it there.
function sendCrashReport(report) {
  const link = () => "mailto:brayden@styli.ink?subject=Styli%20crash%20report&body=" + encodeURIComponent(
    "Styli closed unexpectedly. The report is below; read it before you send it.\n\nWhat I was doing (optional):\n\n\n" + report);
  // shortcut: Windows opens mail links of up to about 2,000 characters, so a long trace loses its end; attach the file once mail can carry one.
  while (link().length > 1900) report = report.slice(0, Math.floor(report.length * 0.9));
  api.post("/api/open-link", { url: link() }).catch(() => {});
}

const EMPTY = {
  trash: { art: "emptytrash", title: "Nothing in here", line: "Discarded notes" },
  audire: { art: "emptyaudire", title: "Audio recordings and voice notes" },
  nexus: { title: "Nexus", line: "Nothing here, start taking notes to make your chart" },
};

/** The page for an empty Trash, Audire or Nexus, in the theme's gold on its own paper. [onRecord] adds Record Audio. */
export function emptyPage(kind, { onRecord } = {}) {
  const c = EMPTY[kind];
  const art = h("div", { class: "emptypage-art" }, kind === "nexus" ? h("div", { class: "emptypage-chart" }) : null);
  if (c.art) drawing(c.art, 2.2).then((el) => art.append(el), () => {});
  return h("div", { class: "emptypage", "data-kind": kind },
    h("div", { class: "emptypage-words" },
      h("h2", {}, c.title),
      c.line ? h("p", {}, c.line) : null,
      onRecord ? blockButton("Record Audio", onRecord) : null),
    art);
}
