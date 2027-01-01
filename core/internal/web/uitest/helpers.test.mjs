// Unit tests for the UI's pure helper modules. Run with `node --test` (Node 22.7 or newer).
// They sit outside ui/ so they are not built into the binary.
import test from "node:test";
import assert from "node:assert/strict";
import { noteFileName, folderPath, titleOf } from "../ui/static/js/names.js";
import { relativeTime, relativeFuture } from "../ui/static/js/time.js";
import { parseRoute, href } from "../ui/static/js/router.js";
import { childFolders, crumbs, coverText, dirname, basename, folderColor } from "../ui/static/js/folders.js";
import { guessBrowserName } from "../ui/static/js/browsername.js";

test("noteFileName keeps ordinary names and unicode", () => {
  assert.equal(noteFileName("Lecture 13"), "Lecture 13");
  assert.equal(noteFileName("  Café — notes  "), "Café — notes");
  assert.equal(noteFileName("日本語のノート"), "日本語のノート");
});

test("noteFileName removes what a path cannot hold", () => {
  assert.equal(noteFileName("a/b\\c:d"), "a b c d");
  assert.equal(noteFileName("tab\tand\nnewline\u0000nul"), "tab and newline nul");
  assert.equal(noteFileName("../../etc/passwd"), "etc passwd");
});

test("noteFileName never starts with a dot, is never empty, and is not endless", () => {
  assert.equal(noteFileName(".hidden"), "hidden");
  assert.equal(noteFileName("...  .x"), "x");
  assert.equal(noteFileName(""), "Untitled");
  assert.equal(noteFileName("   "), "Untitled");
  assert.equal(noteFileName("///"), "Untitled");
  assert.equal(noteFileName("a".repeat(500)).length, 120);
});

test("folderPath tidies a typed folder", () => {
  assert.equal(folderPath(""), "");
  assert.equal(folderPath("  "), "");
  assert.equal(folderPath("a/b"), "a/b");
  assert.equal(folderPath("a\\b//c/"), "a/b/c");
  assert.equal(folderPath("/Science / Bio /"), "Science/Bio");
});

test("folderPath refuses hidden folders and colons", () => {
  for (const bad of [".git/x", "a/.b", ".ids", "a/../b", "c:x", "a/b:c", "x\u0000y"]) {
    assert.equal(folderPath(bad), null, bad);
  }
});

test("titleOf finds the first level-one heading only", () => {
  assert.equal(titleOf("# Title\n\ntext"), "Title");
  assert.equal(titleOf("intro\n\n# Later title\n"), "Later title");
  assert.equal(titleOf("#hashtag\n## Sub\n"), null);
  assert.equal(titleOf("# \n# Real"), "Real");
  assert.equal(titleOf(""), null);
  assert.equal(titleOf("no heading here"), null);
});

test("relativeTime reads like a person would say it", () => {
  const now = new Date("2026-03-10T12:00:00Z");
  const ago = (s) => new Date(now - s * 1000);
  assert.equal(relativeTime(ago(5), now), "just now");
  assert.equal(relativeTime(ago(44), now), "just now");
  assert.equal(relativeTime(ago(60), now), "1 min ago");
  assert.equal(relativeTime(ago(125), now), "2 min ago");
  assert.equal(relativeTime(ago(3600 * 3), now), "3 h ago");
  assert.equal(relativeTime(ago(86400), now), "yesterday");
  assert.equal(relativeTime(ago(86400 * 3), now), "3 days ago");
  assert.match(relativeTime(ago(86400 * 40), now), /Jan|Feb/);
  assert.equal(relativeTime("nonsense", now), "");
  assert.equal(relativeTime(ago(-30), now), "just now"); // a clock slightly ahead
});

test("parseRoute", () => {
  assert.deepEqual(parseRoute(""), { name: "home" });
  assert.deepEqual(parseRoute("#"), { name: "home" });
  assert.deepEqual(parseRoute("#/"), { name: "home" });
  assert.deepEqual(parseRoute("#/folder/CISC%20324/Lectures"), { name: "folder", path: "CISC 324/Lectures" });
  assert.deepEqual(parseRoute("#/note/abc123"), { name: "note", id: "abc123" });
  assert.deepEqual(parseRoute("#/trash"), { name: "trash" });
  assert.deepEqual(parseRoute("#/dashboard"), { name: "dashboard" });
  assert.deepEqual(parseRoute("#/settings"), { name: "settings" });
});

test("parseRoute sends anything odd to not-found instead of throwing", () => {
  for (const bad of ["#/nope", "#/note", "#/note/a/b", "#/trash/extra", "#/folder%", "#//x"]) {
    const r = parseRoute(bad);
    assert.ok(["notfound", "folder", "home"].includes(r.name), bad);
  }
  assert.deepEqual(parseRoute("#/note/%E0%A4%A"), { name: "note", id: "%E0%A4%A" }); // malformed % is kept as is
});

test("href builds links that parseRoute reads back", () => {
  assert.equal(href.home(), "#/");
  const folder = "Science/Bio & more/100%";
  assert.deepEqual(parseRoute(href.folder(folder)), { name: "folder", path: folder });
  const id = "ejguj4tf6pyapkrwnyoc2ha5gm";
  assert.deepEqual(parseRoute(href.note(id)), { name: "note", id });
  assert.equal(href.trash(), "#/trash");
});

import { buildTree, ancestors } from "../ui/static/js/tree.js";

test("buildTree nests folders and keeps parents above children", () => {
  const tree = buildTree(["Archive", "Archive/2026", "Science", "Science/Bio", "Science/Bio/Cells", "Science/Chem"]);
  assert.deepEqual(tree.map((n) => n.path), ["Archive", "Science"]);
  const science = tree[1];
  assert.deepEqual(science.children.map((n) => n.name), ["Bio", "Chem"]);
  assert.deepEqual(science.children[0].children.map((n) => n.path), ["Science/Bio/Cells"]);
  assert.deepEqual(tree[0].children[0], { name: "2026", path: "Archive/2026", children: [] });
});

test("buildTree sorts siblings by name, ignoring case, with numbers in order", () => {
  const tree = buildTree(["Week 10", "Week 2", "apple", "Banana", "Week 1"]);
  assert.deepEqual(tree.map((n) => n.name), ["apple", "Banana", "Week 1", "Week 2", "Week 10"]);
});

test("buildTree copes with an order the server does not use, and with nothing", () => {
  assert.deepEqual(buildTree([]), []);
  const tree = buildTree(["a/b", "a", "a-b"]); // "a-b" sorts between "a" and "a/b"
  assert.deepEqual(tree.map((n) => n.path), ["a", "a-b"]);
  assert.deepEqual(tree[0].children.map((n) => n.path), ["a/b"]);
});

test("buildTree does not lose a folder whose parent is missing", () => {
  assert.deepEqual(buildTree(["x/y"]).map((n) => n.path), ["x/y"]);
});

test("ancestors lists the folders above a path", () => {
  assert.deepEqual(ancestors("a/b/c"), ["a", "a/b"]);
  assert.deepEqual(ancestors("a"), []);
  assert.deepEqual(ancestors(""), []);
  assert.deepEqual(ancestors("/a//b/"), ["a"]);
});

test("relativeFuture says how long until a moment, and nothing once it has passed", () => {
  const now = new Date("2026-03-10T12:00:00Z");
  const ahead = (s) => new Date(now.getTime() + s * 1000);
  assert.equal(relativeFuture(ahead(600), now), "in less than an hour");
  assert.equal(relativeFuture(ahead(3600 * 5), now), "in 5 h");
  assert.equal(relativeFuture(ahead(86400), now), "tomorrow");
  assert.equal(relativeFuture(ahead(86400 * 28), now), "in 28 days");
  assert.equal(relativeFuture(ahead(0), now), "");
  assert.equal(relativeFuture(ahead(-100), now), "");
  assert.equal(relativeFuture("nonsense", now), "");
});

import { splitLines, diffLines, collapse, hasChanges } from "../ui/static/js/diff.js";

const show = (ops) => ops.map((o) => ({ same: " ", del: "-", add: "+" })[o.type] + o.text).join("|");

test("splitLines treats CRLF as a newline and ignores one final newline", () => {
  assert.deepEqual(splitLines(""), []);
  assert.deepEqual(splitLines("a"), ["a"]);
  assert.deepEqual(splitLines("a\n"), ["a"]);
  assert.deepEqual(splitLines("a\n\n"), ["a", ""]);
  assert.deepEqual(splitLines("a\r\nb\rc\n"), ["a", "b", "c"]);
});

