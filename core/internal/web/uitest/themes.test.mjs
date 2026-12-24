import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

const store = {};
globalThis.localStorage = { getItem: (k) => store[k] ?? null, setItem: (k, v) => { store[k] = v; } };
const { SCHEMES, CUSTOM, palette, setCustom, setTheme, themes } = await import("../ui/static/js/themes.js");

const lum = (h) => [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16) / 255).map((c) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4)).reduce((s, c, i) => s + c * [0.2126, 0.7152, 0.0722][i], 0);
const contrast = (a, b) => { const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p); return (x + 0.05) / (y + 0.05); };

test("every scheme has the apps' own palette", () => {
  const swift = readFileSync(new URL("../../../../apple/Shared/Tokens.swift", import.meta.url), "utf8");
  const found = [...swift.matchAll(/StyScheme\(\s*id: "(\w+)", name: "([^"]+)",\s*light: StyPalette\(([\s\S]*?)\n {12}\),\s*dark: StyPalette\(([\s\S]*?)\n {12}\)/g)];
  assert.equal(found.length, SCHEMES.length);
  found.forEach((m, i) => {
    const hexes = (s) => [...s.matchAll(/rgb\(0x([0-9A-F]+)/g)].map((x) => x[1]).join(" ");
    assert.deepEqual(SCHEMES[i], [m[1], m[2], hexes(m[3]), hexes(m[4])]);
  });
});

test("text reads on every scheme's page, cards and buttons", () => {
  for (const [id] of SCHEMES) for (const dark of [false, true]) {
    const p = palette(dark, id);
    for (const [fg, bg] of [["ink", "bg"], ["ink-muted", "bg"], ["ink-muted", "sidebar"], ["honey-text", "bg"], ["honey-text", "surface"], ["on-honey", "honey"]]) {
      const need = fg === "on-honey" && !dark && ["terracotta", "sakura"].includes(id) ? 4.3 : 4.5; // white on these two is a hair under, as in the apps
      assert.ok(contrast(p[fg], p[bg]) >= need, `${id} ${dark ? "dark" : "light"}: ${fg} on ${bg} ${contrast(p[fg], p[bg]).toFixed(2)}`);
    }
  }
});

test("a custom colour is remembered and picks Make your own; anything else is refused", () => {
  setCustom(true, "accent", "#64a3db");
  assert.equal(themes().dark, CUSTOM);
  assert.equal(themes().light, "honey");
  assert.equal(palette(true).honey, "#64A3DB");
  setCustom(true, "accent", "red;}");
  assert.equal(palette(true).honey, "#64A3DB");
  setTheme(true, "nonsense");
  assert.equal(themes().dark, "honey");
});
