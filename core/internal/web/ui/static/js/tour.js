// The first-run tour (docs/TOUR.md), as the apps' TourOverlay. Each step shows the real screen, filled with the atrium's
// sample (GET /api/tour/sample: a small library, its trash, two recordings and a large made-up Nexus map): while a step
// shows it, api.js answers the screens' reads from it, so they draw the sample and never the vault, and nothing is
// written. At the first start it opens on something of the person's own: a few notes about one thing, made for real,
// which the steps after it then show in the Tabularium and the Nexus. The tour's layer covers the screen, so it takes no clicks; it dims all but the part a step explains, rings it
// in honey and draws a hand-drawn trail to it from the caption.

import { calm } from "./a11y.js";
import { api, answerFromTour } from "./api.js";
import { h } from "./dom.js";
import { openToday } from "./daily.js";
import { runCommand } from "./keys.js";
import { href } from "./router.js";
import { startDone, startRows } from "./startcard.js";

const DONE = "styli.tour.done";

const SVG = "http://www.w3.org/2000/svg";

// How devices keep in step, each point under its own picture: the mesh chart, then the sample's three (core/internal/tour/charts.go).
const MESH_POINTS = [
  "Styli works on one device, with nothing else to set up. Add more and they stay in step through one of them, the atrium, which holds every note. There's no account and no cloud.",
  "The atrium is a computer or a small server of yours that stays on. Open Styli there, choose Make this the atrium when it asks, and back up its notes folder.",
  "To add a device, open File on the atrium, then Pair new device. Type the four magic words it shows into Styli on the other device, and check that both screens show the same six symbols.",
  "At home your devices find the atrium over Wi-Fi. Away, they reach it through your own VPN. With neither, keep writing: changes catch up later, and if two devices changed the same words, Styli keeps both and asks you.",
];
// Where the other apps are. The site's front page, with no link: its downloads open with the first release.
const SITE = "styli.ink";

// A point's target is a CSS selector; a point whose target isn't on the page is left out. A point with a third part asks
// the person to open that section from the rail themselves (the tour goes on when they do), so they learn the way round.
const open = (tab, text) => [`.sty-tab[data-tab='${tab}']`, text, tab];
const AI_TEXT = "An AI you run yourself, on your atrium or on your phone or tablet, reads your handwriting into Markdown, turns sketches into diagrams, links related notes and writes up your recordings. Your notes never go to anyone else's server.";
// The steps drawn as a chart on a plain page, with no spotlight.
const CHART_STEPS = new Set(["mesh", "ai", "join"]);

