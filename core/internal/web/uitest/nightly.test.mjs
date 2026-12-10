// Unit tests for the nightly "find related notes" settings. Run with `node --test` (Node 22.7 or newer).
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

test("a vault without the nightly settings shows them off, at midnight", () => {
  const f = toForm(stored());
  assert.equal(f.aiLinkNightly, false);
  assert.equal(f.aiLinkHour, "0");
  assert.equal("link_nightly" in f.aiRest, false);
  assert.equal("link_hour" in f.aiRest, false);
});

test("the nightly settings go out again as they came in", () => {
  const s = stored({ hub: { ai: { ...stored().hub.ai, link_nightly: true, link_hour: 3 } } });
  const f = toForm(s);
  assert.equal(f.aiLinkNightly, true);
  assert.equal(f.aiLinkHour, "3");
  const out = toSettings(f);
  assert.equal(out.errors, undefined);
  assert.equal(out.hub.ai.link_nightly, true);
  assert.equal(out.hub.ai.link_hour, 3);
});

test("the hour must be a whole number from 0 to 23", () => {
  const form = toForm(stored());
  assert.match(toSettings({ ...form, aiLinkHour: "24" }).errors.aiLinkHour, /between 0 and 23/);
  assert.match(toSettings({ ...form, aiLinkHour: "x" }).errors.aiLinkHour, /whole number/);
  assert.equal(toSettings({ ...form, aiLinkHour: "23" }).errors, undefined);
});

test("the AI path order is off unless set, and goes out only when on", () => {
  const f = toForm(stored());
  assert.equal(f.aiPathOrderByAI, false);
  assert.equal("path_order_by_ai" in toSettings(f).hub.ai, false);
  const on = toForm(stored({ hub: { ai: { ...stored().hub.ai, path_order_by_ai: true } } }));
  assert.equal(on.aiPathOrderByAI, true);
  assert.equal(toSettings(on).hub.ai.path_order_by_ai, true);
});
