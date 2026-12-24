import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { SECTIONS, sectionFits } from "../ui/static/js/settingsnav.js";

const listed = SECTIONS.flatMap((g) => g.items);

test("every settings card is in the list, or nobody could open it", () => {
  const read = (f) => readFileSync(new URL(`../ui/static/js/${f}`, import.meta.url), "utf8");
  const cards = ["views/settings.js", "views/devicesettings.js"].flatMap((f) => [...read(f).matchAll(/\bcard\("([^"]+)"/g)].map((m) => m[1]));
  const own = [["views/pairing.js", "pair-title"], ["views/browsers.js", "browsers-title"], ["atriummove.js", "move-title"], ["importnotes.js", "import-card-title"]]
    .map(([f, id]) => read(f).match(new RegExp(`id: "${id}" }, "([^"]+)"`))[1]);
  assert.ok(cards.length > 10);
  assert.deepEqual([...cards, ...own].filter((t) => !listed.some((it) => it.title === t)), []);
});

test("a search finds a section by its name or by what is in it", () => {
  const found = (q) => listed.filter((it) => sectionFits(it, q)).map((it) => it.title);
  assert.deepEqual(found("vim"), ["Markdown editor"]);
  assert.deepEqual(found("COLOUR theme"), ["Look and feel"]);
  assert.deepEqual(found("zzz"), []);
});
