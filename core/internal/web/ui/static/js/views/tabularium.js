// The Tabularium screen, laid out like the tablet's: a title (or the folder's
// breadcrumb), a search box and menu button, collapsible Pinned and Recent
// sections at the top level, folders as coloured tiles and notes as covers,
// a plus button and a new-note button at the bottom right, and a folder panel
// that slides in from the left. Notes and folders have a menu (right-click or
// press and hold), notes can be dragged onto a folder, a breadcrumb or the
// Trash tab, and Select picks several at once.
import { api, ApiError } from "../api.js";
import { h, setChildren } from "../dom.js";
import { icon, folderIcon } from "../icons.js";
import { href } from "../router.js";
import { relativeTime, fullDate } from "../time.js";
import { openDialog, textField, UserError } from "../dialogs.js";
import { noteFileName, folderPath } from "../names.js";
import { showMenu } from "../menu.js";
import { prefs } from "../prefs.js";
import { moveNoteDialog, trashNoteDialog } from "../noteactions.js";
import { buildTree, ancestors } from "../tree.js";
import { childFolders, dirname, basename, folderColor, crumbs, coverText, byName } from "../folders.js";

const MATCH_START = "\u0001"; // the server marks search matches with these two control characters
const MATCH_END = "\u0002";
const PAGE = 200;
const MAX_NOTES = 5000;
export const DRAG_TYPE = "application/x-styli-notes";

