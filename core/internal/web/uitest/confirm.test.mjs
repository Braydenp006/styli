// Unit tests for asking the atrium's password before admin steps (api.js). Run with `node --test`.
import test from "node:test";
import assert from "node:assert/strict";

let confirmed = false;
const calls = [];
globalThis.fetch = async (url, opts = {}) => {
  calls.push(`${opts.method} ${url}`);
  const answer = (status, data) => ({ ok: status >= 200 && status < 300, status, json: async () => data });
  if (!confirmed) return answer(403, { code: "confirm_password", error: "Enter the atrium's password to do this." });
  return answer(200, { ok: true });
};

const { api, onConfirmPassword, ApiError } = await import("../ui/static/js/api.js");

test("an admin step asks once, then is sent again", async () => {
  let asked = 0;
  onConfirmPassword(async () => { asked++; confirmed = true; return true; });
  const [a, b] = await Promise.all([api.put("/api/settings/hub", {}), api.put("/api/settings/device", {})]);
  assert.deepEqual([a, b], [{ ok: true }, { ok: true }]);
  assert.equal(asked, 1); // two saves at once: one ask
});

test("cancelling the ask leaves the step undone", async () => {
  confirmed = false;
  calls.length = 0;
  onConfirmPassword(async () => false);
  await assert.rejects(api.post("/api/browsers/links"), (e) => e instanceof ApiError && e.code === "confirm_password");
  assert.deepEqual(calls, ["POST /api/browsers/links"]);
});

test("a step still refused after the ask is not tried a third time", async () => {
  confirmed = false;
  calls.length = 0;
  onConfirmPassword(async () => true); // said yes, but the atrium still asks (it ran out in between)
  await assert.rejects(api.post("/api/pairing"), (e) => e.code === "confirm_password");
  assert.equal(calls.length, 2);
});
