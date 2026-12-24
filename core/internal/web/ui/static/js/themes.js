// The colour schemes of the phone and tablet apps (StyThemes in apple/Shared/Tokens.swift), and "Make your own".
// Light and dark are picked apart and kept on this device only. The page loads this before its first paint, so a
// scheme never flashes honey first. themes.test.mjs checks the palettes against the Swift file.
const KEY = "styli.theme";
const VARS = ["bg", "surface", "raise", "sidebar", "border", "border-strong", "ink", "ink-muted", "honey", "on-honey", "honey-text", "honey-tint", "danger"];

// [id, name, light, dark], each palette in the order of VARS.
export const SCHEMES = [
  ["honey", "Mel",
    "F6F1E7 FFFDF8 FAF6EE EDE5D5 E2D9C6 857760 1E1B17 5C5346 F2A20F 1E1B17 975500 F2A20F33 A63A31",
    "1A1713 24201B 2D2720 201C17 3A332A 7A6E5C F3ECDF B8AD99 F2A20F 1E1B17 F2A20F F2A20F33 E8695F"],
  ["monochrome", "Atramentum",
    "F7F5F0 FFFFFF F3F0E9 ECE9E2 DDD8CE 7D776D 1A1816 5D5850 2B2620 F7F5F0 2B2620 1A181622 A63A31",
    "141311 1E1C19 282521 1A1816 33302B 777168 F4F1EB AFA99E EAE3D5 141311 EAE3D5 EAE3D528 E8695F"],
  ["sage", "Oliva",
    "F2F6F1 FCFEFB EDF3EC E5EDE3 D3DFD0 6B8068 19221B 4F6052 4E7A5B FFFFFF 335C3F 4E7A5B29 A63A31",
    "111613 1A211C 222C25 161C18 2C3830 627568 EBF2EC A4B5A7 7FB68E 0E1811 8EC59D 7FB68E30 E8695F"],
  ["aegean", "Mare Nostrum",
    "F2F5FA FCFDFF ECF1F8 E4ECF5 D1DCEB 657992 161E29 4D5D73 2E6699 FFFFFF 1E4E7A 2E669926 A63A31",
    "0F141B 18202A 202A37 141B24 293545 5F728A EAF0F7 A1B1C4 64A3DB 0B1622 7BB5E8 64A3DB30 E8695F"],
  ["terracotta", "Terracotta",
    "FAF3EE FFFCF9 F7ECE4 F2E4DA E5D2C5 8C6E5D 241814 695046 C45A3B FFFFFF 963D22 C45A3B28 A63A31",
    "181210 231A17 2D211D 1E1613 3A2B26 7D6359 F6ECE7 BFA99E E37C5D 210F09 EC8F73 E37C5D30 E8695F"],
  ["lavender", "Purpura",
    "F6F3FA FDFCFF F1ECF8 EBE4F4 DCD2EA 7A6A94 1E1829 5A4E6E 7554A8 FFFFFF 58388A 7554A826 A63A31",
    "15121A 1F1B27 282233 1A1621 332B40 6F6185 F2EEF8 B0A3C4 A78BFA 170F29 B9A2FC A78BFA30 E8695F"],
  ["sakura", "Rosa",
    "FAF3F5 FFFCFD F7EBF0 F3E4E8 E6D1D7 8C6B75 24171B 694E56 C45374 FFFFFF 963653 C4537426 A63A31",
    "181114 23191D 2D2025 1E1518 3B2930 7E606B F7ECEF C0A5AE E57A98 240D15 ED90AA E57A9830 E8695F"],
  ["pine", "Silva",
    "F1F6F5 FCFFFE EAF2F0 E2ECEA CEDFDA 607D78 14211F 49615D 2B6E68 FFFFFF 1B524D 2B6E6826 A63A31",
    "0E1514 16201F 1E2B2A 121B1A 263836 5A7572 EAF3F2 9EB5B2 52B2A8 0A1B19 6AC4BA 52B2A830 E8695F"],
];
export const CUSTOM = "custom";
/** The colours "Make your own" asks for, with honey's as the start: [slot, label, light, dark]. */
export const SLOTS = [
  ["bg", "Background", "F6F1E7", "1A1713"],
  ["surface", "Card & surface", "FFFDF8", "24201B"],
  ["accent", "Accent", "F2A20F", "F2A20F"],
  ["ink", "Text", "1E1B17", "F3ECDF"],
  ["muted", "Muted text", "5C5346", "B8AD99"],
];

