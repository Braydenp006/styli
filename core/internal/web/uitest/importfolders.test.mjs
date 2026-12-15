// Unit tests for the words the folder import puts on screen. Run with
// `node --test` (Node 22.7 or newer).
import test from "node:test";
import assert from "node:assert/strict";
import { sizeText, foundLine, folderSummary } from "../ui/static/js/importfolders.js";

test("sizeText rounds a folder to a size people read", () => {
  assert.equal(sizeText(500), "under 1 MB");
  assert.equal(sizeText(5e6), "5 MB");
  assert.equal(sizeText(2.5e9), "2.5 GB");
});

test("foundLine says what the folder is and how much is in it", () => {
  assert.equal(
    foundLine({ path: "/home/me/Vault", name: "Vault", app: "obsidian", notes: 12, bytes: 5e6, can_import: true, why: "" }),
    "Vault: Obsidian vault, 12 notes, 5 MB");
});

test("folderSummary lists everything that came in", () => {
  assert.equal(
    folderSummary({ folder: "Vault", md_notes: 4, notebooks: 2, files: 1, links_kept: 3, renamed: 1, skipped: ["a.pdf"] }),
    "Brought in Vault: 4 notes, 2 notebooks, 1 other file. 3 links named notes that weren't in the folder, so they stay as written. 1 name changed so every device can hold them. Left out: a.pdf.");
});

test("folderSummary is short when only notes came in", () => {
  assert.equal(
    folderSummary({ folder: "Vault", md_notes: 1, notebooks: 0, files: 0, links_kept: 0, renamed: 0, skipped: [] }),
    "Brought in Vault: 1 note.");
});

test("folderSummary says so when nothing came in", () => {
  assert.equal(
    folderSummary({ folder: "Vault", md_notes: 0, notebooks: 0, files: 0, links_kept: 0, renamed: 0, skipped: ["a.pdf", "b.pdf"] }),
    "Brought in Vault: nothing. Left out: a.pdf, b.pdf.");
});
