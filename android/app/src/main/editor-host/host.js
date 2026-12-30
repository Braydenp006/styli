// The tablet's editor page: the web UI's editor, format bar and settings menu, with the app handing it the text
// (Styli.load) and taking every save (Styli.save). It has no other way to reach the device, and no network.
import { createEditor } from "/static/vendor/editor/styli-editor.js";
import { h } from "/static/js/dom.js";
import { icon, pathIcon } from "/static/js/icons.js";
import { showMenu, closeMenu } from "/static/js/menu.js";
import { createFormatBar } from "/static/js/formatbar.js";
import { renderHtml } from "/static/js/rendermd.js";
import { loadMdSettings, saveMdSettings, mdMenuItems, MD_DEFAULTS, PAGE_WIDTHS } from "/static/js/mdsettings.js";

const settings = () => ({ ...MD_DEFAULTS, ...loadMdSettings() });
let dirty = false;
let timer = null;
let blocked = false; // the file changed elsewhere and the person has not chosen yet: nothing is written
let ed;
let reading = false; // the Read view is showing: the text is rendered, not edited

const status = h("span", { class: "status", role: "status", "aria-live": "polite" });
const notice = document.getElementById("notice");
const fmt = createFormatBar(() => ed);

const modeBtns = [["document", "edit", "Document"], ["markdown", "newnote", "Markdown"], ["preview", "eye", "Read"]].map(([m, ic, label]) =>
  h("button", { type: "button", "data-mode": m, onclick: () => setMode(m) }, icon(ic, 16), label));
// On a phone (DESIGN.md, iPhone layout) the views move into the menu, a small arrow at the bottom left opens the app's
// folders (where the app offers them), and the format bar floats above the keyboard while typing.
const phone = window.matchMedia("(max-width: 600px)");
const menuIcon = () => "menu";
const menuBtn = h("button", { class: "sty-icon-btn", type: "button", "aria-label": "Editor settings", "aria-haspopup": "menu", "aria-expanded": "false" }, icon(menuIcon(), 24));
menuBtn.addEventListener("pointerdown", (e) => e.preventDefault());
menuBtn.addEventListener("mousedown", (e) => e.preventDefault());
const viewItems = () => {
  const shown = reading ? "preview" : settings().mode === "markdown" ? "markdown" : "document";
  return [{ heading: "View" }, ...modeBtns.map((b) => ({ label: b.textContent, icon: b.dataset.mode === "preview" ? "eye" : b.dataset.mode === "markdown" ? "newnote" : "edit",
    checked: b.dataset.mode === shown, onSelect: () => setMode(b.dataset.mode) })), { separator: true }];
};
menuBtn.addEventListener("click", () => {
  if (menuBtn.getAttribute("aria-expanded") === "true") { closeMenu(); return; }
  menuBtn.setAttribute("aria-expanded", "true");
  menuBtn.replaceChildren(icon("close", 24));
  const items = mdMenuItems((patch) => { saveMdSettings(patch); ed.setSettings(patch); paint(); });
  showMenu(phone.matches ? [...viewItems(), ...items] : items, { anchor: menuBtn, keepFocus: true, columns: 2, onClose: () => {
    menuBtn.setAttribute("aria-expanded", "false");
    menuBtn.replaceChildren(icon(menuIcon(), 24));
  } });
});
// The app's folder panel, to move about quickly (the iPhone app offers it; the tablet's page has no Styli.folders).
const foldersBtn = typeof Styli.folders === "function"
  ? h("button", { class: "folders-btn", type: "button", "aria-label": "Folders", onclick: () => Styli.folders() }, icon("chevron", 20))
  : null;
// A recording in flight (Audire) shows as a mic beside the settings menu, not a bar over the editing bar: the app
// pushes every change (window.styliRecording) and the taps go back through Styli.recPause()/recStop(). Where the app
// offers no recording bridge (the tablet keeps its own bar), the mic never shows. Collapsed it is only the icon —
// red while it hears, muted while paused — and open it adds pause, stop and the attach tap in one row, the words
// heard wrapped underneath, a handle that makes those words taller and a drag that moves the card anywhere.
//
// Speak (where the app offers Styli.speak) records what the person says into this note; the app has it written up and
// hands it to window.styliSpoken, which puts it where they were. The same mic shows it while they talk.
const speakBtn = typeof Styli.speak === "function"
  ? h("button", { class: "sty-icon-btn", type: "button", "aria-label": "Speak into this note", title: "Speak into this note",
      onclick: () => { if (!save() && !blocked) { setStatus("Not saved yet", true); return; } Styli.speak(JSON.stringify(ed.speakHere())); } },
      pathIcon("M12 2.5l3.5 2v7.5L12 15l-3.5-3V4.5zM5 10.5c0 4 3 7.5 7 7.5s7-3.5 7-7.5M12 18v3.5", 20))
  : null;
