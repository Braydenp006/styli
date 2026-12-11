// Unit tests for "you are here" on a path (itinhere.js). Run with `node --test`.
import test from "node:test";
import assert from "node:assert/strict";
import { hereStore } from "../ui/static/js/itinhere.js";

function fakeStorage() {
  const m = new Map();
  return { getItem: (k) => (m.has(k) ? m.get(k) : null), setItem: (k, v) => m.set(k, String(v)), m };
}

test("opening a stop puts this device there, per path", () => {
  const s = hereStore(fakeStorage());
  assert.equal(s.at("p1"), "");
  s.set("p1", "n2");
  s.set("p2", "n9");
  s.set("p1", "n3");
  assert.equal(s.at("p1"), "n3");
  assert.equal(s.at("p2"), "n9");
});

test("only the most recent paths are kept", () => {
  const s = hereStore(fakeStorage());
  for (let i = 0; i < 60; i++) s.set("p" + i, "n");
  assert.equal(s.at("p0"), "");
  assert.equal(s.at("p59"), "n");
  assert.equal(s.at("p10"), "n");
  assert.equal(s.at("p9"), "");
});

test("blocked or broken storage remembers nothing and throws nothing", () => {
  const broken = { getItem: () => "{not json", setItem: () => { throw new Error("blocked"); } };
  const s = hereStore(broken);
  s.set("p1", "n1");
  assert.equal(s.at("p1"), "");
});