test("diffLines on equal and empty texts", () => {
  assert.equal(show(diffLines("a\nb\n", "a\nb\n")), " a| b");
  assert.equal(show(diffLines("a\r\nb", "a\nb\n")), " a| b"); // line endings alone are not a change
  assert.deepEqual(diffLines("", ""), []);
  assert.equal(show(diffLines("", "x\ny")), "+x|+y");
  assert.equal(show(diffLines("x\ny", "")), "-x|-y");
});

test("diffLines finds additions, deletions and replacements", () => {
  assert.equal(show(diffLines("a\nc", "a\nb\nc")), " a|+b| c");
  assert.equal(show(diffLines("a\nb\nc", "a\nc")), " a|-b| c");
  assert.equal(show(diffLines("a\nb\nc", "a\nB\nc")), " a|-b|+B| c");
  assert.equal(show(diffLines("start\nold\nend", "start\nnew1\nnew2\nend")), " start|-old|+new1|+new2| end");
});

test("diffLines keeps unchanged lines that move apart", () => {
  assert.equal(show(diffLines("1\n2\n3\n4\n5", "1\nX\n3\nY\n5")), " 1|-2|+X| 3|-4|+Y| 5");
  // The same line twice: the matching is by position, not just by text.
  assert.equal(show(diffLines("a\nb\na", "a\na")), " a|-b| a");
});

test("diffLines output always rebuilds both texts", () => {
  const cases = [["a\nb\nc\nd", "d\nc\nb\na"], ["x", "y"], ["a\n\n\nb", "a\nb"], ["one\ntwo\nthree", "zero\none\nthree\nfour"]];
  for (const [oldText, newText] of cases) {
    const ops = diffLines(oldText, newText);
    assert.deepEqual(ops.filter((o) => o.type !== "add").map((o) => o.text), splitLines(oldText));
    assert.deepEqual(ops.filter((o) => o.type !== "del").map((o) => o.text), splitLines(newText));
  }
});

test("diffLines copes with a big rewrite without hanging, and stays correct", () => {
  const a = Array.from({ length: 3000 }, (_, i) => "old " + i).join("\n");
  const b = Array.from({ length: 3000 }, (_, i) => "new " + i).join("\n");
  const start = Date.now();
  const ops = diffLines(a, b);
  assert.ok(Date.now() - start < 2000);
  assert.deepEqual(ops.filter((o) => o.type !== "add").map((o) => o.text), splitLines(a));
  assert.deepEqual(ops.filter((o) => o.type !== "del").map((o) => o.text), splitLines(b));
});

test("diffLines on a long note with one small edit is exact", () => {
  const lines = Array.from({ length: 20000 }, (_, i) => "line " + i);
  const edited = [...lines];
  edited[10000] = "CHANGED";
  const ops = diffLines(lines.join("\n"), edited.join("\n"));
  assert.equal(ops.filter((o) => o.type === "del").length, 1);
  assert.equal(ops.filter((o) => o.type === "add").length, 1);
});

test("collapse folds long unchanged stretches and keeps the context around changes", () => {
  const same = (n, p) => Array.from({ length: n }, (_, i) => ({ type: "same", text: p + i }));
  const ops = [...same(10, "a"), { type: "add", text: "X" }, ...same(10, "b")];
  const items = collapse(ops, 3);
  assert.deepEqual(items.map((i) => [i.kind, i.ops.length]), [["skip", 7], ["lines", 7], ["skip", 7]]);
  assert.equal(items[1].ops[3].text, "X");
  assert.deepEqual(collapse(same(5, "z"), 3).map((i) => i.kind), ["skip"]);
  assert.deepEqual(collapse([], 3), []);
  assert.deepEqual(collapse([{ type: "add", text: "x" }], 3).map((i) => i.kind), ["lines"]);
  assert.equal(hasChanges(ops), true);
  assert.equal(hasChanges(same(3, "q")), false);
});

test("parseRoute reads the history route", () => {
  assert.deepEqual(parseRoute("#/note/abc/history"), { name: "history", id: "abc" });
  assert.deepEqual(parseRoute("#/note/abc/other"), { name: "notfound" });
  assert.deepEqual(parseRoute("#/note/abc/history/x/y"), { name: "notfound" });
  const id = "ejguj4tf6pyapkrwnyoc2ha5gm";
  assert.deepEqual(parseRoute(href.history(id)), { name: "history", id });
});

import { attentionItems, describeOffset, describeJob, describeTimeCheck, baseName, recoveryWhy } from "../ui/static/js/attention.js";
import { folderDevices } from "../ui/static/js/pairingtext.js";

const job = (o = {}) => ({ deleted: 0, would_delete: 0, total: 0, held_back: false, ...o });
const run = (o = {}) => ({ time_check: "off", clock_offset_seconds: 0, history: job(), trash: job(), needs_attention: false, ...o });

test("attentionItems is empty when all is well", () => {
  assert.deepEqual(attentionItems({ run: run(), missing: [] }), []);
  assert.deepEqual(attentionItems({ run: null, missing: [] }), []);
  assert.deepEqual(attentionItems({ run: undefined }), []);
});

test("attentionItems lists missing notes even before the maid has run", () => {
  const items = attentionItems({ run: null, missing: [{ id: "a", paths: ["x.md"] }, { id: "b", paths: ["y.md", "y.pdf"] }] });
  assert.deepEqual(items.map((i) => [i.kind, i.id]), [["missing", "a"], ["missing", "b"]]);
  assert.deepEqual(items[1].paths, ["y.md", "y.pdf"]);
});

test("attentionItems turns held-back jobs into one item, whatever number were held", () => {
  const both = attentionItems({ run: run({ history: job({ held_back: true, would_delete: 60, total: 100 }), trash: job({ held_back: true, would_delete: 6, total: 8 }) }) });
  assert.equal(both.length, 1);
  assert.equal(both[0].kind, "held");
  assert.deepEqual(both[0].jobs.map((j) => [j.job, j.wouldDelete, j.total]), [["history", 60, 100], ["trash", 6, 8]]);
  const one = attentionItems({ run: run({ trash: job({ held_back: true, would_delete: 5, total: 9 }) }) });
  assert.deepEqual(one[0].jobs.map((j) => j.job), ["trash"]);
});

test("attentionItems reports a wrong clock and failures", () => {
  const items = attentionItems({ run: run({ time_check: "wrong", clock_offset_seconds: 7200, history: job({ error: "disk full" }) }), missing: [{ id: "a", paths: ["x.md"] }] });
  assert.deepEqual(items.map((i) => i.kind), ["missing", "clock", "error"]);
  assert.equal(items[1].offsetSeconds, 7200);
  assert.deepEqual([items[2].job, items[2].message], ["history", "disk full"]);
  // The time server being unreachable is not something to act on.
  assert.deepEqual(attentionItems({ run: run({ time_check: "unreachable" }) }), []);
});

test("attentionItems lists device changes that could not be finished", () => {
  const items = attentionItems({ run: null, missing: [{ id: "a", paths: ["x.md"] }], failed: [{ name: "n.json", note_path: "x/b.md", at: "2026-11-25T10:00:00Z", reason: "gone" }, { name: "m.json", at: "2026-11-25T11:00:00Z", reason: "unreadable" }] });
  assert.deepEqual(items.map((i) => i.kind), ["missing", "failed", "failed"]);
  assert.deepEqual([items[1].name, items[1].notePath, items[1].reason], ["n.json", "x/b.md", "gone"]);
  assert.equal(items[2].notePath, "");
});

test("describeOffset says which way and how far", () => {
  assert.equal(describeOffset(600), "about 10 minutes behind");
  assert.equal(describeOffset(-600), "about 10 minutes ahead of");
  assert.equal(describeOffset(60), "about 1 minute behind");
  assert.equal(describeOffset(3 * 3600), "about 3 hours behind");
  assert.equal(describeOffset(-5 * 3600), "about 5 hours ahead of");
  assert.equal(describeOffset(86400 * 400), "about 400 days behind");
  assert.equal(describeOffset(-86400 * 2.2), "about 2 days ahead of");
});

