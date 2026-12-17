// Tests for the caret-follow (followcaret.js), on a small stand-in for the page's element tree: the
// editor's own non-scrolling scroller inside a scrolling page container, with the browser globals stubbed.
import test from "node:test";
import assert from "node:assert/strict";
import { followCaret, move } from "../src/followcaret.js";

// An element with just what the follow reads: a computed overflowY, sizes, a rect and a scrollTop.
function el(overflowY, { top = 0, bottom = 800, scrolls = true, scroller = false } = {}) {
  return {
    overflowY,
    scrollTop: scroller ? 0 : 42, // a scroller that already sits partway down
    scrollHeight: scrolls ? 10000 : 100,
    clientHeight: scrolls ? 600 : 100,
    parentElement: null,
    getBoundingClientRect() { return { top, bottom }; },
  };
}

function setup({ caretTop, caretBottom, visibleBottom = 800, rect = { top: 0, bottom: 800 }, outerOverflow = "auto", outerScrolls = true } = {}) {
  const gcs = { getComputedStyle: () => { throw new Error("only via the stub"); } };
  const scroller = el("auto", { scrolls: false }); // .cm-scroller, sized to its content: never scrolls
  const page = el(outerOverflow, { ...rect, scrolls: outerScrolls });
  const body = el("visible");
  scroller.parentElement = page;
  page.parentElement = body;
  gcs.getComputedStyle = (e) => ({ overflowY: e.overflowY });
  globalThis.getComputedStyle = gcs.getComputedStyle;
  globalThis.window = { visualViewport: { height: visibleBottom, offsetTop: 0 }, innerHeight: 900 };
  globalThis.document = { body };
  const frames = [];
  globalThis.requestAnimationFrame = (fn) => frames.push(fn);
  let scrolled = 0; // the page's scrolling moves the caret's on-screen position, as a real layout would
  const baseScrollTop = page.scrollTop;
  const shift = () => page.scrollTop - baseScrollTop;
  const view = {
    state: { selection: { main: { head: 10 } } },
    coordsAtPos: () => ({ top: caretTop - shift(), bottom: caretBottom - shift(), left: 0, right: 1 }),
    contentDOM: { parentElement: scroller },
  };
  return { page, scroller, view, frames };
}

test("a caret below the fold scrolls the page down to bring it in", () => {
  const { page, view } = setup({ caretTop: 850, caretBottom: 874 }); // 48 of padding: 874 - (800 - 48) = 122
  assert.equal(move(view), true);
  assert.equal(page.scrollTop, 42 + 122);
});

test("a caret already on screen moves nothing", () => {
  const { page, view } = setup({ caretTop: 400, caretBottom: 424 });
  assert.equal(move(view), false);
  assert.equal(page.scrollTop, 42);
});

test("a caret above the top scrolls the page up", () => {
  const { page, view } = setup({ caretTop: 0, caretBottom: 24 }); // (0 + 48) - 0 = 48 up
  assert.equal(move(view), true);
  assert.equal(page.scrollTop, 42 - 48);
});

test("the keyboard's height is respected: the visual viewport, not the rect, is the bottom", () => {
  const { page, view } = setup({ caretTop: 470, caretBottom: 494, visibleBottom: 500 });
  assert.equal(move(view), true);
  assert.equal(page.scrollTop, 42 + (494 - (500 - 48))); // 42
});

test("a non-scrolling page (a short note) moves nothing, and nothing breaks", () => {
  const { page, view } = setup({ caretTop: 100, caretBottom: 124, outerScrolls: false });
  assert.equal(move(view), false);
  assert.equal(page.scrollTop, 42);
});

test("followCaret runs the move again after the frame, once the platform has settled", () => {
  const { page, view, frames } = setup({ caretTop: 850, caretBottom: 874 });
  const before = page.scrollTop;
  followCaret({ docChanged: true, selectionSet: false, view });
  assert.equal(page.scrollTop, before + 122);
  assert.equal(frames.length, 1);
  page.getBoundingClientRect = () => ({ top: 0, bottom: 800 });
  frames[0]();
  assert.equal(page.scrollTop, before + 122); // the caret is now on screen: no further move
});

test("followCaret skips updates that change nothing the caret depends on", () => {
  const { page, view, frames } = setup({ caretTop: 400, caretBottom: 424 });
  followCaret({ docChanged: false, selectionSet: false, view });
  assert.equal(frames.length, 0);
  assert.equal(page.scrollTop, 42);
});
