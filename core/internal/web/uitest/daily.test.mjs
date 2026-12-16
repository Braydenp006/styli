import test from "node:test";
import assert from "node:assert/strict";
import { dailyPath, dailyText } from "../ui/static/js/daily.js";

const d = new Date(2026, 0, 5, 9, 7);

test("dailyPath names the note for the day", () => {
  assert.equal(dailyPath(d), "Daily/2026-01-05.md");
});

test("dailyText without a template is a title line and a blank line", () => {
  assert.equal(dailyText("", d), "# 2026-01-05\n\n");
});

test("dailyText fills the template in", () => {
  assert.equal(dailyText("# {{title}} at {{time}}\n", d), "# 2026-01-05 at 09:07\n");
});