test("describeJob in plain words", () => {
  assert.equal(describeJob("history", job({ deleted: 12 })), "Deleted 12 old versions.");
  assert.equal(describeJob("history", job({ deleted: 1 })), "Deleted 1 old version.");
  assert.equal(describeJob("trash", job({ deleted: 3 })), "Deleted 3 items from the trash.");
  assert.equal(describeJob("trash", job({ deleted: 1 })), "Deleted 1 item from the trash.");
  assert.equal(describeJob("history", job()), "Nothing to delete.");
  assert.equal(describeJob("trash", job({ held_back: true, would_delete: 6, total: 8 })), "Held back: it would delete 6 of 8.");
  assert.equal(describeJob("trash", job({ skipped: "Trash is kept forever" })), "Skipped: trash is kept forever.");
  assert.equal(describeJob("history", job({ skipped: "the clock looks wrong" })), "Skipped: the clock looks wrong.");
  assert.equal(describeJob("history", job({ error: "boom" })), "Failed: boom");
});

test("describeTimeCheck covers every result", () => {
  assert.match(describeTimeCheck(run({ time_check: "ok" })), /matches/);
  assert.match(describeTimeCheck(run({ time_check: "wrong", clock_offset_seconds: 3600 })), /about 1 hour behind the time server/);
  assert.match(describeTimeCheck(run({ time_check: "unreachable" })), /could not be reached/);
  assert.match(describeTimeCheck(run({ time_check: "off" })), /Turn it on in Settings/);
  assert.equal(describeTimeCheck(null), "");
});

test("baseName", () => {
  assert.equal(baseName("a/b/c.md"), "c.md");
  assert.equal(baseName("c.md"), "c.md");
});

import { toForm, toSettings, sameForm, describeAIProgress, linkThresholdSetting, DEFAULT_TIME_SERVER, plainHttpElsewhere } from "../ui/static/js/settingsform.js";

const stored = (o = {}) => ({
  hub: {
    name: "Home",
    history: { on: true, window_minutes: 30, max_versions: 0, max_age_days: 0, per_period: 0, period: "" },
    trash_retention_days: 30,
    time_check: { on: false, server: "pool.ntp.org" },
    ai: { conversion: { server: "", model: "" }, filing: { server: "", model: "" }, linking: { server: "", model: "" }, filer_on: false, idle_minutes: 0, linker_on: false },
    ...o.hub,
  },
  device: { name: "", ...o.device },
});

test("toForm shows the stored settings as the inputs hold them", () => {
  const f = toForm(stored());
  assert.equal(f.hubName, "Home");
  assert.equal(f.historyOn, true);
  assert.equal(f.windowMinutes, "30");
  assert.equal(f.maxVersions, "0");
  assert.equal(f.period, "day"); // a sensible choice for the dropdown while the limit is off
  assert.equal(f.trashDays, "30");
  assert.equal(f.timeServer, "pool.ntp.org");
  assert.equal(f.deviceMode, "hub");
});

test("toForm reads the device's own trash retention", () => {
  assert.deepEqual([toForm(stored({ device: { trash_retention_days: 7 } })).deviceMode, toForm(stored({ device: { trash_retention_days: 7 } })).deviceDays], ["days", "7"]);
  assert.equal(toForm(stored({ device: { trash_retention_days: 0 } })).deviceMode, "forever");
  assert.equal(toForm(stored({ device: { trash_retention_days: null } })).deviceMode, "hub");
  assert.equal(toForm(stored({ hub: { time_check: { on: false, server: "" } } })).timeServer, DEFAULT_TIME_SERVER);
});

test("an unchanged form turns back into the same settings", () => {
  const s = stored();
  const out = toSettings(toForm(s));
  // The two switches are always sent, false when off: the atrium keeps a field left out, so leaving one out could never turn it off.
  assert.deepEqual(out.hub, { ...s.hub, signin_per_address: false, devices_need_password: false });
  assert.deepEqual(out.device, { name: "", trash_retention_days: null });
});

test("toSettings turns text into numbers, with blank meaning off", () => {
  const f = { ...toForm(stored()), windowMinutes: " 45 ", maxVersions: "", maxAgeDays: "90", perPeriod: "2", period: "week", trashDays: "0" };
  const { hub, errors } = toSettings(f);
  assert.equal(errors, undefined);
  assert.deepEqual(hub.history, { on: true, window_minutes: 45, max_versions: 0, max_age_days: 90, per_period: 2, period: "week" });
  assert.equal(hub.trash_retention_days, 0);
});

test("the period is only sent while a per-period limit is on", () => {
  const off = toSettings({ ...toForm(stored()), perPeriod: "0", period: "month" });
  assert.equal(off.hub.history.period, "");
  const on = toSettings({ ...toForm(stored()), perPeriod: "1", period: "month" });
  assert.equal(on.hub.history.period, "month");
});

test("toSettings names the field and says what is wrong", () => {
  for (const bad of ["abc", "1.5", "-3", "1e3", "12 months", "٣"]) {
    const { errors } = toSettings({ ...toForm(stored()), trashDays: bad });
    assert.match(errors.trashDays, /whole number/, bad);
  }
  assert.match(toSettings({ ...toForm(stored()), trashDays: "36501" }).errors.trashDays, /between 0 and 36500/);
  assert.match(toSettings({ ...toForm(stored()), windowMinutes: "10081" }).errors.windowMinutes, /between 0 and 10080/);
  assert.match(toSettings({ ...toForm(stored()), maxVersions: "100001" }).errors.maxVersions, /between 0 and 100000/);
  assert.match(toSettings({ ...toForm(stored()), perPeriod: "1001" }).errors.perPeriod, /between 0 and 1000/);
});

test("toSettings reports every problem at once", () => {
  const { errors } = toSettings({ ...toForm(stored()), trashDays: "x", windowMinutes: "y", hubName: "a".repeat(101) });
  assert.deepEqual(Object.keys(errors).sort(), ["hubName", "trashDays", "windowMinutes"]);
});

test("names are trimmed and counted in characters, not bytes", () => {
  assert.equal(toSettings({ ...toForm(stored()), hubName: "  Home  " }).hub.name, "Home");
  assert.equal(toSettings({ ...toForm(stored()), hubName: "日".repeat(100) }).errors, undefined);
  assert.ok(toSettings({ ...toForm(stored()), hubName: "日".repeat(101) }).errors.hubName);
});

test("the time check needs a server only while it is on", () => {
  assert.ok(toSettings({ ...toForm(stored()), timeOn: true, timeServer: "  " }).errors.timeServer);
  assert.equal(toSettings({ ...toForm(stored()), timeOn: false, timeServer: "" }).hub.time_check.server, "");
  assert.equal(toSettings({ ...toForm(stored()), timeOn: true, timeServer: " time.local:123 " }).hub.time_check.server, "time.local:123");
  for (const bad of ["http://x/y", "pool ntp org", "a/b", "ntp;rm"]) {
    assert.ok(toSettings({ ...toForm(stored()), timeOn: true, timeServer: bad }).errors.timeServer, bad);
  }
  for (const ok of ["pool.ntp.org", "192.168.1.1", "::1", "[fe80::1]:123", "time.local:123"]) {
    assert.equal(toSettings({ ...toForm(stored()), timeOn: true, timeServer: ok }).errors, undefined, ok);
  }
});

test("the per-address sign-in count and the devices' password are off unless set, and sent either way", () => {
  assert.equal(toForm(stored()).signInPerAddress, false);
  assert.equal(toSettings(toForm(stored())).hub.signin_per_address, false);
  assert.equal(toSettings(toForm(stored())).hub.devices_need_password, false);
  const on = stored();
  on.hub.signin_per_address = true;
  on.hub.devices_need_password = true;
  assert.equal(toForm(on).signInPerAddress, true);
  assert.equal(toForm(on).devicesNeedPassword, true);
  assert.equal(toSettings(toForm(on)).hub.signin_per_address, true);
  assert.equal(toSettings(toForm(on)).hub.devices_need_password, true);
  // Turning one off sends false, so the atrium turns it off rather than keeping what it had.
  assert.equal(toSettings({ ...toForm(on), signInPerAddress: false }).hub.signin_per_address, false);
  assert.equal(toSettings({ ...toForm(on), devicesNeedPassword: false }).hub.devices_need_password, false);
});

test("device trash retention: the atrium's, a number of days, or forever", () => {
  const base = toForm(stored());
  assert.equal(toSettings({ ...base, deviceMode: "hub" }).device.trash_retention_days, null);
  assert.equal(toSettings({ ...base, deviceMode: "forever" }).device.trash_retention_days, 0);
  assert.equal(toSettings({ ...base, deviceMode: "days", deviceDays: "14" }).device.trash_retention_days, 14);
  assert.ok(toSettings({ ...base, deviceMode: "days", deviceDays: "nope" }).errors.deviceDays);
  // A bad number in the hidden days box does not block saving when it is not in use.
  assert.equal(toSettings({ ...base, deviceMode: "hub", deviceDays: "nope" }).errors, undefined);
});

