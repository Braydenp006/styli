// The palette: type to jump to a note (Ctrl+P), or start with ">" to run a
// command (Ctrl+Shift+P). Empty, it lists the notes you opened last.
import { api } from "../api.js";
import { h, setChildren } from "../dom.js";
import { icon } from "../icons.js";
import { href } from "../router.js";
import { prefs } from "../prefs.js";
import { allCommands, bindingOf, formatCombo, runCommand } from "../keys.js";

let open = null; // the palette on screen, if any

export function openPalette({ commands = false } = {}) {
  if (open) { open.input.value = commands ? ">" : ""; open.update(); open.input.focus(); return; }
  const previous = document.activeElement;
  const input = h("input", { class: "palette-input", type: "text", placeholder: "Go to a note, or type > for commands", autocomplete: "off", spellcheck: "false",
    role: "combobox", "aria-expanded": "true", "aria-controls": "palette-list", "aria-label": "Go to a note or run a command" });
  const list = h("ul", { class: "palette-list", id: "palette-list", role: "listbox" });
  const box = h("div", { class: "palette-box" }, h("div", { class: "palette-field" }, icon("search", 18), input), list);
  const back = h("div", { class: "palette", role: "dialog", "aria-modal": "true", "aria-label": "Go to" }, box);
  let rows = []; // { label, sub, hint, go }
  let at = 0;
  let seq = 0;
  let timer = null;

  const close = () => {
    clearTimeout(timer);
    back.remove();
    document.removeEventListener("keydown", keys, true);
    open = null;
    if (previous?.isConnected) previous.focus({ preventScroll: true });
  };

  function draw() {
    at = Math.max(0, Math.min(at, rows.length - 1));
    setChildren(list, rows.length ? rows.map((r, i) => h("li", { class: "palette-row" + (i === at ? " is-on" : ""), role: "option", "aria-selected": String(i === at), id: "palette-" + i,
      onmousemove: () => { if (at !== i) { at = i; draw(); } }, onclick: () => choose(i) },
    icon(r.icon || "newnote", 16), h("span", { class: "palette-label" }, r.label), r.sub ? h("span", { class: "palette-sub" }, r.sub) : null, r.hint ? h("span", { class: "palette-hint" }, r.hint) : null))
      : h("li", { class: "palette-empty" }, input.value.startsWith(">") ? "No command matches." : input.value.trim() ? "No note matches." : "Nothing opened yet."));
    input.setAttribute("aria-activedescendant", rows.length ? "palette-" + at : "");
    list.querySelector(".is-on")?.scrollIntoView({ block: "nearest" });
  }
  function choose(i) {
    const r = rows[i];
    if (!r) return;
    close();
    r.go();
  }

  async function update() {
    const raw = input.value;
    const mine = ++seq;
    if (raw.startsWith(">")) {
      const q = raw.slice(1).trim().toLowerCase();
      rows = allCommands().filter((c) => c.scope === "global" && c.label.toLowerCase().includes(q) && (!c.when || c.when()))
        .map((c) => ({ label: c.label, sub: c.group, icon: "chevron", hint: bindingOf(c.id) ? formatCombo(bindingOf(c.id)) : "", go: () => runCommand(c.id) }));
      at = 0;
      return draw();
    }
    const q = raw.trim();
    if (!q) {
      const p = prefs.get();
      rows = p.recent.map((id) => ({ label: p.titles[id] || "Note", sub: "Recent", go: () => { location.hash = href.note(id); } }));
      at = 0;
      return draw();
    }
    try {
      const { notes } = await api.get("/api/notes?" + new URLSearchParams({ q, limit: "12" }));
      if (mine !== seq) return;
      rows = notes.map((n) => ({ label: n.title || n.path, sub: n.path.includes("/") ? n.path.slice(0, n.path.lastIndexOf("/")) : "", go: () => { location.hash = href.note(n.id, n.page); } }));
    } catch {
      if (mine !== seq) return;
      rows = [];
    }
    at = 0;
    draw();
  }

  function keys(e) {
    if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); close(); }
    else if (e.key === "ArrowDown") { e.preventDefault(); at = Math.min(at + 1, rows.length - 1); draw(); }
    else if (e.key === "ArrowUp") { e.preventDefault(); at = Math.max(at - 1, 0); draw(); }
    else if (e.key === "Enter") { e.preventDefault(); choose(at); }
    else if (e.key === "Tab") e.preventDefault(); // the palette keeps the focus
  }
  input.addEventListener("input", () => { clearTimeout(timer); timer = setTimeout(update, 120); });
  back.addEventListener("pointerdown", (e) => { if (e.target === back) close(); });
  document.addEventListener("keydown", keys, true);
  document.body.append(back);
  input.value = commands ? ">" : "";
  open = { input, update };
  update();
  input.focus();
}
