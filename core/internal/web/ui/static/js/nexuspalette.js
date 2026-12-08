// Which palette the Nexus colours its topics with, kept on this device only.
// Each palette is five design tokens (--nexus-<id>-1 to -5) in both themes.
const KEY = "styli.nexus";

export const NEXUS_PALETTES = [["chart", "Chart"], ["honey", "Honey"], ["spectrum", "Spectrum"], ["ocean", "Ocean"], ["forest", "Forest"]];
export const STOPS = 5;
export const stopVars = (id) => Array.from({ length: STOPS }, (_, i) => `--nexus-${id}-${i + 1}`);

export function nexusPalette() {
  try {
    const v = JSON.parse(localStorage.getItem(KEY) || "{}")?.palette;
    return NEXUS_PALETTES.some(([id]) => id === v) ? v : "chart";
  } catch {
    return "chart";
  }
}

export function setNexusPalette(id) {
  try { localStorage.setItem(KEY, JSON.stringify({ palette: id })); } catch { /* private mode: not remembered */ }
  window.dispatchEvent(new CustomEvent("styli:nexus-palette", { detail: id })); // an open Nexus recolours at once
}
