// prefs.js keeps names only for notes this browser has pinned, opened or has in a tab, and forgets them on sign-out.
import test from "node:test";
import assert from "node:assert/strict";

const store = new Map();
globalThis.localStorage = {
  getItem: (k) => store.get(k) ?? null,
  setItem: (k, v) => store.set(k, String(v)),
};
const { prefs } = await import("../ui/static/js/prefs.js");

test("only pinned, recent and open notes keep their titles", () => {
  prefs.set({ pinNotes: ["p"], tabs: ["t"] });
  prefs.opened("r");
  prefs.seen([
    { id: "p", title: "Pinned", path: "a/Pinned.md" },
    { id: "t", title: "", path: "a/Tabbed.md" },
    { id: "r", title: "Recent", path: "a/Recent.md" },
    { id: "x", title: "Secret plans", path: "a/Secret plans.md" },
  ]);
  assert.deepEqual(prefs.get().titles, { p: "Pinned", t: "Tabbed", r: "Recent" });
  assert.ok(!store.get("styli.tabularium").includes("Secret"));
});

test("sign-out forgets every note and folder name but keeps view options", () => {
  prefs.set({ sort: "name", pinFolders: ["Private/Folder"], treeOpen: ["Private"] });
  prefs.forget();
  const p = prefs.get();
  assert.deepEqual([p.titles, p.pinNotes, p.pinFolders, p.recent, p.tabs, p.treeOpen], [{}, [], [], [], [], []]);
  assert.equal(p.sort, "name");
  assert.ok(!store.get("styli.tabularium").includes("Private"));
});
