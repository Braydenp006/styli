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
