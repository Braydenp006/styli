// Unit tests for a path's quizzes and ending (itinquiz.js). Run with `node --test`.
import test from "node:test";
import assert from "node:assert/strict";
import {
  END, endingBody, endingNotes, MAX_PATH_NOTES, quizNotes, quizRun, scoreStore, scoreText, skippedTitles,
} from "../ui/static/js/itinquiz.js";

function fakeStorage() {
  const m = new Map();
  return { getItem: (k) => (m.has(k) ? m.get(k) : null), setItem: (k, v) => m.set(k, String(v)), m };
}

const entries = [
  { id: "a", title: "A", state: "here" },
  { id: "", title: "Typed by hand", state: "missing" },
  { id: "b", title: "B", state: "not_here" },
  { id: "c", title: "C", state: "trash" },
  { id: "d", title: "D", state: "here" },
];

test("a quiz at a stop is on that stop and the ones before it", () => {
  assert.deepEqual(quizNotes(entries, 0), { notes: ["a"], focus: "a" });
  assert.deepEqual(quizNotes(entries, 2), { notes: ["a", "b"], focus: "b" });
  assert.deepEqual(quizNotes(entries, 4), { notes: ["a", "b", "d"], focus: "d" });
  // A stop that can't be read is no focus.
  assert.deepEqual(quizNotes(entries, 3), { notes: ["a", "b"], focus: "" });
  // The ending is the whole path, with no focus.
  assert.deepEqual(quizNotes(entries, END), { notes: ["a", "b", "d"], focus: "" });
  assert.deepEqual(endingNotes(entries), ["a", "b", "d"]);
});

test("a quiz deep in a long path keeps the nearest stops", () => {
  const long = Array.from({ length: 80 }, (_, i) => ({ id: "n" + i, title: "N" + i, state: "here" }));
  const { notes, focus } = quizNotes(long, 70);
  assert.equal(notes.length, MAX_PATH_NOTES);
  assert.equal(notes.at(-1), "n70");
  assert.equal(focus, "n70");
});

test("the ending goes back as the server takes it", () => {
  assert.deepEqual(endingBody({ text: "Wrap.", made: "ab", skip: ["x"], stale: true }), { text: "Wrap.", made: "ab", skip: ["x"] });
  assert.deepEqual(endingBody({ text: "" }), { text: "" });
  assert.deepEqual(skippedTitles(entries, ["d", "a"]), ["A", "D"]);
});

test("a quiz is scored as it goes, one pick a question", () => {
  const run = quizRun([{ answer: 1 }, { answer: 0 }, { answer: 3 }]);
  assert.equal(run.at, 0);
  run.next(); // nothing picked yet: stays
  assert.equal(run.at, 0);
  assert.equal(run.pick(1), true);
  assert.equal(run.pick(2), null); // a second pick is ignored
  run.next();
  assert.equal(run.pick(2), false);
  run.next();
  assert.equal(run.pick(3), true);
  run.next();
  assert.equal(run.done, true);
  assert.equal(run.right, 2);
  assert.equal(run.of, 3);
});

test("scores are kept per path and stop, newest paths first", () => {
  const s = scoreStore(fakeStorage());
  assert.equal(s.last("p1", "a"), null);
  s.set("p1", "a", 3, 5, 1000);
  s.set("p1", END, 5, 5, 2000);
  s.set("p2", "a", 1, 5, 3000);
  assert.deepEqual(s.last("p1", "a"), { right: 3, of: 5, at: 1000 });
  assert.deepEqual(s.last("p1", END), { right: 5, of: 5, at: 2000 });
  assert.equal(s.last("p2", END), null);
  assert.equal(scoreText(s.last("p1", "a")), "Last quiz: 3 of 5");
  for (let i = 0; i < 60; i++) s.set("q" + i, "a", 1, 5);
  assert.equal(s.last("p1", "a"), null);
});

test("blocked or broken storage remembers nothing and throws nothing", () => {
  const broken = { getItem: () => "{nope", setItem: () => { throw new Error("blocked"); } };
  const s = scoreStore(broken);
  s.set("p", "a", 1, 5);
  assert.equal(s.last("p", "a"), null);
});