const TOUR = [
  { id: "welcome", route: "#/", sample: false, title: "Welcome to Styli", points: [
    [null, "Write by hand, type or record. Styli keeps it all as plain files on your own devices, and shows you how your notes connect."],
  ] },
  { id: "first", route: "#/", sample: false, title: "Start with something of yours", when: () => intro && !mine, points: [
    [null, "Name one thing you're working on or thinking about, and put down what comes to mind. Each part becomes a note."],
  ] },
  { id: "tabularium", route: () => mine ? href.folder(mine.folder) : "#/", sample: () => !mine, title: "The Tabularium", points: [
    [".fv-covers", () => mine ? "Everything you write is kept here, newest first. These are the notes you just made. Open one to read it or carry on writing."
      : "Everything you write is kept here, newest first. Open a note to read it or carry on writing. These ones are samples."],
    [".ftree", () => mine ? `Folders keep related notes together, as deep as you like. Yours are in ${mine.folder}.` : "Folders keep related notes together, with folders inside them as deep as you like."],
    ["main .fv-tools .sty-search", "Search your notes by name or by what they say."],
    ["main .sty-btn--primary", "Make a new note here, from a template if you have one."],
    [".fv-quick, .menubar-quick", "Quick note is for jotting something down fast."],
    open("nexus", "Now open Nexus to see how your notes link together."),
  ] },
  { id: "join", route: "#/nexus", sample: false, title: "The Nexus", when: () => mine?.notes.length > 1, points: [
    [null, () => joined ? `That's a path now, called ${mine.subject}. A path leads through your notes in the order you choose. You'll find it here, under Paths.`
      : "The Nexus is a map of your notes, and these are yours so far. Draw a line from one to the next, in the order you'd read them."],
  ] },
  { id: "nexus", route: "#/nexus", sample: true, light: true, title: "As it grows", points: [
    [null, "With an AI of your own set up, Styli links related notes for you and gathers them into topics. This map is made up, to show what a few hundred notes come to."],
  ] },
  { id: "nexus-views", route: "#/nexus", sample: true, title: "Finding your way on the map", points: [
    [".nexus-tools .sty-search", "Search for a note or a folder to find it on the map."],
    [".nexus-cluster", "Pick one cluster to see that topic on its own, or all of them."],
    [".nexus-list-btn", "List shows the same notes as a list, grouped by topic."],
  ] },
  { id: "paths", route: "#/nexus", sample: true, title: "Paths", points: [
    [".nexus-paths-btn", "A path is a route through your notes: a course, a project, a reading list. On the map it runs stop by stop, each one numbered."],
    open("audire", "Next, open Audire for your recordings."),
  ] },
  { id: "audire", route: "#/audire", sample: true, title: "Audire", points: [
    [".audire-record, .audire-list", "Audire is for what's said out loud: a meeting, a lecture, a thought. Record it here, and Styli writes the transcript and a note from it."],
    [".audire-list", "Each recording keeps its audio and its transcript, with who said what."],
    open("trash", "Open Trash to see where deleted notes go."),
  ] },
  { id: "trash", route: "#/trash", sample: true, title: "Trash", points: [
    [".trash-list", "Deleted notes wait here first, so nothing is lost by accident. Restore them, or delete them for good from this device or everywhere."],
    open("settings", "Last, open Settings, to see how your devices work together."),
  ] },
  { id: "mesh", route: "#/settings", sample: false, title: "Keeping your devices in step", points: MESH_POINTS.map((text) => [null, text]) },
  { id: "ai", route: "#/settings", sample: false, title: "What your AI does", points: [[null, AI_TEXT]] },
  { id: "devices", route: "#/settings", sample: false, title: "Styli on your other devices", points: [
    [null, `Styli has an app for your phone, tablet and computer, and a server for the machine that stays on. You'll find them all at ${SITE}. Install one, then pair it here in Settings, under Devices.`],
  ] },
  { id: "ready", route: () => mine ? href.folder(mine.folder) : "#/", sample: () => !mine, title: "That's the whole of it", points: [
    [null, () => (mine ? `${mine.subject} is in your Tabularium whenever you want it.` : "Your Tabularium is ready for your first note.") + " When you have a minute, these are worth a try. The Help menu keeps the list."],
  ] },
];

