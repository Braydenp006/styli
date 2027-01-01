// What the pages say while the atrium moves, and about a new atrium to follow
// (atriummove.js). Run with `node --test`.
import test from "node:test";
import assert from "node:assert/strict";
import { moveLine, askText, copyText, followText, followerLine } from "../ui/static/js/atriummove.js";

const atrium = (phase, more = {}) => ({ role: "atrium", phase, to: "b2", to_name: "Study PC", since: "2026-12-11T10:00:00Z", hosts: [], followers: [], ...more });
const device = (phase, more = {}) => ({ role: "device", phase, to_name: "Study PC", here: false, ...more });
const offer = (more = {}) => ({ atrium: "c3", name: "styli-c3c3", by: "Tablet", at: "2026-12-11T09:00:00Z", ...more });

test("the atrium's pages say it is moving, then where it went", () => {
  assert.equal(moveLine(atrium(""), null), null);
  assert.equal(moveLine(atrium("moving"), null).kind, "moving");
  assert.match(moveLine(atrium("copying"), null).text, /moving to Study PC\. Nothing can be changed here/);
  assert.match(moveLine(atrium("moved"), null).text, /has moved to Study PC\. Make changes there/);
});

test("a device says its changes wait while the atrium moves, and nothing once it followed", () => {
  assert.match(moveLine(device("moving"), null).text, /What you change here waits/);
  assert.equal(moveLine(device("moved"), null), null); // followed by itself
  assert.equal(moveLine(device(""), null), null);
});

test("the computer the atrium moves to shows the copy", () => {
  const line = moveLine(device("copying", { here: true, copy: { phase: "copying", files: 12, done: 5 } }), null);
  assert.equal(line.kind, "here");
  assert.equal(line.text, "This computer is taking over as the atrium: 5 of 12 files copied and checked.");
  assert.match(copyText({ phase: "failed", error: "the atrium didn't answer" }), /stopped: the atrium didn't answer\. It tries again/);
  assert.match(copyText({ phase: "ready" }), /full copy/);
  assert.match(copyText(undefined), /starts in a moment/);
  assert.equal(copyText({ phase: "copying", files: 1, done: 0 }), "This computer is taking over as the atrium: 0 of 1 file copied and checked.");
});

test("the computer the atrium moves to asks before it copies", () => {
  const ask = { from: "Home server", by: "Work laptop", since: "2026-12-11T10:00:00Z" };
  const line = moveLine(device("moving", { here: true, ask, copy: {} }), null);
  assert.equal(line.kind, "ask");
  assert.match(line.text, /^“Home server” wants to move your atrium to this computer\. It was started from the browser “Work laptop” on .+\. Only confirm if that was you\.$/);
  assert.match(askText({ from: "", by: "" }), /^Your atrium wants .+ started from the Styli window on that computer\./);
  assert.equal(moveLine(device("moving", { here: true, ask: null, declined: true }), null).kind, "declined");
  assert.equal(moveLine(device("moving", { here: true, ask: null }), null).kind, "here"); // confirmed
});

test("only a replacement atrium asks to be followed; a signed move is followed by itself", () => {
  const line = moveLine(device(""), offer());
  assert.equal(line.kind, "follow");
  assert.match(line.text, /^Your atrium moved to styli-c3c3, confirmed by Tablet on .+\. Follow it\?$/);
  assert.equal(moveLine(device(""), offer({ handover: true })), null);
  assert.match(followText(offer({ by: "" })), /confirmed by another of your devices/);
  // While the atrium moves, that comes first.
  assert.equal(moveLine(device("moving"), offer()).kind, "waiting");
});

test("the follower list says who follows and who hasn't connected", () => {
  assert.match(followerLine({ name: "Tablet", at: new Date().toISOString() }), /^Tablet follows the new atrium \(just now\)\.$/);
  assert.equal(followerLine({ name: "Phone" }), "Phone hasn't connected since the move. It follows when it next does.");
});
