import test from "node:test";
import assert from "node:assert/strict";

import { toForm, toSettings } from "../ui/static/js/settingsform.js";

const stored = (o = {}) => ({
  hub: {
    name: "Home",
    history: { on: true, window_minutes: 30, max_versions: 0, max_age_days: 0, per_period: 0, period: "" },
    trash_retention_days: 30,
    time_check: { on: false, server: "pool.ntp.org" },
    ai: { conversion: { server: "", model: "" }, filing: { server: "", model: "" }, linking: { server: "", model: "" }, filer_on: false, idle_minutes: 0, linker_on: false },
    ...o.hub,
  },
  device: { name: "", ...o.device },
});

test("toForm reads an absent, empty or unknown default_pdf_profile as slides", () => {
  for (const v of [undefined, "", "essay"]) {
    const f = toForm(stored({ hub: { ai: { default_pdf_profile: v } } }));
    assert.equal(f.aiPdfProfile, "slides", `default_pdf_profile ${JSON.stringify(v)}`);
  }
});

test("toForm reads textbook and none as given", () => {
  for (const v of ["textbook", "none"]) {
    const f = toForm(stored({ hub: { ai: { default_pdf_profile: v } } }));
    assert.equal(f.aiPdfProfile, v);
  }
});

test("toSettings leaves default_pdf_profile out for slides, writes it for none", () => {
  const base = toForm(stored());
  const slides = toSettings({ ...base, aiPdfProfile: "slides" });
  assert.ok(!("default_pdf_profile" in slides.hub.ai));
  const none = toSettings({ ...base, aiPdfProfile: "none" });
  assert.equal(none.hub.ai.default_pdf_profile, "none");
});

test("a stored default_pdf_profile does not leak through aiRest", () => {
  const round = toSettings(toForm(stored({ hub: { ai: { default_pdf_profile: "textbook" } } })));
  assert.equal(round.hub.ai.default_pdf_profile, "textbook");
});