// The mini tours, one for each row of "Where to next?" (startcard.js): a single step, its points on the real screen. [show]
// names the Settings section to open. [act] is the thing itself, offered at the end; a trial leaves it out.
export const MINI = {
  markdown: { route: () => href.note(PRACTICE), title: "The Markdown editor", act: ["New note", () => runCommand("file.newNote")], points: [
    [".note-pane:not([hidden]) .note-sheet", "This is a practice note, and it goes when the tour ends. In your own notes, type as you would anywhere. Styli saves as you go."],
    [".note-pane:not([hidden]) .note-tools .seg", "Document shows the note formatted as you type, Markdown shows the plain text, and Read shows it finished."],
    [".note-pane:not([hidden]) .fmt-bar", "These set headings, bold, lists, tables, code blocks and dividers. The Markdown for each is written for you."],
    [".note-pane:not([hidden]) .side-toggle", "This opens the side panel: the note's sticky notes and to-dos, related notes, and its earlier versions."],
  ] },
  folder: { route: "#/", title: "Your first folder", act: ["Make a folder", () => runCommand("file.newNoteInNewFolder")], points: [
    [".ftree", "Folders keep related notes together, with folders inside them as deep as you like. Each is an ordinary folder on your disk."],
    [".fv-tools [aria-label='More']", "New note in a new folder is in this menu, and in the File menu. Name the folder, and the note goes inside."],
    [".fv-covers", "To move a note you already have, drag it onto a folder in the list."],
  ] },
  daily: { route: "#/", title: "Today's daily note", act: ["Open today's note", () => openToday()], points: [
    [".fv-tools [aria-label='More']", "Today's note is in this menu. It's one note a day, named for the date and kept in a folder called Daily."],
    [".fv-quick, .menubar-quick", "In the Tabularium you can also hold Quick note for a moment to open it."],
    [null, "To start each day the same way, make a note called Daily in a folder called Templates. Every new daily note begins as a copy of it."],
  ] },
  importNotes: { route: "#/settings", show: "Import notes", title: "Importing notes", act: ["Choose files", () => runCommand("file.importNotes")], points: [
    ["#card-import-notes:not(.is-off)", "Styli reads what other apps export: Notability, Samsung Notes and Evernote files, a Notion export, PDFs, and zips of any of them."],
    ["#card-import-notes:not(.is-off) .banner-actions .sty-btn", "Choose files, and Styli makes a note from each one, in a folder called Imported. The files you chose are only read, never changed."],
    [null, "Coming from Obsidian, or any folder of Markdown? Bring the whole folder in, and its own folders come with it."],
  ] },
  record: { route: "#/audire", title: "Your first recording", points: [
    [".audire-record, .audire-list", "In the Styli app, Record starts one from the microphone or, for a call, the computer's sound too. Let people know first."],
    [".audire-list", "When you stop, Styli writes down what was said and who said it. The audio and the transcript are kept together here."],
    [".audire-settings", "The transcript is written on your own devices, and these settings say how. Turn this on to choose for yourself when a recording is written up as a note."],
  ] },
  pair: { route: "#/settings", show: "Devices", title: "Linking another device", points: [
    [".settings-card[aria-labelledby=pair-title]:not(.is-off)", "Devices are linked from the atrium, the one that holds every note. Install Styli on the other device, and keep it beside you."],
    [".settings-card:not(.is-off) .pair-body .sty-btn, .settings-card:not(.is-off) .pair-body", "Pair new device shows four magic words. On the other device, open Settings, then Sync, and type them in."],
    [null, "Both screens then show six symbols. If they're the same, say they match on each, and your notes start to arrive."],
  ] },
};

let steps = TOUR; // or the one step of a mini tour
let mini = null; // and which: a row's id
let active = false;
let step = 0;
let sub = 0;
let intro = false; // the first start, not a replay
let trial = false; // For developers' run of a first start on an atrium with notes: a made-up library, and nothing kept
let own = null; // the trial's library, in the API's shapes: empty, then with the notes made
let mine = null; // the notes made at the first step: {subject, folder, notes:[{title, path}]}
let joined = false; // and they were joined into a path
let sample = null; // the atrium's sample, as the screens' reads are answered from it
let shim = false; // the screens are reading the sample
let layer = null;
let ticker = 0;
let drawnFor = ""; // the point the trail was last drawn in for
let point = null; // the point shown, whatever else has loaded since
let lastHole = null; // kept while the next part is not on screen yet, so the spotlight never blinks off

/** What the Nexus shows for the tour now: its map building itself, or the sample path (by note ids); null for nothing. */
export function tourNexus() {
  if (!active || !shim || !sample) return null;
  const id = steps[step].id;
  if (id === "nexus") return { reveal: true };
  if (id === "paths") return { path: sample.path.map((i) => sample.nexus.nodes[i].id) };
  return null;
}

