// What the workspace shows for a folder with no note open: its note covers in a
// row, and the folders and notes in a list beneath, like a file manager's.
// Click selects, double-click or Enter opens, Ctrl or Shift click and the arrow
// keys extend the selection, Delete moves the selection to the trash, and the
// right-click or menu key opens a menu. Notes drag onto folders (in the list or
// the tree), onto a breadcrumb or onto the Trash tab.
import { startDone } from "../startcard.js";
import { api, ApiError } from "../api.js";
import { h, setChildren, skeletons, words, nameAt } from "../dom.js";
import { icon, folderIcon, sealIcon } from "../icons.js";
import { href } from "../router.js";
import { relativeTime, fullDate } from "../time.js";
import { openDialog, textField, UserError } from "../dialogs.js";
import { noteFileName, folderPath } from "../names.js";
import { showMenu, closeMenu } from "../menu.js";
import { prefs } from "../prefs.js";
import { moveNoteDialog, trashNoteDialog, trashManyDialog } from "../noteactions.js";
import { showToast } from "../toast.js";
import { childFolders, dirname, basename, folderColor, crumbs, coverText, byName, newNoteFolder } from "../folders.js";
import { loadPdfjs } from "./notebook.js";
import { thumbKey, getThumb, putThumb } from "../thumbcache.js";
import { openQuickNote } from "../quicknote.js";
import { openToday } from "../daily.js";
import { sumUp } from "../sumup.js";
import { newFromTemplate } from "../templates.js";
import { notePages } from "../notepages.js";
import { createFolderAsks } from "../folderasks.js";

const MATCH_START = "\u0001"; // the server marks search matches with these two control characters
const MATCH_END = "\u0002";
const KIND_LABEL = { ink: "ink", markdown: "Markdown", pdf: "PDF" }; // a chip's name in the empty folder's words
const PAGE = 200;
const MAX_NOTES = 5000;
export const DRAG_TYPE = "application/x-styli-notes";

