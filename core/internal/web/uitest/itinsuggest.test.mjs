// Unit tests for the suggested paths' wording in itinlogic.js. Run with
// `node --test`.
import test from "node:test";
import assert from "node:assert/strict";
import { suggestedStepText } from "../ui/static/js/itinlogic.js";

test("suggestedStepText puts the note after the title", () => {
  assert.equal(suggestedStepText({ title: "Cells", note: "Start here" }), "Cells — Start here");
});

test("suggestedStepText leaves the title alone when there is no note", () => {
  assert.equal(suggestedStepText({ title: "Cells", note: "" }), "Cells");
  assert.equal(suggestedStepText({ title: "Cells", note: "  " }), "Cells");
});
