// Unit tests for the settings form's pure text helpers in settingsform.js.
// Run with `node --test`.
import test from "node:test";
import assert from "node:assert/strict";
import { describeAIConverting, describeAILinking, describeLinkNow } from "../ui/static/js/settingsform.js";

test("describeAIConverting names the notebook being read", () => {
  assert.equal(describeAIConverting({ current: "Pendulum lab" }), "Converting “Pendulum lab”");
});

test("describeAIConverting falls back when no notebook is named", () => {
  assert.equal(describeAIConverting({}), "Converting notebooks");
  assert.equal(describeAIConverting(null), "Converting notebooks");
  assert.equal(describeAIConverting({ current: "" }), "Converting notebooks");
  assert.equal(describeAIConverting({ current: "   " }), "Converting notebooks");
  assert.equal(describeAIConverting({ current: 42 }), "Converting notebooks");
});

test("describeAIConverting cuts a long title at 40 characters, with an ellipsis", () => {
  const exact = "a".repeat(40);
  assert.equal(describeAIConverting({ current: exact }), `Converting “${exact}”`);
  const cut = describeAIConverting({ current: "b".repeat(41) });
  assert.equal(cut, `Converting “${"b".repeat(40)}…”`);
});

test("describeAILinking says how many pairs still wait to be checked", () => {
  assert.equal(describeAILinking({ linking: true, converting: false, link_waiting: 12 }), "Finding related notes: 12 pairs to check");
  assert.equal(describeAILinking({ linking: true, converting: false, link_waiting: 1 }), "Finding related notes: 1 pair to check");
  assert.equal(describeAILinking({ linking: true, converting: false, link_waiting: 0 }), "Finding related notes");
  assert.equal(describeAILinking({ linking: true, converting: false }), "Finding related notes");
});

test("describeAILinking says why linking is stuck, even when not asked to find notes now", () => {
  const trouble = "no reader to check the pairs: set the filing or conversion reader in Settings, AI";
  assert.equal(describeAILinking({ linking: true, link_waiting: 32, link_trouble: trouble }), `Finding related notes is stuck: ${trouble}`);
  assert.equal(describeAILinking({ linking: false, link_trouble: trouble }), `Finding related notes is stuck: ${trouble}`);
  assert.equal(describeAILinking({ linking: false, link_trouble: "  " }), "");
});

test("describeAILinking waits for reading first, and says nothing when it is off", () => {
  assert.equal(describeAILinking({ linking: true, converting: true, link_waiting: 12 }), "Related notes are found once reading is done");
  assert.equal(describeAILinking({ linking: false, converting: true, link_waiting: 12 }), "");
  assert.equal(describeAILinking({}), "");
  assert.equal(describeAILinking(null), "");
});

test("describeLinkNow says when the button can't be used, and why", () => {
  assert.deepEqual(describeLinkNow({ linkerOn: false, linking: false }),
    { disabled: true, reason: "Turn on “Find related notes” above to use this." });
  assert.deepEqual(describeLinkNow({ linkerOn: false, linking: true }),
    { disabled: true, reason: "Turn on “Find related notes” above to use this." });
  assert.deepEqual(describeLinkNow({ linkerOn: true, linking: true }),
    { disabled: true, reason: "Already finding related notes." });
});

test("describeLinkNow lets the button be used when the switch is on and nothing is running", () => {
  assert.deepEqual(describeLinkNow({ linkerOn: true, linking: false }), { disabled: false, reason: "" });
  assert.deepEqual(describeLinkNow(), { disabled: true, reason: "Turn on “Find related notes” above to use this." });
});