// host: { folders(), refreshFolders(), noteTrashed({id,title,local}), createdNote(id), toggleTree(), pinsChanged() }
export function createFolderView(host) {
  let folder = "";
  let q = "";
  let meaning = false; // search by meaning (the atrium's linking reader) instead of by the words
  let all = []; // every note under `folder` (or the search results)
  let state = { loading: false, error: null, loaded: false, truncated: false };
  let seq = 0;
  let items = []; // what the list shows, in order
  let extras = []; // pinned items from other folders: covers on the first screen, not rows of the list
  let kind = "all"; // the filter chips: "all", "ink", "markdown" or "pdf"
  // A note's kind as the atrium keeps it: "ink", "markdown" or "pdf". A list from an atrium that sends none has
  // only the notebook flag, which still tells ink from Markdown.
  const noteKind = (n) => n.kind || (n.notebook ? "ink" : "markdown");
  const picked = new Set();
  let anchor = -1;
  let focusKey = null;
  const covers = new Map(); // id + modified -> cover text or pictures
  const asked = new Set(); // keys queued or being fetched, so a redraw does not ask twice

  // ---- the parts that stay put ----
  const treeBtn = h("button", { class: "sty-icon-btn", type: "button", "aria-label": "Show or hide the folders", onclick: () => host.toggleTree() }, icon("panel", 22));
  const title = h("h1", { class: "view-title" });
  const crumbBar = h("nav", { class: "crumbs", "aria-label": "Folder" });
  const searchInput = h("input", { type: "search", autocomplete: "off", spellcheck: "false", "aria-label": "Search notes" });
  const meaningBox = h("input", { type: "checkbox", onchange: () => { meaning = meaningBox.checked; if (q) load({ search: true }); } });
  const meaningToggle = h("label", { class: "sty-toggle", title: "Find notes about the same thing, not only with the same words" }, meaningBox, h("span"), "Match meaning");
  const newBtn = h("button", { class: "sty-btn sty-btn--primary", type: "button", onclick: () => newNoteDialog() }, icon("newnote", 18), "New note");
  const quickBtn = h("button", { class: "sty-btn sty-btn--secondary fv-quick", type: "button", onclick: () => { if (held) { held = false; return; } openQuickNote(); } }, icon("edit", 18), "Quick note");
  // Holding the quick button opens today's note instead of a quick note.
  let held = false;
  let holdTimer = null;
  const endHold = () => { clearTimeout(holdTimer); holdTimer = null; };
  quickBtn.addEventListener("pointerdown", () => {
    held = false; // a hold whose release fell outside the button left no click to clear it
    if (!prefs.get().daily) return;
    endHold();
    holdTimer = setTimeout(() => { held = true; openToday(); }, 600);
  });
  for (const ev of ["pointerup", "pointerleave", "pointercancel"]) quickBtn.addEventListener(ev, endHold);
  const menuBtn = h("button", { class: "sty-icon-btn", type: "button", "aria-label": "More", "aria-haspopup": "menu", "aria-expanded": "false" }, icon("menu", 24));
  const listBtn = h("button", { class: "sty-icon-btn", type: "button", "aria-label": "Show the list", "aria-expanded": "false", "aria-controls": "fv-drawer", onclick: () => setDrawer(!drawerOpen) }, icon("bullets", 22));
  const head = h("header", { class: "fv-head" }, treeBtn, h("div", { class: "fv-titles" }, title, crumbBar),
    h("div", { class: "fv-tools" }, h("label", { class: "sty-search" }, icon("search", 18), searchInput), quickBtn, newBtn, listBtn, menuBtn));
  const actions = h("div", { class: "fv-actions", hidden: true, role: "toolbar", "aria-label": "Selected items" });
  const status = h("p", { class: "list-status", role: "status", "aria-live": "polite" });
  const chips = h("div", { class: "fv-chips", role: "group", "aria-label": "Show" }, [["all", "All"], ["ink", "Ink"], ["markdown", "Markdown"], ["pdf", "PDF"]].map(([id, label]) =>
    h("button", { class: "sty-chip", type: "button", "aria-pressed": String(id === kind), "data-id": id, onclick: () => { kind = id; draw(); } }, label)));
  const filters = h("div", { class: "fv-filters" }, chips, meaningToggle);
  const coverBox = h("div", { class: "fv-sections" });
  const listEl = h("div", { class: "fv-list", role: "grid", "aria-label": "Folders and notes", "aria-multiselectable": "true" });
  const drawer = h("aside", { class: "fv-drawer", id: "fv-drawer", "aria-label": "List of folders and notes", inert: "" }, listEl);
  // Notes on the atrium that are not on this device (only on a device), and the atrium's search hits among them.
  const elsewhere = h("section", { class: "fv-elsewhere", "aria-label": "Not on this device", hidden: true });
  let notHere = [];
  let atriumHits = null; // ids, while searching
  const asks = createFolderAsks(() => load());
  const body = h("div", { class: "fv-body" }, asks.element, coverBox, elsewhere, drawer);
  const element = h("section", { class: "folderview", "aria-label": "Tabularium" }, head, filters, status, body, actions);

  // The name list slides out from the right over the covers; search opens it, for the snippets.
  let drawerOpen = false;
  function setDrawer(on) {
    drawerOpen = on;
    drawer.classList.toggle("is-open", on);
    drawer.inert = !on;
    listBtn.setAttribute("aria-expanded", String(on));
    listBtn.setAttribute("aria-label", on ? "Hide the list" : "Show the list");
  }

  searchInput.addEventListener("input", debounce(() => { q = searchInput.value.trim(); if (q) setDrawer(true); load({ search: true }); }, 250));
  searchInput.addEventListener("keydown", (e) => {
    if (e.key === "Escape" && searchInput.value) { searchInput.value = ""; q = ""; load({ search: true }); }
    if (e.key === "ArrowDown") { e.preventDefault(); setDrawer(true); focusRow(0); }
  });
  menuBtn.addEventListener("click", () => {
    if (menuBtn.getAttribute("aria-expanded") === "true") { closeMenu(); return; }
    menuBtn.setAttribute("aria-expanded", "true");
    menuBtn.replaceChildren(icon("close", 24));
    showMenu(listMenu(), { anchor: menuBtn, onClose: () => {
      menuBtn.setAttribute("aria-expanded", "false");
      menuBtn.replaceChildren(icon("menu", 24));
    } });
  });
  document.addEventListener("folders-changed", () => { if ((state.loaded || all.length) && element.isConnected) draw(); });

  function listMenu() {
    const p = prefs.get();
    const items = [
      p.daily ? { label: "Today's note", icon: "edit", onSelect: () => openToday() } : null,
      { label: "New note", icon: "newnote", onSelect: () => newNoteDialog() },
      { label: "New note in a new folder", icon: "folder", onSelect: () => newNoteDialog({ newFolder: true }) },
      { label: "New folder", icon: "folder", onSelect: () => newFolderDialog() },
      { label: "New from template…", icon: "newnote", onSelect: () => newFromTemplate(folder) },
    ];
    if (folder) items.push({ label: "Sum up this folder", icon: "newnote", onSelect: () => sumUpFolder() });
    items.push(
      { separator: true },
      { label: "Sort by", items: [
        { label: "Name", checked: p.sort === "name", onSelect: () => { prefs.set({ sort: "name" }); draw(); } },
        { label: "Last edited", checked: p.sort === "edited", onSelect: () => { prefs.set({ sort: "edited" }); draw(); } },
      ] },
      { label: "Daily notes", checked: p.daily, onSelect: () => { prefs.set({ daily: !p.daily }); draw(); } },
    );
    return items.filter(Boolean);
  }

  // Writes a summing up of every listed note, saves it in this folder, and opens it.
  async function sumUpFolder() {
    const name = folder.slice(folder.lastIndexOf("/") + 1);
    showToast("Summing up…");
    try {
      const id = await sumUp(all.map((n) => n.id), folder, name, "From the notes in " + name + ".");
      location.hash = href.note(id);
    } catch (err) {
      showToast(err instanceof ApiError ? err.message : "Something went wrong.");
    }
  }

  // ---- loading ----
  // A new search changes only which notes are listed, so the folders are not fetched again for it.
  async function load({ search = false } = {}) {
    const my = ++seq;
    state = { ...state, loading: true, error: null };
    draw();
    try {
      let out = [];
      if (q && meaning) { // best first, from the atrium; only this folder's
        const { notes } = await api.get("/api/search/meaning?" + new URLSearchParams({ q }));
        out = folder ? notes.filter((n) => n.path.startsWith(folder + "/")) : notes;
      } else out = await notePages(async (limit, offset) => {
        const params = new URLSearchParams({ limit: String(limit), offset: String(offset) });
        if (q) params.set("q", q);
        if (folder) params.set("folder", folder);
        return (await api.get("/api/notes?" + params)).notes;
      }, PAGE, MAX_NOTES, (notes) => {
        if (my !== seq) return false;
        if (search || state.loaded && all.length > notes.length) return true; // what is there stays until all of it is here
        all = notes;
        state = { loading: false, error: null, loaded: false, truncated: false };
        draw();
        return true;
      });
      if (!out || my !== seq) return; // a newer request has taken over
      all = out;
      prefs.seen(out);
      notHere = (await api.get("/api/nothere").catch(() => ({ notes: [] }))).notes;
      atriumHits = q && !meaning ? new Set((await api.get("/api/atrium/search?" + new URLSearchParams({ q })).catch(() => ({ hits: [] }))).hits.map((x) => x.id)) : null;
      if (my !== seq) return;
      state = { loading: false, error: null, loaded: true, truncated: out.length >= MAX_NOTES };
      if (!search) host.refreshFolders();
      host.pinsChanged();
    } catch (err) {
      if (my !== seq) return;
      state = { ...state, loading: false, error: err };
    }
    draw();
  }

  function show(path) {
    const moved = path !== folder || !state.loaded;
    folder = path;
    if (moved) {
      q = "";
      searchInput.value = "";
      picked.clear();
      anchor = -1;
      all = []; // the notes of the folder before must not stay on screen
      state = { loading: false, error: null, loaded: false, truncated: false };
    }
    load();
    asks.load();
    drawChrome();
  }

  // ---- drawing ----
  function drawChrome() {
    title.textContent = folder ? basename(folder) : "Tabularium";
    document.title = folder ? `${basename(folder)} — Styli` : "Tabularium — Styli";
    searchInput.placeholder = "Search " + (folder ? basename(folder) : "all notes");
    setChildren(crumbBar, folder ? crumbs(folder).flatMap((c, i, a) => [
      i ? h("span", { "aria-hidden": "true" }, "/") : null,
      i === a.length - 1 ? h("span", { "aria-current": "page" }, c.name) : dropLink(c.path, c.name),
    ]) : null);
    crumbBar.hidden = !folder;
    quickBtn.hidden = !!folder; // quick notes only from the top of the Tabularium; in a folder, New note puts it there
    quickBtn.title = prefs.get().daily ? "Quick note (hold for today's note)" : "";
  }

  function dropLink(path, name) {
    const a = h("a", { class: "crumb", href: path ? href.folder(path) : href.home() }, name);
    acceptDrops(a, path);
    return a;
  }

  function sorted(list) {
    const by = prefs.get().sort;
    return [...list].sort(by === "name" ? (a, b) => byName(a.title || basename(a.path), b.title || basename(b.path)) : (a, b) => (a.modified < b.modified ? 1 : -1));
  }

  function buildItems() {
    const shown = kind === "all" ? all : all.filter((n) => noteKind(n) === kind);
    extras = [];
    if (q) return (meaning ? shown : sorted(shown)).map((n) => noteItem(n)); // by meaning keeps the closest first
    const subs = childFolders(host.folders(), folder).map((p) => ({ key: "f:" + p, kind: "folder", path: p, name: basename(p),
      count: shown.filter((n) => n.path.startsWith(p + "/")).length }));
    const notes = sorted(shown.filter((n) => dirname(n.path) === folder)).map((n) => noteItem(n));
    const list = kind === "all" ? [...subs, ...notes] : [...subs.filter((f) => f.count), ...notes];
    if (!folder) {
      const p = prefs.get();
      extras = [...p.pinFolders.filter((f) => f.includes("/") && host.folders().includes(f)).map((f) => ({ key: "f:" + f, kind: "folder", path: f, name: basename(f), count: shown.filter((n) => n.path.startsWith(f + "/")).length })),
        ...shown.filter((n) => p.pinNotes.includes(n.id) && dirname(n.path)).map((n) => noteItem(n))];
    }
    return list;
  }
  const isPinned = (it) => (it.kind === "folder" ? prefs.get().pinFolders.includes(it.path) : prefs.get().pinNotes.includes(it.id));
  const itemAt = (i) => items[i] ?? extras[i - items.length];
  const itemByKey = (key) => items.find((x) => x.key === key) ?? extras.find((x) => x.key === key);

  const section = (label, cards) => (cards.length ? h("div", { class: "fv-section" }, h("p", { class: "fv-section-title", "aria-hidden": "true" }, label), h("div", { class: "fv-covers" }, cards)) : null);

  // The covers before the notes are read, under the headings they will have: the folders are known already, the notes not.
  function drawSkeleton() {
    const cards = (n, page) => skeletons(n, (i) => h("div", { class: "sty-cover" }, page(), h("span", { class: "sty-cover-name" }, nameAt(i)), h("span", { class: "sty-cover-meta" }, words("Edited 3 days ago"))));
    const notes = (n) => cards(n, () => h("div", { class: "sty-cover-page" }));
    if (q) return setChildren(coverBox, h("div", { class: "fv-covers" }, notes(12)));
    const p = prefs.get();
    setChildren(coverBox, section("Pinned", folder ? [] : notes(p.pinFolders.length + p.pinNotes.length)),
      section("Folders", kind === "all" ? childFolders(host.folders(), folder).map((path) => folderCard({ key: "f:" + path, kind: "folder", path, name: basename(path), count: null })) : []),
      section("Files", notes(12)));
  }

  // The covers under their headings, as the apps have them: what is pinned (on the first screen), the folders, the files.
  function drawCovers() {
    const card = (it) => (it.kind === "folder" ? folderCard(it) : coverCard(it));
    const part = (label, list) => section(label, list.map(card));
    const shown = items.slice(0, 300);
    if (q) return setChildren(coverBox, h("div", { class: "fv-covers" }, shown.map(card)));
    setChildren(coverBox, folder ? null : part("Pinned", [...items.filter(isPinned), ...extras]),
      part("Folders", shown.filter((it) => it.kind === "folder")), part("Files", shown.filter((it) => it.kind === "note")));
  }
  const noteItem = (n) => ({ key: "n:" + n.id, kind: "note", id: n.id, name: n.title || basename(n.path), note: n });

  function draw() {
    drawChrome();
    status.textContent = "";
    for (const c of chips.children) c.setAttribute("aria-pressed", String(c.dataset.id === kind));
    element.setAttribute("aria-busy", String(state.loading && !state.loaded));
    if (state.error) {
      setChildren(coverBox);
      return setChildren(listEl, h("div", { class: "banner banner--danger", role: "alert" },
        h("span", { class: "grow" }, state.error instanceof ApiError ? state.error.message : "Something went wrong."),
        h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: load }, "Try again")));
    }
    // The first page is here but the rest is still on its way: show what there is.
    if (!state.loaded && !(all.length && !state.loading)) { drawSkeleton(); return setChildren(listEl); }
    items = buildItems();
    for (const k of [...picked]) if (!itemByKey(k)) picked.delete(k);
    if (items.length + extras.length) drawCovers(); else if (state.loaded) setChildren(coverBox, nothing());
    if (q) status.textContent = `${all.length}${state.truncated ? "+" : ""} ${all.length === 1 ? "note" : "notes"}`;
    if (!items.length) {
      setChildren(listEl, state.loaded ? nothing() : null);
    } else {
      setChildren(listEl, listHeader(), items.map(rowFor));
    }
    if (state.truncated) listEl.append(h("p", { class: "view-sub" }, `Showing the first ${MAX_NOTES} notes. Search or open a folder to find the rest.`));
    drawElsewhere();
    drawActions();
    syncPicked();
    observeCovers();
    const f = focusKey && listEl.querySelector(`[data-key="${CSS.escape(focusKey)}"]`);
    if (f && listEl.contains(document.activeElement)) f.focus({ preventScroll: true });
  }

  const nothing = () => h("div", { class: "list-empty" }, q
    ? [h("strong", {}, "No notes match"), h("span", {}, ` “${q}”.`), h("span", { class: "view-sub" }, "Try fewer or different words.")]
    : kind !== "all" ? h("strong", {}, `No ${KIND_LABEL[kind]} notes here`)
    : [h("strong", {}, folder ? "Nothing in this folder yet" : "Your tabularium is empty"),
      h("span", { class: "view-sub" }, "Press New note to write one, or drop Markdown files into your vault folder and they will appear here.")]);

  function drawElsewhere() {
    const list = atriumHits ? notHere.filter((n) => atriumHits.has(n.id)) : notHere.filter((n) => !folder || dirname(n.path) === folder);
    elsewhere.hidden = list.length === 0;
    setChildren(elsewhere, list.length ? [h("h2", { class: "fv-elsewhere-title" }, "Not on this device"),
      h("div", { class: "fv-covers" }, list.map((n) => {
        // The same cover card as a note here, dimmed: nothing of it is on this device to draw.
        const where = dirname(n.path);
        const kind = { ink: "Notebook", pdf: "PDF" }[n.kind] || "Markdown";
        const meta = n.downloading ? "Downloading at the next sync" : [kind, !folder && where ? where : ""].filter(Boolean).join(" · ");
        return h("div", { class: "sty-cover fv-elsewhere-card" },
          h("button", { class: "fv-elsewhere-open", type: "button", "aria-label": `Open ${notHereName(n.path)}`, onclick: () => fetchNote(n, false) },
            h("div", { class: "sty-cover-page", "aria-hidden": "true" }, kind)),
          h("span", { class: "sty-cover-name" }, notHereName(n.path)),
          h("span", { class: "sty-cover-meta" }, meta),
          n.downloading ? null : h("button", { class: "sty-icon-btn fv-elsewhere-get", type: "button", "aria-label": "Download to this device", title: "Download to this device", onclick: () => fetchNote(n, true) }, icon("download", 18)));
      }))] : null);
  }

  // Brings a note here: to open it (it may be removed again when room runs short) or, with keep, for good.
  async function fetchNote(n, keep) {
    status.textContent = "Downloading…";
    try {
      const r = await api.post(`/api/notes/${encodeURIComponent(n.id)}/${keep ? "download" : "open"}`);
      if (!r.here) status.textContent = "The atrium can't be reached. It downloads at the next sync.";
      else if (keep) status.textContent = `“${notHereName(n.path)}” is on this device now.`;
      else { location.hash = href.note(n.id); return; }
    } catch (err) {
      status.textContent = `Could not download “${notHereName(n.path)}”: ${err.message}`;
    }
    load();
  }

  function listHeader() {
    const by = prefs.get().sort;
    const col = (key, label) => h("button", { class: "fv-colhead", type: "button", "aria-pressed": String(by === key), onclick: () => { prefs.set({ sort: key }); draw(); } }, label);
    return h("div", { class: "fv-row fv-row--head", role: "row" },
      h("span", { role: "columnheader" }, col("name", "Name")),
      h("span", { role: "columnheader" }),
      h("span", { role: "columnheader", class: "fv-when" }, col("edited", "Edited")));
  }

  function rowFor(it, i) {
    const n = it.note;
    const pinned = it.kind === "folder" ? prefs.get().pinFolders.includes(it.path) : prefs.get().pinNotes.includes(it.id);
    const el = h("div", { class: "fv-row", role: "row", tabindex: i === 0 ? "0" : "-1", "data-key": it.key, "aria-selected": String(picked.has(it.key)), draggable: it.kind === "note" ? "true" : false },
      h("span", { role: "gridcell", class: "fv-name" }, it.kind === "folder" ? folderIcon(folderColor(it.path), 22, 17) : icon("newnote", 20),
        h("span", { class: "fv-title" }, it.name), pinned ? sealIcon(16) : null,
        it.kind === "folder" ? h("span", { class: "fv-count" }, `${it.count} ${it.count === 1 ? "file" : "files"}`) : null,
        n?.conflict ? h("span", { class: "sty-chip sty-chip--danger" }, "Disputed") : null,
        n && !n.notebook && !n.path.toLowerCase().endsWith(".md") ? h("span", { class: "sty-chip" }, "File only") : null,
        q && n ? h("span", { class: "fv-where" }, dirname(n.path) || "Top level") : null,
        q && n?.snippet ? h("span", { class: "fv-snippet" }, snippetNodes(n.snippet)) : null),
      h("span", { role: "gridcell", class: "fv-item-actions" }),
      h("span", { role: "gridcell", class: "fv-when" }, n ? h("time", { datetime: n.modified, title: fullDate(n.modified) }, relativeTime(n.modified)) : ""));
    wire(el, it, i);
    return el;
  }

  // A notebook's thumbnail is its cover, or else its first page, as the atrium draws it, with an imported PDF's own page
  // behind the ink. Only the parts of the PDF that page needs are fetched, and the picture of it is kept in this
  // browser, so a reload fetches nothing from the PDF until it changes.
  async function notebookCover(url, { pages, cover }) {
    const p = cover >= 0 ? { index: cover } : pages.find((x) => !x.error);
    if (!p) return "";
    const src = `${url}/pages/${p.index}`;
    if (!(p.pdf_page > 0 && p.source >= 0)) return { src };
    const key = thumbKey(p);
    const kept = await getThumb(url, key);
    if (kept) return { src: src + "?behind=1", under: kept };
    try {
      const doc = await (await loadPdfjs()).getDocument({ url: `${url}/files/${p.source}`, isEvalSupported: false, disableStream: true, disableAutoFetch: true }).promise;
      try {
        const page = await doc.getPage(p.pdf_page);
        const viewport = page.getViewport({ scale: 400 / page.getViewport({ scale: 1 }).width });
        const canvas = h("canvas", { width: Math.ceil(viewport.width), height: Math.ceil(viewport.height) });
        await page.render({ canvas, viewport }).promise;
        const under = canvas.toDataURL();
        putThumb(url, key, under);
        return { src: src + "?behind=1", under };
      } finally {
        doc.loadingTask.destroy();
      }
    } catch {
      return { src }; // without the original, the atrium's picture says it is missing
    }
  }
  function fillCover(page, cover) {
    page.classList.toggle("fv-cover-picture", !!cover.src);
    if (!cover.src) page.textContent = cover;
    else page.replaceChildren(...[cover.under, cover.src].filter(Boolean).map((src) => h("img", { src, alt: "" })));
  }

  const indexOf = (it) => { const i = items.indexOf(it); return i < 0 ? items.length + extras.indexOf(it) : i; };

  function coverCard(it) {
    const n = it.note;
    const page = h("div", { class: "sty-cover-page", "data-cover": n.id, "data-mod": n.modified, "aria-hidden": "true" });
    if (n.notebook) page.dataset.notebook = "1";
    const cached = covers.get(n.id + n.modified);
    if (cached !== undefined) fillCover(page, cached);
    const el = h("div", { class: "sty-cover", "data-key": it.key, "aria-hidden": "true", draggable: "true" }, page,
      h("span", { class: "sty-cover-name" }, it.name, isPinned(it) ? sealIcon(14) : null),
      h("span", { class: "sty-cover-meta" }, "Edited " + relativeTime(n.modified)),
      h("div", { class: "fv-cover-actions", hidden: true }));
    wire(el, it, indexOf(it));
    return el;
  }

  function folderCard(it) {
    const el = h("div", { class: "sty-cover fv-folder-card", "data-key": it.key, "aria-hidden": "true" },
      h("div", { class: "sty-cover-page fv-folder-page", "aria-hidden": "true" }, folderIcon(folderColor(it.path), 64, 50)),
      h("span", { class: "sty-cover-name" }, it.name, isPinned(it) ? sealIcon(14) : null),
      h("span", { class: "sty-cover-meta" }, it.count == null ? words("12 files") : `${it.count} ${it.count === 1 ? "file" : "files"}`),
      h("div", { class: "fv-cover-actions", hidden: true }));
    if (it.count == null) el.inert = true; // not counted yet: only its place (drawSkeleton)
    wire(el, it, indexOf(it));
    return el;
  }

  // Click, double-click, drag and menu for a row or a cover.
  function wire(el, it, i) {
    el.addEventListener("click", (e) => {
      if (e.target.closest("a, button")) return;
      focusKey = it.key;
      if (window.matchMedia("(pointer: coarse)").matches && !e.shiftKey && !e.ctrlKey && !e.metaKey) return open(it);
      choose(i, { shift: e.shiftKey, toggle: e.ctrlKey || e.metaKey });
    });
    el.addEventListener("dblclick", (e) => { if (e.target.closest("a, button")) return; open(it); });
    if (it.kind === "folder") acceptDrops(el, it.path);
    if (it.kind === "note") {
      el.addEventListener("dragstart", (e) => {
        if (!picked.has(it.key)) choose(i, {});
        const ids = [...picked].filter((k) => k.startsWith("n:")).map((k) => k.slice(2));
        e.dataTransfer.setData(DRAG_TYPE, JSON.stringify(ids));
        e.dataTransfer.effectAllowed = "move";
        document.body.classList.add("is-dragging");
      });
      el.addEventListener("dragend", () => document.body.classList.remove("is-dragging"));
    }
    onMenu(el, () => { if (!picked.has(it.key)) choose(i, {}); return itemMenu(); });
  }

  const open = (it) => { location.hash = it.kind === "folder" ? href.folder(it.path) : href.note(it.id, q ? it.note?.page : 0); };

  function choose(i, { shift = false, toggle = false }) {
    const it = itemAt(i);
    if (!it) return;
    if (shift && anchor >= 0) {
      const [a, b] = [Math.min(anchor, i), Math.max(anchor, i)];
      if (!toggle) picked.clear();
      for (let k = a; k <= b; k++) picked.add(itemAt(k).key);
    } else if (toggle) {
      if (picked.has(it.key)) picked.delete(it.key); else picked.add(it.key);
      anchor = i;
    } else {
      picked.clear();
      picked.add(it.key);
      anchor = i;
    }
    focusKey = it.key;
    syncPicked();
    drawActions();
  }

  function syncPicked() {
    const singleKey = picked.size === 1 ? [...picked][0] : null;
    for (const el of element.querySelectorAll("[data-key]")) {
      const on = picked.has(el.dataset.key);
      el.classList.toggle("is-selected", on);
      if (el.classList.contains("fv-row")) el.setAttribute("aria-selected", String(on));
      if (el.classList.contains("sty-cover")) el.setAttribute("aria-hidden", String(!(on && singleKey)));
      const box = el.querySelector(".fv-item-actions, .fv-cover-actions");
      if (!box) continue;
      if (box.classList.contains("fv-cover-actions")) box.hidden = !(on && singleKey); // a row's cell stays in its column, empty
      setChildren(box, on && singleKey ? itemActions(itemByKey(singleKey)) : null);
    }
  }

  function focusRow(i) {
    const it = items[Math.max(0, Math.min(items.length - 1, i))];
    const el = it && listEl.querySelector(`[data-key="${CSS.escape(it.key)}"].fv-row`);
    if (!el) return;
    for (const r of listEl.querySelectorAll(".fv-row[tabindex]")) r.tabIndex = -1;
    el.tabIndex = 0;
    el.focus();
    focusKey = it.key;
  }

  listEl.addEventListener("keydown", (e) => {
    if (e.target.closest?.("button")) return; // the item buttons handle their own keys
    const row = e.target.closest?.(".fv-row[data-key]");
    if (!row) return;
    const i = items.findIndex((x) => x.key === row.dataset.key);
    const move = (to) => {
      e.preventDefault();
      const j = Math.max(0, Math.min(items.length - 1, to));
      focusRow(j);
      if (e.shiftKey) choose(j, { shift: true }); else if (!e.ctrlKey && !e.metaKey) choose(j, {});
    };
    switch (e.key) {
      case "ArrowDown": return move(i + 1);
      case "ArrowUp": return i === 0 ? (e.preventDefault(), searchInput.focus()) : move(i - 1);
      case "Home": return move(0);
      case "End": return move(items.length - 1);
      case "Enter": e.preventDefault(); return open(items[i]);
      case " ": e.preventDefault(); return choose(i, { toggle: true });
      case "a": if (e.ctrlKey || e.metaKey) { e.preventDefault(); items.forEach((x) => picked.add(x.key)); syncPicked(); drawActions(); } return;
      case "Delete": e.preventDefault(); return trashPicked();
      case "Escape": picked.clear(); syncPicked(); drawActions(); return;
      default:
    }
  });

  // ---- actions on the selection ----
  const pickedNotes = () => [...picked].filter((k) => k.startsWith("n:")).map((k) => all.find((n) => n.id === k.slice(2))).filter(Boolean);
  const pickedFolders = () => [...picked].filter((k) => k.startsWith("f:")).map((k) => k.slice(2));
  const trashPicked = () => { const ns = pickedNotes(); if (ns.length) trashNotes(ns); };

  function drawActions() {
    const ns = pickedNotes();
    const fs = pickedFolders();
    actions.hidden = picked.size < 2; // one selection acts on the item itself, in the item
    if (actions.hidden) return setChildren(actions);
    const label = ns.length && fs.length ? `${picked.size} selected` : ns.length ? `${ns.length} ${ns.length === 1 ? "note" : "notes"} selected` : `${fs.length} ${fs.length === 1 ? "folder" : "folders"} selected`;
    setChildren(actions,
      h("span", { class: "sel-count" }, label),
      h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => pinPicked() }, icon("pin", 16), "Pin"),
      h("button", { class: "sty-btn sty-btn--secondary", type: "button", disabled: !ns.length, onclick: () => moveNotes(ns) }, icon("move", 16), "Move…"),
      h("button", { class: "sty-btn sty-btn--danger", type: "button", disabled: !ns.length, onclick: () => trashNotes(ns) }, icon("trash", 16), "Delete…"),
      h("button", { class: "sty-btn sty-btn--ghost", type: "button", onclick: clearPicked }, "Clear"));
  }

  // The actions for one selected item, shown on the item itself (list row and cover).
  function itemActions(it) {
    if (!it) return null;
    const n = it.kind === "note" ? it.note : null;
    const pinned = it.kind === "folder" ? prefs.get().pinFolders.includes(it.path) : prefs.get().pinNotes.includes(it.id);
    const refocus = () => { const i = items.findIndex((x) => x.key === it.key); if (i >= 0) focusRow(i); };
    const btn = (label, ic, onclick) => h("button", { class: "fv-act", type: "button", "aria-label": label, title: label, onclick }, icon(ic, 16));
    return [
      btn((pinned ? "Unpin " : "Pin ") + it.name, "pin", () => { pinPicked(); refocus(); }),
      n ? btn("Move " + it.name, "move", () => moveNotes([n])) : null,
      n ? btn("Delete " + it.name, "trash", () => trashNotes([n])) : null,
      btn("Clear selection", "close", clearPicked),
    ].filter(Boolean);
  }

  function clearPicked() {
    const key = picked.size ? [...picked][0] : null;
    picked.clear();
    syncPicked();
    drawActions();
    const i = key ? items.findIndex((x) => x.key === key) : -1;
    if (i >= 0) focusRow(i);
  }

  function pinPicked() {
    const p = prefs.get();
    const nIds = pickedNotes().map((n) => n.id);
    const fPaths = pickedFolders();
    const allPinned = nIds.every((id) => p.pinNotes.includes(id)) && fPaths.every((f) => p.pinFolders.includes(f));
    for (const id of nIds) if (p.pinNotes.includes(id) === allPinned) prefs.togglePin("notes", id);
    for (const f of fPaths) if (p.pinFolders.includes(f) === allPinned) prefs.togglePin("folders", f);
    draw();
    host.pinsChanged();
  }

  function itemMenu() {
    const ns = pickedNotes();
    const fs = pickedFolders();
    const one = picked.size === 1 ? itemByKey([...picked][0]) : null;
    const allPinned = ns.every((n) => prefs.get().pinNotes.includes(n.id)) && fs.every((f) => prefs.get().pinFolders.includes(f));
    return [
      one ? { label: "Open", icon: "eye", onSelect: () => open(one) } : null,
      one?.kind === "note" ? { label: "Open to the side", icon: "panel", onSelect: () => host.openSide(one.id) } : null,
      { label: allPinned ? "Unpin" : "Pin", icon: "pin", onSelect: pinPicked },
      ns.length ? { label: "Move…", icon: "move", onSelect: () => moveNotes(ns) } : null,
      ns.length ? { separator: true } : null,
      ns.length ? { label: "Delete…", icon: "trash", danger: true, onSelect: () => trashNotes(ns) } : null,
    ].filter(Boolean);
  }
  host.folderMenu = (path) => [
    { label: "Open", onSelect: () => { location.hash = href.folder(path); } },
    { label: prefs.get().pinFolders.includes(path) ? "Unpin" : "Pin", icon: "pin", onSelect: () => { prefs.togglePin("folders", path); draw(); host.pinsChanged(); } },
  ];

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
  host.onMenu = onMenu;

  // Cover text is fetched when a cover scrolls into view, a few at a time.
  const queue = [];
  let active = 0;
  const observer = typeof IntersectionObserver === "undefined" ? null : new IntersectionObserver((entries) => {
    for (const en of entries) {
      if (!en.isIntersecting) continue;
      observer.unobserve(en.target);
      const key = en.target.dataset.cover + en.target.dataset.mod;
      if (covers.has(key) || asked.has(key) || !en.target.dataset.cover) continue;
      asked.add(key);
      queue.push([en.target.dataset.cover, key, en.target.dataset.notebook]);
    }
    pump();
  }, { rootMargin: "200px" });
  function observeCovers() {
    if (!observer) return;
    for (const el of element.querySelectorAll("[data-cover]")) observer.observe(el);
  }
  function pump() {
    while (active < 4 && queue.length) {
      const [id, key, notebook] = queue.shift();
      active++;
      const url = "/api/notes/" + encodeURIComponent(id);
      const get = notebook
        ? api.get(url + "/pages").then((res) => notebookCover(url, res))
        : api.get(url + "?cover=1").then((n) => coverText(n.text || ""));
      get.then((cover) => {
        covers.set(key, cover);
        for (const same of element.querySelectorAll(`[data-cover="${CSS.escape(id)}"]`)) fillCover(same, cover);
      }).catch(() => {}).finally(() => { asked.delete(key); active--; pump(); });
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
  host.drop = acceptDrops;

  async function undoMoves(moved, to) {
    let changed = false;
    const failed = [];
    for (const m of moved) {
      try {
        const cur = await api.get(`/api/notes/${encodeURIComponent(m.id)}`);
        if (dirname(cur.path || "") !== to) { changed = true; continue; }
        await api.post(`/api/notes/${encodeURIComponent(m.id)}/move`, { folder: m.from });
      } catch (err) {
        failed.push(err instanceof ApiError ? err.message : "Couldn't undo move.");
      }
    }
    await load();
    host.refreshFolders();
    if (failed.length) showToast(failed[0]);
    else if (changed) showToast("It has changed since, so it was left as it is.");
  }

  async function moveInto(ids, path) {
    const failed = [];
    const moved = [];
    for (const id of ids) {
      const note = all.find((n) => n.id === id);
      const from = note ? dirname(note.path) : folder;
      const title = note ? (note.title || basename(note.path)) : "Note";
      try {
        await api.post(`/api/notes/${encodeURIComponent(id)}/move`, { folder: path });
        if (from !== path) moved.push({ id, from, title });
      } catch (err) { failed.push(err instanceof ApiError ? err.message : "Couldn't move it."); }
    }
    picked.clear();
    await load();
    host.refreshFolders();
    if (failed.length) openDialog({ title: "Some notes didn't move", description: failed[0], submitLabel: "OK", onSubmit: async () => {} });
    else if (moved.length) {
      const where = path || "Top level";
      const msg = moved.length === 1 ? `“${moved[0].title}” moved to ${where}.` : `Moved ${moved.length} notes to ${where}.`;
      showToast(msg, { actionLabel: "Undo", onAction: () => undoMoves(moved, path) });
    }
  }

  // ---- actions on notes ----
  async function moveNotes(notes) {
    const first = notes[0];
    const fromFirst = dirname(first.path);
    const titleFirst = first.title || basename(first.path);
    const folderChosen = await moveNoteDialog({ id: first.id, here: fromFirst, folders: host.folders() });
    if (folderChosen === null) return;
    if (notes.length > 1) {
      await moveInto(notes.slice(1).map((n) => n.id), folderChosen);
    } else {
      picked.clear();
      await load();
      host.refreshFolders();
      if (fromFirst !== folderChosen) {
        const where = folderChosen || "Top level";
        showToast(`“${titleFirst}” moved to ${where}.`, {
          actionLabel: "Undo",
          onAction: () => undoMoves([{ id: first.id, from: fromFirst, title: titleFirst }], folderChosen),
        });
      }
    }
  }

  // One confirmation per note, so what each delete does is always spelled out.
  async function trashNotes(notes) {
    if (notes.length > 1) return trashMany(notes);
    for (const n of notes) {
      const res = await trashNoteDialog({ id: n.id });
      if (!res) break;
      host.noteTrashed({ id: n.id, title: n.title || basename(n.path), local: res.local });
    }
    picked.clear();
    load();
    host.refreshFolders();
  }

  // A group asks once (never per note), and the page believes it at once: the rows go, the trash calls catch up behind
  // them, and the reload at the end sets the list straight — whatever refused comes back.
  async function trashMany(notes) {
    const res = await trashManyDialog({ count: notes.length });
    if (!res) return;
    const gone = new Set(notes.map((n) => n.id));
    picked.clear();
    syncPicked();
    drawActions();
    items = items.filter((x) => x.kind !== "note" || !gone.has(x.note.id));
    draw();
    for (const n of notes) {
      try {
        await api.post(`/api/notes/${encodeURIComponent(n.id)}/${res.local ? "clear" : "trash"}`);
        host.noteTrashed({ id: n.id, title: n.title || basename(n.path), local: res.local });
      } catch (e) { /* the reload brings back whatever refused */ }
    }
    load();
    host.refreshFolders();
  }
  // A quick note saved from anywhere: the list and the folders show it (a Quick notes folder may be new).
  document.addEventListener("styli:quicknote-saved", () => {
    if (!element.isConnected) return;
    load();
    host.refreshFolders();
  });
  // The first-run tour put its sample in place of the notes, or took it away again (tour.js).
  document.addEventListener("styli:tour", (e) => {
    if (!e.detail?.reload) return;
    load();
    host.refreshFolders();
  });
  // Notes brought in from another app: the same, for the Imported folder.
  document.addEventListener("styli:notes-imported", () => {
    if (!element.isConnected) return;
    load();
    host.refreshFolders();
  });
  document.addEventListener("styli:trash-drop", (e) => {
    if (!element.isConnected || element.closest("[hidden]")) return;
    const notes = e.detail.map((id) => all.find((n) => n.id === id)).filter(Boolean);
    if (notes.length) trashNotes(notes);
  });

  async function newNoteDialog({ newFolder = false, inFolder = folder } = {}) {
    let created = null;
    const st = await api.get("/api/settings").catch(() => null);
    const filerOn = st?.hub?.ai?.filer_on === true;
    const ok = await openDialog({
      title: "New note",
      fields: [
        textField({ label: "Name", name: "name", required: true, placeholder: "Lecture 13" }),
        textField({ label: "Folder", name: "folder", value: newFolder ? (inFolder ? inFolder + "/" : "") : inFolder, suggestions: host.folders(),
          help: filerOn
            ? "Leave it empty to put it in the Inbox, where the AI files it. A folder you type keeps the note there."
            : "Leave it empty for the top level. Type a new name to make a new folder." }),
      ],
      submitLabel: "Create note",
      onSubmit: async (data) => {
        const name = noteFileName(String(data.get("name")));
        const f = folderPath(String(data.get("folder")));
        if (f === null) throw new UserError("Folder names can't start with a dot or contain a colon.");
        const target = newNoteFolder(f, filerOn);
        created = await api.post("/api/notes", { path: (target ? target + "/" : "") + name + ".md", text: `# ${name}\n\n` });
      },
    });
    if (!ok || !created) return;
    if (newFolder) startDone("folder");
    host.createdNote(created.id);
    host.refreshFolders();
  }

  // A folder with nothing in it yet: the place for notes to come. It is this device's until one is moved into it.
  async function newFolderDialog() {
    let made = "";
    const ok = await openDialog({
      title: "New folder",
      fields: [textField({ label: "Name", name: "name", required: true, placeholder: "Maths", value: folder ? folder + "/" : "",
        suggestions: host.folders(), help: "Type a name, or a path such as Maths/2026, to make every folder on it." })],
      submitLabel: "Make folder",
      onSubmit: async (data) => {
        const into = folderPath(String(data.get("name")));
        if (!into) throw new UserError("Folder names can't start with a dot or contain a colon.");
        made = (await api.post("/api/folders", { path: into })).path;
      },
    });
    if (!ok || !made) return;
    await host.refreshFolders();
    showToast(`Made “${basename(made)}”.`);
  }

  return { element, show, reload: load, newNote: newNoteDialog, focusList: () => focusRow(0), searchFocus: () => searchInput.focus() };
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

// The name a note not on this device shows as: its last part without .ink, .md or .pdf.
export const notHereName = (path) => basename(path).replace(/\.(ink|md|pdf)$/i, "");
