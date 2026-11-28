// The app itself: the tab bar (a left rail on a wide window, a bar along the
// bottom on a phone, like the tablet's), the views and routing. app.js loads it
// once the browser is signed in (or on a device, whose page needs no sign-in).
import { api, ApiError } from "./api.js";
import { h, setChildren } from "./dom.js";
import { icon } from "./icons.js";
import { href, onRouteChange } from "./router.js";
import * as vault from "./views/vault.js";
import * as trash from "./views/trash.js";
import * as conflicts from "./views/conflicts.js";
import * as dashboard from "./views/dashboard.js";
import * as settings from "./views/settings.js";
import * as soon from "./views/soon.js";
import { attentionItems } from "./attention.js";

const app = document.getElementById("app");
const brand = h("a", { class: "brand", href: href.home(), "aria-label": "Styli, tabularium" },
  h("picture", {},
    h("source", { srcset: "/static/img/styli-mark-dark-bg.svg", media: "(prefers-color-scheme: dark)" }),
    h("img", { src: "/static/img/styli-mark-light-bg.svg", alt: "", width: "32", height: "32" })));
const pill = h("span", { class: "sty-pill", "aria-hidden": "true" });
const tabbar = h("nav", { class: "sty-bar tabbar", "aria-label": "Main" }, brand, pill);
const main = h("main", { id: "main", class: "main", tabindex: "-1" });
setChildren(app, tabbar, main);

let folders = [];
let route = { name: "home" };
let counts = { trash: 0, atrium: 0 };

// [tab, label, icon, where it goes, the routes that belong to it]
const TABS = [
  ["tabularium", "Tabularium", "library", href.home(), ["home", "folder", "note", "history"]],
  ["nexus", "Nexus", "nexus", href.nexus(), ["nexus"]],
  ["itinerarium", "Itinerarium", "itinerarium", href.itinerarium(), ["itinerarium"]],
  ["trash", "Trash", "trash", href.trash(), ["trash"]],
  ["atrium", "Atrium", "atrium", href.dashboard(), ["dashboard", "conflicts"]],
  ["settings", "Settings", "settings", href.settings(), ["settings"]],
];

const tabEls = new Map();
for (const [key, label, ic, to] of TABS) {
  const el = h("a", { class: "sty-tab", href: to, "data-tab": key }, icon(ic, 24), h("span", {}, label));
  tabEls.set(key, el);
  tabbar.append(el);
}

// Dropping notes on the Trash tab asks to delete them (the dialog still asks, so a slip loses nothing).
const trashTab = tabEls.get("trash");
trashTab.addEventListener("dragover", (e) => {
  if (![...e.dataTransfer.types].includes("application/x-styli-notes")) return;
  e.preventDefault();
  e.dataTransfer.dropEffect = "move";
  trashTab.classList.add("is-drop");
});
trashTab.addEventListener("dragleave", () => trashTab.classList.remove("is-drop"));
trashTab.addEventListener("drop", (e) => {
  trashTab.classList.remove("is-drop");
  const raw = e.dataTransfer.getData("application/x-styli-notes");
  if (!raw) return;
  e.preventDefault();
  try {
    document.dispatchEvent(new CustomEvent("styli:trash-drop", { detail: JSON.parse(raw).filter((x) => typeof x === "string") }));
  } catch { /* not ours */ }
});

// The honey pill slides to the tab that is open.
let pillPlaced = false;
function movePill() {
  const active = tabbar.querySelector(".sty-tab.is-active");
  if (!active) { pill.style.opacity = "0"; return; }
  pill.style.opacity = "1";
  pill.style.width = active.offsetWidth + "px";
  pill.style.height = active.offsetHeight + "px";
  pill.style.transition = pillPlaced ? "" : "none"; // the first placement does not slide in from the corner
  pill.style.transform = `translate(${active.offsetLeft}px, ${active.offsetTop}px)`;
  if (!pillPlaced) requestAnimationFrame(() => { pill.style.transition = ""; });
  pillPlaced = true;
}
window.addEventListener("resize", movePill);
document.fonts?.ready.then(movePill);

function drawTabs() {
  const here = TABS.find((t) => t[4].includes(route.name))?.[0];
  for (const [key, label] of TABS.map((t) => [t[0], t[1]])) {
    const el = tabEls.get(key);
    el.classList.toggle("is-active", key === here);
    if (key === here) el.setAttribute("aria-current", "page"); else el.removeAttribute("aria-current");
    el.querySelector(".sty-tab-badge")?.remove();
    const n = key === "trash" ? counts.trash : key === "atrium" ? counts.atrium : 0;
    if (n) {
      el.append(h("span", { class: "sty-tab-badge", "aria-hidden": "true" }, n > 99 ? "99+" : String(n)));
      el.setAttribute("aria-label", `${label}, ${n} ${key === "trash" ? (n === 1 ? "item" : "items") : (n === 1 ? "thing needs" : "things need") + " your attention"}`);
    } else {
      el.removeAttribute("aria-label");
    }
  }
  movePill();
}