test("sameForm notices any change", () => {
  const a = toForm(stored());
  assert.equal(sameForm(a, { ...a }), true);
  assert.equal(sameForm(a, toForm(stored())), true);
  assert.equal(sameForm(a, { ...a, historyOn: false }), false);
  assert.equal(sameForm(a, { ...a, hubName: "Other" }), false);
  assert.equal(sameForm(a, { ...a, aiServer: "http://localhost:11434/v1" }), false);
  assert.equal(sameForm(a, { ...a, aiModel: "qwen3-vl:8b" }), false);
  assert.equal(sameForm(a, { ...a, aiIdleMinutes: "10" }), false);
});

test("AI reader settings: both empty turns off, one missing is an error, other fields kept", () => {
  const s = stored({
    hub: {
      name: "Home",
      history: { on: true, window_minutes: 30, max_versions: 0, max_age_days: 0, per_period: 0, period: "" },
      trash_retention_days: 30,
      time_check: { on: false, server: "pool.ntp.org" },
      ai: {
        conversion: { server: "http://localhost:11434/v1", model: "qwen3-vl:8b" },
        filing: { server: "http://filer.local/v1", model: "llama3" },
        linking: { server: "http://linker.local/v1", model: "embed" },
        filer_on: true,
        idle_minutes: 15,
        extra_future_field: "keep-me",
        linker_on: false,
      },
    },
  });

  const f = toForm(s);
  assert.equal(f.aiServer, "http://localhost:11434/v1");
  assert.equal(f.aiModel, "qwen3-vl:8b");
  assert.equal(f.aiIdleMinutes, "15");

  // Unchanged round-trip keeps every other field of hub.ai as it came.
  assert.deepEqual(toSettings(f).hub.ai, s.hub.ai);

  // Both empty turns the reader off while keeping the other fields of hub.ai.
  const off = toSettings({ ...f, aiServer: "  ", aiModel: "  ", aiIdleMinutes: "" });
  assert.equal(off.errors, undefined);
  assert.deepEqual(off.hub.ai, {
    conversion: { server: "", model: "" },
    filing: { server: "http://filer.local/v1", model: "llama3" },
    linking: { server: "http://linker.local/v1", model: "embed" },
    filer_on: true,
    idle_minutes: 0,
    extra_future_field: "keep-me",
    linker_on: false,
  });

  // One without the other is an error on the missing field.
  const missingModel = toSettings({ ...f, aiServer: "http://localhost:11434/v1", aiModel: "  " });
  assert.ok(missingModel.errors.aiModel);
  assert.equal(missingModel.errors.aiServer, undefined);

  const missingServer = toSettings({ ...f, aiServer: "  ", aiModel: "qwen3-vl:8b" });
  assert.ok(missingServer.errors.aiServer);
  assert.equal(missingServer.errors.aiModel, undefined);

  // Invalid address, model, or idle minutes report on their own field.
  assert.ok(toSettings({ ...f, aiServer: "localhost:11434/v1", aiModel: "m" }).errors.aiServer);
  assert.ok(toSettings({ ...f, aiServer: "ftp://host/v1", aiModel: "m" }).errors.aiServer);
  assert.ok(toSettings({ ...f, aiServer: "http://localhost:11434/v1", aiModel: "m".repeat(201) }).errors.aiModel);
  assert.ok(toSettings({ ...f, aiIdleMinutes: "1441" }).errors.aiIdleMinutes);
  assert.ok(toSettings({ ...f, aiIdleMinutes: "-1" }).errors.aiIdleMinutes);
  assert.equal(toSettings({ ...f, aiIdleMinutes: "0" }).hub.ai.idle_minutes, 0);
  assert.equal(toSettings({ ...f, aiIdleMinutes: "1440" }).hub.ai.idle_minutes, 1440);
});

test("toForm handles omitted hub.ai or omitted idle_minutes", () => {
  const s = stored();
  delete s.hub.ai;
  const f = toForm(s);
  assert.equal(f.aiServer, "");
  assert.equal(f.aiModel, "");
  assert.equal(f.aiIdleMinutes, "0");
});

test("the filing switch is off unless the atrium says it is on, and is saved as it is shown", () => {
  assert.equal(toForm(stored()).aiFilerOn, false);
  assert.equal(toForm(stored({ hub: { ai: { filer_on: true } } })).aiFilerOn, true);
  const set = toForm(stored({ hub: { ai: { filing: { server: "http://filer.local/v1", model: "llama3" } } } }));
  assert.deepEqual([set.aiFilingServer, set.aiFilingModel], ["http://filer.local/v1", "llama3"]);
  const f = toForm(stored());
  assert.equal(toSettings({ ...f, aiFilerOn: true }).hub.ai.filer_on, true);
  assert.equal(toSettings({ ...f, aiFilerOn: false }).hub.ai.filer_on, false);
  assert.equal(toSettings({ ...f, aiFilerOn: undefined }).hub.ai.filer_on, false);
});

test("filing reader: both empty is fine, one missing is an error, other ai fields kept", () => {
  const s = stored({
    hub: {
      ai: {
        conversion: { server: "http://localhost:11434/v1", model: "qwen3-vl:8b" },
        filing: { server: "", model: "" },
        linking: { server: "http://linker.local/v1", model: "embed" },
        filer_on: true,
        idle_minutes: 15,
        extra_future_field: "keep-me",
      },
    },
  });
  const f = toForm(s);
  assert.deepEqual([f.aiFilingServer, f.aiFilingModel], ["", ""]);

  // Both empty: the filing reader falls back to the reader above, so nothing is wrong.
  const empty = toSettings(f);
  assert.equal(empty.errors, undefined);
  assert.deepEqual(empty.hub.ai.filing, { server: "", model: "" });

  // One without the other is an error on the field it is missing from, and only there.
  const noModel = toSettings({ ...f, aiFilingServer: "http://filer.local/v1" });
  assert.ok(noModel.errors.aiFilingModel);
  assert.equal(noModel.errors.aiFilingServer, undefined);
  const noServer = toSettings({ ...f, aiFilingModel: "llama3" });
  assert.ok(noServer.errors.aiFilingServer);
  assert.equal(noServer.errors.aiFilingModel, undefined);

  // Both set is saved trimmed, and every other field of hub.ai is kept as it came.
  const both = toSettings({ ...f, aiFilingServer: " http://filer.local/v1 ", aiFilingModel: " llama3 " });
  assert.equal(both.errors, undefined);
  assert.deepEqual(both.hub.ai, {
    conversion: { server: "http://localhost:11434/v1", model: "qwen3-vl:8b" },
    filing: { server: "http://filer.local/v1", model: "llama3" },
    linking: { server: "http://linker.local/v1", model: "embed" },
    filer_on: true,
    idle_minutes: 15,
    extra_future_field: "keep-me",
    linker_on: false,
  });

  // A bad filing address is reported on its own field, not on the reader above.
  const bad = toSettings({ ...f, aiFilingServer: "filer.local/v1", aiFilingModel: "llama3" });
  assert.ok(bad.errors.aiFilingServer);
  assert.equal(bad.errors.aiServer, undefined);
});

test("describeAIProgress formats page counts and failed pages", () => {
  assert.equal(describeAIProgress({ done: 12, total: 40, failed: 0 }), "12 of 40 pages");
  assert.equal(describeAIProgress({ done: 0, total: 1, failed: 0 }), "0 of 1 page");
  assert.equal(describeAIProgress({ done: 1, total: 1, failed: 0 }), "1 of 1 page");
  assert.equal(describeAIProgress({ done: 12, total: 40, failed: 3 }), "12 of 40 pages (3 failed)");
  assert.equal(describeAIProgress({ done: 5, total: 10, failed: 1 }), "5 of 10 pages (1 failed)");
});

import { describePairing, minutesLeft, completeLast, wordsLine } from "../ui/static/js/pairingtext.js";

test("minutesLeft rounds down and never says zero", () => {
  const now = new Date("2026-11-25T12:00:00Z");
  assert.equal(minutesLeft("2026-11-25T12:05:00Z", now), "5 minutes");
  assert.equal(minutesLeft("2026-11-25T12:01:30Z", now), "1 minute");
  assert.equal(minutesLeft("2026-11-25T12:00:30Z", now), "less than a minute");
  assert.equal(minutesLeft("2026-11-25T11:59:00Z", now), "less than a minute");
});

