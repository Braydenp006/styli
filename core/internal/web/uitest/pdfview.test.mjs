import test from "node:test";
import assert from "node:assert/strict";
import { parseRoute, href } from "../ui/static/js/router.js";
import { ZOOM_STEPS, stepZoom, clampPage, isPdfName } from "../ui/static/js/views/pdfview.js";

test("parseRoute and href handle in-app PDF viewer routes", () => {
  assert.deepEqual(parseRoute("#/note/abc/pdf/0"), { name: "pdf", id: "abc", file: 0 });
  assert.deepEqual(parseRoute("#/note/abc/pdf/12"), { name: "pdf", id: "abc", file: 12 });
  assert.deepEqual(parseRoute("#/note/abc/pdf/-1"), { name: "notfound" });
  assert.deepEqual(parseRoute("#/note/abc/pdf/foo"), { name: "notfound" });
  assert.equal(href.pdf("a/b", 2), "#/note/a%2Fb/pdf/2");
  assert.deepEqual(parseRoute(href.pdf("a/b", 2)), { name: "pdf", id: "a/b", file: 2 });
});

test("stepZoom steps cleanly through ZOOM_STEPS and clamps at ends", () => {
  assert.equal(stepZoom(1, 1), 1.25);
  assert.equal(stepZoom(1, -1), 0.75);
  assert.equal(stepZoom(ZOOM_STEPS[0], -1), ZOOM_STEPS[0]);
  assert.equal(stepZoom(ZOOM_STEPS[ZOOM_STEPS.length - 1], 1), ZOOM_STEPS[ZOOM_STEPS.length - 1]);
});

test("clampPage bounds page numbers to 1..total", () => {
  assert.equal(clampPage(0, 10), 1);
  assert.equal(clampPage(-3, 10), 1);
  assert.equal(clampPage(5, 10), 5);
  assert.equal(clampPage(99, 10), 10);
  assert.equal(clampPage(2, 0), 1);
});

test("isPdfName matches .pdf case-insensitively", () => {
  assert.equal(isPdfName("Lecture 1.pdf"), true);
  assert.equal(isPdfName("SLIDES.PDF"), true);
  assert.equal(isPdfName("notes.md"), false);
  assert.equal(isPdfName("pdf.txt"), false);
});