// host: { folders(), refreshFolders(), noteTrashed({id,title,local}), createdNote(id) }
export function createTabularium(host) {
  let folder = "";
  let q = "";
  let all = []; // every note under `folder`, or the search results
  let state = { loading: false, error: null, loaded: false, truncated: false };
  let seq = 0;
  let selecting = false;
  const picked = new Set();
  let panelOpen = false;
  const covers = new Map(); // id + modified -> cover text
  const treeOpen = new Set();

  // ---- the parts that stay put ----
  const title = h("h1", { class: "view-title" });
  const crumbBar = h("nav", { class: "crumbs", "aria-label": "Folder" });
  const searchInput = h("input", { type: "search", autocomplete: "off", spellcheck: "false", "aria-label": "Search notes" });
  const menuBtn = h("button", { class: "sty-icon-btn", type: "button", "aria-label": "Menu", "aria-haspopup": "menu", "aria-expanded": "false" }, icon("menu", 24));
  const head = h("header", { class: "tab-head" }, h("div", { class: "tab-titles" }, title, crumbBar),
    h("div", { class: "tab-tools" }, h("label", { class: "sty-search" }, icon("search", 18), searchInput), menuBtn));
  const status = h("p", { class: "list-status", role: "status", "aria-live": "polite" });
  const body = h("div", { class: "tab-body" });
  const plusBtn = h("button", { class: "sty-fab", type: "button", "aria-label": "Add", "aria-haspopup": "menu" }, icon("plus", 26));
  const newBtn = h("button", { class: "sty-fab sty-fab--primary", type: "button", "aria-label": "New note", onclick: () => newNoteDialog() }, icon("newnote", 26));
  const fabs = h("div", { class: "fabs" }, plusBtn, newBtn);
  const selBar = h("div", { class: "sel-bar", hidden: true, role: "toolbar", "aria-label": "Selected notes" });
  const panelBtn = h("button", { class: "sty-fab panel-btn", type: "button", "aria-label": "Folders", "aria-expanded": "false" }, icon("chevron", 26));
  const panel = h("aside", { class: "folder-panel", "aria-label": "Folders", hidden: true });
  const element = h("section", { class: "tabularium", "aria-label": "Tabularium" }, head, status, body, panel, panelBtn, fabs, selBar);

  searchInput.addEventListener("input", debounce(() => { q = searchInput.value.trim(); load(); }, 250));
  searchInput.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && searchInput.value) { searchInput.value = ""; q = ""; load(); }
  });
  menuBtn.addEventListener("click", () => {
    menuBtn.setAttribute("aria-expanded", "true");
    menuBtn.replaceChildren(icon("close", 24));
    showMenu(listMenu(), { anchor: menuBtn, onClose: () => {
      menuBtn.setAttribute("aria-expanded", "false");
      menuBtn.replaceChildren(icon("menu", 24));
    } });
  });
  plusBtn.addEventListener("click", () => showMenu([
    { label: "New note", icon: "newnote", onSelect: () => newNoteDialog() },
    { label: "New note in a new folder", icon: "folder", onSelect: () => newNoteDialog({ newFolder: true }) },
  ], { anchor: plusBtn }));
  panelBtn.addEventListener("click", () => setPanel(!panelOpen));
  document.addEventListener("folders-changed", () => { drawPanel(); if (state.loaded) draw(); });
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && panelOpen && element.isConnected) setPanel(false);
  });

  function listMenu() {
    const p = prefs.get();
    return [
      { label: "New note", icon: "newnote", onSelect: () => newNoteDialog() },
      { label: selecting ? "Stop selecting" : "Select", icon: "select", onSelect: () => setSelecting(!selecting) },
      { label: "Folders", icon: "panel", onSelect: () => setPanel(true) },
      { separator: true },
      { label: "View options", items: [
        { heading: "Sort by" },
        { label: "Name", checked: p.sort === "name", onSelect: () => { prefs.set({ sort: "name" }); draw(); } },
        { label: "Last edited", checked: p.sort === "edited", onSelect: () => { prefs.set({ sort: "edited" }); draw(); } },
      ] },
    ];
  }

  // ---- loading ----
  async function load() {
    const my = ++seq;
    state = { ...state, loading: true, error: null };
    draw();
    try {
      let out = [];
      for (let offset = 0; offset < MAX_NOTES; offset += PAGE) {
        const params = new URLSearchParams({ limit: String(PAGE), offset: String(offset) });
        if (q) params.set("q", q);
        if (folder) params.set("folder", folder);
        const { notes } = await api.get("/api/notes?" + params);
        if (my !== seq) return; // a newer request has taken over
        out = out.concat(notes);
        if (notes.length < PAGE) break;
      }
      all = out;
      state = { loading: false, error: null, loaded: true, truncated: out.length >= MAX_NOTES };
      host.refreshFolders();
    } catch (err) {
      if (my !== seq) return;
      state = { ...state, loading: false, error: err };
    }
    draw();
  }

  function show(path) {
    if (!state.loaded || path !== folder) {
      folder = path;
      q = "";
      searchInput.value = "";
      leaveSelecting();
      load();
    } else {
      load(); // come back to a fresh list; it is cheap and keeps edits from showing stale
    }
    drawChrome();
  }

  // ---- drawing ----
  function drawChrome() {
    title.textContent = folder ? basename(folder) : "Tabularium";
    document.title = folder ? `${basename(folder)} — Styli` : "Tabularium — Styli";
    searchInput.placeholder = "Search " + (folder ? basename(folder) : "by name or text");
    setChildren(crumbBar, folder ? crumbs(folder).flatMap((c, i, a) => [
      i ? h("span", { "aria-hidden": "true" }, "/") : null,
      i === a.length - 1 ? h("span", { "aria-current": "page" }, c.name) : dropLink(c.path, c.name),
    ]) : null);
    crumbBar.hidden = !folder;
  }

  function dropLink(path, name) {
    const a = h("a", { class: "crumb", href: path ? href.folder(path) : href.home() }, name);
    acceptDrops(a, path);
    return a;
  }

  function sortNotes(list) {
    const by = prefs.get().sort;
    return [...list].sort(by === "name" ? (a, b) => byName(a.title || basename(a.path), b.title || basename(b.path)) : (a, b) => (a.modified < b.modified ? 1 : -1));
  }

  function draw() {
    drawChrome();
    drawPanel();
    status.textContent = state.loading && !state.loaded ? "Loading…" : "";
    if (state.error) {
      return setChildren(body, h("div", { class: "banner banner--danger", role: "alert" },
        h("span", { class: "grow" }, state.error instanceof ApiError ? state.error.message : "Something went wrong."),
        h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: load }, "Try again")));
    }
    if (!state.loaded) return setChildren(body);
    if (q) return drawResults();
    const p = prefs.get();
    const here = all.filter((n) => dirname(n.path) === folder);
    const subs = childFolders(host.folders(), folder);
    const byId = new Map(all.map((n) => [n.id, n]));
    const sections = [];
    if (!folder) {
      const pinF = p.pinFolders.filter((f) => host.folders().includes(f));
      const pinN = p.pinNotes.map((id) => byId.get(id)).filter(Boolean);
      if (pinF.length || pinN.length) {
        sections.push(section("Pinned", p.pinnedOpen, (open) => { prefs.set({ pinnedOpen: open }); },
          pinF.length ? [h("h3", { class: "sub-head" }, "Pinned folders"), h("div", { class: "tile-row" }, pinF.map(folderTile))] : null,
          pinN.length ? [h("h3", { class: "sub-head" }, "Pinned notes"), h("div", { class: "cover-row" }, pinN.map(coverCard))] : null));
      }
      const recent = p.recent.map((id) => byId.get(id)).filter(Boolean);
      if (recent.length) {
        sections.push(section("Recent", p.recentOpen, (open) => { prefs.set({ recentOpen: open }); },
          h("div", { class: "cover-row cover-row--scroll" }, recent.map(coverCard))));
      }
    }
    if (subs.length) sections.push(h("section", { class: "tab-section" }, h("h2", { class: "section-title" }, "Folders"), h("div", { class: "tile-row" }, subs.map(folderTile))));
    sections.push(h("section", { class: "tab-section" }, folder || subs.length ? h("h2", { class: "section-title" }, "Notes") : null,
      here.length ? h("div", { class: "cover-row" }, sortNotes(here).map(coverCard)) : emptyNotes(subs.length > 0)));
    if (state.truncated) sections.push(h("p", { class: "view-sub" }, `Showing the first ${MAX_NOTES} notes. Search or open a folder to find the rest.`));
    setChildren(body, sections);
    observeCovers();
    drawSelBar();
  }

  function drawResults() {
    status.textContent = `${all.length}${state.truncated ? "+" : ""} ${all.length === 1 ? "note" : "notes"}`;
    if (!all.length) {
      return setChildren(body, h("div", { class: "list-empty" }, h("strong", {}, "No notes match"), h("span", {}, ` “${q}”.`), h("span", { class: "view-sub" }, "Try fewer or different words.")));
    }
    setChildren(body, h("div", { class: "cover-row" }, all.map((n) => coverCard(n, true))));
    observeCovers();
  }

  function emptyNotes(hasFolders) {
    if (hasFolders) return h("p", { class: "view-sub" }, "No notes at this level.");
    return h("div", { class: "list-empty" }, h("strong", {}, folder ? "No notes in this folder yet" : "Your tabularium is empty"),
      h("span", { class: "view-sub" }, folder ? "Press the new note button to write one here." : "Press the new note button to write one, or drop Markdown files into your vault folder and they will appear here."));
  }

  function section(name, open, onToggle, ...content) {
    const btn = h("button", { class: "sty-section-head", type: "button", "aria-expanded": String(open) }, icon("chevron", 20), name);
    const inner = h("div", { class: "section-body", hidden: !open }, content);
    btn.addEventListener("click", () => {
      const now = inner.hidden;
      inner.hidden = !now;
      btn.setAttribute("aria-expanded", String(now));
      onToggle(now);
    });
    return h("section", { class: "tab-section" }, btn, inner);
  }

  // ---- tiles and covers ----
  function folderTile(path) {
    const count = all.filter((n) => n.path.startsWith(path + "/")).length;
    const pinned = prefs.get().pinFolders.includes(path);
    const a = h("a", { class: "sty-tile", href: href.folder(path), "data-folder": path },
      h("span", { class: "tile-art" }, folderIcon(folderColor(path), 96, 73), pinned ? h("span", { class: "pin-mark" }, icon("pin", 14)) : null),
      h("span", { class: "sty-tile-name" }, basename(path)),
      h("span", { class: "sty-tile-meta" }, `${count} ${count === 1 ? "file" : "files"}`));
    acceptDrops(a, path);
    onMenu(a, () => [
      { label: pinned ? "Unpin" : "Pin", icon: "pin", onSelect: () => { prefs.togglePin("folders", path); draw(); } },
      { label: "Open", onSelect: () => { location.hash = href.folder(path); } },
    ]);
    return a;
  }

  function coverCard(n, withSnippet = false) {
    const pinned = prefs.get().pinNotes.includes(n.id);
    const isNote = n.path.toLowerCase().endsWith(".md");
    const page = h("div", { class: "sty-cover-page", "data-cover": n.id, "data-mod": n.modified, "aria-hidden": "true" });
    const cached = covers.get(n.id + n.modified);
    if (cached !== undefined) page.textContent = cached;
    const a = h("a", {
      class: "sty-cover" + (picked.has(n.id) ? " is-selected" : ""), href: href.note(n.id), draggable: "true", "data-id": n.id,
      "aria-label": `${n.title || basename(n.path)}${picked.has(n.id) ? ", selected" : ""}`,
    },
    page,
    h("span", { class: "sty-cover-name" }, pinned ? icon("pin", 14) : null, n.title || basename(n.path)),
    withSnippet && n.snippet ? h("span", { class: "sty-cover-meta cover-snippet" }, snippetNodes(n.snippet)) : null,
    h("span", { class: "sty-cover-meta" }, h("time", { datetime: n.modified, title: fullDate(n.modified) }, "Edited " + relativeTime(n.modified)),
      n.conflict ? h("span", { class: "sty-chip sty-chip--danger" }, "Disputed") : null,
      isNote ? null : h("span", { class: "sty-chip" }, "File only")));
    a.addEventListener("click", (e) => {
      if (selecting) { e.preventDefault(); toggle(n.id); }
    });
    a.addEventListener("dragstart", (e) => {
      const ids = picked.has(n.id) ? [...picked] : [n.id];
      e.dataTransfer.setData(DRAG_TYPE, JSON.stringify(ids));
      e.dataTransfer.effectAllowed = "move";
      document.body.classList.add("is-dragging");
    });
    a.addEventListener("dragend", () => document.body.classList.remove("is-dragging"));
    onMenu(a, () => noteMenu(n));
    return a;
  }

  function noteMenu(n) {
    const pinned = prefs.get().pinNotes.includes(n.id);
    return [
      { label: "Open", icon: "eye", onSelect: () => { location.hash = href.note(n.id); } },
      { label: pinned ? "Unpin" : "Pin", icon: "pin", onSelect: () => { prefs.togglePin("notes", n.id); draw(); } },
      { label: "Move…", icon: "move", onSelect: () => moveNotes([n]) },
      { label: "Select", icon: "select", onSelect: () => { setSelecting(true); toggle(n.id); } },
      { separator: true },
      { label: "Delete…", icon: "trash", danger: true, onSelect: () => trashNotes([n]) },
    ];
  }

  // The menu opens on right-click, on the menu key, and on press and hold (touch).
  function onMenu(el, items) {
    el.addEventListener("contextmenu", (e) => { e.preventDefault(); showMenu(items(), { x: e.clientX, y: e.clientY }); });
    let timer = null;
    const stop = () => clearTimeout(timer);
    el.addEventListener("pointerdown", (e) => {
      if (e.pointerType !== "touch") return;
      const { clientX: x, clientY: y } = e;
      timer = setTimeout(() => showMenu(items(), { x, y }), 550);
    });
    for (const ev of ["pointerup", "pointercancel", "pointermove", "dragstart"]) el.addEventListener(ev, stop);
  }

  // Cover text is fetched when a card scrolls into view, a few at a time.
  const queue = [];
  let active = 0;
  const observer = typeof IntersectionObserver === "undefined" ? null : new IntersectionObserver((entries) => {
    for (const en of entries) {
      if (!en.isIntersecting) continue;
      observer.unobserve(en.target);
      const key = en.target.dataset.cover + en.target.dataset.mod;
      if (covers.has(key) || !en.target.dataset.cover) continue;
      queue.push([en.target, en.target.dataset.cover, key]);
    }
    pump();
  }, { rootMargin: "200px" });
  function observeCovers() {
    if (!observer) return;
    for (const el of element.querySelectorAll("[data-cover]")) observer.observe(el);
  }
  function pump() {
    while (active < 4 && queue.length) {
      const [el, id, key] = queue.shift();
      active++;
      api.get("/api/notes/" + encodeURIComponent(id)).then((n) => {
        const text = coverText(n.text || "");
        covers.set(key, text);
        for (const same of element.querySelectorAll(`[data-cover="${CSS.escape(id)}"]`)) same.textContent = text; // pinned and recent show the same note twice
      }).catch(() => {}).finally(() => { active--; pump(); });
    }
  }

  // ---- drag and drop onto folders and breadcrumbs ----
  function acceptDrops(el, path) {
    el.addEventListener("dragover", (e) => {
      if (![...e.dataTransfer.types].includes(DRAG_TYPE)) return;
      e.preventDefault();
      e.dataTransfer.dropEffect = "move";
      el.classList.add("is-drop");
    });
    el.addEventListener("dragleave", () => el.classList.remove("is-drop"));
    el.addEventListener("drop", async (e) => {
      el.classList.remove("is-drop");
      const raw = e.dataTransfer.getData(DRAG_TYPE);
      if (!raw) return;
      e.preventDefault();
      let ids = [];
      try { ids = JSON.parse(raw).filter((x) => typeof x === "string"); } catch { return; }
      await moveInto(ids, path);
    });
  }

  async function moveInto(ids, path) {
    const failed = [];
    for (const id of ids) {
      try { await api.post(`/api/notes/${encodeURIComponent(id)}/move`, { folder: path }); } catch (err) { failed.push(err instanceof ApiError ? err.message : "Couldn't move it."); }
    }
    leaveSelecting();
    await load();
    host.refreshFolders();
    if (failed.length) openDialog({ title: "Some notes didn't move", description: failed[0], submitLabel: "OK", onSubmit: async () => {} });
  }

  // ---- actions on notes ----
  async function moveNotes(notes) {
    const first = notes[0];
    const folderChosen = await moveNoteDialog({ id: first.id, here: dirname(first.path), folders: host.folders() });
    if (folderChosen === null) return;
    // The first one moved inside the dialog; the rest follow it.
    if (notes.length > 1) await moveInto(notes.slice(1).map((n) => n.id), folderChosen); else { leaveSelecting(); await load(); }
    host.refreshFolders();
  }

  // One confirmation per note, so what each delete does is always spelled out.
  async function trashNotes(notes) {
    for (const n of notes) {
      const res = await trashNoteDialog({ id: n.id });
      if (!res) break;
      host.noteTrashed({ id: n.id, title: n.title || basename(n.path), local: res.local });
    }
    leaveSelecting();
    load();
    host.refreshFolders();
  }
  document.addEventListener("styli:trash-drop", (e) => {
    if (!element.isConnected) return;
    const notes = e.detail.map((id) => all.find((n) => n.id === id)).filter(Boolean);
    if (notes.length) trashNotes(notes);
  });

  async function newNoteDialog({ newFolder = false } = {}) {
    let created = null;
    const ok = await openDialog({
      title: "New note",
      fields: [
        textField({ label: "Name", name: "name", required: true, placeholder: "Lecture 13" }),
        textField({ label: "Folder", name: "folder", value: newFolder ? (folder ? folder + "/" : "") : folder, suggestions: host.folders(),
          help: "Leave it empty for the top level. Type a new name to make a new folder." }),
      ],
      submitLabel: "Create note",
      onSubmit: async (data) => {
        const name = noteFileName(String(data.get("name")));
        const f = folderPath(String(data.get("folder")));
        if (f === null) throw new UserError("Folder names can't start with a dot or contain a colon.");
        created = await api.post("/api/notes", { path: (f ? f + "/" : "") + name + ".md", text: `# ${name}\n\n` });
      },
    });
    if (!ok || !created) return;
    host.createdNote(created.id);
    host.refreshFolders();
  }

  // ---- select mode ----
  function setSelecting(on) {
    selecting = on;
    if (!on) picked.clear();
    element.classList.toggle("is-selecting", on);
    fabs.hidden = on;
    drawSelBar();
    if (state.loaded) draw();
  }
  const leaveSelecting = () => { if (selecting) setSelecting(false); };
  function toggle(id) {
    if (picked.has(id)) picked.delete(id); else picked.add(id);
    for (const el of element.querySelectorAll(`.sty-cover[data-id="${CSS.escape(id)}"]`)) el.classList.toggle("is-selected", picked.has(id));
    drawSelBar();
  }
  function drawSelBar() {
    selBar.hidden = !selecting;
    if (!selecting) return;
    const notes = [...picked].map((id) => all.find((n) => n.id === id)).filter(Boolean);
    const none = notes.length === 0;
    setChildren(selBar,
      h("span", { class: "sel-count" }, none ? "Select notes" : `${notes.length} selected`),
      h("button", { class: "sty-btn sty-btn--secondary", type: "button", disabled: none, onclick: () => {
        const allPinned = notes.every((n) => prefs.get().pinNotes.includes(n.id));
        for (const n of notes) if (prefs.get().pinNotes.includes(n.id) === allPinned) prefs.togglePin("notes", n.id);
        draw();
      } }, icon("pin", 16), "Pin"),
      h("button", { class: "sty-btn sty-btn--secondary", type: "button", disabled: none, onclick: () => moveNotes(notes) }, icon("move", 16), "Move"),
      h("button", { class: "sty-btn sty-btn--danger", type: "button", disabled: none, onclick: () => trashNotes(notes) }, icon("trash", 16), "Delete"),
      h("button", { class: "sty-btn sty-btn--primary", type: "button", onclick: () => setSelecting(false) }, "Done"));
  }

  // ---- the folder panel ----
  function setPanel(on) {
    panelOpen = on;
    panel.hidden = !on;
    panelBtn.setAttribute("aria-expanded", String(on));
    panelBtn.classList.toggle("is-open", on);
    if (on) { for (const p of ancestors(folder)) treeOpen.add(p); drawPanel(); }
  }
  function drawPanel() {
    if (!panelOpen) return;
    const tree = buildTree(host.folders());
    const row = (label, path, depth, node) => {
      const open = treeOpen.has(path);
      const link = h("a", { class: "panel-link" + (path === folder ? " is-active" : ""), href: path ? href.folder(path) : href.home(), "data-folder": path,
        style: `padding-left:${12 + depth * 16}px`, "aria-current": path === folder ? "page" : false, onclick: () => { if (window.matchMedia("(max-width: 899px)").matches) setPanel(false); } }, label);
      acceptDrops(link, path);
      const toggleBtn = node?.children.length
        ? h("button", { class: "nav-toggle", type: "button", "aria-expanded": String(open), "aria-label": `${open ? "Hide" : "Show"} the folders inside ${label}`,
          onclick: () => { if (open) treeOpen.delete(path); else treeOpen.add(path); drawPanel(); } }, icon("chevron", 16))
        : h("span", { class: "nav-toggle nav-toggle--none" });
      return h("div", { class: "nav-node" }, h("div", { class: "nav-row" }, link, toggleBtn),
        open && node ? h("div", { class: "nav-children" }, node.children.map((c) => row(c.name, c.path, depth + 1, c))) : null);
    };
    setChildren(panel, h("div", { class: "panel-head" }, h("h2", {}, "Folders"),
      h("button", { class: "sty-icon-btn", type: "button", "aria-label": "Close folders", onclick: () => setPanel(false) }, icon("close", 20))),
    row("Tabularium", "", 0, { children: tree }));
  }

  return { element, show, reload: load };
}

function snippetNodes(snippet) {
  const out = [];
  let rest = snippet.replace(/\s+/g, " ");
  while (rest) {
    const start = rest.indexOf(MATCH_START);
    if (start < 0) { out.push(rest.replaceAll(MATCH_END, "")); break; }
    if (start > 0) out.push(rest.slice(0, start));
    const end = rest.indexOf(MATCH_END, start);
    if (end < 0) { out.push(rest.slice(start + 1)); break; }
    out.push(h("mark", { class: "hit" }, rest.slice(start + 1, end)));
    rest = rest.slice(end + 1);
  }
  return out;
}

function debounce(fn, ms) {
  let t = null;
  return (...a) => { clearTimeout(t); t = setTimeout(() => fn(...a), ms); };
}