/** The first start, on an empty notes folder: offer the tour once. Whether it did. */
export async function maybeOfferTour() {
  if (active || localStorage.getItem(DONE) === "1") return false;
  try {
    const res = await api.get("/api/notes?limit=1");
    if (!Array.isArray(res?.notes) || res.notes.length) return false;
    await startTour({ fromIntro: true });
    return active;
  } catch { return false; /* offline or signed out: not now */ }
}

/** Starts the tour: at the welcome, or (Settings, About, Replay tour) at its first step. [asTrial]: a first start, with nothing kept. */
export function startTour({ fromIntro = false, asTrial = false } = {}) { return begin({ fromIntro, asTrial }); }

/** Starts the mini tour behind a row of "Where to next?". A trial (For developers) shows it over the sample, and does nothing at the end. */
export function startMini(id, { asTrial = false } = {}) { return begin({ asTrial, only: id }); }

async function begin({ fromIntro = false, asTrial, only = null }) {
  if (active) return;
  try {
    sample = await api.get("/api/tour/sample");
  } catch {
    return; // shortcut: an atrium too old to have the sample shows no tour; it is the same build as this page, so only a stale tab
  }
  if (active) return; // asked twice while the sample was on its way
  active = true;
  mini = only;
  steps = mini ? [{ ...MINI[mini], id: "mini", sample: asTrial }] : TOUR;
  intro = fromIntro;
  trial = asTrial;
  own = trial ? ownShapes("", []) : null;
  made = null;
  mine = null;
  joined = false;
  point = null;
  layer = h("div", { class: "tour-layer", role: "dialog", "aria-modal": "true", "aria-labelledby": "tour-title" });
  layer.addEventListener("click", (e) => { // a click on the section a point asks for opens it, and the tour goes on
    const [sel, , tab] = point || [];
    const r = tab && find(sel)?.getBoundingClientRect();
    if (r && e.clientX >= r.left && e.clientX <= r.right && e.clientY >= r.top && e.clientY <= r.bottom) go(after(step));
  });
  document.body.append(layer);
  document.addEventListener("keydown", onKey, true);
  ticker = setInterval(place, 250); // the screens load and lay out under the tour: follow them
  window.addEventListener("resize", place);
  if (mini === "markdown" && !trial) answerFromTour((path, method) => (isPractice(path) ? answer(path, method) : undefined));
  go(fromIntro || mini ? 0 : after(0));
}

// The steps this tour has: a replay makes no notes, and the step that joins them needs two.
const has = (st) => !st.when || st.when();
const after = (i) => { do i++; while (steps[i] && !has(steps[i])); return i; };
const before = (i) => { do i--; while (i > 0 && !has(steps[i])); return i; };
const say = (text) => (typeof text === "function" ? text() : text);

function end(next = "#/") {
  if (!active) return;
  active = false;
  if (!trial && !mini) localStorage.setItem(DONE, "1");
  if (mini === "markdown" && !trial) startDone("markdown");
  clearInterval(ticker);
  window.removeEventListener("resize", place);
  document.removeEventListener("keydown", onKey, true);
  layer?.remove();
  layer = null;
  setShim(false);
  answerFromTour(null);
  if (trial) showSettings("For developers");
  else if (!mini || mini === "markdown") location.hash = next; // a mini tour leaves you on the screen it was about
  document.dispatchEvent(new CustomEvent("styli:practice-over"));
}

// Opens Settings on this section, once its list is there.
function showSettings(title) {
  location.hash = "#/settings";
  const until = performance.now() + 5000;
  const pick = () => {
    const btn = document.querySelector(`.settings-navbtn[data-title="${title}"]`);
    if (btn) btn.click(); else if (performance.now() < until) requestAnimationFrame(pick);
  };
  pick();
}

