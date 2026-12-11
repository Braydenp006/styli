import { test } from "node:test";
import assert from "node:assert/strict";
import { storageChoiceOf, parseCacheGb, joinStorage } from "../ui/static/js/settingsform.js";

test("storage choice from kinds", () => {
  assert.equal(storageChoiceOf(["pdf", "markdown", "ink"]), "default");
  assert.equal(storageChoiceOf(["ink", "pdf"]), "text");
  assert.equal(storageChoiceOf([]), "full");
  assert.equal(storageChoiceOf(null), "full");
  assert.equal(storageChoiceOf(["pdf"]), null);
});

test("cache limit in GB", () => {
  assert.equal(parseCacheGb(""), 0);
  assert.equal(parseCacheGb("0"), 0);
  assert.equal(parseCacheGb(" 2 "), 2048);
  assert.equal(parseCacheGb("1.5"), 1536);
  assert.equal(parseCacheGb("-1"), null);
  assert.equal(parseCacheGb("abc"), null);
  assert.equal(parseCacheGb("200000"), null);
});

test("join steps: storage choice and room for opened notes", () => {
  assert.deepEqual(joinStorage("default", ""), { storage: "default", cache_limit_mb: 0 });
  assert.deepEqual(joinStorage("text", "2"), { storage: "text", cache_limit_mb: 2048 });
  assert.deepEqual(joinStorage("default", undefined), { storage: "default", cache_limit_mb: 0 });
  assert.deepEqual(joinStorage("full", "5"), { storage: "full", cache_limit_mb: 0 });
  assert.deepEqual(joinStorage("full", "abc"), { storage: "full", cache_limit_mb: 0 });
  assert.equal(joinStorage("default", "lots"), null);
});