const hexOK = (v) => typeof v === "string" && /^[0-9A-F]{6}$/.test(v);
const side = (dark) => (dark ? "dark" : "light");

/** What is picked: { light, dark } scheme ids and the custom colours of each. */
export function themes() {
  let v = {};
  try { v = JSON.parse(localStorage.getItem(KEY) || "{}") || {}; } catch { /* storage blocked: honey */ }
  const id = (x) => (x === CUSTOM || SCHEMES.some((s) => s[0] === x) ? x : "honey");
  const own = (dark) => Object.fromEntries(SLOTS.map(([slot, , l, d]) => {
    const c = v.custom?.[side(dark)]?.[slot];
    return [slot, hexOK(c) ? c : dark ? d : l];
  }));
  return { light: id(v.light), dark: id(v.dark), custom: { light: own(false), dark: own(true) } };
}

function save(next) {
  try { localStorage.setItem(KEY, JSON.stringify(next)); } catch { /* not remembered */ }
  apply(next);
  if (typeof document !== "undefined") window.dispatchEvent(new CustomEvent("styli:nexus-palette")); // an open Nexus draws itself again
}

export const setTheme = (dark, id) => save({ ...themes(), [side(dark)]: id });

export function setCustom(dark, slot, hex) {
  const t = themes();
  const c = hex.replace("#", "").toUpperCase();
  if (!hexOK(c)) return;
  save({ ...t, [side(dark)]: CUSTOM, custom: { ...t.custom, [side(dark)]: { ...t.custom[side(dark)], [slot]: c } } });
}

export function resetCustom(dark) {
  const t = themes();
  save({ ...t, custom: { ...t.custom, [side(dark)]: {} } });
}

const rgb = (hex) => [0, 2, 4].map((i) => parseInt(hex.slice(i, i + 2), 16));
const hex = (c) => c.map((x) => Math.round(x).toString(16).padStart(2, "0")).join("").toUpperCase();
const mix = (a, b, t) => hex(rgb(a).map((x, i) => x + (rgb(b)[i] - x) * t));

/** A whole palette from the five colours, worked out as the apps do (customPalette in Tokens.swift). */
export function customPalette(c, dark) {
  const [r, g, b] = rgb(c.accent);
  return [
    c.bg, c.surface, mix(c.surface, dark ? "FFFFFF" : c.bg, dark ? 0.06 : 0.35), mix(c.bg, c.ink, dark ? 0.06 : 0.05),
    mix(c.bg, c.ink, dark ? 0.16 : 0.14), mix(c.bg, c.ink, 0.45), c.ink, c.muted, c.accent,
    (0.299 * r + 0.587 * g + 0.114 * b) / 255 > 0.54 ? "1A1713" : "FFFFFF",
    dark ? mix(c.accent, "FFFFFF", 0.15) : mix(c.accent, "000000", 0.24),
    c.accent + (dark ? "38" : "2E"), dark ? "E8695F" : "A63A31",
  ];
}

/** The palette picked for light or dark, or any scheme's, as { bg: "#…", … }. */
export function palette(dark, id = themes()[side(dark)], t = themes()) {
  const list = id === CUSTOM ? customPalette(t.custom[side(dark)], dark) : SCHEMES.find((s) => s[0] === id)[dark ? 3 : 2].split(" ");
  return Object.fromEntries(VARS.map((v, i) => [v, "#" + list[i]]));
}

function rules(dark, t) {
  if (t[side(dark)] === "honey") return ""; // tokens.css as it is
  const p = palette(dark, t[side(dark)], t);
  return Object.entries({ ...p, hover: p.ink + (dark ? "14" : "0F") }).map(([k, v]) => `--${k}:${v}`).join(";");
}

let sheet = null;
function apply(t = themes()) {
  if (typeof CSSStyleSheet === "undefined" || typeof document === "undefined" || !document.adoptedStyleSheets) return;
  if (!sheet) document.adoptedStyleSheets = [...document.adoptedStyleSheets, sheet = new CSSStyleSheet()];
  sheet.replaceSync(`@media (prefers-color-scheme:light){:root{${rules(false, t)}}}@media (prefers-color-scheme:dark){:root{${rules(true, t)}}}`);
}
apply();
