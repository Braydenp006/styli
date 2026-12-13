// Which palette the Nexus colours its topics with, kept on this device only.
// Each palette is five design tokens (--nexus-<id>-1 to -5) in both themes.
const KEY = "styli.nexus";

export const NEXUS_PALETTES = [["chart", "Chart"], ["honey", "Honey"], ["spectrum", "Spectrum"], ["ocean", "Ocean"], ["forest", "Forest"]];
export const STOPS = 5;
export const stopVars = (id) => Array.from({ length: STOPS }, (_, i) => `--nexus-${id}-${i + 1}`);

// Everything kept under KEY: { palette, fade, suggest }.
function saved() {
  try { return JSON.parse(localStorage.getItem(KEY) || "{}") || {}; } catch { return {}; }
}
function save(change) {
  try { localStorage.setItem(KEY, JSON.stringify({ ...saved(), ...change })); } catch { /* private mode: not remembered */ }
}

export function nexusPalette() {
  const v = saved().palette;
  return NEXUS_PALETTES.some(([id]) => id === v) ? v : "chart";
}

export function setNexusPalette(id) {
  save({ palette: id });
  window.dispatchEvent(new CustomEvent("styli:nexus-palette", { detail: id })); // an open Nexus recolours at once
}

// How faint the notes and links off a picked path are (the apps' AppSettings.FADES and FADE_NAMES).
export const FADES = [0.35, 0.15, 0.05];
export const FADE_NAMES = ["A little", "Faint", "Almost hidden"];

export function nexusFade() {
  const v = saved().fade;
  return Number.isInteger(v) && v >= 0 && v < FADES.length ? v : 1;
}

export function setNexusFade(i) {
  save({ fade: i });
  window.dispatchEvent(new CustomEvent("styli:nexus-palette", { detail: nexusPalette() })); // an open Nexus draws again
}

// Whether the Paths section offers suggested paths.
export function pathSuggestions() { return saved().suggest !== false; }
export function setPathSuggestions(on) { save({ suggest: !!on }); }