// The Atrium tab shows how many things on the atrium need a decision, and how
// many notes are flagged after a merge.
let attentionCount = 0;
let conflictCount = 0;
const setAtrium = () => { counts.atrium = attentionCount + conflictCount; drawTabs(); };
async function refreshAttention() {
  try {
    const [status, missing] = await Promise.all([api.get("/api/status"), api.get("/api/missing")]);
    attentionCount = attentionItems({ run: status.last_maid_run, missing: missing.missing, failed: status.failed_commits, recovery: status.recovery }).length;
    setAtrium();
  } catch {
    // keep the old number; the dashboard shows the real error if there is one
  }
}
document.addEventListener("attention-changed", refreshAttention);
document.addEventListener("attention-count", (e) => {
  if (e.detail !== attentionCount) { attentionCount = e.detail; setAtrium(); }
});
setInterval(() => { if (document.visibilityState === "visible") refreshAttention(); }, 60000);

async function refreshTrashCount() {
  try {
    counts.trash = (await api.get("/api/trash")).trash.length;
    drawTabs();
  } catch {
    // leave the old number; the trash screen shows the real error if there is one
  }
}
document.addEventListener("trash-changed", () => { refreshTrashCount(); refreshAttention(); }); // recovery candidates count as attention

async function refreshConflictCount() {
  try {
    conflictCount = (await api.get("/api/conflicts")).conflicts.length;
    setAtrium();
  } catch {
    // leave the old number; the Conflicts screen shows the real error
  }
}
document.addEventListener("conflicts-refresh", refreshConflictCount);
document.addEventListener("conflicts-changed", (e) => { conflictCount = e.detail; setAtrium(); });
setInterval(() => { if (document.visibilityState === "visible") refreshConflictCount(); }, 60000);

function simpleView(...children) {
  main.classList.remove("main--bleed");
  document.title = "Styli";
  setChildren(main, ...children);
}

function drawMain() {
  if (route.name === "home" || route.name === "folder" || route.name === "note" || route.name === "history") {
    main.classList.add("main--bleed");
    if (main.firstChild !== vault.element) setChildren(main, vault.element);
    vault.show(route);
    return;
  }
  switch (route.name) {
    case "trash":
      simpleView(trash.element);
      return trash.show();
    case "nexus":
      return simpleView(soon.view("Nexus", "Your notes as a map of links will live here."));
    case "itinerarium":
      return simpleView(soon.view("Itinerarium", "Paths through your notes will live here."));
    case "conflicts":
      simpleView(conflicts.element);
      return conflicts.show();
    case "dashboard":
      simpleView(dashboard.element);
      return dashboard.show();
    case "settings":
      simpleView(settings.element);
      return settings.show();
    default:
      return simpleView(h("div", { class: "empty" }, h("h2", {}, "Nothing here"), h("p", {}, "That page doesn't exist. Use the tabs to find your notes.")));
  }
}

async function refreshFolders() {
  try {
    folders = (await api.get("/api/folders")).folders;
    document.dispatchEvent(new CustomEvent("folders-changed"));
  } catch (err) {
    if (!(err instanceof ApiError)) throw err;
    // The note list shows its own error with a retry button; the tabs just keep what they had.
  }
}

vault.init({ refreshFolders, folders: () => folders });
trash.init({ refreshFolders, folders: () => folders });
dashboard.init({ refreshFolders });

// Moving away from a note first saves it. If it can't be saved, the person
// stays where they are with their text intact, and the address goes back.
let firstRoute = true;
let routeSeq = 0;
let shownHash = location.hash;
onRouteChange(async (r) => {
  const seq = ++routeSeq;
  const allowed = (await vault.canLeave(r)) && (await settings.canLeave(r));
  if (seq !== routeSeq) return; // the person already went somewhere else
  if (!allowed) {
    history.replaceState(null, "", shownHash || "#/");
    return;
  }
  shownHash = location.hash;
  route = r;
  drawTabs();
  drawMain();
  if (!firstRoute) main.focus({ preventScroll: true });
  firstRoute = false;
});
refreshFolders();
refreshTrashCount();
refreshConflictCount();
refreshAttention();
