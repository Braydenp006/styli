// The open note: reading it, editing it, saving it, and its menu.
//
// The rule that shapes this file: never lose what someone typed. The text in
// the editor is only replaced when it has been saved or the person chose to
// replace it, a failed save leaves it exactly where it is, and leaving a note
// first saves it (and stays put if that does not work).
import { api, ApiError } from "../api.js";
import { h, setChildren } from "../dom.js";
import { href } from "../router.js";
import { renderMarkdown } from "../render.js";
import { renderHtml } from "../rendermd.js";
import { relativeTime, fullDate } from "../time.js";
import { UserError } from "../dialogs.js";
import { titleOf } from "../names.js";
import { parseMarkers, clashCount, resolveClash } from "../markers.js";
import { loadMdSettings, saveMdSettings, mdMenuItems, MD_DEFAULTS, PAGE_WIDTHS } from "../mdsettings.js";
import { icon } from "../icons.js";
import { showMenu, closeMenu } from "../menu.js";
import { createFormatBar } from "../formatbar.js";
import { showToast } from "../toast.js";
import { crumbs } from "../folders.js";
import { editorKeyMap } from "../editorkeys.js";
import { moveNoteDialog, trashNoteDialog } from "../noteactions.js";
import { notebookView, exportHref, convertProgressText, convertPollDelay, convertOutcome, convertReason, nextLockValue, nextPinValue, profileOptions, folderLabel, relatedPanel, relatedReasonText } from "./notebook.js";
import { createSidePanel } from "./sidepanel.js";
import { splitCards, joinCards } from "../cardlogic.js";
import { createAudireStrip } from "./audirenote.js";
import { startRecording, canRecordHere } from "../audire.js";
import { sumUp, noteLink } from "../sumup.js";
import { isPdfName } from "./pdfview.js";

const AUTOSAVE_MS = 1500;
let editorMod = null; // the shared Markdown editor, loaded on first use
let pickerSeq = 0; // keeps each "Kind of notebook" select's label pointing at its own select
let hintSeq = 0; // gives each hidden hint its own id, so aria-describedby points at the hint beside its control

// The hint sentences of the pin button and the kind select: a tooltip and a hidden line, not text under the control.
const PIN_HINT = "The AI never moves a notebook that is kept here. Moving it yourself keeps it too.";
const PROFILE_HINT = "Changes how the reader is told to read the next pages. Pages already read are not read again.";