// Puts in what was said ({ text, rows, items, why } from the core) and saves it. True only once it is in the file, so
// the app keeps the words until then.
window.styliSpoken = (add, place) => {
  if (!ed) return false;
  if (reading) setMode(settings().mode); // back to the text, to show it going in
  ed.putSpoken(add, place, (block, rows) => Styli.addRows(block, JSON.stringify(rows)));
  dirty = true;
  const kept = save();
  if (add.why && !blocked) say(add.why);
  return kept;
};
// A sentence for the person over the note, until they close it.
function say(text) {
  notice.replaceChildren(h("span", { class: "grow", role: "status" }, text), h("button", { type: "button", onclick: () => { notice.hidden = true; } }, "Close"));
  notice.hidden = false;
}
let rec = null; // { starting, paused, live } while a recording runs
let recOpen = false;
let recShape = ""; // what the open card holds (starting, attach, attached): the card is rebuilt when it changes
let recPos = null; // { left, top } once dragged, kept across drawRec() and cleared when the recording ends
let recLiveH = 0; // the transcription height dragged out, 0 until the person resizes it
let recFollow = true; // the transcription follows the newest words until the person scrolls it back
const recClamp = (v, lo, hi) => Math.min(Math.max(v, lo), Math.max(lo, hi));
const recPausePath = () => (rec?.paused ? "M8.5 5.5v13l10 -6.5z" : "M9 6v12M15 6v12");
const recPauseLabel = () => (rec?.paused ? "Resume recording" : "Pause recording");
const recBtn = typeof Styli.recording === "function"
  ? h("button", { class: "sty-icon-btn rec-btn", type: "button", "aria-label": "Recording", "aria-haspopup": "dialog",
      onclick: () => { recOpen = !recOpen; drawRec(); } }, icon("audire", 20))
  : null;
const recCard = h("div", { class: "rec-card", role: "group", "aria-label": "Recording", hidden: true });
window.styliRecording = (s) => {
  rec = s && s.on ? s : null;
  if (s?.busy) setStatus(s.busy); else if (!rec && status.dataset.busy) setStatus("");
  status.dataset.busy = s?.busy ? "1" : "";
  if (!rec) { recOpen = false; recShape = ""; recPos = null; recLiveH = 0; recFollow = true; }
  drawRec();
};
if (recBtn) { recBtn.hidden = true; }
function drawRec() {
  if (!recBtn) return;
  recBtn.hidden = !rec;
  if (speakBtn) { speakBtn.hidden = !!rec; speakBtn.disabled = !!status.dataset.busy; }
  recBtn.classList.toggle("is-on", !!rec && !rec.starting && !rec.paused);
  recBtn.setAttribute("aria-expanded", String(recOpen));
  recBtn.setAttribute("aria-label", !rec ? "Recording" : rec.starting ? "Starting a recording"
    : recOpen ? "Hide the recording controls" : "Recording: show the controls");
  recCard.hidden = !(rec && recOpen);
  if (!rec || !recOpen) return;
  placeRec();
  if (rec.starting) { recShape = ""; recCard.replaceChildren(h("span", { class: "rec-skel" }, "Starting a recording")); return; }
  const attach = !!rec.canAttach && typeof Styli.recAttach === "function";
  const shape = `${attach}|${!!rec.attached}`;
  if (shape === recShape && recCard.querySelector(".rec-row")) { updateRec(); return; }
  recShape = shape;
  buildRec(attach);
}

// Where the card sits: under the bar's right side until it is dragged, then exactly where it was let go.
function placeRec() {
  recCard.style.right = recPos ? "auto" : "";
  recCard.style.left = recPos ? `${recPos.left}px` : "";
  recCard.style.top = `${recPos ? recPos.top : document.getElementById("bar").getBoundingClientRect().bottom + 8}px`;
}

