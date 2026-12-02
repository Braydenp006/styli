// The two parts of Settings that belong to this device only and take effect at
// once (no Save button): how the Markdown editor behaves, and the keyboard
// shortcuts. Neither is sent to the atrium.
import { h, setChildren } from "../dom.js";
import { loadMdSettings, saveMdSettings, MD_DEFAULTS } from "../mdsettings.js";
import { NEXUS_PALETTES, nexusPalette, setNexusPalette, stopVars } from "../nexuspalette.js";
import { allCommands, bindingOf, comboFromEvent, formatCombo, conflictWith, setBinding, resetBinding, resetAll, isCustom, captureKeys, onBindingsChange } from "../keys.js";

let nextId = 0;
const uid = () => `dev-setting-${++nextId}`;

function card(title, intro, ...children) {
  const titleId = uid();
  return h("section", { class: "dash-card settings-card", "aria-labelledby": titleId, id: "card-" + title.toLowerCase().replace(/\W+/g, "-") },
    h("h2", { id: titleId }, title), intro ? h("p", { class: "hint" }, intro) : null, ...children);
}

// ---- the Markdown editor ----
export function markdownCard() {
  const s = { ...MD_DEFAULTS, ...loadMdSettings() };
  const apply = (patch) => {
    Object.assign(s, patch);
    saveMdSettings(patch);
    window.dispatchEvent(new CustomEvent("styli:md-settings", { detail: patch })); // open editors follow at once
  };
  const toggle = (key, label, help) => {
    const id = uid();
    const input = h("input", { type: "checkbox", id, checked: !!s[key] });
    input.addEventListener("change", () => apply({ [key]: input.checked }));
    return h("div", { class: "setting" }, h("label", { class: "sty-toggle", for: id }, input, h("span", {}), label), help ? h("p", { class: "sty-help" }, help) : null);
  };
  const select = (key, label, options, numeric = false) => {
    const id = uid();
    const el = h("select", { class: "sty-input", id }, options.map(([v, l]) => h("option", { value: v, selected: String(s[key]) === String(v) }, l)));
    el.addEventListener("change", () => apply({ [key]: numeric ? Number(el.value) : el.value }));
    return h("div", { class: "sty-field setting" }, h("label", { for: id }, label), el);
  };
  const size = () => {
    const id = uid();
    const el = h("input", { class: "sty-input narrow", id, type: "number", min: "11", max: "28", value: String(s.fontSize) });
    el.addEventListener("change", () => {
      const n = Math.min(28, Math.max(11, Math.round(Number(el.value)) || MD_DEFAULTS.fontSize));
      el.value = String(n);
      apply({ fontSize: n });
    });
    return h("div", { class: "sty-field setting" }, h("label", { for: id }, "Text size"), el, h("span", { class: "sty-help" }, "11 to 28 pixels."));
  };
  return card("Markdown editor", "How notes are written on this device. Changes apply at once and are not sent anywhere.",
    select("mode", "Open notes as", [["document", "Document"], ["markdown", "Markdown"]]),
    toggle("vim", "Vim keys", "Normal, insert and visual modes, and :w to save."),
    select("pageWidth", "Page width", [["narrow", "Narrow"], ["medium", "Medium"], ["wide", "Wide"], ["full", "Full width"]]),
    select("font", "Font", [["mono", "Monospace"], ["sans", "Sans-serif"]]),
    size(),
    select("tabSize", "Tab size", [[2, "2 spaces"], [4, "4 spaces"], [8, "8 spaces"]], true),
    toggle("wrap", "Wrap long lines"), toggle("lineNumbers", "Line numbers"), toggle("spellcheck", "Check spelling"),
    toggle("autoPair", "Close brackets and quotes automatically"), toggle("activeLine", "Highlight the current line"));
}

// ---- the Nexus ----
export function nexusCard() {
  const opts = NEXUS_PALETTES.map(([id, label]) => {
    const strip = h("span", { class: "palette-strip", "aria-hidden": "true", style: `background: linear-gradient(to right, ${stopVars(id).map((v) => `var(${v})`).join(", ")})` });
    return h("button", { class: "palette-opt", type: "button", role: "radio", "data-id": id, "aria-checked": String(nexusPalette() === id), onclick: () => pick(id) }, strip, label);
  });
  const group = h("div", { class: "palette-opts", role: "radiogroup", "aria-label": "Topic colours" }, opts);
  function pick(id) {
    setNexusPalette(id);
    for (const o of opts) o.setAttribute("aria-checked", String(o.dataset.id === id));
  }
  return card("Nexus", "How the Nexus colours its topics on this device. Linked topics get neighbouring shades. Changes apply at once.",
    h("div", { class: "setting" }, h("p", { class: "sty-help" }, "Topic colours"), group));
}

