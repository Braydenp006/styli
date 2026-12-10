// measure.js measures the page as it is: nothing here changes the app, it only
// waits for what the app draws and times what it costs. A plain script, no
// libraries, because the page's CSP forbids inline code.
(function () {
  "use strict";

  var WAIT_MS = 30000;
  var FRAMES = 120;
  var SCROLL_FRAMES = 300;
  var SCROLL_BY = 40;
  var TYPED = 200;
  var LONG_NOTE = "Long note.md";

  function sleep(ms) {
    return new Promise(function (resolve) {
      setTimeout(resolve, ms);
    });
  }

  // nextFrame resolves with the frame's timestamp, so intervals are measured
  // from the same clock performance.now() uses.
  function nextFrame() {
    return new Promise(function (resolve) {
      requestAnimationFrame(function (t) {
        resolve(t);
      });
    });
  }

  function round(x) {
    return Math.round(x * 10) / 10;
  }

  function post(body) {
    return fetch("/spike/result", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body)
    }).catch(function () {
      // Nothing to do: the harness is gone or refused it.
    });
  }

  function fail(message) {
    post({ event: "error", message: String(message) });
  }

  function waitFor(selector) {
    var started = performance.now();
    return new Promise(function (resolve, reject) {
      (function poll() {
        if (document.querySelector(selector)) {
          resolve();
          return;
        }
        if (performance.now() - started > WAIT_MS) {
          reject(new Error("timed out waiting for " + selector));
          return;
        }
        requestAnimationFrame(poll);
      })();
    });
  }

  // intervals records the gap between n consecutive frames.
  function intervals(n) {
    var out = [];
    return nextFrame().then(function (last) {
      var step = function (left) {
        if (left === 0) {
          return out;
        }
        return nextFrame().then(function (t) {
          out.push(round(t - last));
          last = t;
          return step(left - 1);
        });
      };
      return step(n);
    });
  }

  // scroll records n frames while scrolling by dy each frame, and the pixels
  // the document really moved (a page that has reached its end moves less).
  function scroll(n, dy) {
    var out = [];
    var px = 0;
    var el = document.scrollingElement || document.documentElement;
    return nextFrame().then(function (last) {
      var step = function (left) {
        if (left === 0) {
          return { intervals: out, px: px };
        }
        var before = el.scrollTop;
        el.scrollBy(0, dy);
        px += Math.abs(el.scrollTop - before);
        return nextFrame().then(function (t) {
          out.push(round(t - last));
          last = t;
          return step(left - 1);
        });
      };
      return step(n);
    });
  }

  // longNote finds the seeded long note in the API's list. The shape is
  // tolerated rather than assumed: a bare array, or one under "notes".
  function longNote() {
    return fetch("/api/notes?q=Long") /* the plain list stops at 50 */.then(function (r) {
      if (!r.ok) {
        throw new Error("GET /api/notes: " + r.status);
      }
      return r.json();
    }).then(function (data) {
      var list = Array.isArray(data) ? data : (data && (data.notes || data.Notes || data.items)) || [];
      for (var i = 0; i < list.length; i++) {
        var entry = list[i];
        var path = entry && (entry.path || entry.Path || entry.name || entry.Name);
        if (path === LONG_NOTE) {
          return entry.id || entry.ID;
        }
      }
      throw new Error("no " + LONG_NOTE + " in /api/notes");
    });
  }

  // type measures 200 single keystrokes: from the execCommand to two frames
  // later, which is when the editor has painted the character.
  function type() {
    var el = document.querySelector(".cm-content");
    var out = [];
    var before = document.scrollingElement || document.documentElement;
    before.scrollTop = 0;
    el.focus();
    var step = function (left) {
      if (left === 0) {
        return out;
      }
      var t0 = performance.now();
      document.execCommand("insertText", false, "a");
      return nextFrame().then(function () {
        return nextFrame();
      }).then(function () {
        out.push(round(performance.now() - t0));
        return step(left - 1);
      });
    };
    return step(TYPED);
  }

  function run() {
    var ready = 0;
    var grid = null;
    var note = null;
    var typing = null;

    waitFor(".sty-cover").then(function () {
      ready = performance.now();
      return post({ event: "ready", ready_ms: round(ready) });
    }).then(function () {
      return intervals(FRAMES);
    }).then(function (idle) {
      return sleep(1000).then(function () {
        return scroll(SCROLL_FRAMES, SCROLL_BY);
      }).then(function (result) {
        grid = result;
        return longNote();
      }).then(function (id) {
        location.hash = "#/note/" + id;
        return waitFor(".editor-text .cm-content");
      }).then(function () {
        return sleep(1000);
      }).then(function () {
        return scroll(SCROLL_FRAMES, SCROLL_BY);
      }).then(function (result) {
        note = result;
        return type();
      }).then(function (result) {
        typing = result;
        return post({
          event: "done",
          ua: navigator.userAgent,
          idle: idle,
          grid_scroll: grid.intervals,
          grid_px: grid.px,
          note_scroll: note.intervals,
          note_px: note.px,
          typing: typing
        });
      });
    }).catch(function (err) {
      fail(err && err.message ? err.message : err);
    });
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", run);
  } else {
    run();
  }
})();
