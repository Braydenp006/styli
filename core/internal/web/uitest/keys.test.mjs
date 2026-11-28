// Tests for the keyboard shortcut helpers: reading a key press, showing it, and the command table.
import test from "node:test";
import assert from "node:assert/strict";
import { comboFromEvent, formatCombo, toCodeMirror, defineCommand, bindingOf, conflictWith, setBinding, resetBinding, isCustom } from "../ui/static/js/keys.js";

const ev = (o) => ({ key: "", code: "", ctrlKey: false, metaKey: false, altKey: false, shiftKey: false, ...o });

test("a key press becomes a combo, with Mod for Ctrl (or Cmd on a Mac)", () => {
  assert.equal(comboFromEvent(ev({ key: "n", code: "KeyN", ctrlKey: true }), false), "Mod+n");
  assert.equal(comboFromEvent(ev({ key: "P", code: "KeyP", ctrlKey: true, shiftKey: true }), false), "Mod+Shift+p");
  assert.equal(comboFromEvent(ev({ key: "p", code: "KeyP", metaKey: true }), true), "Mod+p");
  assert.equal(comboFromEvent(ev({ key: "p", code: "KeyP", metaKey: true }), false), "p"); // Cmd is not Mod on other systems
  assert.equal(comboFromEvent(ev({ key: "ArrowRight", code: "ArrowRight", ctrlKey: true, altKey: true }), false), "Mod+Alt+ArrowRight");
});

test("letters and digits go by the physical key, so Alt does not change them", () => {
  assert.equal(comboFromEvent(ev({ key: "¡", code: "Digit1", altKey: true }), true), "Alt+1");
  assert.equal(comboFromEvent(ev({ key: "å", code: "KeyA", altKey: true }), true), "Alt+a");
  assert.equal(comboFromEvent(ev({ key: "|", code: "Backslash", ctrlKey: true, shiftKey: true }), false), "Mod+Shift+\\");
});

test("a modifier on its own is not a combo", () => {
  assert.equal(comboFromEvent(ev({ key: "Control", code: "ControlLeft", ctrlKey: true }), false), null);
  assert.equal(comboFromEvent(ev({ key: "Shift", code: "ShiftLeft", shiftKey: true }), false), null);
});

test("combos read well, and convert for the editor", () => {
  assert.equal(formatCombo("Mod+Shift+p", false), "Ctrl+Shift+P");
  assert.equal(formatCombo("Mod+Shift+p", true), "⇧⌘P");
  assert.equal(formatCombo("Mod+Alt+ArrowRight", false), "Ctrl+Alt+→");
  assert.equal(formatCombo("F1", false), "F1");
  assert.equal(formatCombo(null), "");
  assert.equal(toCodeMirror("Mod+Shift+x"), "Mod-Shift-x");
  assert.equal(toCodeMirror("Mod+Shift+."), "Mod-Shift-.");
});

test("the person's own key wins, and can be removed or reset", () => {
  defineCommand({ id: "t.one", label: "One", keys: "Mod+1", run() {} });
  defineCommand({ id: "t.two", label: "Two", keys: null, run() {} });
  assert.equal(bindingOf("t.one"), "Mod+1");
  assert.equal(conflictWith("t.two", "Mod+1").id, "t.one");
  assert.equal(conflictWith("t.one", "Mod+1"), null); // a command does not clash with itself
  setBinding("t.one", "Mod+9");
  assert.equal(bindingOf("t.one"), "Mod+9");
  assert.equal(isCustom("t.one"), true);
  assert.equal(conflictWith("t.two", "Mod+1"), null);
  setBinding("t.one", null); // no key at all
  assert.equal(bindingOf("t.one"), null);
  resetBinding("t.one");
  assert.equal(bindingOf("t.one"), "Mod+1");
  setBinding("t.one", "Mod+1"); // choosing the default again clears the override
  assert.equal(isCustom("t.one"), false);
});

test("a fixed command's key cannot be changed", () => {
  defineCommand({ id: "t.fixed", label: "Fixed", keys: "Mod+z", fixed: true });
  setBinding("t.fixed", "Mod+q");
  assert.equal(bindingOf("t.fixed"), "Mod+z");
});