// ---- keyboard shortcuts ----
export function shortcutsCard() {
  const rows = h("div", { class: "keys-table" });
  const filter = h("input", { class: "sty-input", type: "search", placeholder: "Find a shortcut", "aria-label": "Find a shortcut" });
  const note = h("p", { class: "hint", role: "status", "aria-live": "polite" });
  let waiting = null; // the command id being given a new key
  let message = null; // { id, text, take? }

  const groups = () => {
    const q = filter.value.trim().toLowerCase();
    const by = new Map();
    for (const c of allCommands()) {
      if (q && !c.label.toLowerCase().includes(q) && !c.group.toLowerCase().includes(q)) continue;
      if (!by.has(c.group)) by.set(c.group, []);
      by.get(c.group).push(c);
    }
    return by;
  };

  function draw() {
    setChildren(rows, [...groups()].map(([name, list]) => h("div", { class: "keys-group" },
      h("h3", {}, name), list.map((c) => row(c)))));
  }

  function row(c) {
    const key = bindingOf(c.id);
    const on = waiting === c.id;
    const btn = c.fixed
      ? h("span", { class: "key-fixed", title: "This shortcut can't be changed" }, formatCombo(key))
      : h("button", { class: "key-btn" + (on ? " is-waiting" : ""), type: "button", "aria-label": `Change the shortcut for ${c.label}`, onclick: () => listen(c.id) },
        on ? "Press the new keys…" : key ? formatCombo(key) : "Not set");
    return h("div", { class: "keys-row" },
      h("span", { class: "keys-label" }, c.label),
      btn,
      c.fixed ? null : h("span", { class: "keys-actions" },
        key ? h("button", { class: "link-button", type: "button", onclick: () => { setBinding(c.id, null); message = null; } }, "Remove") : null,
        isCustom(c.id) ? h("button", { class: "link-button", type: "button", onclick: () => { resetBinding(c.id); message = null; } }, "Reset") : null),
      message?.id === c.id ? h("p", { class: "keys-msg", role: "alert" }, message.text,
        message.take ? [" ", h("button", { class: "link-button", type: "button", onclick: message.take }, `Take it from “${message.takeLabel}”`)] : null) : null);
  }

  // Waits for the next key press and gives it to the command.
  function listen(id) {
    stop();
    waiting = id;
    message = null;
    captureKeys(true);
    window.addEventListener("keydown", onKey, true);
    draw();
  }
  function stop() {
    waiting = null;
    captureKeys(false);
    window.removeEventListener("keydown", onKey, true);
  }
  function onKey(e) {
    e.preventDefault();
    e.stopPropagation();
    if (e.key === "Escape") { stop(); return draw(); }
    const combo = comboFromEvent(e);
    if (!combo) return; // only a modifier so far: keep waiting
    const id = waiting;
    const plain = !/^(Mod|Alt)\+/.test(combo) && !/^(Shift\+)?F\d+$/.test(combo);
    if (plain) { message = { id, text: "Use Ctrl, Alt or ⌘ with the key (or one of the F keys), so typing isn't affected." }; stop(); return draw(); }
    const other = conflictWith(id, combo);
    stop();
    if (other) {
      message = { id, text: `${formatCombo(combo)} is already used by “${other.label}”.`, takeLabel: other.label,
        take: other.fixed ? null : () => { setBinding(other.id, null); setBinding(id, combo); message = null; } };
      return draw();
    }
    setBinding(id, combo);
    message = null;
  }

  const off = onBindingsChange(() => draw());
  filter.addEventListener("input", draw);
  const reset = h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => { stop(); resetAll(); message = null; note.textContent = "Every shortcut is back to its default."; } }, "Reset all shortcuts");
  draw();
  const el = card("Keyboard shortcuts", "Click a shortcut, then press the keys you want. Browsers keep a few keys for themselves (Ctrl+N, Ctrl+W, Ctrl+Tab); those work in the desktop app, or you can give the command other keys here.",
    h("div", { class: "keys-tools" }, filter, reset), note, rows);
  el.addEventListener("remove", off);
  return el;
}
