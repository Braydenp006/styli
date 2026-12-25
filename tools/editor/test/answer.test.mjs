// The answer shown after "=" (src/answer.js): what counts as a sum, and where it shows.
import test from "node:test";
import assert from "node:assert/strict";
import { EditorState } from "@codemirror/state";
import { markdown, markdownLanguage } from "@codemirror/lang-markdown";
import { answerTo, answerAt } from "../src/answer.js";

test("sums are worked out", () => {
  const cases = {
    "12*7.5=": "90", "12 * 7.5 =": " 90", "12 * 7.5 = ": "90", "0.1+0.2=": "0.3", "2+3*4=": "14", "(2+3)*4=": "20",
    "-2^2=": "-4", "2^3^2=": "512", "2^-1=": "0.5", "10/4=": "2.5", "7-10=": "-3", "3-3=": "0", "3 x 4 =": " 12", "3x4=": "12", "6×7÷2=": "21",
    "1,200*3=": "3600", "$5 + $3.50 =": " 8.5", "20%*50=": "10", "sqrt(16)+1=": "5", "2pi=": "6.28318530718", "2(3+4)=": "14", "(1+1)(2+2)=": "8",
    "Total: 12*7.5=": "90", "we need 3*4=": "12", "- 3*4=": "12", "- [ ] 3*4=": "12", "1. 3*4=": "12", "> 3*4=": "12", "- -3*4=": "-12", "| 3*4=": "12", "3*4=12, 5*5=": "25", "log2(8)=": "3",
  };
  for (const [text, want] of Object.entries(cases)) assert.equal(answerTo(text)?.text, want, text);
});

test("what is not a sum has no answer", () => {
  for (const text of ["x=", "5=", "name =", "3*4", "3*4==", "3*4!=", "1/0=", "(3*4=", "3*=", "y + 3*4=", "y+3*4=", "a-3*4=", "sqrt(-1)=", "constructor(2)=", "2 3=", "=", "- =", "e=", "3**4=", "item3*4=", "1/2/=", "10%3="]) {
    assert.equal(answerTo(text), null, text);
  }
});

test("it shows at the cursor, not in code or before other text", () => {
  const at = (doc, cursor = doc.length) => answerAt(EditorState.create({ doc, selection: { anchor: cursor }, extensions: [markdown({ base: markdownLanguage })] }));
  assert.deepEqual(at("# Shop\n\n3*4="), { pos: 12, from: 8, text: "12" });
  assert.deepEqual(at("$3*4=$", 5), { pos: 5, from: 0, text: "12" });
  assert.equal(at("3*4=12", 4), null);
  assert.equal(at("3*4= ok", 2), null);
  assert.equal(at("`3*4=`", 5), null);
  assert.equal(at("```\n3*4=\n```", 8), null);
});

test("it knows where the sum starts", () => {
  for (const [text, sum] of [["Total: 12*7.5=", "12*7.5="], ["- [ ] 3*4 = ", "3*4 = "], ["word ".repeat(90) + "3*4=", "3*4="]]) assert.equal(text.slice(answerTo(text).start), sum);
});

test("a very long line is quick to read", () => {
  const t = Date.now();
  answerTo("1+".repeat(20000) + "=");
  answerTo("word ".repeat(20000) + "3*4=");
  assert.ok(Date.now() - t < 200);
});
