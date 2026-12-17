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
// red while it hears, muted while paused — and open it adds pause, stop and the last words heard.
let rec = null; // { starting, paused, live } while a recording runs
let recOpen = false;
const recBtn = typeof Styli.recording === "function"
  ? h("button", { class: "sty-icon-btn rec-btn", type: "button", "aria-label": "Recording", "aria-haspopup": "dialog",
      onclick: () => { recOpen = !recOpen; drawRec(); } }, icon("audire", 20))
  : null;
const recCard = h("div", { class: "rec-card", role: "group", "aria-label": "Recording", hidden: true });
window.styliRecording = (s) => { rec = s && s.on ? s : null; if (!rec) recOpen = false; drawRec(); };
if (recBtn) { recBtn.hidden = true; }
function drawRec() {
  if (!recBtn) return;
  recBtn.hidden = !rec;
  recBtn.classList.toggle("is-on", !!rec && !rec.starting && !rec.paused);
  recBtn.setAttribute("aria-expanded", String(recOpen));
  recBtn.setAttribute("aria-label", !rec ? "Recording" : rec.starting ? "Starting a recording"
    : recOpen ? "Hide the recording controls" : "Recording: show the controls");
  recCard.hidden = !(rec && recOpen);
  if (!rec || !recOpen) return;
  recCard.style.top = `${document.getElementById("bar").getBoundingClientRect().bottom + 8}px`;
  recCard.replaceChildren(...(rec.starting
    ? [h("span", { class: "rec-skel" }, "Starting a recording")]
    : [h("div", { class: "rec-row" },
        h("button", { class: "sty-icon-btn", type: "button", "aria-label": rec.paused ? "Resume recording" : "Pause recording",
          onclick: () => Styli.recPause() }, pathIcon(rec.paused ? "M8.5 5.5v13l10 -6.5z" : "M9 6v12M15 6v12", 18)),
        h("button", { class: "sty-icon-btn rec-stop", type: "button", "aria-label": "Stop recording",
          onclick: () => Styli.recStop() }, pathIcon("M7.5 7.5h9v9h-9z", 18)),
        h("span", { class: "rec-live", title: rec.live || "" }, rec.live || "")),
      // The recording in flight is another note's and the app offers the tap: it can be attached to the note open here.
      rec.canAttach && typeof Styli.recAttach === "function"
        ? h("button", { class: "rec-attach", type: "button", onclick: () => Styli.recAttach() }, "Attach to this note")
        : rec.attached ? h("div", { class: "rec-attached" }, "Attached to this note") : null]).filter(Boolean));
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
  document.body.append(recCard);
  const s = Styli.recording();
  if (s && s.on) { rec = s; drawRec(); }
}
if (foldersBtn) document.body.append(foldersBtn);
// A phone's way to put the keyboard away while it is up, floating above the format bar on the right.
const kbBtn = h("button", { class: "kb-dismiss-btn", type: "button", "aria-label": "Hide keyboard", onclick: () => { ed?.view?.contentDOM?.blur(); document.activeElement?.blur?.(); } }, pathIcon("M4 6h16a1 1 0 0 1 1 1v7a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1zM7 9h1M11 9h2M16 9h1M8 12h8M9 18l3 3 3-3", 20));
document.body.append(kbBtn);
document.getElementById("bar").after(fmt.element);

// The floating format bar: shown while the text has the focus, and kept just above the keyboard, which shrinks the
// visual viewport and not the page.
const editorEl = document.getElementById("editor");
const typing = () => phone.matches && (editorEl.contains(document.activeElement) || fmt.element.contains(document.activeElement));
function placeFmt() {
  fmt.element.classList.toggle("is-floating", phone.matches);
  fmt.element.classList.toggle("is-up", typing() && !reading);
  foldersBtn?.classList.toggle("is-hidden", typing()); // the format bar sits there while typing
  kbBtn.classList.toggle("is-up", typing() && !reading);
  const vv = window.visualViewport;
  const under = vv ? Math.max(0, window.innerHeight - vv.height - vv.offsetTop) : 0;
  fmt.element.style.transform = phone.matches ? `translateY(${-under}px)` : "";
  kbBtn.style.transform = phone.matches ? `translateY(${-under}px)` : "";
}
document.addEventListener("focusin", placeFmt);
document.addEventListener("focusout", () => setTimeout(placeFmt, 0)); // a tap on the bar moves the focus back at once
window.visualViewport?.addEventListener("resize", placeFmt);
window.visualViewport?.addEventListener("scroll", placeFmt);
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