// host is the list view, which the note pane tells about changes:
//   host.folders()               the folder names, for suggestions
//   host.listHref()              where "← Notes" goes
//   host.noteChanged(id, patch)  a title or time changed
//   host.noteMoved(id)           moved: refresh the list and sidebar
//   host.noteTrashed({ id, title, local })   moved to the trash (local: from this device only)
export function createNotePane(host) {
  const backLink = () => h("a", { class: "back-link", href: host.listHref() }, icon("back", 18), "Notes");
  const pane = h("article", { class: "vault-note" });
  let cur = null; // the open note's state, or null
  let loadSeq = 0;
  let pendingPage = 0; // the page a notebook still loading is to open at

  // Where a note's text lives: a notebook keeps its Markdown apart from its ink.
  const textUrl = (c) => `/api/notes/${encodeURIComponent(c.id)}${c.notebook ? "/markdown" : ""}`;
  // Typed text that is not saved yet (a notebook with no editor has none).
  const isNoteDirty = (c) => !!c.ed && (c.draft !== c.text || !!c.inflight || c.conflict);

  function cleanupCur() {
    if (!cur) return;
    stopConvertPoll(cur);
    cur.paneObserver?.disconnect();
    cur.els?.audire?.destroy();
  }

  // ---- opening ----

  async function open(id, { edit = false } = {}) {
    if (cur && cur.id === id) {
      if (edit && (!cur.notebook || (cur.nbView === "markdown" && cur.ed))) setMode(cur, "edit");
      return;
    }
    const seq = ++loadSeq;
    cleanupCur();
    cur = null;
    document.title = "Styli";
    setChildren(pane, backLink(), h("p", { class: "view-sub", role: "status" }, "Loading…"));
    let note;
    try {
      note = await api.get("/api/notes/" + encodeURIComponent(id));
    } catch (err) {
      if (seq === loadSeq) drawLoadError(id, err);
      return;
    }
    if (seq !== loadSeq) return;
    try {
      if (!note.notebook) editorMod ||= await import("../../vendor/editor/styli-editor.js"); // big, so only loaded when a note opens
    } catch (err) {
      if (seq === loadSeq) drawLoadError(id, err);
      return;
    }
    if (seq !== loadSeq) return;
    start(note, edit);
  }

  function drawLoadError(id, err) {
    setChildren(pane, backLink(),
      err instanceof ApiError && err.code === "not_found"
        ? emptyBlock("Note not found", "It may have been moved to the trash or deleted from your vault.")
        : err instanceof ApiError && err.code === "missing"
          ? h("div", { class: "empty" }, h("h2", {}, "This note's file is missing"), h("p", {}, "Its file is gone from your vault folder."), h("a", { href: href.dashboard() }, "See the atrium dashboard"))
          : errorBanner(err, () => open(id)));
  }

  // A handwritten note: ink pages by default, with a toggle to its converted Markdown and a convert bar.
  function startNotebook(note) {
    delete pane.dataset.noteId; // nothing records into a notebook from here
    const title = note.title || stripExt(basename(note.files[0]?.path ?? "")) || "Handwritten note";
    const c = {
      id: note.id, note, notebook: true, nbView: "ink", title,
      mdLoaded: false, mdExists: null, mdSeq: 0,
      text: "", draft: "", base: "", mode: null,
      timer: null, inflight: null, conflict: false, keepOld: false, settle: false, previewSeq: 0,
      convert: null, convertError: null, convertBusy: false, lockBusy: false, profileBusy: false, convertTimer: null, convertSeq: 0,
      wasConverting: false, noReaderReason: "", newVersionReady: false,
      related: null,
      els: {},
    };
    cur = c;
    host.noteShown?.(note);
    document.title = `${title} — Styli`;

    const nbBtn = (view, label) => h("button", { type: "button", "data-nb": view, "aria-pressed": String(view === "ink"), onclick: () => switchNbView(c, view) }, label);
    c.els.nbBtns = [nbBtn("ink", "Ink"), nbBtn("markdown", "Markdown")];
    const toggle = h("div", { class: "seg", role: "group", "aria-label": "Notebook view" }, c.els.nbBtns);
    c.els.status = h("span", { class: "save-status", role: "status", "aria-live": "polite", hidden: true });
    c.els.modified = h("time", { datetime: note.modified, title: fullDate(note.modified) }, relativeTime(note.modified));
    c.els.convertSlot = h("div", { class: "nb-convert-slot" });
    c.els.pages = notebookView(note);
    if (pendingPage) { c.els.pages.goToPage(pendingPage); pendingPage = 0; }
    c.els.inkWrap = h("div", { class: "nb-sheet" }, c.els.pages);

    c.els.disputed = h("div", { class: "conflict-slot" });
    c.els.newVersionSlot = h("div", { class: "conflict-slot" });
    c.els.banner = h("div", { class: "conflict-slot" });
    c.els.mdBar = h("div", { class: "note-bar nb-md-bar", hidden: true });
    c.els.formatSlot = h("div");
    c.els.sheet = h("div", { class: "note-sheet" });
    c.els.mdWrap = h("div", { class: "nb-md-wrap", hidden: true },
      c.els.disputed, c.els.newVersionSlot, c.els.banner, c.els.mdBar, c.els.formatSlot, c.els.sheet);
    c.els.related = h("section", { class: "related" });
    c.els.panel = createSidePanel(c.id, c.els.related, { toggle: null });

    const treeBtn = h("button", { class: "sty-icon-btn", type: "button", "aria-label": "Show or hide the folders", onclick: () => host.toggleTree?.() }, icon("panel", 22));
    const back = h("a", { class: "sty-icon-btn", href: host.listHref(), "aria-label": "Back to the list" }, icon("back", 22));
    setChildren(pane,
      h("header", { class: "note-head" }, treeBtn, back,
        h("div", { class: "note-titles" }, h("h1", { class: "note-title" }, title)),
        h("div", { class: "note-tools" }, toggle, c.els.status, makeMenuBtn(c))),
      h("p", { class: "view-sub note-sub" }, "Handwritten, on the tablet. Edited ", c.els.modified, "."),
      c.els.convertSlot,
      c.els.inkWrap,
      c.els.mdWrap,
      c.els.panel.element);
    pane.style.setProperty("--sheet-width", "1000px");

    drawConvertBar(c);
    observePaneVisibility(c);
    refreshConvert(c);
    loadRelated(c);
  }

  function buildEditor(c) {
    c.els.prose = h("div", { class: "prose" });
    c.els.text = h("div", { class: "editor-text", hidden: true });
    c.ed = editorMod.createEditor(c.els.text, {
      doc: c.draft,
      settings: { ...loadMdSettings(), keys: editorKeyMap(), docMode: { ...MD_DEFAULTS, ...loadMdSettings() }.mode !== "markdown" },
      onState: (st) => c.fmt?.update(st),
      onChange: (text) => {
        if (c.setting) return; // we put the text there ourselves; it is already saved or handled
        c.draft = text;
        if (!c.conflict) markUnsaved(c);
      },
      onSave: () => save(c),
    });
    const modeBtn = (mode, ic, label) => h("button", { type: "button", "data-mode": mode, onclick: () => setMode(c, mode) }, icon(ic, 16), label);
    c.els.modeBtns = [modeBtn("document", "edit", "Document"), modeBtn("markdown", "newnote", "Markdown"), modeBtn("preview", "eye", "Read")];
    c.fmt = createFormatBar(() => c.ed);
    c.els.format = c.fmt.element;
  }

  function makeMenuBtn(c) {
    const menuBtn = h("button", { class: "sty-icon-btn", type: "button", "aria-label": "Note menu", "aria-haspopup": "menu", "aria-expanded": "false" }, icon("menu", 24));
    menuBtn.addEventListener("click", () => {
      if (menuBtn.getAttribute("aria-expanded") === "true") { closeMenu(); return; }
      menuBtn.setAttribute("aria-expanded", "true");
      menuBtn.replaceChildren(icon("close", 24));
      showMenu(c.notebook ? notebookMenu(c) : noteMenu(c), { anchor: menuBtn, onClose: () => {
        menuBtn.setAttribute("aria-expanded", "false");
        menuBtn.replaceChildren(icon("menu", 24));
      } });
    });
    return menuBtn;
  }

  async function switchNbView(c, view) {
    if (cur !== c || !c.notebook || c.nbView === view) return;
    if (view === "ink" && c.ed) {
      const ok = await save(c);
      if (cur !== c) return;
      if (!ok) {
        setMode(c, "edit");
        c.ed.focus();
        return;
      }
    }
    c.nbView = view;
    for (const b of c.els.nbBtns) b.setAttribute("aria-pressed", String(b.dataset.nb === view));
    const md = view === "markdown";
    c.els.inkWrap.hidden = md;
    c.els.mdWrap.hidden = !md;
    if (!md) {
      c.mdSeq++;
      c.els.status.hidden = true;
      pane.style.setProperty("--sheet-width", "1000px");
      return;
    }
    applyPage();
    await loadNotebookMarkdown(c);
  }

  async function loadNotebookMarkdown(c) {
    if (cur !== c || c.nbView !== "markdown") return;
    const seq = ++c.mdSeq;
    if (!c.mdLoaded) {
      c.els.mdBar.hidden = true;
      c.els.formatSlot.hidden = true;
      c.els.status.hidden = true;
      setChildren(c.els.sheet, h("p", { class: "view-sub", role: "status" }, "Loading…"));
    }
    let res;
    try {
      res = await api.get(`/api/notes/${encodeURIComponent(c.id)}/markdown`);
    } catch (err) {
      if (cur !== c || seq !== c.mdSeq || c.nbView !== "markdown") return;
      if (!c.mdLoaded) setChildren(c.els.sheet, errorBanner(err, () => loadNotebookMarkdown(c)));
      else setStatus(c, err instanceof ApiError ? err.message : "Couldn't load the Markdown.", "error");
      return;
    }
    if (cur !== c || seq !== c.mdSeq || c.nbView !== "markdown") return;
    await applyLoadedMarkdown(c, res, seq);
  }

  async function reloadNotebookMarkdown(c) {
    if (cur !== c) return;
    if (c.inflight) { await c.inflight; if (cur !== c) return; } // our own save first, so it is not taken for a new version
    const seq = ++c.mdSeq;
    let res;
    try {
      res = await api.get(`/api/notes/${encodeURIComponent(c.id)}/markdown`);
    } catch {
      return; // leave whatever is on screen untouched
    }
    if (cur !== c || seq !== c.mdSeq) return;
    await applyLoadedMarkdown(c, res, seq); // it checks for unsaved edits itself, after every await
  }

  // Unsaved edits stay; when the file moved on, say so.
  function keepEditsOver(c, res) {
    if (res.version !== c.base && !c.conflict) {
      c.newVersionReady = true;
      drawNewVersionBanner(c);
    }
  }

  async function applyLoadedMarkdown(c, res, seq) {
    if (!res.exists && isNoteDirty(c)) {
      setStatus(c, "This notebook's Markdown is gone, but your text is still here.", "error");
      return;
    }
    if (!res.exists) {
      c.mdExists = false;
      c.mdLoaded = false;
      c.ed = null;
      c.fmt = null;
      c.text = c.draft = c.base = "";
      c.conflict = false;
      c.newVersionReady = false;
      c.note.conflict = false;
      c.els.mdBar.hidden = true;
      c.els.formatSlot.hidden = true;
      c.els.status.hidden = true;
      setChildren(c.els.disputed);
      setChildren(c.els.newVersionSlot);
      setChildren(c.els.banner);
      setChildren(c.els.sheet, h("div", { class: "empty" },
        h("h2", {}, "Nothing converted yet"),
        h("p", {}, c.convert?.reader === false
          ? "Set up a reader in Settings to turn handwritten pages into Markdown."
          : "Use Convert now above to turn this notebook's pages into Markdown.")));
      return;
    }

    c.mdExists = true;
    if (!editorMod) {
      try {
        editorMod = await import("../../vendor/editor/styli-editor.js");
      } catch (err) {
        if (cur === c && seq === c.mdSeq && c.nbView === "markdown" && !c.mdLoaded) {
          setChildren(c.els.sheet, errorBanner(err, () => loadNotebookMarkdown(c)));
        }
        return;
      }
      if (cur !== c || seq !== c.mdSeq) return;
    }

    if (isNoteDirty(c)) return keepEditsOver(c, res);

    c.note.conflict = !!res.conflict;
    if (!c.mdLoaded) {
      c.text = c.draft = bodyOf(c, res.text);
      c.base = res.version;
      buildEditor(c);
      c.mdLoaded = true;
      setChildren(c.els.mdBar, h("div", { class: "seg", role: "group", "aria-label": "View" }, c.els.modeBtns));
      setChildren(c.els.formatSlot, c.els.format);
      setChildren(c.els.sheet, c.els.prose, c.els.text);
    } else if (res.version !== c.base || res.text !== joinCards(c.text, c.cards)) {
      c.text = c.draft = bodyOf(c, res.text);
      c.base = res.version;
      c.conflict = false;
      c.newVersionReady = false;
      setChildren(c.els.banner);
      setChildren(c.els.newVersionSlot);
      setEditorText(c, c.text);
      setStatus(c, "Saved");
    }

    if (c.nbView === "markdown") {
      c.els.mdBar.hidden = false;
      c.els.formatSlot.hidden = false;
      c.els.status.hidden = false;
      drawDisputed(c);
      drawNewVersionBanner(c);
      setMode(c, clashCount(parseMarkers(c.draft)) ? "preview" : (c.mode || "edit"));
    }
  }

  // ---- notebook conversion polling, progress bar and cancel ----

  const isNotebookOnScreen = (c) => cur === c && pane.isConnected && !pane.closest("[hidden]");

  function observePaneVisibility(c) {
    const wrap = pane.closest("[data-note]");
    if (!wrap) return;
    c.paneObserver = new MutationObserver(() => syncConvertPoll(c));
    c.paneObserver.observe(wrap, { attributes: true, attributeFilter: ["hidden"] });
  }

  function stopConvertPoll(c) {
    clearTimeout(c.convertTimer);
    c.convertTimer = null;
  }

  function scheduleConvertPoll(c) {
    stopConvertPoll(c);
    const wait = convertPollDelay({ state: c.convert, onScreen: isNotebookOnScreen(c), visible: document.visibilityState !== "hidden" });
    if (!wait) return;
    c.convertTimer = setTimeout(() => {
      c.convertTimer = null;
      if (cur !== c || !isNotebookOnScreen(c) || document.visibilityState === "hidden") return;
      refreshConvert(c);
    }, wait);
  }

  function syncConvertPoll(c) {
    if (!c || cur !== c || !c.notebook) return;
    if (!isNotebookOnScreen(c) || document.visibilityState === "hidden") {
      stopConvertPoll(c);
      return;
    }
    refreshConvert(c); // coming back to the notebook: the reader may have been set up or finished meanwhile
  }

  async function refreshConvert(c) {
    if (cur !== c) return;
    const seq = ++c.convertSeq;
    try {
      const st = await api.get(`/api/notes/${encodeURIComponent(c.id)}/convert`);
      if (cur !== c || seq !== c.convertSeq) return;
      c.convertError = null;
      c.noReaderReason = "";
      applyConvertState(c, st);
    } catch (err) {
      if (cur !== c || seq !== c.convertSeq) return;
      stopConvertPoll(c);
      if (err instanceof ApiError && err.code === "no_reader") {
        c.convert = { reader: false, converting: false, waiting: false, done: 0, total: 0, failed: 0 };
        c.noReaderReason = err.message;
        c.convertError = null;
      } else {
        c.convertError = err instanceof ApiError ? err.message : "Couldn't check conversion status.";
      }
      drawConvertBar(c);
    }
  }

  async function startConvert(c) {
    if (cur !== c || c.convertBusy) return;
    c.convertBusy = true;
    c.convertError = null;
    c.postponed = false;
    drawConvertBar(c);
    const seq = ++c.convertSeq;
    try {
      const st = await api.post(`/api/notes/${encodeURIComponent(c.id)}/convert`);
      if (cur !== c || seq !== c.convertSeq) return;
      c.convertBusy = false;
      applyConvertState(c, st);
    } catch (err) {
      if (cur !== c || seq !== c.convertSeq) return;
      c.convertBusy = false;
      if (err instanceof ApiError && err.code === "no_reader") {
        c.convert = { ...(c.convert || {}), reader: false, converting: false, waiting: false };
        c.noReaderReason = err.message;
      } else {
        c.convertError = err instanceof ApiError ? err.message : "Couldn't start converting.";
      }
      drawConvertBar(c);
    }
  }

  async function cancelConvert(c) {
    if (cur !== c || c.convertBusy) return;
    c.convertBusy = true;
    c.convertError = null;
    stopConvertPoll(c);
    const seq = ++c.convertSeq;
    try {
      const st = await api.post(`/api/notes/${encodeURIComponent(c.id)}/convert/later`);
      if (cur !== c || seq !== c.convertSeq) return;
      c.convertBusy = false;
      c.wasConverting = false;
      c.postponed = true;
      applyConvertState(c, st);
    } catch (err) {
      if (cur !== c || seq !== c.convertSeq) return;
      c.convertBusy = false;
      c.convertError = err instanceof ApiError ? err.message : "Couldn't pause converting.";
      drawConvertBar(c);
      scheduleConvertPoll(c);
    }
  }

  // Keeps the AI out of this notebook, or lets it back in. Nothing else about the bar changes until the answer arrives.
  async function toggleLock(c) {
    if (cur !== c || c.lockBusy) return;
    c.lockBusy = true;
    c.convertError = null;
    drawConvertBar(c);
    const seq = ++c.convertSeq;
    try {
      const st = await api.put(`/api/notes/${encodeURIComponent(c.id)}/ai-lock`, { locked: nextLockValue(c.convert) });
      if (cur !== c || seq !== c.convertSeq) return;
      c.lockBusy = false;
      applyConvertState(c, st);
    } catch (err) {
      if (cur !== c || seq !== c.convertSeq) return;
      c.lockBusy = false;
      c.convertError = err instanceof ApiError ? err.message : "Couldn't change that.";
      drawConvertBar(c);
    }
  }

  // Keeps this notebook in the folder it is in, or lets the AI file it again. Nothing else about the bar changes until
  // the answer arrives.
  async function togglePin(c) {
    if (cur !== c || c.pinBusy) return;
    c.pinBusy = true;
    c.convertError = null;
    drawConvertBar(c);
    const seq = ++c.convertSeq;
    try {
      const st = await api.put(`/api/notes/${encodeURIComponent(c.id)}/ai-pin`, { pinned: nextPinValue(c.convert) });
      if (cur !== c || seq !== c.convertSeq) return;
      c.pinBusy = false;
      applyConvertState(c, st);
    } catch (err) {
      if (cur !== c || seq !== c.convertSeq) return;
      c.pinBusy = false;
      c.convertError = err instanceof ApiError ? err.message : "Couldn't change that.";
      drawConvertBar(c);
    }
  }

  // Tells the reader what kind of notebook this is ("" for the atrium's default). The answer is the notebook's state,
  // as after a lock change, so the bar and the polling catch up with it.
  async function setProfile(c, select) {
    if (cur !== c || c.profileBusy) return;
    c.profileBusy = true;
    c.convertError = null;
    drawConvertBar(c); // the select waits, disabled, for the answer
    const seq = ++c.convertSeq;
    try {
      const st = await api.put(`/api/notes/${encodeURIComponent(c.id)}/ai-profile`, { profile: select.value });
      if (cur !== c || seq !== c.convertSeq) return;
      c.profileBusy = false;
      applyConvertState(c, st);
    } catch (err) {
      if (cur !== c || seq !== c.convertSeq) return;
      c.profileBusy = false;
      c.convertError = err instanceof ApiError ? err.message : "Couldn't change that.";
      drawConvertBar(c); // the select shows the kind the notebook had again
    }
  }

  // The "Kind of notebook" select, its label inline beside it. The select is kept between redraws, so redrawing the
  // bar never takes the focus away from it.
  function profilePicker(c, { converting = false } = {}) {
    const options = profileOptions(c.convert?.profiles, c.convert?.profile);
    let select = c.els.profile;
    if (!select) {
      select = h("select", {
        class: "sty-input nb-profile",
        id: `nb-profile-${++pickerSeq}`,
        title: PROFILE_HINT,
        "aria-describedby": `nb-profile-${pickerSeq}-hint`,
      });
      select.addEventListener("change", () => setProfile(c, select));
      c.els.profile = select;
    }
    setChildren(select, ...options.map((o) => h("option", { value: o.value, selected: o.selected }, o.label)));
    select.value = options.find((o) => o.selected)?.value ?? "";
    select.disabled = converting || !c.convert || c.profileBusy;
    return h("div", { class: "nb-profile-field" },
      h("label", { for: select.id }, "Kind of notebook"),
      select,
      h("span", { class: "sr-only nb-profile-hint", id: `${select.id}-hint` }, PROFILE_HINT));
  }

  function applyConvertState(c, st) {
    const wasBusy = c.wasConverting;
    c.convert = st;
    if (st?.converting) c.postponed = false;
    const outcome = convertOutcome({
      wasBusy,
      state: st,
      hasUnsavedEdits: isNoteDirty(c),
    });
    c.wasConverting = Boolean(st?.converting || st?.waiting || st?.retrying);
    if (wasBusy && !c.wasConverting) c.postponed = false;
    drawConvertBar(c);
    scheduleConvertPoll(c);
    if (outcome.reload) {
      if (c.nbView === "markdown" || c.mdLoaded) reloadNotebookMarkdown(c);
    } else if (outcome.notifyNewVersion && c.mdLoaded && !c.conflict) {
      c.newVersionReady = true;
      drawNewVersionBanner(c);
    }
  }

  // The toolbar under the note's meta line: converting and exporting, the two AI toggles, and the kind of notebook.
  // While converting, everything in it waits (disabled); the Cancel beside the progress bar is what still answers.
  function convertToolbar(c, { converting = false } = {}) {
    const st = c.convert;
    const noReader = !!st && !st.reader;
    const locked = !!st?.locked;
    const convertBtn = h("button", {
      class: "sty-btn sty-btn--secondary",
      type: "button",
      disabled: !st || noReader || locked || c.convertBusy || converting,
      "aria-disabled": noReader ? "true" : false,
      onclick: () => startConvert(c),
    }, "Convert now");
    const exportAttrs = { class: "sty-btn sty-btn--secondary", href: exportHref(c.id), download: "" };
    if (converting) Object.assign(exportAttrs, { "aria-disabled": "true", tabindex: "-1", onclick: (e) => e.preventDefault() }); // a link has no disabled: it is taken out of reach instead
    const lockBtn = h("button", {
      class: "sty-btn sty-btn--secondary nb-lock",
      type: "button",
      "aria-pressed": String(locked),
      disabled: !st || c.lockBusy || converting,
      onclick: () => toggleLock(c),
    }, "Keep the AI out");
    const pinHintId = `nb-pin-hint-${++hintSeq}`;
    const pinBtn = h("button", {
      class: "sty-btn sty-btn--secondary nb-pin",
      type: "button",
      "aria-pressed": String(Boolean(st?.pinned)),
      "aria-describedby": pinHintId,
      title: PIN_HINT,
      disabled: !st || c.pinBusy || converting,
      onclick: () => togglePin(c),
    }, "Keep in this folder");
    return h("div", { class: "nb-actions" },
      h("div", { class: "nb-group" }, convertBtn, h("a", exportAttrs, "Export as PDF"),
        h("button", { class: "sty-btn sty-btn--secondary", type: "button", disabled: converting, onclick: () => choosePagesToExport(c) }, "Export chosen pages")),
      h("span", { class: "nb-sep", "aria-hidden": "true" }),
      h("div", { class: "nb-group" },
        lockBtn,
        pinBtn,
        h("span", { class: "sr-only nb-pin-hint", id: pinHintId }, PIN_HINT)),
      h("span", { class: "nb-sep", "aria-hidden": "true" }),
      profilePicker(c, { converting }));
  }

  function drawConvertBar(c) {
    if (cur !== c || !c.els.convertSlot) return;
    const st = c.convert;
    const slot = c.els.convertSlot;
    const existing = slot.querySelector(".nb-convert-bar");

    if (st?.converting && !st?.locked) {
      const text = convertProgressText(st);
      if (existing) {
        const prog = existing.querySelector("progress");
        const txt = existing.querySelector(".ai-progress-text");
        const cancelBtn = existing.querySelector("button");
        const errEl = slot.querySelector(".nb-convert-error");
        if (prog && txt) {
          if (st.total > 0) {
            prog.max = st.total;
            prog.value = st.done;
          } else {
            prog.max = 1;
            prog.removeAttribute("value");
          }
          prog.setAttribute("aria-valuetext", text);
          prog.textContent = text;
          txt.textContent = text;
          if (cancelBtn) cancelBtn.disabled = c.convertBusy;
          if (errEl) { errEl.textContent = c.convertError || ""; errEl.hidden = !c.convertError; }
          return;
        }
      }
      const attrs = { class: "sty-progress", max: String(st.total > 0 ? st.total : 1), "aria-valuetext": text };
      if (st.total > 0) attrs.value = String(st.done);
      const cancelBtn = h("button", { class: "sty-btn sty-btn--secondary", type: "button", disabled: c.convertBusy, onclick: () => cancelConvert(c) }, "Cancel");
      setChildren(slot,
        convertToolbar(c, { converting: true }),
        h("div", { class: "nb-convert-bar", role: "status" },
          h("div", { class: "nb-convert-head" },
            h("span", {}, "The reader is converting this notebook"),
            h("div", { class: "nb-convert-meta" },
              h("span", { class: "ai-progress-text" }, text),
              cancelBtn)),
          h("progress", attrs, text)),
        h("p", { class: "field-error nb-convert-error", role: "alert", hidden: !c.convertError }, c.convertError || ""));
      return;
    }

    const reason = convertReason({ state: st, noReaderReason: c.noReaderReason, postponed: c.postponed });
    setChildren(slot,
      convertToolbar(c),
      reason ? h("p", { class: "nb-reason", role: "status" }, reason) : null,
      c.convertError ? h("p", { class: "field-error nb-convert-error", role: "alert" }, c.convertError) : null);
  }

  function drawNewVersionBanner(c) {
    if (cur !== c || !c.els.newVersionSlot) return;
    if (!c.newVersionReady) { setChildren(c.els.newVersionSlot); return; }
    const previewBox = h("div", { class: "theirs", hidden: true });
    const showBtn = h("button", { class: "sty-btn sty-btn--secondary", type: "button" }, "Show new version");
    showBtn.addEventListener("click", async () => {
      if (!previewBox.hidden) { previewBox.hidden = true; showBtn.textContent = "Show new version"; return; }
      try {
        const latest = await fetchTheirs(c);
        setChildren(previewBox, h("h3", {}, "New version"), h("pre", {}, latest.text));
        previewBox.hidden = false;
        showBtn.textContent = "Hide new version";
      } catch (err) {
        setChildren(previewBox, errorBanner(err, () => showBtn.click()));
        previewBox.hidden = false;
      }
    });
    const useBtn = h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: async () => {
      try {
        const latest = await fetchTheirs(c);
        if (cur !== c) return;
        c.text = c.draft = bodyOf(c, latest.text);
        c.base = latest.version;
        c.newVersionReady = false;
        c.conflict = false;
        setEditorText(c, c.text);
        setChildren(c.els.banner);
        drawNewVersionBanner(c);
        setStatus(c, "Saved");
        if (c.mode === "preview") drawPreview(c);
      } catch (err) {
        setStatus(c, msgOf(err, "Couldn't load the new version."), "error");
      }
    } }, "Use new version");
    const dismissBtn = h("button", { class: "sty-btn sty-btn--ghost", type: "button", onclick: () => {
      c.newVersionReady = false;
      drawNewVersionBanner(c);
    } }, "Dismiss");
    setChildren(c.els.newVersionSlot, h("div", { class: "banner", role: "status" },
      h("div", { class: "grow" },
        h("strong", {}, "There is a new version from the reader."),
        h("p", { class: "banner-text" }, "You have unsaved edits, so your text was kept."),
        h("div", { class: "banner-actions" }, showBtn, useBtn, dismissBtn)),
      previewBox));
  }

  function start(note, edit) {
    if (note.notebook) return startNotebook(note);
    const [body, cards] = splitCards(note.text || "");
    const c = {
      id: note.id, note, text: body, draft: body, cards, base: note.version,
      mode: "preview", timer: null, inflight: null, conflict: false, keepOld: false, settle: false, previewSeq: 0,
      related: null, els: {},
    };
    cur = c;
    host.noteShown?.(note);
    const name = note.has_note ? note.path : note.files[0]?.path ?? "";
    c.title = note.title || stripExt(basename(name)) || "Untitled";
    document.title = `${c.title} — Styli`;

    const folder = name.includes("/") ? name.slice(0, name.lastIndexOf("/")) : "";
    c.els.modified = h("time", { datetime: note.modified, title: fullDate(note.modified) }, relativeTime(note.modified));
    c.els.status = h("span", { class: "save-status", role: "status", "aria-live": "polite" });
    c.els.banner = h("div", { class: "conflict-slot" });
    c.els.disputed = h("div", { class: "conflict-slot" });
    drawDisputed(c);
    c.els.prose = h("div", { class: "prose" });
    c.els.text = h("div", { class: "editor-text", id: "note-text", hidden: true });
    c.els.related = h("section", { class: "related" });
    c.els.panel = createSidePanel(c.id, c.els.related, note.has_note ? { toggle: keepVersionsToggle(c, note) } : null, { cards: note.has_note });
    c.els.sheet = h("div", { class: "note-sheet" }, c.els.prose, c.els.text);
    pane.dataset.noteId = c.id; // Mark checks the cursor is in the note being recorded
    c.els.audire = note.has_note ? createAudireStrip({
      id: c.id,
      draft: () => c.draft,
      dirty: () => isNoteDirty(c),
      showSheet: (show) => {
        c.els.sheet.hidden = !show;
        c.els.format.hidden = !show || c.mode === "preview";
      },
      reloadNote: () => {
        if (cur !== c || isNoteDirty(c)) return;
        const wasEditing = c.mode !== "preview";
        cleanupCur();
        cur = null;
        open(c.id, { edit: wasEditing });
      },
    }) : null;
    if (c.els.audire) c.els.prose.addEventListener("click", c.els.audire.onClick); // timestamp links play in place
    c.ed = editorMod.createEditor(c.els.text, {
      doc: c.draft,
      settings: { ...loadMdSettings(), keys: editorKeyMap(), docMode: { ...MD_DEFAULTS, ...loadMdSettings() }.mode !== "markdown" },
      onState: (st) => c.fmt?.update(st),
      onChange: (text) => {
        if (c.setting) return; // we put the text there ourselves; it is already saved or handled
        c.draft = text;
        if (!c.conflict) markUnsaved(c);
      },
      onSave: () => save(c),
    });
    const modeBtn = (mode, ic, label) => h("button", { type: "button", "data-mode": mode, onclick: () => setMode(c, mode) }, icon(ic, 16), label);
    c.els.modeBtns = [modeBtn("document", "edit", "Document"), modeBtn("markdown", "newnote", "Markdown"), modeBtn("preview", "eye", "Read")];
    const modes = note.has_note
      ? h("div", { class: "seg", role: "group", "aria-label": "View" }, c.els.modeBtns)
      : null;
    c.fmt = createFormatBar(() => c.ed);
    c.els.format = c.fmt.element;
    const menuBtn = h("button", { class: "sty-icon-btn", type: "button", "aria-label": "Note menu", "aria-haspopup": "menu", "aria-expanded": "false" }, icon("menu", 24));
    menuBtn.addEventListener("click", () => {
      if (menuBtn.getAttribute("aria-expanded") === "true") { closeMenu(); return; }
      menuBtn.setAttribute("aria-expanded", "true");
      menuBtn.replaceChildren(icon("close", 24));
      showMenu(noteMenu(c), { anchor: menuBtn, onClose: () => {
        menuBtn.setAttribute("aria-expanded", "false");
        menuBtn.replaceChildren(icon("menu", 24));
      } });
    });
    const trail = crumbs(folder);
    const where = h("nav", { class: "crumbs", "aria-label": "Where this note is" },
      trail.flatMap((cr, i) => [i ? h("span", { "aria-hidden": "true" }, "/") : null, h("a", { class: "crumb", href: cr.path ? href.folder(cr.path) : href.home() }, cr.name)]));
    const back = h("a", { class: "sty-icon-btn", href: host.listHref(), "aria-label": "Back to the list" }, icon("back", 22));
    const treeBtn = h("button", { class: "sty-icon-btn", type: "button", "aria-label": "Show or hide the folders", onclick: () => host.toggleTree?.() }, icon("panel", 22));
    const chips = [note.has_note ? null : h("span", { class: "sty-chip" }, "File only"), ...note.tags.map((t) => h("span", { class: "sty-chip" }, t))];

    setChildren(pane,
      h("header", { class: "note-head" }, treeBtn, back,
        h("div", { class: "note-titles" }, where, h("h1", { class: "note-title" }, c.title)),
        h("div", { class: "note-tools" }, modes, c.els.status, menuBtn)),
      h("p", { class: "view-sub note-sub" }, "Edited ", c.els.modified, chips),
      c.els.disputed, c.els.banner, c.els.audire?.element, c.els.format, c.els.sheet,
      c.els.panel.element);
    applyPage();

    if (note.has_note) {
      // A note with merge clashes opens as a read-only page, where each clash has its buttons.
      setMode(c, clashCount(parseMarkers(c.draft)) && !edit ? "preview" : "edit");
    } else {
      setChildren(c.els.prose, h("h1", {}, c.title), h("p", {}, "This is a file in your vault with no note yet."));
    }
    c.els.audire?.load();
    loadRelated(c);
  }

  // Replaces the editor's text without it counting as typing.
  // A note's text as the editor holds it: without its cards block (sticky notes and to-dos), which the side panel
  // shows and changes card by card. The block is kept in c.cards and put back on every save.
  function bodyOf(c, md) {
    const [body, cards] = splitCards(md || "");
    c.cards = cards;
    return body;
  }

  function setEditorText(c, text) {
    c.setting = true;
    try { c.ed.setText(text); } finally { c.setting = false; }
  }

  // ---- edit and preview ----

  // mode: "document" (formatted as you type), "markdown" (the raw text) or "preview" (read only).
  function setMode(c, mode) {
    if (cur !== c || !c.ed || (!c.notebook && !c.note.has_note)) return;
    if (mode === "edit") mode = { ...MD_DEFAULTS, ...loadMdSettings() }.mode; // older callers ask for "edit"
    c.mode = mode;
    const editing = mode !== "preview";
    c.els.text.hidden = !editing;
    c.els.prose.hidden = editing;
    c.els.format.hidden = !editing || !!c.els.sheet?.hidden;
    for (const b of c.els.modeBtns) b.setAttribute("aria-pressed", String(b.dataset.mode === mode));
    if (editing) {
      saveMdSettings({ mode });
      c.ed.setSettings({ docMode: mode === "document" });
      c.ed.focus();
    } else {
      drawPreview(c);
    }
  }

  // The formatting toolbar: every button only adds or removes Markdown characters.
  async function drawPreview(c) {
    const seq = ++c.previewSeq;
    const parts = parseMarkers(c.draft);
    try {
      if (!clashCount(parts)) {
        const { html } = await api.post("/api/render", { text: c.draft });
        if (seq !== c.previewSeq || cur !== c) return; // a newer preview was asked for meanwhile
        renderHtml(c.els.prose, html);
      } else {
        // A sync merge left clashes: show each as its two copies with buttons,
        // not as raw markers (which Markdown would turn into headings). The parts render side by side.
        let n = 0;
        const out = await Promise.all(parts.map((p) => {
          if (p.type !== "same") return clashBox(c, p, n++);
          const el = h("div");
          return renderMarkdown(el, p.lines.join("\n")).then(() => el);
        }));
        if (seq !== c.previewSeq || cur !== c) return;
        setChildren(c.els.prose, ...out);
      }
    } catch (err) {
      if (seq === c.previewSeq && cur === c) setChildren(c.els.prose, errorBanner(err, () => drawPreview(c)));
      return;
    }
  }

  async function clashBox(c, p, i) {
    const side = async (label, lines) => {
      const body = h("div", { class: "clash-body" });
      if (lines.length) await renderMarkdown(body, lines.join("\n"));
      else setChildren(body, h("p", { class: "hint" }, "(nothing)"));
      return h("div", { class: "clash-side" }, h("strong", {}, label), body);
    };
    const buttons = [["Keep device copy", "device"], ["Keep atrium copy", "atrium"], ["Keep both", "both"]].map(([label, choice]) =>
      h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => {
        buttons.forEach((b) => { b.disabled = true; });
        settleClash(c, i, choice).finally(() => buttons.forEach((b) => { b.disabled = false; }));
      } }, label));
    return h("section", { class: "clash-box", "aria-label": `Clash ${i + 1}: two devices changed these lines` },
      h("div", { class: "clash" }, await side("Device copy", p.mine), await side("Atrium copy", p.theirs)),
      h("div", { class: "banner-actions clash-actions" }, buttons));
  }

  // settleClash keeps one copy (or both) of clash i and saves at once. The
  // text with the markers is kept as a version (settle), so the copy not
  // chosen is never lost. When no clash is left, the note is marked settled.
  async function settleClash(c, i, choice) {
    if (!(await save(c))) return; // anything typed is saved first
    const next = resolveClash(c.text, i, choice);
    if (next === null) return drawPreview(c);
    c.draft = next;
    setEditorText(c, next);
    c.settle = true;
    if (!(await save(c))) return; // a clash with another save shows its own banner
    if (!c.notebook && c.note.conflict && !clashCount(parseMarkers(next))) {
      try {
        await markSettled(c);
      } catch (err) {
        setStatus(c, err instanceof ApiError ? err.message : "Couldn't mark it as settled.", "error");
      }
    }
    if (cur === c && c.mode === "preview") drawPreview(c);
  }

  // ---- saving ----

  function setStatus(c, text, kind = "") {
    if (cur !== c) return;
    c.els.status.className = "save-status" + (kind ? " save-status--" + kind : "");
    setChildren(c.els.status, text);
  }

  function markUnsaved(c) {
    setStatus(c, "Unsaved changes");
    clearTimeout(c.timer);
    c.timer = setTimeout(() => save(c), AUTOSAVE_MS);
  }

  // Saves c.draft. Resolves true when everything typed so far is saved.
  function save(c) {
    clearTimeout(c.timer);
    if (c.inflight) return c.inflight.then((ok) => (ok ? save(c) : false));
    if (c.conflict) return Promise.resolve(false);
    if (c.draft === c.text) return Promise.resolve(true);
    if (c.notebook && !c.base) { // never send a save with no base: it would overwrite whatever is there
      setStatus(c, "Not saved: this notebook's Markdown isn't loaded. Your text is still here.", "error");
      return Promise.resolve(false);
    }
    c.inflight = doSave(c).finally(() => { c.inflight = null; });
    return c.inflight;
  }

  async function doSave(c) {
    while (c.draft !== c.text) {
      const sent = c.draft;
      setStatus(c, "Saving…");
      try {
        // After a conflict, "save mine anyway" asks the server to keep the text it replaces as its own version.
        const res = await api.put(textUrl(c), { text: joinCards(sent, c.cards), base: c.base, keep_old: c.keepOld || undefined, settle: c.settle || undefined });
        c.base = res.version;
        c.text = sent;
        c.keepOld = c.settle = false;
      } catch (err) {
        if (err instanceof ApiError && err.code === "conflict" && (await onlyCardsMoved(c))) continue; // saved again on top
        if (err instanceof ApiError && err.code === "conflict") {
          c.conflict = true;
          setStatus(c, "Not saved: this note changed", "error");
          drawConflict(c);
        } else {
          setStatus(c, [err instanceof ApiError ? err.message : "Couldn't save.", " Your text is still here. ",
            h("button", { class: "link-button", type: "button", onclick: () => save(c) }, "Try again")], "error");
        }
        return false;
      }
      const now = new Date();
      if (cur === c) {
        c.els.modified.textContent = relativeTime(now);
        c.els.modified.dateTime = now.toISOString();
      }
      const title = c.notebook ? "" : titleOf(sent); // a notebook keeps its own title
      if (title) c.title = title;
      host.noteChanged(c.id, { title: c.title, modified: now.toISOString() });
    }
    setStatus(c, "Saved");
    return true;
  }

  // ---- a disputed note: a sync merge left both versions for you to settle ----

  function drawDisputed(c) {
    if (!c.note.conflict) { setChildren(c.els.disputed); return; }
    if (c.notebook) { // pages may clash too, so settling is done where both are shown
      setChildren(c.els.disputed, h("div", { class: "banner", role: "note" },
        h("div", { class: "grow" }, h("strong", {}, "This notebook is disputed: two devices changed it at once. "),
          h("a", { href: "#/conflicts" }, "Settle it on the Conflicts page"))));
      return;
    }
    const msg = h("p", { class: "sty-help", role: "status", "aria-live": "polite" });
    const btn = h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: async () => {
      btn.disabled = true;
      try {
        await markSettled(c);
      } catch (err) {
        btn.disabled = false;
        msg.textContent = err instanceof ApiError ? err.message : "Couldn't mark it as settled.";
      }
    } }, "Mark as settled");
    setChildren(c.els.disputed, h("div", { class: "banner", role: "note" },
      h("div", { class: "grow" },
        h("strong", {}, "This note is disputed: two devices changed it at once."),
        h("p", { class: "banner-text" }, "Where they changed the same lines, both copies are shown below: keep one or both, and the text you replace stays in this note's version history. If an attached file changed on both, both copies are kept; mark the note as settled when you're done."),
        h("div", { class: "banner-actions" }, btn), msg)));
  }

  async function markSettled(c) {
    await api.delete(`/api/notes/${encodeURIComponent(c.id)}/conflict`);
    c.note.conflict = false;
    if (cur === c) drawDisputed(c);
    host.noteMoved(c.id); // the list shows the same flag
    document.dispatchEvent(new CustomEvent("conflicts-refresh")); // so does the sidebar count
  }

  // ---- a conflict: the note changed somewhere else while this one was open ----

  function drawConflict(c) {
    if (cur !== c) return;
    c.newVersionReady = false; // the conflict banner offers the same choices
    drawNewVersionBanner(c);
    const history = c.note.history_enabled;
    const theirsBox = h("div", { class: "theirs", hidden: true });
    const showBtn = h("button", { class: "sty-btn sty-btn--secondary", type: "button" }, "Show their version");
    showBtn.addEventListener("click", async () => {
      if (!theirsBox.hidden) { theirsBox.hidden = true; showBtn.textContent = "Show their version"; return; }
      try {
        const theirs = await fetchTheirs(c);
        setChildren(theirsBox, h("h3", {}, "Their version"), h("pre", {}, theirs.text));
        theirsBox.hidden = false;
        showBtn.textContent = "Hide their version";
      } catch (err) {
        setChildren(theirsBox, errorBanner(err, () => showBtn.click()));
        theirsBox.hidden = false;
      }
    });
    const useBtn = h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: async () => {
      try {
        const theirs = await fetchTheirs(c);
        c.text = c.draft = bodyOf(c, theirs.text);
        c.base = theirs.version;
        setEditorText(c, c.text);
        resolveConflict(c);
        if (c.mode === "preview") drawPreview(c);
      } catch (err) { setStatus(c, msgOf(err, "Couldn't load their version."), "error"); }
    } }, "Use their version");
    const mineBtn = h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: async () => {
      try {
        c.base = (await fetchTheirs(c)).version;
        c.keepOld = true;
        resolveConflict(c);
        await save(c);
      } catch (err) { setStatus(c, msgOf(err, "Couldn't save."), "error"); }
    } }, "Save mine anyway");
    setChildren(c.els.banner, h("div", { class: "banner banner--danger", role: "alert" },
      h("div", { class: "grow" },
        h("strong", {}, "This note changed while you were editing."),
        h("p", { class: "banner-text" }, "Your text is still here, but it hasn't been saved. ",
          history ? "Their version stays in this note's version history." : "Version history is off for this note, so their version would be lost if you save yours."),
        h("div", { class: "banner-actions" }, showBtn, useBtn, mineBtn)),
      ), theirsBox);
  }

  // A save was refused because the note changed elsewhere. When only its sticky notes and to-dos changed (its text is
  // still the text this save started from), take the new cards and version, so the save can go again on top of them.
  async function onlyCardsMoved(c) {
    try {
      const theirs = await fetchTheirs(c);
      const [body, cards] = splitCards(theirs.text || "");
      if (body !== c.text || theirs.version === c.base) return false;
      c.cards = cards;
      c.base = theirs.version;
      return true;
    } catch {
      return false;
    }
  }

  async function fetchTheirs(c) {
    const n = await api.get(textUrl(c));
    if (c.notebook && !n.exists) throw new UserError("This notebook has no Markdown any more.");
    return { text: n.text, version: n.version };
  }

  function resolveConflict(c) {
    c.conflict = false;
    setChildren(c.els.banner);
    setStatus(c, c.draft === c.text ? "Saved" : "Unsaved changes");
  }

  // ---- related notes: what the AI found to be about the same thing ----

  // Looked at once when a note opens, and again only when another note opens: never in the background.
  async function loadRelated(c) {
    let res = null;
    let error = "";
    try {
      res = await api.get(`/api/notes/${encodeURIComponent(c.id)}/related`);
    } catch (err) {
      error = err instanceof ApiError ? err.message : "Couldn't look for related notes.";
    }
    if (cur !== c) return; // another note was opened meanwhile
    c.related = { ...relatedPanel(res), error };
    drawRelated(c);
  }

  function drawRelated(c) {
    if (!c.els.related || cur !== c) return;
    const st = c.related;
    if (!st) { setChildren(c.els.related); return; } // not looked at yet
    const line = (text) => h("p", { class: "related-line" }, text);
    setChildren(c.els.related, h("section", { class: "related-panel" },
      h("h2", {}, "Related notes"),
      st.error ? line(st.error)
        // Nothing found and nothing waiting can also mean linking is off.
        : !st.show ? line("No related notes found")
        : [st.rows.length ? h("ul", { class: "related-list" }, st.rows.map((r) => relatedRow(c, r))) : null,
          st.waitingText ? line(st.waitingText) : null]));
  }

  // One note the AI put with this one: where it is, why, and a way to say the two are not related.
  function relatedRow(c, r) {
    const title = typeof r.title === "string" && r.title.trim() ? r.title.trim() : "Untitled";
    const reason = relatedReasonText(r.reason);
    const error = h("span", { class: "field-error related-error", role: "alert", hidden: true });
    const btn = h("button", {
      class: "sty-btn sty-btn--ghost related-dismiss",
      type: "button",
      "aria-label": `Not related: ${title}`,
      onclick: () => dismissRelated(c, r, btn, error),
    }, "Not related");
    return h("li", { class: "related-row" },
      h("a", { class: "related-title", href: href.note(r.id) }, title),
      h("span", { class: "related-folder" }, folderLabel(r.folder)),
      reason ? h("span", { class: "related-reason" }, reason) : null,
      btn, error);
  }

  async function dismissRelated(c, r, btn, error) {
    btn.disabled = true;
    error.hidden = true;
    try {
      await api.post(`/api/notes/${encodeURIComponent(c.id)}/related/${encodeURIComponent(r.id)}/dismiss`);
    } catch (err) {
      if (cur !== c) return;
      btn.disabled = false;
      error.textContent = err instanceof ApiError ? err.message : "Couldn't dismiss it. Try again.";
      error.hidden = false;
      return;
    }
    if (cur !== c) return;
    const rows = c.related.rows.filter((x) => x.id !== r.id);
    c.related = { ...c.related, rows, show: rows.length > 0 || c.related.waiting > 0 };
    drawRelated(c); // the row goes
  }

  // ---- leaving ----

  // Saves what is pending. False means it could not be saved, so the caller
  // must stay on this note.
  async function flush() {
    if (!cur) return true;
    return save(cur);
  }

  // Called before the app moves away from this note. Moving to another view
  // is only allowed once everything typed is saved.
  async function canLeave(nextRoute) {
    if (!cur) return true;
    if (nextRoute?.name === "note" && nextRoute.id === cur.id) return true;
    const ok = await flush();
    if (!ok && cur) {
      if (cur.notebook && cur.nbView !== "markdown") switchNbView(cur, "markdown");
      setMode(cur, "edit");
      cur.ed?.focus();
    }
    return ok;
  }

  // Forget the open note, so the next open() loads it again from the server
  // (after a restore, for example). Only call this when nothing is unsaved.
  function invalidate() {
    cleanupCur();
    cur = null;
  }

  // Changes made on the Settings screen reach the open editor at once.
  window.addEventListener("styli:md-settings", (e) => {
    const { mode: _ignored, ...patch } = e.detail || {}; // "Open notes in" only decides how the next note opens
    if (cur?.ed && Object.keys(patch).length) { cur.ed.setSettings(patch); applyPage(); }
  });

  const isDirty = () => !!cur && isNoteDirty(cur);

  window.addEventListener("beforeunload", (e) => {
    if (isDirty()) { e.preventDefault(); e.returnValue = ""; }
  });
  // On a phone the tab can disappear without a warning: save as soon as it is hidden.
  document.addEventListener("visibilitychange", () => {
    if (document.visibilityState === "hidden" && cur && !cur.conflict) save(cur);
    if (cur?.notebook) syncConvertPoll(cur); // stops the poll while hidden, catches up when shown again
  });

  function clear() {
    cleanupCur();
    cur = null;
    delete pane.dataset.noteId;
    loadSeq++;
    document.title = "Styli";
    setChildren(pane, emptyBlock("Pick a note", "Choose a note from the list to read it here."));
  }

  // The page sheet's width follows the Page width setting.
  function applyPage() {
    if (cur?.notebook && cur.nbView === "ink") return; // the ink pages keep their own width
    const w = { ...MD_DEFAULTS, ...loadMdSettings() }.pageWidth;
    pane.style.setProperty("--sheet-width", PAGE_WIDTHS[w] || PAGE_WIDTHS.wide);
  }

  // ---- the note's menu: details, version history, editor settings, move and trash ----

  function noteMenu(c) {
    const { note } = c;
    const items = [];
    if (note.files.length) {
      items.push({ label: `Attached files (${note.files.length})`, items: note.files.map((f) => ({
        label: f.name,
        onSelect: () => {
          if (isPdfName(f.name)) location.hash = href.pdf(note.id, f.index);
          else window.open(`/api/notes/${encodeURIComponent(note.id)}/files/${f.index}`, "_blank", "noopener,noreferrer");
        },
      })) });
    }
    if (note.has_note) {
      if (items.length) items.push({ separator: true });
      if (canRecordHere()) items.push({ label: "Record into this note…", onSelect: () => startRecording(c.id) });
      items.push(
        { label: "Editor settings", items: mdMenuItems((patch) => { saveMdSettings(patch); c.ed.setSettings(patch); applyPage(); }) },
        { separator: true });
    }
    items.push(
      { label: "Sum up", icon: "newnote", onSelect: () => sumUpHere(c) },
      { label: "Move…", icon: "move", onSelect: () => moveDialog(c) },
      { label: "Move to trash…", icon: "trash", danger: true, onSelect: () => trashDialog(c) });
    return items;
  }

  // Shows the pages (not the Markdown) and lets the reader click the ones to put in a PDF.
  function choosePagesToExport(c) {
    if (cur !== c) return;
    if (c.nbView !== "ink") switchNbView(c, "ink");
    c.els.pages?.startChoosing?.();
  }

  function notebookMenu(c) {
    const items = [
      { label: "Export as PDF", icon: "move", onSelect: () => { location.assign(exportHref(c.id)); } },
      { label: "Export chosen pages…", icon: "move", onSelect: () => choosePagesToExport(c) },
    ];
    if (c.ed) items.push({ separator: true }, { label: "Editor settings", items: mdMenuItems((patch) => { saveMdSettings(patch); c.ed.setSettings(patch); applyPage(); }) });
    items.push({ label: "Sum up", icon: "newnote", onSelect: () => sumUpHere(c) });
    return items;
  }

  // Writes a summing up of this note beside it, and opens it.
  async function sumUpHere(c) {
    const { note } = c;
    const name = note.has_note ? note.path : note.files[0]?.path ?? "";
    const folder = name.includes("/") ? name.slice(0, name.lastIndexOf("/")) : "";
    showToast("Summing up…");
    try {
      const id = await sumUp([c.id], folder, c.title, "From [" + c.title + "](" + noteLink(name) + ")");
      location.hash = href.note(id);
    } catch (err) {
      showToast(err instanceof ApiError ? err.message : "Something went wrong.");
    }
  }

  // The "Keep older versions" switch in the side panel: it flips the note's
  // history setting, then shows the setting as it ended up and refreshes the
  // panel's version list.
  function keepVersionsToggle(c, note) {
    const box = h("input", { type: "checkbox", checked: note.history_enabled });
    box.addEventListener("change", async () => {
      await toggleHistory(c);
      box.checked = note.history_enabled;
      c.els.panel.reload();
    });
    return h("label", { class: "side-history-toggle" }, box, "Keep older versions");
  }

  async function toggleHistory(c) {
    const { note } = c;
    try {
      const res = await api.put(`/api/notes/${encodeURIComponent(note.id)}/history-enabled`, { on: !note.history_enabled });
      note.history_enabled = res.history_enabled;
      showToast(res.history_enabled ? "Older versions of this note are being kept." : "Older versions are no longer being kept. The ones already saved stay.");
    } catch (err) {
      showToast(err instanceof ApiError ? err.message : "Couldn't change that.");
    }
  }

  // ---- move and trash ----

  async function saveFirst(c) {
    if (!(await save(c))) throw new UserError("Your changes couldn't be saved yet, so nothing was moved. Fix that first.");
  }

  async function moveDialog(c) {
    const here = (c.note.path || c.note.files[0]?.path || "").split("/").slice(0, -1).join("/");
    const folder = await moveNoteDialog({ id: c.id, here, files: c.note.files.length, folders: host.folders(), before: () => saveFirst(c) });
    if (folder === null) return;
    host.noteMoved(c.id);
    if (cur === c) {
      const wasEditing = c.mode !== "preview";
      cur = null; // reopen from the server, so the path, details and files are current
      await open(c.id, { edit: wasEditing });
    }
  }

  async function trashDialog(c) {
    const res = await trashNoteDialog({ id: c.id, files: c.note.files.length, before: () => saveFirst(c) });
    if (!res) return;
    const t = { id: c.id, title: c.title, local: res.local };
    if (cur === c) cur = null;
    host.noteTrashed(t);
  }

  return {
    pane, open, clear, invalidate, canLeave, flush, isDirty,
    goToPage: (n) => { if (cur?.notebook) cur.els.pages?.goToPage?.(n); else pendingPage = n; },
    exec: (name, arg) => cur?.ed?.exec(name, arg),
    setKeys: (keys) => cur?.ed?.setSettings({ keys }),
    setMode: (m) => { if (cur) setMode(cur, m); },
    mode: () => cur?.mode,
    menu: () => (cur ? (cur.notebook ? notebookMenu(cur) : noteMenu(cur)) : []),
  };
}

function emptyBlock(title, text) {
  return h("div", { class: "empty" }, h("h2", {}, title), h("p", {}, text));
}

const msgOf = (err, fallback) => (err instanceof ApiError || err instanceof UserError ? err.message : fallback);

function errorBanner(err, retry) {
  return h("div", { class: "banner banner--danger", role: "alert" },
    h("span", { class: "grow" }, msgOf(err, "Something went wrong.")),
    h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: retry }, "Try again"));
}

const basename = (p) => p.slice(p.lastIndexOf("/") + 1);
const stripExt = (n) => n.replace(/\.[^.]+$/, "");