// Pause, stop and the attach tap in one row, the words heard underneath, and the handle that makes them taller.
function buildRec(attach) {
  const live = h("div", { class: "rec-live" }, rec.live || "");
  live.hidden = !rec.live && !recLiveH;
  if (recLiveH) live.style.height = `${recLiveH}px`;
  live.addEventListener("scroll", () => { recFollow = live.scrollTop + live.clientHeight >= live.scrollHeight - 24; });
  const resize = h("div", { class: "rec-resize", role: "separator", "aria-label": "Resize transcription" });
  resize.addEventListener("pointerdown", (e) => startResize(e, live));
  const row = h("div", { class: "rec-row" }, ...[
    h("button", { class: "sty-icon-btn rec-pause", type: "button", "aria-label": recPauseLabel(), "data-paused": String(!!rec.paused),
      onclick: () => Styli.recPause() }, pathIcon(recPausePath(), 18)),
    h("button", { class: "sty-icon-btn rec-stop", type: "button", "aria-label": "Stop recording",
      onclick: () => Styli.recStop() }, pathIcon("M7.5 7.5h9v9h-9z", 18)),
    // The recording in flight is another note's and the app offers the tap: it can be attached to the note open here.
    attach ? h("button", { class: "rec-attach", type: "button", onclick: () => Styli.recAttach() }, "Attach to this note")
      : rec.attached ? h("div", { class: "rec-attached" }, "Attached") : null,
  ].filter(Boolean));
  recCard.replaceChildren(row, live, resize);
  if (rec.live) live.scrollTop = live.scrollHeight; // the words heard so far start at the newest line
}

// A tick only rewrites the words themselves, so a drag or a resize in progress is not thrown away with the card.
function updateRec() {
  const live = recCard.querySelector(".rec-live");
  const text = rec.live || "";
  if (live && live.textContent !== text) {
    live.textContent = text;
    live.hidden = !text && !recLiveH;
    if (!live.hidden && recFollow) live.scrollTop = live.scrollHeight;
  }
  const pauseBtn = recCard.querySelector(".rec-pause");
  if (pauseBtn && pauseBtn.dataset.paused !== String(!!rec.paused)) {
    pauseBtn.dataset.paused = String(!!rec.paused);
    pauseBtn.setAttribute("aria-label", recPauseLabel());
    pauseBtn.replaceChildren(pathIcon(recPausePath(), 18));
  }
}

// Dragging the handle under the words makes them taller — 48px up to what still fits under the card's top edge —
// and the size stays while the card is open.
function startResize(e, live) {
  if (e.button) return;
  e.preventDefault();
  const handle = e.currentTarget;
  handle.setPointerCapture?.(e.pointerId);
  const startY = e.clientY;
  const startH = live.hidden ? 48 : live.getBoundingClientRect().height;
  const cardTop = recCard.getBoundingClientRect().top;
  const move = (ev) => {
    const room = Math.max(48, Math.min(360, window.innerHeight - cardTop - 96));
    recLiveH = Math.round(recClamp(startH + ev.clientY - startY, 48, room));
    live.hidden = false;
    live.style.height = `${recLiveH}px`;
  };
  const end = () => {
    handle.removeEventListener("pointermove", move);
    handle.removeEventListener("pointerup", end);
    handle.removeEventListener("pointercancel", end);
  };
  handle.addEventListener("pointermove", move);
  handle.addEventListener("pointerup", end);
  handle.addEventListener("pointercancel", end);
}

// The whole card, minus its buttons and the handle, is a drag surface: it goes anywhere that keeps it on screen.
function startDrag(e) {
  if (e.button || e.target.closest("button, .rec-resize")) return;
  const live = e.target.closest(".rec-live");
  if (live && live.scrollHeight > live.clientHeight) return;
  const r = recCard.getBoundingClientRect();
  const gripX = e.clientX - r.left;
  const gripY = e.clientY - r.top;
  e.preventDefault();
  recCard.setPointerCapture?.(e.pointerId);
  const move = (ev) => {
    recPos = {
      left: recClamp(ev.clientX - gripX, 8, window.innerWidth - r.width - 8),
      top: recClamp(ev.clientY - gripY, 8, window.innerHeight - r.height - 8),
    };
    placeRec();
  };
  const end = () => {
    recCard.removeEventListener("pointermove", move);
    recCard.removeEventListener("pointerup", end);
    recCard.removeEventListener("pointercancel", end);
  };
  recCard.addEventListener("pointermove", move);
  recCard.addEventListener("pointerup", end);
  recCard.addEventListener("pointercancel", end);
}
document.getElementById("bar").append(
  h("button", { class: "sty-icon-btn", type: "button", "aria-label": "Close and go back", onclick: () => leave() }, icon("back", 22)),
  h("div", { class: "titles" }, typeof Styli.rename === "function"
    // A tap on the name renames the note (where the app offers it): the text is saved first.
    ? h("h1", { role: "button", tabindex: "0", title: "Rename", style: "cursor: pointer",
        onclick: () => { if (save()) Styli.rename(); else if (!blocked) setStatus("Not saved yet", true); } }, Styli.title())
    : h("h1", {}, Styli.title())),
  h("div", { class: "seg", role: "group", "aria-label": "View" }, modeBtns), status, menuBtn);
