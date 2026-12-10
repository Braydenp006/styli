// Unit tests for the PDF presets in the settings form. Run with `node --test` (Node 22.7 or newer).
import test from "node:test";
import assert from "node:assert/strict";
import { toForm, toSettings, presetId, presetFolderOK, PRESET_TEMPLATES } from "../ui/static/js/settingsform.js";

const stored = (ai = {}) => ({
  hub: {
    name: "Home",
    history: { on: true, window_minutes: 30, max_versions: 0, max_age_days: 0, per_period: 0, period: "" },
    trash_retention_days: 30,
    time_check: { on: false, server: "pool.ntp.org" },
    ai: { conversion: { server: "", model: "" }, filing: { server: "", model: "" }, linking: { server: "", model: "" }, filer_on: false, idle_minutes: 0, linker_on: false, ...ai },
  },
  device: { name: "" },
});
const presets = (f) => JSON.parse(f.aiPdfPresets);

test("with none saved the form shows the two templates, and saving leaves them out", () => {
  const f = toForm(stored());
  assert.deepEqual(presets(f), PRESET_TEMPLATES);
  assert.equal(f.aiDefaultPdfPreset, "");
  const ai = toSettings(f).hub.ai;
  assert.equal("pdf_presets" in ai, false);
  assert.equal("default_pdf_preset" in ai, false);
});

test("saved presets go out as they came in, folder and manual only when set", () => {
  const saved = [{ id: "lab", name: "Lab sheets", kind: "none", folder: "Labs/2026", manual: true }, { id: "book", name: "Book", kind: "textbook" }];
  const f = toForm(stored({ pdf_presets: saved, default_pdf_preset: "book" }));
  assert.equal(presets(f)[1].folder, "");
  assert.equal("pdf_presets" in f.aiRest, false);
  const ai = toSettings(f).hub.ai;
  assert.deepEqual(ai.pdf_presets, saved);
  assert.equal(ai.default_pdf_preset, "book");
  // The first preset as the default, or one that is gone, is left out.
  assert.equal("default_pdf_preset" in toSettings({ ...f, aiDefaultPdfPreset: "lab" }).hub.ai, false);
  assert.equal("default_pdf_preset" in toSettings({ ...f, aiDefaultPdfPreset: "gone" }).hub.ai, false);
});

test("a preset needs a name and a plain folder, and one must be kept", () => {
  const f = toForm(stored());
  const with1 = (p) => ({ ...f, aiPdfPresets: JSON.stringify([{ ...PRESET_TEMPLATES[0], ...p }]) });
  assert.match(toSettings(with1({ name: "  " })).errors.aiPdfPresets, /name/);
  for (const folder of ["../x", "a//b", ".hidden", "A.ink", "a\\b"]) assert.match(toSettings(with1({ folder })).errors.aiPdfPresets, /folder/, folder);
  assert.equal(toSettings(with1({ folder: "/Courses/Biology/" })).hub.ai.pdf_presets[0].folder, "Courses/Biology");
  assert.match(toSettings({ ...f, aiPdfPresets: "[]" }).errors.aiPdfPresets, /at least one/);
});

test("presetId makes a short free id from a name", () => {
  assert.equal(presetId("Lab sheets, 2026!", []), "lab-sheets-2026");
  assert.equal(presetId("Lab", ["lab", "lab-2"]), "lab-3");
  assert.equal(presetId("Ünïcode", []), "n-code");
  assert.equal(presetId("!!!", []), "preset");
  assert.ok(presetFolderOK("") && presetFolderOK("Courses/Bio") && !presetFolderOK("a/../b"));
});