test("describePairing says where pairing stands, in plain words", () => {
  const now = new Date("2026-11-25T12:00:00Z");
  assert.deepEqual(describePairing({ phase: "idle" }), { headline: "", detail: "" });
  assert.match(describePairing({ phase: "waiting", expires: "2026-11-25T12:04:10Z" }, now).detail, /work once, for the next 4 minutes/);
  assert.equal(describePairing({ phase: "checking", device_name: "Laptop" }).headline, "“Laptop” is trying the words…");
  const cmp = (o) => describePairing({ phase: "comparing", device_name: "Laptop", ...o });
  assert.equal(cmp({}).headline, "The words matched. “Laptop” wants to join.");
  assert.match(cmp({}).detail, /They don't match/);
  assert.match(cmp({ atrium_approved: true }).detail, /Now confirm on the device/);
  assert.match(cmp({ device_approved: true }).detail, /confirm here too/);
  assert.equal(describePairing({ phase: "paired", device_name: "Laptop" }).headline, "“Laptop” is paired and can sync now.");
  const failed = describePairing({ phase: "failed", reason: "The words did not match. Start again for new words." });
  assert.equal(failed.headline, "The words did not match. Start again for new words.");
  assert.equal(failed.detail, "Nothing was saved.");
  assert.equal(describePairing({ phase: "expired" }).headline, "The pairing ended.");
});

test("attentionItems lists recovery candidates", () => {
  const recovery = [{ key: "k", note_path: "Work/Plan.md", files: [], why: "edited_after_delete", from: "Tablet" }];
  assert.deepEqual(attentionItems({ run: null, recovery }), [{ kind: "recovery", key: "k", notePath: "Work/Plan.md", why: "edited_after_delete", from: "Tablet" }]);
  const fileOnly = [{ key: "k", note_path: "", files: ["a.pdf"], why: "edited_after_delete", from: "Tablet" }];
  assert.equal(attentionItems({ run: null, recovery: fileOnly })[0].notePath, "a.pdf");
});

test("recoveryWhy says what happened, by device", () => {
  assert.equal(recoveryWhy({ why: "edited_after_delete", from: "Tablet" }), "Changed on Tablet after it was deleted everywhere.");
  assert.equal(recoveryWhy({ why: "deleted_while_changed", from: "Laptop" }), "Deleted everywhere from Laptop, which hadn't seen this newer version.");
});

import { parseMarkers, clashCount, resolveClash } from "../ui/static/js/markers.js";

test("parseMarkers splits shared text from clashes", () => {
  const parts = parseMarkers("top\n<<<<<<< this device\nmine\n=======\ntheirs\n>>>>>>> atrium\nbottom\n");
  assert.deepEqual(parts, [
    { type: "same", lines: ["top"] },
    { type: "clash", mine: ["mine"], theirs: ["theirs"], raw: ["<<<<<<< this device", "mine", "=======", "theirs", ">>>>>>> atrium"] },
    { type: "same", lines: ["bottom"] },
  ]);
  assert.equal(clashCount(parts), 1);
});

test("parseMarkers leaves incomplete markers as plain text", () => {
  assert.equal(clashCount(parseMarkers("<<<<<<< x\nno end\n")), 0);
  assert.equal(clashCount(parseMarkers("a\n=======\nb\n")), 0);
  assert.deepEqual(parseMarkers("<<<<<<< x\n=======\n"), [{ type: "same", lines: ["<<<<<<< x", "======="] }]);
});

test("parseMarkers handles two clashes and an empty side", () => {
  const parts = parseMarkers("<<<<<<< a\n=======\nonly theirs\n>>>>>>> b\n<<<<<<< a\nx\n=======\n>>>>>>> b");
  assert.deepEqual(parts.map((p) => p.type), ["clash", "clash"]);
  assert.deepEqual(parts[1], { type: "clash", mine: ["x"], theirs: [], raw: ["<<<<<<< a", "x", "=======", ">>>>>>> b"] });
});

test("resolveClash keeps the chosen side and nothing else changes", () => {
  const text = "top\n<<<<<<< this device\nmine\n=======\ntheirs\n>>>>>>> atrium\nmiddle\n<<<<<<< this device\nm2\n=======\nt2\n>>>>>>> atrium\nbottom\n";
  assert.equal(resolveClash(text, 0, "device"), "top\nmine\nmiddle\n<<<<<<< this device\nm2\n=======\nt2\n>>>>>>> atrium\nbottom\n");
  assert.equal(resolveClash(text, 0, "atrium"), "top\ntheirs\nmiddle\n<<<<<<< this device\nm2\n=======\nt2\n>>>>>>> atrium\nbottom\n");
  assert.equal(resolveClash(text, 1, "both"), "top\n<<<<<<< this device\nmine\n=======\ntheirs\n>>>>>>> atrium\nmiddle\nm2\nt2\nbottom\n");
  const once = resolveClash(text, 0, "device");
  assert.equal(clashCount(parseMarkers(resolveClash(once, 0, "atrium"))), 0);
});

test("resolveClash keeps line endings, and refuses what isn't there", () => {
  assert.equal(resolveClash("<<<<<<< a\r\nx\r\n=======\r\ny\r\n>>>>>>> b\r\nend", 0, "atrium"), "y\r\nend");
  assert.equal(resolveClash("<<<<<<< a\n=======\ny\n>>>>>>> b\n", 0, "device"), "");
  assert.equal(resolveClash("no clash\n", 0, "device"), null);
  assert.equal(resolveClash("<<<<<<< a\nx\n=======\ny\n>>>>>>> b\n", 1, "device"), null);
  assert.equal(resolveClash("<<<<<<< a\nx\n=======\ny\n>>>>>>> b\n", 0, "mine"), null);
});

test("conflicts route", () => {
  assert.deepEqual(parseRoute("#/conflicts"), { name: "conflicts" });
  assert.equal(href.conflicts(), "#/conflicts");
});

test("parseRoute reads a sign-in link, and one already read", () => {
  assert.deepEqual(parseRoute("#/join/abc-DEF_123"), { name: "join", token: "abc-DEF_123" });
  assert.deepEqual(parseRoute("#/join"), { name: "join", token: "" });
  assert.deepEqual(parseRoute("#/join/a/b"), { name: "join", token: "" });
});

test("guessBrowserName names common browsers", () => {
  const ua = {
    iphoneSafari: "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1",
    iphoneChrome: "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/130.0 Mobile/15E148 Safari/604.1",
    linuxFirefox: "Mozilla/5.0 (X11; Linux x86_64; rv:132.0) Gecko/20100101 Firefox/132.0",
    windowsEdge: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36 Edg/130.0",
    macChrome: "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36",
    android: "Mozilla/5.0 (Linux; Android 14; SM-P620) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36",
  };
  assert.equal(guessBrowserName(ua.iphoneSafari), "Safari on iPhone");
  assert.equal(guessBrowserName(ua.iphoneChrome), "Chrome on iPhone");
  assert.equal(guessBrowserName(ua.linuxFirefox), "Firefox on Linux");
  assert.equal(guessBrowserName(ua.windowsEdge), "Edge on Windows");
  assert.equal(guessBrowserName(ua.macChrome), "Chrome on Mac");
  assert.equal(guessBrowserName(ua.android), "Chrome on Android");
  assert.equal(guessBrowserName(""), "Browser");
});

test("the nexus is a route", () => {
  assert.deepEqual(parseRoute("#/nexus"), { name: "nexus" });
  assert.deepEqual(parseRoute("#/nexus/x"), { name: "notfound" });
  assert.equal(href.nexus(), "#/nexus");
});

test("childFolders lists only the folders directly inside one", () => {
  const all = ["Ideas", "Ideas/Sub", "Ideas/Sub/Deep", "Recipes", "Week 10", "Week 2"];
  assert.deepEqual(childFolders(all, ""), ["Ideas", "Recipes", "Week 2", "Week 10"]);
  assert.deepEqual(childFolders(all, "Ideas"), ["Ideas/Sub"]);
  assert.deepEqual(childFolders(all, "Ideas/Sub"), ["Ideas/Sub/Deep"]);
  assert.deepEqual(childFolders(all, "Rec"), []); // a name that only starts the same is not a parent
});

test("dirname, basename and crumbs split a path", () => {
  assert.equal(dirname("a/b/c.md"), "a/b");
  assert.equal(dirname("c.md"), "");
  assert.equal(basename("a/b/c.md"), "c.md");
  assert.deepEqual(crumbs("Docs/Week 1"), [{ name: "Tabularium", path: "" }, { name: "Docs", path: "Docs" }, { name: "Week 1", path: "Docs/Week 1" }]);
  assert.deepEqual(crumbs(""), [{ name: "Tabularium", path: "" }]);
});

test("folderColor is steady for a name", () => {
  assert.equal(folderColor("Ideas"), folderColor("Ideas"));
  assert.ok(folderColor("anything").length > 0);
});

test("coverText drops hidden comments and stray blank lines", () => {
  assert.equal(coverText("\n\n# T\n\n\n\nbody\n<!-- styli:tags a, b -->\n"), "# T\n\nbody\n");
  assert.equal(coverText("a\nb\nc\nd", 2), "a\nb");
});

test("settings has a keyboard shortcuts section, and nothing else below it", () => {
  assert.deepEqual(parseRoute("#/settings"), { name: "settings" });
  assert.deepEqual(parseRoute("#/settings/keys"), { name: "settings", section: "keys" });
  assert.deepEqual(parseRoute("#/settings/pair"), { name: "settings", section: "pair" });
  assert.deepEqual(parseRoute(href.pairDevice()), { name: "settings", section: "pair" });
  assert.deepEqual(parseRoute("#/settings/other"), { name: "notfound" });
});

import { rollbackLine } from "../ui/static/js/attention.js";

test("attentionItems puts a rollback first, with a line for each device", () => {
  const items = attentionItems({ run: null, missing: [{ id: "a", paths: ["x.md"] }], rollback: [{ device: "Tablet", newer: 2, only: 0, back: 0 }] });
  assert.deepEqual(items.map((i) => i.kind), ["rollback", "missing"]);
  assert.deepEqual(items[0].lines, ["Tablet has another version of 2 notes."]);
});

test("attentionItems says which devices have yet to follow a choice", () => {
  const chosen = { device: "Phone", newer: 1, only: 0, back: 0, chosen: true };
  assert.deepEqual(attentionItems({ run: null, rollback: [chosen] }), [{ kind: "rollback", lines: [], following: ["Phone"] }]);
  const both = attentionItems({ run: null, rollback: [chosen, { device: "Tablet", newer: 1, only: 0, back: 0, chosen: false }] });
  assert.deepEqual(both, [{ kind: "rollback", lines: ["Tablet has another version of 1 note."], following: ["Phone"] }]);
});

test("rollbackLine reads well for every mix", () => {
  assert.equal(rollbackLine({ device: "T", newer: 1, only: 0, back: 0 }), "T has another version of 1 note.");
  assert.equal(rollbackLine({ device: "T", newer: 0, only: 1, back: 2 }), "T has 1 note that is not here and had deleted 2 notes that are back here.");
  assert.equal(rollbackLine({ device: "T", newer: 3, only: 2, back: 1 }), "T has another version of 3 notes, has 2 notes that are not here and had deleted 1 note that is back here.");
});

test("the AI lock is what the convert bar says and what the toggle sends", async () => {
  const { convertReason, nextLockValue, AI_LOCK_REASON } = await import("../ui/static/js/views/notebook.js");
  const reader = { reader: true, locked: true };
  assert.equal(convertReason({ state: reader }), AI_LOCK_REASON);
  // The lock wins over every other reason, including a reader that is not set up or one being retried.
  assert.equal(convertReason({ state: { reader: false, locked: true }, noReaderReason: "No reader." }), AI_LOCK_REASON);
  assert.equal(convertReason({ state: { reader: true, locked: true, retrying: true } }), AI_LOCK_REASON);
  assert.equal(convertReason({ state: { reader: true, locked: true, waiting: true }, postponed: true }), AI_LOCK_REASON);

  // Unlocked, or a state without `locked`, says what it said before.
  assert.equal(convertReason({ state: { reader: true } }), "");
  assert.equal(convertReason({ state: { reader: true }, postponed: true }), "The reader will come back once you leave this notebook alone");
  assert.equal(convertReason({ state: { reader: true, retrying: true } }), "The reader gave no good answer. It is tried again by itself.");
  assert.equal(convertReason({ state: { reader: false } }), "No reader is set up yet. Add one in Settings, AI.");
  assert.equal(convertReason({ state: { reader: false }, noReaderReason: "No reader." }), "No reader.");
  assert.equal(convertReason({}), "");

  // A locked notebook is unlocked, and an absent `locked` counts as unlocked.
  assert.equal(nextLockValue({ locked: true }), false);
  assert.equal(nextLockValue({ locked: false }), true);
  assert.equal(nextLockValue({ reader: true }), true);
  assert.equal(nextLockValue(null), true);
});

// views/notebook.js touches the DOM only when it is used, so its plain helpers can be loaded here.
test("a notebook is looked at again every 2 s while converting, slowly otherwise, and not when hidden", async () => {
  const { convertPollDelay } = await import("../ui/static/js/views/notebook.js");
  assert.equal(convertPollDelay({ state: { reader: true, converting: true }, onScreen: true }), 2000);
  assert.equal(convertPollDelay({ state: { reader: true, waiting: true }, onScreen: true }), 15000);
  assert.equal(convertPollDelay({ state: { reader: false }, onScreen: true }), 0);
  assert.equal(convertPollDelay({ state: { reader: true, converting: true }, onScreen: false }), 0);
  assert.equal(convertPollDelay({ state: { reader: true, converting: true }, onScreen: true, visible: false }), 0);
});

test("the text is loaded again only when a conversion ended, and never over unsaved edits", async () => {
  const { convertOutcome } = await import("../ui/static/js/views/notebook.js");
  const end = { reader: true };
  assert.deepEqual(convertOutcome({ wasBusy: true, state: end, hasUnsavedEdits: false }), { reload: true, notifyNewVersion: false });
  assert.deepEqual(convertOutcome({ wasBusy: true, state: end, hasUnsavedEdits: true }), { reload: false, notifyNewVersion: true });
  for (const st of [{ converting: true }, { waiting: true }, { retrying: true }]) {
    assert.deepEqual(convertOutcome({ wasBusy: true, state: st, hasUnsavedEdits: false }), { reload: false, notifyNewVersion: false });
  }
  assert.deepEqual(convertOutcome({ wasBusy: false, state: end, hasUnsavedEdits: false }), { reload: false, notifyNewVersion: false });
});

test("profileOptions names every kind in sentence case, the default first", async () => {
  const { profileOptions } = await import("../ui/static/js/views/notebook.js");
  const opts = profileOptions(["page", "slides", "textbook"], "slides");
  assert.deepEqual(opts.map((o) => [o.value, o.label]), [["", "Default"], ["page", "Page"], ["slides", "Slides"], ["textbook", "Textbook"]]);
  assert.deepEqual(opts.filter((o) => o.selected).map((o) => o.value), ["slides"]);

  // An absent kind, and one the atrium's list does not know, are shown as the default.
  for (const cur of [undefined, "", "essay"]) {
    assert.deepEqual(profileOptions(["page", "slides"], cur).filter((o) => o.selected).map((o) => o.value), [""], String(cur));
  }
  assert.deepEqual(profileOptions(undefined, "slides").map((o) => o.value), [""]);

  // A kind the labels do not name yet still reads well.
  assert.deepEqual(profileOptions(["page", "essay"], "").map((o) => o.label), ["Default", "Page", "Essay"]);
});

test("the default kind of notebook: absent and unknown are Page, and Page is saved as absent", () => {
  const conversion = { server: "http://localhost:11434/v1", model: "qwen3-vl:8b" };
  const filing = { server: "http://filer.local/v1", model: "llama3" };
  const withProfile = (profile) => stored({ hub: { ai: {
    conversion, filing, linking: { server: "", model: "" }, filer_on: true, idle_minutes: 15, linker_on: false,
    ...(profile === undefined ? {} : { default_profile: profile }),
  } } });

  for (const absent of [undefined, "", "essay"]) assert.equal(toForm(withProfile(absent)).aiProfile, "page", String(absent));
  assert.equal(toForm(withProfile("slides")).aiProfile, "slides");
  assert.equal(toForm(withProfile("textbook")).aiProfile, "textbook");

  // Page, the default, is saved by leaving the field out; the other kinds are saved as they are.
  assert.deepEqual(toSettings(toForm(withProfile("page"))).hub.ai, { conversion, filing, linking: { server: "", model: "" }, filer_on: true, idle_minutes: 15, linker_on: false });
  assert.equal(toSettings({ ...toForm(stored()), aiProfile: "slides" }).hub.ai.default_profile, "slides");
  for (const odd of ["essay", ""]) {
    assert.equal("default_profile" in toSettings({ ...toForm(stored()), aiProfile: odd }).hub.ai, false, odd);
  }

  // Every other field of hub.ai comes back as it came.
  const textbook = withProfile("textbook");
  assert.deepEqual(toSettings(toForm(textbook)).hub.ai, textbook.hub.ai);
});

test("a folder is named as a person reads it, with the top level as words", async () => {
  const { folderLabel } = await import("../ui/static/js/views/notebook.js");
  assert.equal(folderLabel("."), "Top level");
  assert.equal(folderLabel(""), "Top level");
  assert.equal(folderLabel("   "), "Top level");
  assert.equal(folderLabel(undefined), "Top level");
  assert.equal(folderLabel(null), "Top level");
  assert.equal(folderLabel("Maths"), "Maths");
  assert.equal(folderLabel("Science/Bio"), "Science/Bio");
});

test("a move reads as one line: the note, where it came from and where it went", async () => {
  const { moveText } = await import("../ui/static/js/views/notebook.js");
  assert.equal(moveText({ title: "Maths", from: ".", to: "Algebra" }), "Maths: from Top level to Algebra");
  assert.equal(moveText({ title: "Plan", from: "Work/2026", to: "" }), "Plan: from Work/2026 to Top level");
  assert.equal(moveText({ title: "Cells", from: "Science/Bio", to: "Science/Bio/Cells" }), "Cells: from Science/Bio to Science/Bio/Cells");
  assert.equal(moveText({ title: "", from: ".", to: "Ideas" }), "Untitled: from Top level to Ideas");
  assert.equal(moveText({}), "Untitled: from Top level to Top level");
});

test("the pin toggle sends the other of kept here and free, an absent pin counting as free", async () => {
  const { nextPinValue } = await import("../ui/static/js/views/notebook.js");
  assert.equal(nextPinValue({ pinned: false }), true);
  assert.equal(nextPinValue({ pinned: true }), false);
  assert.equal(nextPinValue({ reader: true }), true);
  assert.equal(nextPinValue(undefined), true);
  assert.equal(nextPinValue(null), true);
});

test("how alike notes must be: the usual value is saved by leaving it out, anything else must be in range", () => {
  assert.equal(linkThresholdSetting("").value, undefined);
  assert.equal(linkThresholdSetting("  ").value, undefined);
  assert.equal(linkThresholdSetting("0.75").value, undefined); // the atrium's own default
  assert.equal(linkThresholdSetting("0.5").value, 0.5);
  assert.equal(linkThresholdSetting(" 0.5 ").value, 0.5);
  assert.equal(linkThresholdSetting("0.30").value, 0.3);
  assert.equal(linkThresholdSetting("0.99").value, 0.99);
  for (const bad of ["0.2", "0.29", "1.2", "1", "0", "2", "-0.5"]) assert.ok(linkThresholdSetting(bad).error, bad);
  for (const bad of ["text", "0.7.5", "half", "1e-1", "٥٠", "0.5 extra"]) assert.ok(linkThresholdSetting(bad).error, bad);
  assert.match(linkThresholdSetting("1.2").error, /0\.30 to 0\.99/);
  assert.match(linkThresholdSetting("text").error, /0\.75/);
});

test("the threshold field shows the usual value, and is stored only when it is another number", () => {
  const f = toForm(stored());
  assert.equal(f.aiLinkThreshold, "0.75");
  assert.equal("link_threshold" in toSettings(f).hub.ai, false);
  assert.equal("link_threshold" in toSettings({ ...f, aiLinkThreshold: "  " }).hub.ai, false);
  assert.equal(toSettings({ ...f, aiLinkThreshold: "0.5" }).hub.ai.link_threshold, 0.5);
  assert.ok(toSettings({ ...f, aiLinkThreshold: "0.2" }).errors.aiLinkThreshold);
  assert.ok(toSettings({ ...f, aiLinkThreshold: "much" }).errors.aiLinkThreshold);

  // A threshold the atrium already holds is shown as it is, and comes back unchanged.
  const held = toForm(stored({ hub: { ai: { link_threshold: 0.4 } } }));
  assert.equal(held.aiLinkThreshold, "0.4");
  assert.equal(toSettings(held).hub.ai.link_threshold, 0.4);
});

test("linking reader: both empty turns it off, one missing is an error, other ai fields kept", () => {
  const s = stored({
    hub: { ai: {
      conversion: { server: "http://localhost:11434/v1", model: "qwen3-vl:8b" },
      filing: { server: "http://filer.local/v1", model: "llama3" },
      linking: { server: "http://linker.local/v1", model: "nomic-embed-text" },
      linker_on: true,
      link_threshold: 0.5,
      filer_on: true,
      idle_minutes: 15,
      extra_future_field: "keep-me",
    } },
  });
  const f = toForm(s);
  assert.deepEqual([f.aiLinkingServer, f.aiLinkingModel, f.aiLinkerOn, f.aiLinkThreshold],
    ["http://linker.local/v1", "nomic-embed-text", true, "0.5"]);

  // Unchanged, every field of hub.ai comes back as it came.
  assert.deepEqual(toSettings(f).hub.ai, s.hub.ai);

  // Both empty turns the linking reader off, and changes nothing else.
  const off = toSettings({ ...f, aiLinkingServer: "  ", aiLinkingModel: "" });
  assert.equal(off.errors, undefined);
  assert.deepEqual(off.hub.ai.linking, { server: "", model: "" });
  assert.equal(off.hub.ai.linker_on, true);
  assert.equal(off.hub.ai.link_threshold, 0.5);

  // One without the other is an error on the field it is missing from, and only there.
  const noModel = toSettings({ ...f, aiLinkingModel: "  " });
  assert.ok(noModel.errors.aiLinkingModel);
  assert.equal(noModel.errors.aiLinkingServer, undefined);
  const noServer = toSettings({ ...f, aiLinkingServer: "" });
  assert.ok(noServer.errors.aiLinkingServer);
  assert.equal(noServer.errors.aiLinkingModel, undefined);

  // Both set is saved trimmed.
  const both = toSettings({ ...f, aiLinkingServer: " http://linker.local/v1 ", aiLinkingModel: " nomic-embed-text " });
  assert.equal(both.errors, undefined);
  assert.deepEqual(both.hub.ai.linking, { server: "http://linker.local/v1", model: "nomic-embed-text" });

  // A bad linking address is reported on its own field, not on the reader above.
  const bad = toSettings({ ...f, aiLinkingServer: "linker.local/v1" });
  assert.ok(bad.errors.aiLinkingServer);
  assert.equal(bad.errors.aiServer, undefined);
});

test("the linking switch is saved as ai.linker_on, and is off unless the atrium says it is on", () => {
  const f = toForm(stored());
  assert.equal(f.aiLinkerOn, false);
  assert.equal(toForm(stored({ hub: { ai: { linker_on: true } } })).aiLinkerOn, true);
  assert.equal(toForm(stored({ hub: { ai: { linker_on: "yes" } } })).aiLinkerOn, false);
  assert.equal(toSettings({ ...f, aiLinkerOn: true }).hub.ai.linker_on, true);
  assert.equal(toSettings({ ...f, aiLinkerOn: false }).hub.ai.linker_on, false);
  assert.equal(toSettings({ ...f, aiLinkerOn: undefined }).hub.ai.linker_on, false);
});

test("the panel says how many pairs are still to be looked at, and nothing when there are none", async () => {
  const { relatedWaitingText, relatedPanel } = await import("../ui/static/js/views/notebook.js");
  assert.equal(relatedWaitingText(0), "");
  assert.equal(relatedWaitingText(undefined), "");
  assert.equal(relatedWaitingText(1), "Looking for related notes: 1 pair to check.");
  assert.equal(relatedWaitingText(2), "Looking for related notes: 2 pairs to check.");
  assert.equal(relatedWaitingText(37), "Looking for related notes: 37 pairs to check.");

  // Nothing found and nothing waiting: the feature may be off, so the panel says nothing at all.
  assert.equal(relatedPanel({ related: [], waiting: 0 }).show, false);
  assert.equal(relatedPanel(undefined).show, false);
  assert.equal(relatedPanel(undefined).waitingText, "");
  assert.equal(relatedPanel({ related: [], waiting: 3 }).show, true);
  assert.equal(relatedPanel({ related: [], waiting: 3 }).waitingText, "Looking for related notes: 3 pairs to check.");
});

test("the panel lists a short list, closest first, and keeps every other answer of the atrium", async () => {
  const { relatedPanel, RELATED_MAX } = await import("../ui/static/js/views/notebook.js");
  const many = Array.from({ length: 9 }, (_, i) => ({ id: String(i), title: `Note ${i}`, folder: "Maths", reason: "same topic", score: 1 - i / 10 }));
  const p = relatedPanel({ related: many, waiting: 2 });
  assert.equal(p.rows.length, RELATED_MAX);
  assert.deepEqual(p.rows.map((r) => r.id), ["0", "1", "2", "3", "4"]);
  assert.equal(p.waiting, 2);
  assert.equal(p.show, true);
  assert.deepEqual(relatedPanel({ related: [] }).rows, []);
});

test("the reason a note is related reads as a sentence", async () => {
  const { relatedReasonText } = await import("../ui/static/js/views/notebook.js");
  assert.equal(relatedReasonText("same topic"), "Same topic");
  assert.equal(relatedReasonText("  shared sources  "), "Shared sources");
  assert.equal(relatedReasonText("Already capital"), "Already capital");
  for (const empty of ["", "   ", undefined, null, 7]) assert.equal(relatedReasonText(empty), "", String(empty));
});

test("a history address can name one version", () => {
  assert.deepEqual(parseRoute(href.history("a b", 7)), { name: "history", id: "a b", version: "7" });
  assert.deepEqual(parseRoute(href.history("a b")), { name: "history", id: "a b" });
});

test("hostile text is read quickly: unmatched markers and unclosed comments", () => {
  const t0 = Date.now();
  assert.equal(clashCount(parseMarkers("<<<<<<< x\n".repeat(50000))), 0);
  assert.equal(coverText("<!--".repeat(100000) + "\nhello").startsWith("<!--"), true);
  assert.equal(coverText("a<!-- hid\nden -->b\nc<!--x-->d"), "ab\ncd");
  assert.ok(Date.now() - t0 < 2000, "took " + (Date.now() - t0) + "ms");
});

test("a reader address keeps keys out of it, and plain http to another machine is pointed out", () => {
  for (const server of ["https://key:secret@host/v1", "http://host/v1?x=", "http://host/v1#a"]) {
    const { errors } = toSettings({ ...toForm(stored()), aiServer: server, aiModel: "m" });
    assert.ok(errors?.aiServer, server);
  }
  assert.equal(toSettings({ ...toForm(stored()), aiServer: "https://host/v1", aiModel: "m" }).errors, undefined);
  assert.equal(plainHttpElsewhere("http://192.168.1.5:11434/v1"), true);
  assert.equal(plainHttpElsewhere("http://ollama.lan/v1"), true);
  for (const ok of ["http://localhost:11434/v1", "http://127.0.0.1:1/v1", "http://[::1]:1/v1", "https://host/v1", "", "nonsense"]) {
    assert.equal(plainHttpElsewhere(ok), false, ok);
  }
});

test("noteFileName makes names Windows can use", () => {
  assert.equal(noteFileName("con"), "con-1");
  assert.equal(noteFileName("NUL.tar"), "NUL-1.tar");
  assert.equal(noteFileName("What? Why*"), "What Why");
  assert.equal(noteFileName("Ends with a dot."), "Ends with a dot");
  assert.equal(noteFileName("Console"), "Console");
});

import { describeAddresses } from "../ui/static/js/pairingtext.js";

test("pairing names the address it is kept to and the ones turned away", () => {
  assert.equal(describeAddresses({ phase: "waiting" }), "");
  assert.equal(describeAddresses({ addr: "192.168.1.5" }), "Kept to the device at 192.168.1.5.");
  assert.match(describeAddresses({ addr: "192.168.1.5", turned_away: ["192.168.1.9"] }), /A device at 192\.168\.1\.9 also tried and was turned away/);
  assert.match(describeAddresses({ addr: "a", turned_away: ["b", "c"] }), /Devices at b, c also tried and were turned away/);
});

test("File quick notes is on unless the atrium stores it off, and only off is stored", async () => {
  const { toForm, toSettings } = await import("../ui/static/js/settingsform.js");
  const stored = (ai = {}) => ({
    hub: { name: "a", history: { on: true, window_minutes: 1, max_versions: 1, max_age_days: 1, per_period: 0, period: "" }, trash_retention_days: 30, time_check: { on: false, server: "" }, ai },
    device: { name: "d", trash_retention_days: null },
  });
  assert.equal(toForm(stored()).aiFileQuickNotes, true);
  assert.equal(toForm(stored({ quick_notes_stay: true })).aiFileQuickNotes, false);
  const f = toForm(stored({ quick_notes_stay: true }));
  assert.equal("quick_notes_stay" in f.aiRest, false, "kept by its own field, not passed through");
  assert.equal(toSettings({ ...f, aiFileQuickNotes: false }).hub.ai.quick_notes_stay, true);
  assert.equal("quick_notes_stay" in toSettings({ ...f, aiFileQuickNotes: true }).hub.ai, false);
});

test("completeLast finishes the word being typed and keeps the rest", () => {
  assert.equal(completeLast("amb", "amber"), "amber ");
  assert.equal(completeLast("Copper otter lan", "lantern"), "Copper otter lantern ");
  assert.equal(completeLast("copper-otter-lan", "lantern"), "copper-otter-lantern ");
  assert.equal(completeLast("copper ", "otter"), "copper otter ");
  assert.equal(completeLast("", "amber"), "amber ");
});

test("wordsLine spells out beginnings and shows problems", () => {
  assert.deepEqual(wordsLine(null, ""), { kind: "", text: "" });
  assert.deepEqual(wordsLine({ words: ["", ""], ready: false, problem: "“arc” could be arch, archer. Type more of it." }, "arc an"),
    { kind: "problem", text: "“arc” could be arch, archer. Type more of it." });
  assert.deepEqual(wordsLine({ words: ["amber"], ready: false, problem: "" }, "amb"), { kind: "", text: "" });
  assert.deepEqual(wordsLine({ words: ["amber", "anchor", "anvil", "apple"], ready: true, problem: "" }, "amb anch anv app"),
    { kind: "reads", text: "Reads as: amber anchor anvil apple" });
  assert.deepEqual(wordsLine({ words: ["amber", "anchor", "anvil", "apple"], ready: true, problem: "" }, "Amber-anchor, anvil apple"),
    { kind: "", text: "" });
});

// Exporting chosen pages: the link names them, and they go out in the notebook's order whatever order they were clicked in.
test("exportHref names only the chosen pages", async () => {
  const { exportHref } = await import("../ui/static/js/views/notebook.js");
  assert.equal(exportHref("a b"), "/api/notes/a%20b/export.pdf");
  assert.equal(exportHref("n", [3, 5, 9]), "/api/notes/n/export.pdf?pages=3,5,9");
});

test("chosen pages keep the notebook's order, and a second click unticks a page", async () => {
  const { chosenInOrder, toggleChosen, chosenText } = await import("../ui/static/js/views/notebook.js");
  const order = [4, 2, 7, 9];
  let chosen = new Set();
  for (const i of [9, 4, 7]) chosen = toggleChosen(chosen, i);
  assert.deepEqual(chosenInOrder(order, chosen), [4, 7, 9]);
  chosen = toggleChosen(chosen, 7);
  assert.deepEqual(chosenInOrder(order, chosen), [4, 9]);
  assert.deepEqual(chosenInOrder(order, new Set([5])), []); // a page that is not in the notebook any more
  assert.equal(chosenText(0), "Click the pages to export");
  assert.equal(chosenText(1), "1 page chosen");
  assert.equal(chosenText(3), "3 pages chosen");
});

test("attentionItems asks about devices the notes folder brought", () => {
  const items = attentionItems({ devices: [{ name: "Tablet" }, { name: "Old phone", pending: true }, { pending: true }] });
  assert.deepEqual(items, [{ kind: "devices", names: ["Old phone", "Unnamed device"] }]);
  assert.match(folderDevices(1), /brought a paired device .+ until you trust it/);
  assert.match(folderDevices(2), /brought 2 paired devices .+ until you trust them/);
});
