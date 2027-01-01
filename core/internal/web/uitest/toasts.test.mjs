// Unit tests for the notification stack's pure functions in toasts.js: which
// events become toasts, how identical consecutive ones merge, the kind labels
// and how long a toast stays. Run with `node --test`.
import test from "node:test";
import assert from "node:assert/strict";
import { newestEventTime, selectNewEvents, mergeToasts, toastDurationMs, KIND_LABELS, pollDue, MIN_GAP_MS } from "../ui/static/js/toasts.js";

const T1 = "2025-01-01T10:00:00Z";
const T2 = "2025-01-01T11:00:00Z";
const T3 = "2025-01-01T12:00:00Z";
const ev = (time, kind, text) => ({ time, kind, text });

test("newestEventTime takes the first event's time, the feed being newest first", () => {
  assert.equal(newestEventTime([ev(T3, "ai", "a"), ev(T2, "maid", "b")]), T3);
  assert.equal(newestEventTime([]), null);
  assert.equal(newestEventTime(null), null);
  assert.equal(newestEventTime([{ text: "no time" }]), null);
});

test("selectNewEvents shows nothing before the first look has a time to go by", () => {
  assert.deepEqual(selectNewEvents([ev(T1, "ai", "a")], null), []);
  assert.deepEqual(selectNewEvents([ev(T1, "ai", "a")], undefined), []);
  assert.deepEqual(selectNewEvents([ev(T1, "ai", "a")], "not a date"), []);
  assert.deepEqual(selectNewEvents(null, T1), []);
});

test("selectNewEvents keeps only the toasting kinds", () => {
  const feed = [ev(T3, "ai", "read"), ev(T3, "maid", "cleaned"), ev(T2, "browser", "signed in"), ev(T2, "device", "paired"), ev(T1, "failed", "older")];
  assert.deepEqual(selectNewEvents(feed, T1), [ev(T3, "ai", "read")]);
});

test("selectNewEvents keeps only events newer than the last one seen, and puts the oldest first", () => {
  const feed = [ev(T3, "rollback", "newest"), ev(T2, "conflict", "middle"), ev(T1, "failed", "seen already")];
  assert.deepEqual(selectNewEvents(feed, T1), [ev(T2, "conflict", "middle"), ev(T3, "rollback", "newest")]);
  // an event at exactly the last seen time is not shown again
  assert.deepEqual(selectNewEvents([ev(T2, "conflict", "middle")], T2), []);
});

test("mergeToasts merges identical consecutive texts with a count", () => {
  const inOrder = [ev(T1, "ai", "Read “Pendulum lab”"), ev(T2, "ai", "Read “Pendulum lab”"), ev(T3, "ai", "Read “Pendulum lab”")];
  assert.deepEqual(mergeToasts(inOrder), [{ text: "Read “Pendulum lab”", kind: "ai", count: 3 }]);
});

test("mergeToasts leaves runs apart alone, and takes the kind of the newest in a run", () => {
  const events = [ev(T1, "ai", "same"), ev(T2, "failed", "same"), ev(T3, "ai", "other"), ev(T3, "ai", "same")];
  assert.deepEqual(mergeToasts(events), [
    { text: "same", kind: "failed", count: 2 },
    { text: "other", kind: "ai", count: 1 },
    { text: "same", kind: "ai", count: 1 },
  ]);
  assert.deepEqual(mergeToasts([]), []);
  assert.deepEqual(mergeToasts(null), []);
});

test("toastDurationMs gives conflicts and failed changes longer to be read", () => {
  assert.equal(toastDurationMs("ai"), 8000);
  assert.equal(toastDurationMs("rollback"), 8000);
  assert.equal(toastDurationMs("conflict"), 15000);
  assert.equal(toastDurationMs("failed"), 15000);
  assert.equal(toastDurationMs("unknown"), 8000);
});

test("the kind labels are the ones the stack shows", () => {
  assert.deepEqual(KIND_LABELS, { ai: "AI reading", conflict: "Conflict", failed: "Failed change", rollback: "Rollback", aiaddress: "AI address" });
});

test("pollDue lets the first look through and holds back looks that come too close together", () => {
  assert.equal(pollDue(null, 1000), true);
  assert.equal(pollDue(1000, 1000), false);
  assert.equal(pollDue(1000, 1000 + MIN_GAP_MS - 1), false);
  assert.equal(pollDue(1000, 1000 + MIN_GAP_MS), true);
  assert.ok(MIN_GAP_MS < 5000, "the gap must stay under the 5 s poll, or ordinary ticks get skipped");
});
