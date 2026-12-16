// templates.js turns a date into the two strings a template note carries, and fills them into its text.
import test from "node:test";
import assert from "node:assert/strict";

import { isoDate, hourMinute, fillTemplate } from "../ui/static/js/templates.js";

test("isoDate pads month and day", () => {
  assert.equal(isoDate(new Date(2026, 0, 5, 9, 7)), "2026-01-05");
});

test("hourMinute is 24-hour and padded", () => {
  assert.equal(hourMinute(new Date(2026, 0, 5, 9, 7)), "09:07");
});

test("fillTemplate replaces every placeholder and leaves the rest alone", () => {
  const got = fillTemplate("# {{title}}\n{{date}} {{time}} {{title}} {{other}}", { title: "Week 1", date: "2026-01-05", time: "09:07" });
  assert.equal(got, "# Week 1\n2026-01-05 09:07 Week 1 {{other}}");
});