if (recBtn) {
  // Into the bar beside the settings menu, now that the append above has put menuBtn there (before() on a
  // detached node does nothing), and the state asked for: a recording already running as the page opened.
  menuBtn.before(recBtn);
  if (speakBtn) menuBtn.before(speakBtn);
  document.body.append(recCard);
  recCard.addEventListener("pointerdown", startDrag);
  const s = Styli.recording();
  if (s && s.on) { rec = s; drawRec(); }
}
if (foldersBtn) document.body.append(foldersBtn);
// A phone's way to put the keyboard away while it is up, floating above the format bar on the right.
const kbBtn = h("button", { class: "kb-dismiss-btn", type: "button", "aria-label": "Hide keyboard", onclick: () => { ed?.view?.contentDOM?.blur(); document.activeElement?.blur?.(); } }, pathIcon("M4 6h16a1 1 0 0 1 1 1v7a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1zM7 9h1M11 9h2M16 9h1M8 12h8M9 18l3 3 3-3", 20));
document.body.append(kbBtn);
document.getElementById("bar").after(fmt.element);

// Where the parts the editor's mini tour points at are, as [left, top, width, height] (MiniTour.swift, MiniTour.kt); a part
// that isn't showing is left out.
window.styliSpots = () => {
  const out = {};
  const mark = (id, ...els) => {
    const r = els.map((el) => el?.getBoundingClientRect()).find((b) => b?.width > 0);
    if (r) out[id] = [r.left, r.top, r.width, r.height];
  };
  mark("md.modes", document.querySelector("#bar .seg"), menuBtn);
  if (!phone.matches) mark("md.format", fmt.element); // on a phone it comes up with the keyboard
  mark("md.back", document.querySelector("#bar button"));
  return JSON.stringify(out);
};

// The floating format bar: shown while the text has the focus, and kept just above the keyboard, which shrinks the
// visual viewport and not the page.
const editorEl = document.getElementById("editor");
const typing = () => phone.matches && (editorEl.contains(document.activeElement) || fmt.element.contains(document.activeElement));
function placeFmt() {
  fmt.element.classList.toggle("is-floating", phone.matches);
  fmt.element.classList.toggle("is-up", typing() && !reading);
  foldersBtn?.classList.toggle("is-hidden", typing()); // the format bar sits there while typing
  kbBtn.classList.toggle("is-up", typing() && !reading);
  // How much of the page the keyboard covers. The page can be resized for the keyboard too (the app's view shrinking),
  // and then the visual viewport already ends at the keyboard: never lift by more than the space actually under it.
  const vv = window.visualViewport;
  const under = vv ? Math.max(0, Math.min(window.innerHeight - vv.height - vv.offsetTop, window.innerHeight * 0.6)) : 0;
  fmt.element.style.transform = phone.matches ? `translateY(${-under}px)` : "";
  // The down button sits right on top of the bar, joined to it.
  const lift = fmt.element.offsetHeight + 8 - 1;
  kbBtn.style.transform = phone.matches ? `translateY(${-(under + lift - 8)}px)` : "";
}
// The keyboard and the page's own size settle in separate events, in either order: place the bar again once both have.
let placing = 0;
function placeSoon() { placeFmt(); cancelAnimationFrame(placing); placing = requestAnimationFrame(() => requestAnimationFrame(placeFmt)); }
document.addEventListener("focusin", placeFmt);
document.addEventListener("focusout", () => setTimeout(placeFmt, 0)); // a tap on the bar moves the focus back at once
window.visualViewport?.addEventListener("resize", placeSoon);
window.visualViewport?.addEventListener("scroll", placeSoon);
window.addEventListener("resize", placeSoon);
phone.addEventListener("change", placeFmt);

// A new, empty note starts with its title line: what is typed there names the note (the app renames it on the way out).
const loaded = Styli.load();
const fresh = loaded === "";
ed = createEditor(document.getElementById("editor"), {
  doc: fresh ? "# " : loaded,
  settings: { ...settings(), docMode: settings().mode !== "markdown" },
  onState: (st) => fmt.update(st),
  onChange: () => { dirty = true; if (!blocked) { setStatus("Unsaved changes"); clearTimeout(timer); timer = setTimeout(() => save(), 1500); } },
  onSave: () => save(),
});

function setStatus(text, error = false) { status.textContent = text; status.classList.toggle("is-error", error); }

