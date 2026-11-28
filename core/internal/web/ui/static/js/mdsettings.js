// The Markdown editor's settings, kept on this device (in this browser, in the
// Wails app, in the tablet's web view). Anything missing or unreadable falls
// back to the editor's defaults, so a damaged value never stops a note opening.
const KEY = "styli.markdown.settings";

export function loadMdSettings() {
  try {
    const v = JSON.parse(localStorage.getItem(KEY) || "{}");
    return v && typeof v === "object" && !Array.isArray(v) ? v : {};
  } catch {
    return {};
  }
}

export function saveMdSettings(patch) {
  const next = { ...loadMdSettings(), ...patch };
  try { localStorage.setItem(KEY, JSON.stringify(next)); } catch { /* private mode: keep going */ }
  return next;
}

// What the editor does when nothing is set. The editor module has the same
// defaults; they are repeated here so the menus can show them without loading it.
export const MD_DEFAULTS = {
  vim: false, wrap: true, lineNumbers: false, pageWidth: "wide", spellcheck: true, autoPair: true, activeLine: false,
  font: "mono", fontSize: 16, tabSize: 4,
  mode: "document", // how a note is written: "document" (formatted as you type) or "markdown" (the raw text)
};

// The Markdown editor's settings as menu items (the note's menu and the
// Settings screen share them). apply(patch) stores a change and tells any open editor.
export function mdMenuItems(apply) {
  const s = { ...MD_DEFAULTS, ...loadMdSettings() };
  const set = (patch) => { Object.assign(s, patch); apply(patch); };
  const toggle = (key, label) => ({ label, checked: s[key], keepOpen: true, onSelect: () => { set({ [key]: !s[key] }); return { checked: s[key] }; } });
  const pick = (key, value, label) => ({ label, checked: s[key] === value, onSelect: () => set({ [key]: value }) });
  const size = (delta, label) => ({ label, keepOpen: true, hint: undefined, onSelect: () => { set({ fontSize: Math.min(28, Math.max(11, s.fontSize + delta)) }); return {}; } });
  return [
    toggle("vim", "Vim keys"),
    toggle("wrap", "Wrap long lines"),
    toggle("lineNumbers", "Line numbers"),
    toggle("spellcheck", "Check spelling"),
    toggle("autoPair", "Auto-close brackets"),
    toggle("activeLine", "Highlight the current line"),
    { label: "Page width", items: [["narrow", "Narrow"], ["medium", "Medium"], ["wide", "Wide"], ["full", "Full width"]].map(([v, l]) => pick("pageWidth", v, l)) },
    { label: "Font", items: [pick("font", "mono", "Monospace"), pick("font", "sans", "Sans-serif")] },
    { label: "Text size", items: [size(1, "Larger"), size(-1, "Smaller")] },
    { label: "Tab size", items: [2, 4, 8].map((n) => pick("tabSize", n, `${n} spaces`)) },
  ];
}

// How wide the page sheet is, for each choice of the Page width setting.
export const PAGE_WIDTHS = { narrow: "40rem", medium: "52rem", wide: "68rem", full: "none" };
