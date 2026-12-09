// Unit tests for starting a path from a note, in Nexus. Run with `node --test`.
import test from "node:test";
import assert from "node:assert/strict";

// The module is loaded after the fake below is in place, because api.js calls
// globalThis.fetch and imports here are resolved when the import runs.
const calls = [];
globalThis.fetch = async (url, opts = {}) => {
  const method = opts.method || "GET";
  calls.push({ method, url, body: opts.body === undefined ? undefined : JSON.parse(opts.body) });
  const answer = (status, data) => ({ ok: status >= 200 && status < 300, status, json: async () => data });
  if (method === "GET" && url === "/api/notes/n1") return answer(200, { path: "ideas/a.md" });
  if (method === "POST" && url === "/api/notes") return answer(201, { id: "p1", path: "Itineraria/My path.md", version: "v1" });
  if (method === "PUT" && url === "/api/itineraria/p1") return answer(200, { version: "v2" });
  throw new Error(`unexpected request ${method} ${url}`);
};
globalThis.location = { hash: "" };

const { startPath } = await import("../ui/static/js/views/itinstart.js");
const { UserError } = await import("../ui/static/js/dialogs.js");

test("startPath creates the note, saves the first entry, and returns the path id", async () => {
  const id = await startPath(" My path ", { id: "n1", title: "A" });
  assert.equal(id, "p1");
  assert.deepEqual(calls.map((c) => c.method), ["GET", "POST", "PUT"]);
  assert.equal(calls[0].url, "/api/notes/n1");
  assert.equal(calls[1].url, "/api/notes");
  assert.equal(calls[2].url, "/api/itineraria/p1");
  assert.deepEqual(calls[1].body, {
    path: "Itineraria/My path.md",
    text: "<!-- styli:itinerarium -->\n# My path\n",
  });
  assert.deepEqual(calls[2].body, {
    title: "My path",
    description: "",
    entries: [{ title: "A", path: "../ideas/a.md", id: "n1", comment: "" }],
    base: "v1",
  });
});

test("a blank title is a UserError and makes no request", async () => {
  calls.length = 0;
  await assert.rejects(() => startPath("   ", { id: "n1", title: "A" }), (err) => err instanceof UserError);
  assert.deepEqual(calls, []);
});