function setShim(on, from = null) {
  if (on === shim && from === made) {
    document.dispatchEvent(new CustomEvent("styli:tour", { detail: { reload: false } }));
    return;
  }
  shim = on;
  made = from;
  answerFromTour(on ? answer : null);
  document.dispatchEvent(new CustomEvent("styli:tour", { detail: { reload: true } }));
}

function go(i, atEnd = false) {
  step = i;
  sub = 0;
  lastHole = null;
  const st = steps[i];
  const sampled = typeof st.sample === "function" ? st.sample() : st.sample;
  // A trial's own steps read its made-up library, never the vault.
  if (!mini || trial) setShim(sampled || trial, sampled ? (theSample ??= shapes(sample)) : own);
  if (st.show) showSettings(st.show);
  else if (location.hash !== say(st.route)) location.hash = say(st.route);
  window.scrollTo(0, 0);
  document.querySelectorAll(".page, .folderview, .audire-page, .trash-view").forEach((el) => { el.scrollTop = 0; });
  // The card changes once the new screen has drawn the parts it points at (or after a moment, for a part that is not
  // there), so it doesn't flash a stand-in first.
  const until = performance.now() + 1500;
  const wanted = st.points.filter(([sel, , tab]) => sel && !tab);
  const ready = () => {
    if (!layer || step !== i) return;
    if (performance.now() < until && wanted.length && !find(wanted[0][0])) { requestAnimationFrame(ready); return; }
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
  return [...document.querySelectorAll(sel)].find((e) => {
    const r = e.getBoundingClientRect();
    return r.width > 0 && r.left < window.innerWidth && r.right > 0; // a closed drawer waits past the edge
  }) || null;
}

function points() {
  const st = steps[step];
  const shown = st.points.filter(([sel]) => !sel || find(sel));
  return shown.length ? shown : [[null, st.points[0][1]]];
}

function next() {
  if (sub < points().length - 1) { sub++; render(); return; }
  if (step === steps.length - 1) { end(mine ? href.folder(mine.folder) : "#/"); return; }
  go(after(step));
}

function back() {
  if (sub > 0) { sub--; render(); return; }
  if (step > 0) go(before(step), true);
}

function onKey(e) {
  if (!active) return;
  if (e.key === "Escape") { e.preventDefault(); end(); return; }
  if (!layer.contains(e.target)) { e.stopPropagation(); if (e.key !== "Tab") e.preventDefault(); } // the screens under the tour take no keys
}

// ---- drawing ----

const dot = (i, now) => h("span", { class: "tour-dot" + (i === now ? " is-on" : i < now ? " is-done" : "") });

function render() {
  if (!layer) return;
  const st = steps[step];
  const pts = points();
  sub = Math.min(sub, pts.length - 1);
  point = pts[sub];
  const text = say(point[1]);
  const last = step === steps.length - 1 && (!mini || sub === pts.length - 1);
  const act = mini && last && !trial && st.act;
  const first = step === 0 && !mini; // the welcome
  const inTour = steps.map((_, i) => i).filter((i) => i > 0 && (has(steps[i]) || i < step)); // the welcome has no dot
  const button = (label, look, onclick) => h("button", { class: `sty-btn sty-btn--${look}`, type: "button", onclick }, label);
  const skip = last ? (act ? button("Done", "ghost", () => end()) : null) : button(first ? "Not now" : "Skip", "ghost", () => end());
  skip?.classList.add("tour-skip");
  const prev = step > 0 || (mini && sub > 0) ? button("Back", "ghost", back) : null;
  let goBtn = null, body = null;
  if (st.id === "first") {
    ({ form: body, submit: goBtn } = firstForm());
  } else if (mini) {
    goBtn = !last ? button("Next", "primary", next) : act ? button(act[0], "primary", () => { end(); act[1](); }) : button("Done", "primary", () => end());
  } else if (!pts[sub][2]) {
    goBtn = button(step === 0 ? "Show me around" : last ? (mine ? `Open ${mine.subject}` : "Start writing") : "Next", "primary", next);
  }
  if (first) body = h("button", { class: "tour-link", type: "button", onclick: () => end("#/settings/pair") }, "I already use Styli on another device");
  if (last && !mini) body = h("ul", { class: "start-list" }, startRows({ run: (id) => { const asTrial = trial; end(); startMini(id, { asTrial }); }, trial }));
  const card = h("div", { class: "tour-card" },
    h("h2", { class: "tour-title", id: "tour-title" }, st.title),
    h("p", { class: "tour-body", "aria-live": "polite" }, text),
    body,
    h("div", { class: "tour-actions" },
      ...(mini ? pts.map((_, i) => dot(i, sub)) : step > 0 ? inTour.map((i) => dot(i, step)) : []),
      skip, prev, goBtn));
  const svg = document.createElementNS(SVG, "svg");
  svg.setAttribute("class", "tour-svg");
  svg.setAttribute("aria-hidden", "true");
  layer.classList.toggle("is-light", Boolean(st.light));
  const page = `${st.id}-${sub}`;
  const chart = CHART_STEPS.has(st.id) && layer.dataset.step === page && layer.querySelector(".tour-mesh-page"); // not drawn again for a card that only changes
  layer.dataset.step = page;
  if (chart) layer.querySelector(".tour-card").replaceWith(card);
  else layer.replaceChildren(...(st.id === "mesh" ? [sub ? chartPage(sample.charts[sub - 1]) : meshPage()] : st.id === "ai" ? [aiPage()] : st.id === "join" ? [joinPage()] : [svg]), card);
  (st.id === "first" ? body.querySelector("input") : goBtn || prev || skip).focus({ preventScroll: true });
  place();
}

// Puts the spotlight, ring, trail and caption where the part this point explains is now.
function place() {
  if (!layer || !point) return;
  const st = steps[step];
  const [sel, , isTab] = point;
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
  card.classList.toggle("at-middle", (step === 0 && !mini) || (!hole && !CHART_STEPS.has(st.id) && st.id !== "nexus"));
  card.classList.toggle("at-top", Boolean(top));
  card.classList.toggle("at-bottom", !top && !((step === 0 && !mini) || (!hole && !CHART_STEPS.has(st.id) && st.id !== "nexus")));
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

// The first step's form: a name, and up to three things about it. The server makes the notes (tour.MakeFirst).
const typed = { subject: "", know: "", do: "", wonder: "" }; // kept if they go back
function firstForm() {
  const error = h("p", { class: "field-error", role: "alert", hidden: true });
  const field = (key, label, el) => {
    el.id = `tour-${key}`;
    el.value = typed[key];
    el.addEventListener("input", () => { typed[key] = el.value; error.hidden = true; });
    return h("div", { class: "tour-field" }, h("label", { for: el.id }, label), el);
  };
  const line = (placeholder) => h("textarea", { class: "sty-input", rows: "1", placeholder });
  const submit = h("button", { class: "sty-btn sty-btn--primary", type: "submit", form: "tour-first" }, "Make my notes");
  const form = h("form", { id: "tour-first", class: "tour-form", novalidate: true, onsubmit: async (e) => {
    e.preventDefault();
    submit.disabled = true;
    try {
      if (trial) answerFromTour(null); // for this one request, which only asks what the notes would be
      const asked = api.post("/api/tour/first", { ...typed, trial });
      if (trial) answerFromTour(answer);
      mine = { subject: typed.subject.trim(), ...await asked };
      Object.keys(typed).forEach((k) => { typed[k] = ""; });
      if (trial) own = ownShapes(mine.folder, mine.notes);
      else {
        startDone("folder");
        document.dispatchEvent(new CustomEvent("styli:notes-imported", { detail: mine.notes.map((n) => n.id) })); // the lists read again
      }
      go(after(step));
    } catch (err) {
      error.textContent = err?.code === "blank" ? "Give it a name and write something in at least one part." : "Your notes couldn't be made. Try again.";
      error.hidden = false;
      submit.disabled = false;
    }
  } },
  field("subject", "Name", h("input", { class: "sty-input", type: "text", maxlength: "100", autocomplete: "off", placeholder: "A course, a trip, a project" })),
  field("know", "What you know so far", line("The trams are old and steep")),
  field("do", "What needs doing", line("One thing on each line")),
  field("wonder", "What you want to find out", line("Is it warm in May?")),
  error,
  h("button", { class: "tour-link", type: "button", onclick: () => go(after(step)) }, "Look around with sample notes instead"));
  return { form, submit };
}

// Where the notes sit on the join step's chart, a 342 by 300 grid.
const SPOTS = [[74, 214], [168, 84], [270, 190]];

/** Which note a point on the chart is on, or -1: a finger's width round it. */
export const spotAt = (x, y, n) => SPOTS.slice(0, n).findIndex(([a, b]) => Math.hypot(a - x, b - y) < 34);

// The join step's chart: their notes, to be joined by drawing a line through them (or by clicking each in turn, or from
// the keyboard). Joining the last keeps them as a path.
let order = [];
const el = (tag, attrs) => { const e = document.createElementNS(SVG, tag); for (const [k, v] of Object.entries(attrs)) e.setAttribute(k, v); return e; };
function joinPage() {
  const notes = mine.notes;
  if (!joined) order = [];
  const pt = (i) => ({ x: SPOTS[i][0], y: SPOTS[i][1] });
  const line = el("path", { class: "join-line" });
  const loose = el("path", { class: "join-line is-loose" });
  const name = el("text", { class: "carved join-name", x: 171, y: 280, "text-anchor": "middle", "font-size": 22 });
  name.textContent = mine.subject;
  const svg = el("svg", { class: "tour-join", viewBox: "0 0 342 300", role: "group", "aria-label": "Your notes" });
  svg.append(line, loose);
  const stars = notes.map((n, i) => {
    const { x, y } = pt(i);
    const g = el("g", { class: "join-star", tabindex: "0", role: "button", "aria-pressed": "false" });
    const star = [...Array(8)].map((_, k) => { const r = k % 2 ? 5 : 14, a = (k * Math.PI) / 4; return `${(x + r * Math.sin(a)).toFixed(1)} ${(y - r * Math.cos(a)).toFixed(1)}`; });
    const label = el("text", { x, y: y < 100 ? y - 24 : y + 36, "text-anchor": "middle" });
    label.textContent = n.title;
    g.append(el("circle", { cx: x, cy: y, r: 30, class: "join-hit" }), el("path", { d: `M${star.join("L")}Z` }), label);
    g.addEventListener("keydown", (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); add(i); } });
    return g;
  });
  svg.append(...stars, name);
  const draw = () => {
    line.setAttribute("d", order.slice(1).map((b, k) => handTrail(pt(order[k]), pt(b))).join(""));
    stars.forEach((g, i) => { const on = order.includes(i); g.classList.toggle("is-on", on); g.setAttribute("aria-pressed", String(on)); });
    svg.classList.toggle("is-joined", joined);
  };
  const add = (i) => {
    if (joined || i < 0 || order.includes(i)) return;
    order.push(i);
    if (order.length === notes.length) { loose.setAttribute("d", ""); keep(); }
    draw();
  };
  const keep = async () => {
    joined = true;
    const text = layer.querySelector(".tour-body");
    try {
      if (!trial) await api.post("/api/tour/join", { title: mine.subject, notes: order.map((i) => notes[i].path) });
      text.textContent = say(steps[step].points[0][1]);
    } catch {
      joined = false;
      order = [];
      draw();
      text.textContent = "The path couldn't be saved. Draw it again, or go on without it.";
    }
  };
  const where = (e) => { const p = new DOMPoint(e.clientX, e.clientY).matrixTransform(svg.getScreenCTM().inverse()); return [p.x, p.y]; };
  svg.addEventListener("pointerdown", (e) => { const [x, y] = where(e); add(spotAt(x, y, notes.length)); svg.setPointerCapture(e.pointerId); });
  svg.addEventListener("pointermove", (e) => {
    if (!svg.hasPointerCapture(e.pointerId) || joined) return;
    const [x, y] = where(e);
    add(spotAt(x, y, notes.length));
    if (order.length && !joined) { const from = pt(order.at(-1)); loose.setAttribute("d", `M${from.x} ${from.y}L${x.toFixed(1)} ${y.toFixed(1)}`); }
  });
  const drop = () => loose.setAttribute("d", "");
  svg.addEventListener("pointerup", drop);
  svg.addEventListener("pointercancel", drop);
  draw();
  const page = h("div", { class: "tour-mesh-page" });
  page.append(svg);
  return page;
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

// One of the sample's own charts, for the syncing step's later points: strokes and words on the same grid, in the same wobble.
function chartPage(c) {
  const page = meshPage();
  const svg = page.querySelector("svg");
  svg.setAttribute("aria-label", c.alt);
  const pen = svg.querySelector("g");
  pen.replaceChildren(...c.strokes.map((s) => {
    let d = "";
    for (let i = 0; i < s.pts.length; i += 2) d += `${i ? "L" : "M"}${s.pts[i].toFixed(1)} ${s.pts[i + 1].toFixed(1)}`;
    const line = el("path", { class: "d", pathLength: 1, d, stroke: s.honey ? "var(--honey)" : "var(--ink)", "stroke-width": s.honey ? 2.2 : 2 });
    line.style.animationDelay = `${s.at}s`;
    return line;
  }));
  svg.querySelector(".f").replaceChildren(...c.labels.map((l) => {
    const t = el("text", { x: l.x, y: l.y, "text-anchor": "middle", "font-size": l.size, fill: { strong: "var(--ink)", muted: "var(--ink-muted)", honey: "var(--honey-text)" }[l.look] });
    t.textContent = l.text;
    return t;
  }));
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

// ---- the sample, as the screens read it ----

let theSample = null; // the sample's notes, folders and trash in the shapes the atrium's API gives them
let made = null; // the shapes answered from now: the sample's, or a trial's own
const ownShapes = (folder, notes) => ({ ...shapes({ library: notes.length ? [{ folder, notes: notes.map((n) => ({ name: n.title, kind: "markdown" })) }] : [], trash: [], nexus: { nodes: [], edges: [] } }), audire: { recordings: [] } });

/** The Markdown editor's tour opens this note, which is only ever here: the workspace remembers nothing of it. */
export const PRACTICE = "tour-practice";
const isPractice = (path) => path.startsWith("/api/notes/" + PRACTICE);
const PRACTICE_NOTE = `# Practice note

A Markdown note is **plain text** with a few marks in it, so any app can read it.

## What goes in one

- Lists, and to-dos you can tick
- [ ] Try the format bar
- [x] Open a note

> A quote stands out like this.

| Day | Plan |
| --- | --- |
| Friday | The tile museum |
`;

function answer(path, method) {
  if (method !== "GET") return null; // nothing is written while the sample shows
  if (isPractice(path)) {
    return path === "/api/notes/" + PRACTICE ? { id: PRACTICE, title: "Practice note", modified: new Date().toISOString(), tags: [], has_note: true, path: "Practice note.md", version: "1", text: PRACTICE_NOTE, files: [], history_enabled: true, conflict: false, notebook: false }
      : { recordings: [] }; // it has no recordings, related notes or versions
  }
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
    case "/api/audire": return made.audire;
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
  return { notes, folders, trash, nexus, audire: s.audire };
}
