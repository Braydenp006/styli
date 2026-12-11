// Tests for atrium lock in the page: a call refused because the desktop window
// locked waits for the unlock and is then sent again, unchanged.
import test from "node:test";
import assert from "node:assert/strict";

const events = new EventTarget();
globalThis.addEventListener = events.addEventListener.bind(events);
globalThis.dispatchEvent = events.dispatchEvent.bind(events);
const { api } = await import("../ui/static/js/api.js");

const answer = (status, body) => ({ status, ok: status < 400, json: async () => body });

test("a save refused by a locked window goes through after the unlock", async () => {
  const sent = [];
  let locked = true;
  globalThis.fetch = async (path, init) => {
    sent.push({ path, method: init.method, body: init.body });
    return locked ? answer(423, { code: "window_locked", error: "Styli is locked." }) : answer(200, { saved: true });
  };
  let heardLock = false;
  globalThis.addEventListener("styli:window-locked", () => { heardLock = true; }, { once: true });

  let done = false;
  const saving = api.put("/api/notes/a", { text: "typed just as it locked" }).then((r) => { done = true; return r; });
  await new Promise((r) => setTimeout(r, 10));
  assert.equal(heardLock, true, "the lock screen is asked for");
  assert.equal(done, false, "the save waits while locked");

  locked = false;
  globalThis.dispatchEvent(new Event("styli:window-unlocked"));
  assert.deepEqual(await saving, { saved: true });
  assert.equal(sent.length, 2);
  assert.deepEqual(sent[1], sent[0], "the same call is sent again");
});

test("other errors are not held", async () => {
  globalThis.fetch = async () => answer(423, { code: "something_else", error: "No." });
  await assert.rejects(api.get("/api/x"), (err) => err.status === 423);
});
