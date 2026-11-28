// Keyboard shortcuts. Every action the app can do is a command with a default
// key. The person can give any command another key (or none) in Settings; that
// is remembered on this device. Menus, the command palette and the editor all
// read the same table, so a change shows up everywhere.
//
// A key is written as a "combo": modifiers in a fixed order, then the key:
//   "Mod+Shift+p"   (Mod is Ctrl, or Cmd on a Mac)   "Alt+1"   "Mod+Alt+ArrowRight"
const STORE = "styli.keys";
const MODIFIER_KEYS = ["Control", "Shift", "Alt", "Meta", "AltGraph", "OS"];
const PUNCT = { Backslash: "\\", Period: ".", Comma: ",", Slash: "/", Semicolon: ";", Quote: "'", BracketLeft: "[", BracketRight: "]", Minus: "-", Equal: "=", Backquote: "`" };

export const isMac = () => typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform || "");

// The combo for a key press, or null for a press of only a modifier key.
// Letters and digits go by the physical key, so Alt (Option) or Shift can't change which one it is.
export function comboFromEvent(e, mac = isMac()) {
  if (MODIFIER_KEYS.includes(e.key)) return null;
  let key = e.key;
  if (/^Key[A-Z]$/.test(e.code || "")) key = e.code.slice(3).toLowerCase();
  else if (/^Digit\d$/.test(e.code || "")) key = e.code.slice(5);
  else if (PUNCT[e.code]) key = PUNCT[e.code];
  else if (key === " ") key = "Space";
  else if (key.length === 1) key = key.toLowerCase();
  const mod = mac ? e.metaKey : e.ctrlKey;
  return (mod ? "Mod+" : "") + (e.altKey ? "Alt+" : "") + (e.shiftKey ? "Shift+" : "") + key;
}

// A combo as the person reads it: "Ctrl+Shift+P", or "⇧⌘P" on a Mac.
export function formatCombo(combo, mac = isMac()) {
  if (!combo) return "";
  const parts = combo.split("+");
  const key = parts.pop();
  const shown = ({ ArrowLeft: "←", ArrowRight: "→", ArrowUp: "↑", ArrowDown: "↓", Space: "Space" })[key] || (key.length === 1 ? key.toUpperCase() : key);
  if (mac) return ["Alt", "Shift", "Mod"].filter((m) => parts.includes(m)).map((m) => ({ Mod: "⌘", Alt: "⌥", Shift: "⇧" })[m]).join("") + shown; // a Mac's order: ⌥ ⇧ ⌘
  return [...parts.map((m) => (m === "Mod" ? "Ctrl" : m)), shown].join("+");
}

// A combo in CodeMirror's spelling ("Mod-Shift-p").
export const toCodeMirror = (combo) => combo.replace(/\+(?=.)/g, "-").replace(/-Space$/, "-Space");

// ---- the command table ----
const table = new Map(); // id -> { id, label, group, keys, run, when, scope, fixed }
let overrides = load();
const listeners = new Set();
let capturing = false; // the Settings screen is waiting for a new key: do not run commands meanwhile

function load() {
  try {
    const v = JSON.parse(localStorage.getItem(STORE) || "{}");
    return v && typeof v === "object" && !Array.isArray(v) ? v : {};
  } catch {
    return {};
  }
}
function store() {
  try { localStorage.setItem(STORE, JSON.stringify(overrides)); } catch { /* not remembered; nothing else to do */ }
}

// defineCommand({ id, label, group, keys, run, when, scope, fixed })
//   keys: the default combo, or null.  scope: "global" (the app listens) or "editor" (the editor listens).
//   when(): false means it does not apply right now.  fixed: the key can't be changed (the editor's own undo, find).
export function defineCommand(cmd) {
  table.set(cmd.id, { scope: "global", group: "General", keys: null, ...cmd });
}
export const allCommands = () => [...table.values()];
export const getCommand = (id) => table.get(id);

export function bindingOf(id) {
  const c = table.get(id);
  if (!c) return null;
  if (c.fixed) return c.keys;
  return Object.hasOwn(overrides, id) ? overrides[id] || null : c.keys;
}

// The command that already uses this combo, other than `id`, or null.
export function conflictWith(id, combo) {
  if (!combo) return null;
  for (const c of table.values()) if (c.id !== id && bindingOf(c.id) === combo) return c;
  return null;
}

export function setBinding(id, combo) {
  const c = table.get(id);
  if (!c || c.fixed) return;
  if (combo === c.keys) delete overrides[id]; // back to the default
  else overrides[id] = combo || ""; // "" means no key
  store();
  for (const fn of listeners) fn();
}
export const resetBinding = (id) => { delete overrides[id]; store(); for (const fn of listeners) fn(); };
export const resetAll = () => { overrides = {}; store(); for (const fn of listeners) fn(); };
export const isCustom = (id) => Object.hasOwn(overrides, id);
export const onBindingsChange = (fn) => { listeners.add(fn); return () => listeners.delete(fn); };
export const captureKeys = (on) => { capturing = on; };

export function runCommand(id) {
  const c = table.get(id);
  if (!c || (c.when && !c.when())) return false;
  c.run?.();
  return true;
}

// The one key listener of the app (capture phase): runs the command whose key this is.
export function handleKeydown(e) {
  if (capturing || e.defaultPrevented || e.isComposing) return false;
  if (document.querySelector?.("dialog[open], .palette")) return false; // a dialog or the palette has the keyboard
  const combo = comboFromEvent(e);
  if (!combo) return false;
  for (const c of table.values()) {
    if (c.scope !== "global" || bindingOf(c.id) !== combo) continue;
    if (c.when && !c.when()) continue;
    e.preventDefault();
    e.stopPropagation();
    c.run?.();
    return true;
  }
  return false;
}
