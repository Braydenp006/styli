// Speaking into a note (src/speak.js): where it goes, whatever happened to the text meanwhile.
import test from "node:test";
import assert from "node:assert/strict";
import { EditorState } from "@codemirror/state";
import { markdown, markdownLanguage } from "@codemirror/lang-markdown";
import { spot, speakHere, putSpoken } from "../src/speak.js";

// A note with the cursor at the | (or at its start), in as much of a view as the code needs.
function open(text) {
  const at = text.indexOf("¦");
  const v = { state: EditorState.create({ doc: text.replace("¦", ""), selection: { anchor: Math.max(at, 0) }, extensions: [markdown({ base: markdownLanguage }), spot] }) };
  v.dispatch = (tr) => { v.state = v.state.update(tr).state; };
  v.text = () => v.state.doc.toString();
  return v;
}
const addRows = (block, rows) => block.replace(/(\n\n\*\*Total.*)?$/, "\n" + rows.join("\n") + "$1");
function say(text, add, meanwhile) {
  const v = open(text);
  const place = speakHere(v);
  if (meanwhile) v.dispatch(meanwhile);
  putSpoken(v, { text: "FALLBACK\n", ...add }, place, addRows);
  return { place, text: v.text() };
}
const table = "| Date | Total |\n| --- | --- |\n| Mon | 8 |";

test("rows go under the table's last, over its total", () => {
  for (const note of [`# H\n\n| Date | Total |\n| --- | --- |\n| M¦on | 8 |\n\n**Total: 8 hours**\n\nAfter.\n`, `# H\n\n| Da¦te | Total |\n| --- | --- |\n| Mon | 8 |\n\n**Total: 8 hours**\n\nAfter.\n`]) {
    const r = say(note, { rows: ["| Tue | 7 |"] });
    assert.equal(r.place.head, "| Date | Total |");
    assert.equal(r.text, `# H\n\n${table}\n| Tue | 7 |\n\n**Total: 8 hours**\n\nAfter.\n`);
  }
});

test("a note just opened, or its end, is the table it ends with", () => {
  const hidden = "\n\n<!-- styli:speakers rec=a -->\n";
  for (const note of [`# H\n\n${table}\n\n**Total: 8 hours**\n`, `# H\n\n${table}\n`, `# H\n\n${table}\n\n**Total: 8 hours**\n¦`, `# H\n\n${table}${hidden}`]) {
    const r = say(note, { rows: ["| Tue | 7 |"] });
    assert.equal(r.place.head, "| Date | Total |", note);
    assert.match(r.text, /\| Mon \| 8 \|\n\| Tue \| 7 \|\n/, note);
  }
  assert.equal(say(`# H\n\n${table}\n\nMore.\n`, {}).place.head, "");
});

test("typing meanwhile moves the place, and a table that went is not needed", () => {
  const note = "# H\n\n| Date | Total |\n| --- | --- |\n| Mon | 8¦ |\n";
  assert.match(say(note, { rows: ["| Tue | 7 |"] }, { changes: { from: 0, insert: "Hello\n\n" } }).text, /^Hello\n\n# H[^]*\| Tue \| 7 \|\n$/);
  assert.equal(say(note, { rows: ["| Tue | 7 |"] }, { changes: { from: 5, to: note.length - 1, insert: "gone" } }).text, "# H\n\ngone FALLBACK");
  assert.match(say(note, { rows: ["| Tue | 7 |"] }, { changes: { from: 7, to: 11, insert: "Day" } }).text, /\| Mon \| 8 \|\n\nFALLBACK\n$/); // other columns now
});

test("items join the list as it is written", () => {
  const add = { items: ["Salt", "Tape"] };
  assert.equal(say("- [x] Mi¦lk\n- [ ] Eggs\n", add).text, "- [x] Milk\n- [ ] Salt\n- [ ] Tape\n- [ ] Eggs\n");
  assert.equal(say("1. Milk\n2. Eggs¦\n\nx\n", add).text, "1. Milk\n2. Eggs\n3. Salt\n4. Tape\n\nx\n");
  assert.equal(say("- Milk¦\n  - two\n- Eggs\n", add).text, "- Milk\n  - two\n- Salt\n- Tape\n- Eggs\n");
  assert.equal(say("- [ ] Milk\n- [ ] ¦\n", add).text, "- [ ] Milk\n- [ ] Salt\n- [ ] Tape\n");
});

test("text goes in the line, or on lines of its own", () => {
  assert.equal(say("One¦ two.\n", { text: "and a half\n" }).text, "One and a half two.\n");
  assert.equal(say("One¦\nTwo\n", { text: "## Site\n\n- x\n" }).text, "One\n\n## Site\n\n- x\n\nTwo\n");
  assert.equal(say("One\n\n¦\n\nTwo\n", { text: "## Site\n" }).text, "One\n\n## Site\n\nTwo\n");
  assert.equal(say("# T\n\nOne\n", { text: "## Site\n" }).text, "# T\n\nOne\n\n## Site\n"); // never tapped in: at the end
  const fresh = say("# ¦", { text: "# Groceries\n\n- [ ] Milk\n" });
  assert.equal(fresh.place.empty, true);
  assert.equal(fresh.text, "# Groceries\n\n- [ ] Milk\n");
});