// Returns true if nothing is waiting to be written.
function save(force = false) {
  clearTimeout(timer);
  if (!dirty) return true;
  if (blocked && !force) return false;
  const r = Styli.save(ed.getText(), force);
  if (r === "ok") { dirty = false; blocked = false; notice.hidden = true; setStatus("Saved"); return true; }
  if (r === "changed") { conflict(); return false; }
  setStatus("Not saved: " + r, true);
  return false;
}

// The file was changed somewhere else since this was opened. The person's text stays; nothing is written until they choose.
function conflict() {
  blocked = true;
  setStatus("Changed elsewhere", true);
  const theirs = Styli.theirs();
  notice.replaceChildren(
    h("span", { class: "grow" }, theirs === null ? "This file was moved or deleted somewhere else. Your text is kept here." : "This file was changed somewhere else. Your text is kept here and nothing was overwritten."),
    theirs === null ? null : h("button", { type: "button", onclick: () => { const t = Styli.useTheirs(); if (t !== null) { ed.setText(t); dirty = false; blocked = false; notice.hidden = true; setStatus("Their version"); } } }, "Use their version"),
    h("button", { type: "button", onclick: () => save(true) }, theirs === null ? "Save mine here again" : "Save mine anyway (keeps theirs as a copy)"));
  notice.hidden = false;
}

function setMode(m) {
  if (m === "preview") {
    reading = true;
    renderHtml(document.getElementById("read"), Styli.render(ed.getText()));
    paint();
    return;
  }
  reading = false;
  saveMdSettings({ mode: m });
  ed.setSettings({ docMode: m !== "markdown" });
  paint();
  ed.focus();
}

// Page width and which view is showing.
function paint() {
  const s = settings();
  const shown = reading ? "preview" : s.mode === "markdown" ? "markdown" : "document";
  for (const b of modeBtns) b.setAttribute("aria-pressed", String(b.dataset.mode === shown));
  document.getElementById("editor").hidden = reading;
  document.getElementById("read").hidden = !reading;
  fmt.element.hidden = reading;
  placeFmt();
  for (const id of ["editor", "read"]) document.getElementById(id).style.maxWidth = PAGE_WIDTHS[s.pageWidth] || "none";
}

// A recording's time in the note ("[0:44](Dec%2021%2004.11.opus#t=44)", as Audire writes them): a tap plays that
// recording from there, in the app's player, instead of moving the cursor into the link. As audire.js's timeLink.
function timeAt(target) {
  if (typeof Styli.playAt !== "function") return null;
  const el = target?.closest?.(".cm-link[data-url], #read a[href]");
  if (!el) return null;
  const m = /^(?:\.\/)?([^/?#]+\.opus)#t=([0-9]+(?:\.[0-9]+)?)$/i.exec(el.getAttribute("data-url") ?? el.getAttribute("href") ?? "");
  if (!m) return null;
  let audio = m[1];
  try { audio = decodeURIComponent(audio); } catch { /* keep it as written */ }
  return { audio, seconds: Number(m[2]) };
}
let touch = null; // where a touch on a time began, so a scroll that starts there is not taken for a tap
let tapped = 0;
function playTime(e, t) {
  e.preventDefault();
  e.stopPropagation();
  if (Date.now() - tapped < 600) return; // the mouse events a touch makes come after it
  tapped = Date.now();
  Styli.playAt(t.audio, t.seconds);
}
document.addEventListener("touchstart", (e) => {
  touch = timeAt(e.target) && e.touches.length === 1 ? { x: e.touches[0].clientX, y: e.touches[0].clientY } : null;
}, { capture: true, passive: true });
document.addEventListener("touchend", (e) => {
  const t = touch && timeAt(e.target);
  const c = e.changedTouches[0];
  if (t && c && Math.hypot(c.clientX - touch.x, c.clientY - touch.y) < 10) playTime(e, t);
  touch = null;
}, { capture: true });
document.addEventListener("mousedown", (e) => { const t = e.button === 0 && timeAt(e.target); if (t) playTime(e, t); }, true);
document.addEventListener("click", (e) => { if (timeAt(e.target)) { e.preventDefault(); e.stopPropagation(); } }, true);

// Leaving (the back button or the system's back): save first, and stay if that fails so nothing typed is lost.
function leave() {
  if (save()) Styli.close(); else if (!blocked) setStatus("Not saved yet", true);
}
window.styliLeave = leave;
// Switching apps or going home must not lose typing.
document.addEventListener("visibilitychange", () => { if (document.hidden) save(); });
window.addEventListener("pagehide", () => save());
paint();
if (fresh) ed.view.dispatch({ selection: { anchor: ed.view.state.doc.length } }); // the cursor after "# ", ready for the title
ed.focus();

