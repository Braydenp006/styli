// The folder tree beside the notes, like a desktop file manager's: Pinned and
// Recent at the top, then Tabularium and its folders. It is a proper tree for
// the keyboard (arrows move, Right opens a folder, Left closes it or goes up,
// Enter opens, Home and End jump), and folders accept notes dragged onto them.
import { h, setChildren } from "../dom.js";
import { icon, folderIcon } from "../icons.js";
import { href } from "../router.js";
import { prefs } from "../prefs.js";
import { buildTree, ancestors } from "../tree.js";
import { basename, dirname, byName, folderColor } from "../folders.js";
import { api } from "../api.js";

// host: { folders(), drop(el, path), onMenu(el, items) }  (drop and menu come from the folder view, so both share one set of rules)
export function createFolderTree(host) {
  const treeEl = h("ul", { class: "ftree", role: "tree", "aria-label": "Folders" });
  const element = h("nav", { class: "folder-tree", "aria-label": "Folders" },
    h("div", { class: "ftree-head" }, h("h2", {}, "Files")), treeEl);
  let current = { folder: "", note: null };
  const open = new Set(prefs.get().treeOpen);
  let rows = []; // visible rows in order, for the keyboard
  let focusKey = null;
  let notes = []; // every note, so each folder can list its own under it
  let loading = 0;

  const save = () => prefs.set({ treeOpen: [...open] });

  // shortcut: fetches every note's title (up to 5000) on each reload; page it by folder if vaults get far bigger.
  async function reload() {
    const my = ++loading;
    try {
      let out = [];
      for (let offset = 0; offset < 5000; offset += 200) {
        const { notes: page } = await api.get("/api/notes?" + new URLSearchParams({ limit: "200", offset: String(offset) }));
        if (my !== loading) return;
        out = out.concat(page);
        if (page.length < 200) break;
      }
      notes = out;
    } catch { /* the tree still shows the folders */ }
    if (my === loading) draw();
  }
  const notesIn = (folder) => notes.filter((n) => dirname(n.path) === folder)
    .sort((a, b) => byName(a.title || basename(a.path), b.title || basename(b.path)));
  const noteRows = (folder, depth) => notesIn(folder).map((n) => row({ key: "n:" + n.id, label: n.title || basename(n.path), to: href.note(n.id), depth, ic: "newnote", active: current.note === n.id }));

  function accordion(isOpen, ul) {
    const wrap = h("div", { class: "sty-accordion" + (isOpen ? " is-open" : "") }, h("div", { class: "sty-accordion-inner" }, ul));
    if (!isOpen) wrap.setAttribute("inert", "");
    return wrap;
  }

  function toggleAccordion(btnOrRow, wrap, next, onToggle) {
    onToggle(next);
    btnOrRow.setAttribute("aria-expanded", String(next));
    wrap.classList.toggle("is-open", next);
    if (next) wrap.removeAttribute("inert"); else wrap.setAttribute("inert", "");
  }

  function group(key, label, isOpen, onToggle, children) {
    // The group is the tree item (a tree may hold only those): it holds its heading button and its own group of rows.
    const li = h("li", { role: "treeitem", class: "ftree-group", "aria-level": "1", "aria-expanded": String(isOpen) });
    const btn = h("button", { class: "ftree-group-head", type: "button", "aria-expanded": String(isOpen) }, icon("chevron", 14), label);
    const wrap = accordion(isOpen, h("ul", { role: "group", class: "ftree-sub" }, children));
    let cur = isOpen;
    btn.addEventListener("click", () => { cur = !cur; li.setAttribute("aria-expanded", String(cur)); toggleAccordion(btn, wrap, cur, onToggle); });
    li.append(btn, wrap);
    return li;
  }

  function row({ key, label, to, depth, ic, node, isOpen, onToggle, pathForDrop, active, menu }) {
    let cur = !!isOpen;
    let wrap = null;
    const el = h("a", {
      class: "ftree-row" + (active ? " is-active" : ""), href: to, role: "treeitem", tabindex: "-1", "data-key": key,
      "aria-level": String(depth + 1), "aria-selected": String(!!active), "aria-expanded": node && hasKids(node) ? String(isOpen) : false,
      style: `--depth:${depth}`, "aria-current": active ? "page" : false,
    },
    node && hasKids(node)
      ? h("button", { class: "ftree-toggle", type: "button", tabindex: "-1", "aria-label": `${isOpen ? "Hide" : "Show"} what is inside ${label}`,
        onclick: (e) => {
          e.preventDefault(); e.stopPropagation();
          cur = !cur;
          if (wrap) {
            toggleAccordion(el, wrap, cur, onToggle);
            e.currentTarget.setAttribute("aria-label", `${cur ? "Hide" : "Show"} what is inside ${label}`);
          } else {
            onToggle(cur); draw();
          }
        } }, icon("chevron", 14))
      : h("span", { class: "ftree-toggle ftree-toggle--none" }),
    // A folder is the portfolio in its colour, as on the tiles; anything else a line icon.
    ic === "folder" ? folderIcon(folderColor(key.slice(key.indexOf(":") + 1)), 20, 15) : icon(ic, 16), h("span", { class: "ftree-label" }, label));
    if (pathForDrop !== undefined) host.drop(el, pathForDrop);
    if (menu) host.onMenu(el, menu);
    rows.push({ el, key, node, isOpen, depth, to });
    const li = h("li", { role: "none" }, el);
    li._attachWrap = (w) => { wrap = w; };
    return li;
  }

  const hasKids = (node) => node.children.length > 0 || notes.some((n) => dirname(n.path) === (node.path ?? ""));

  function folderRows(nodes, depth) {
    return nodes.flatMap((n) => {
      const isOpen = open.has(n.path);
      const rLi = row({ key: "f:" + n.path, label: n.name, to: href.folder(n.path), depth, ic: "folder", node: n, isOpen, pathForDrop: n.path,
        active: current.folder === n.path && !current.note, onToggle: (v) => { if (v) open.add(n.path); else open.delete(n.path); save(); },
        menu: () => host.folderMenu(n.path) });
      if (!hasKids(n)) return [rLi];
      const w = accordion(isOpen, h("ul", { role: "group", class: "ftree-sub" }, [...folderRows(n.children, depth + 1), ...noteRows(n.path, depth + 1)]));
      rLi._attachWrap(w);
      return [rLi, h("li", { role: "none" }, w)];
    });
  }

  function draw() {
    const p = prefs.get();
    const focused = document.activeElement?.closest?.(".ftree-row")?.dataset.key ?? focusKey;
    rows = [];
    const out = [];
    const pinF = p.pinFolders.filter((f) => host.folders().includes(f));
    const pinN = p.pinNotes;
    if (pinF.length || pinN.length) {
      out.push(group("pinned", "Pinned", p.pinnedOpen, (v) => prefs.set({ pinnedOpen: v }), [
        ...pinF.map((f) => row({ key: "pf:" + f, label: basename(f), to: href.folder(f), depth: 0, ic: "folder", pathForDrop: f, active: false })),
        ...pinN.map((id) => row({ key: "pn:" + id, label: p.titles[id] || "Note", to: href.note(id), depth: 0, ic: "newnote", active: current.note === id })),
      ]));
    }
    if (p.recent.length) {
      out.push(group("recent", "Recent", p.recentOpen, (v) => prefs.set({ recentOpen: v }),
        p.recent.slice(0, 8).map((id) => row({ key: "rn:" + id, label: p.titles[id] || "Note", to: href.note(id), depth: 0, ic: "newnote", active: current.note === id }))));
    }
    const tree = buildTree(host.folders());
    const rootOpen = !open.has("\u0000closed");
    const rootLi = row({ key: "f:", label: "Tabularium", to: href.home(), depth: 0, ic: "library", node: { path: "", children: tree }, isOpen: rootOpen, pathForDrop: "",
      active: current.folder === "" && !current.note, onToggle: (v) => { if (v) open.delete("\u0000closed"); else open.add("\u0000closed"); save(); } });
    const rootWrap = accordion(rootOpen, h("ul", { role: "group", class: "ftree-sub" }, [...folderRows(tree, 1), ...noteRows("", 1)]));
    rootLi._attachWrap(rootWrap);
    out.push(h("li", { role: "none", class: "ftree-root" }, h("ul", { role: "group", class: "ftree-sub ftree-sub--root" }, [
      rootLi,
      h("li", { role: "none" }, rootWrap),
    ])));
    setChildren(treeEl, out);
    const target = rows.find((r) => r.key === focused) || rows.find((r) => r.el.classList.contains("is-active")) || rows[0];
    if (target) target.el.tabIndex = 0;
    if (focused && treeEl.contains(document.activeElement) === false && document.activeElement === document.body && target && focusKey) target.el.focus({ preventScroll: true });
  }

  treeEl.addEventListener("focusin", (e) => {
    const r = e.target.closest?.(".ftree-row");
    if (!r) return;
    focusKey = r.dataset.key;
    for (const x of rows) x.el.tabIndex = x.el === r ? 0 : -1;
  });
  treeEl.addEventListener("focusout", (e) => { if (!treeEl.contains(e.relatedTarget)) focusKey = null; });
  treeEl.addEventListener("keydown", (e) => {
    const r = rows.findIndex((x) => x.el === document.activeElement);
    if (r < 0 || e.altKey || e.ctrlKey || e.metaKey) return;
    const cur = rows[r];
    const go = (i) => { e.preventDefault(); rows[Math.max(0, Math.min(rows.length - 1, i))].el.focus(); };
    switch (e.key) {
      case "ArrowDown": return go(r + 1);
      case "ArrowUp": return go(r - 1);
      case "Home": return go(0);
      case "End": return go(rows.length - 1);
      case "ArrowRight":
        if (cur.node && hasKids(cur.node) && !cur.isOpen) { e.preventDefault(); cur.el.querySelector(".ftree-toggle")?.click(); } else if (cur.isOpen) go(r + 1);
        return;
      case "ArrowLeft":
        if (cur.node && hasKids(cur.node) && cur.isOpen) { e.preventDefault(); cur.el.querySelector(".ftree-toggle")?.click(); return; }
        for (let i = r - 1; i >= 0; i--) if (rows[i].depth < cur.depth) return go(i);
        return;
      case " ": e.preventDefault(); location.hash = cur.to; return;
      default:
    }
  });

  // Shows where the app is: a folder, or a note (its folder unfolds so it can be found).
  function setCurrent(c) {
    current = c;
    for (const p of ancestors(c.folder + (c.folder ? "/x" : ""))) open.add(p);
    if (c.folder) open.add(c.folder);
    draw();
  }

  return { element, draw, reload, setCurrent, focus: () => (rows.find((r) => r.el.tabIndex === 0) || rows[0])?.el.focus() };
}
