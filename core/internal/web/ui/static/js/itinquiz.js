// A path's quizzes and ending, the parts with no screen: which stops a quiz is
// on, how a quiz is scored, and the last score at each stop. Scores are kept
// on this device only, in the browser's storage, never in the path's file, so
// two devices never clash over them. Storage may be blocked (a private
// window); then nothing is remembered.
const KEY = "styli.itinerarium.quiz";
const KEEP = 50; // paths remembered; the one left alone longest goes first
export const MAX_PATH_NOTES = 60; // keep in step with aiqueue.MaxPathNotes
export const END = "end"; // the ending's place in the score store

// The stops a quiz at stop `i` is on: that stop and every one before it with
// a note ID, at most MAX_PATH_NOTES (the nearest ones). `i` past the last stop
// (or END) is the ending: the whole path. Answers { notes, focus }.
export function quizNotes(entries, i) {
  const end = i === END || i >= entries.length;
  const upTo = end ? entries : entries.slice(0, i + 1);
  const notes = upTo.filter((e) => e.id && e.state !== "missing" && e.state !== "trash").map((e) => e.id);
  const focus = end ? "" : entries[i]?.id || "";
  return { notes: notes.slice(-MAX_PATH_NOTES), focus: notes.includes(focus) ? focus : "" };
}

// The stops an ending covers: every stop with a note ID, in order.
export function endingNotes(entries) {
  return entries.filter((e) => e.id && e.state !== "missing" && e.state !== "trash").map((e) => e.id);
}

// The ending as the server takes it back.
export function endingBody(ending) {
  const body = { text: ending.text || "" };
  if (ending.made) body.made = ending.made;
  if (ending.skip?.length) body.skip = ending.skip;
  if (ending.extra) body.extra = ending.extra;
  return body;
}

// The titles of the stops an ending or quiz left out, in path order.
export function skippedTitles(entries, skip) {
  const left = new Set(skip || []);
  return entries.filter((e) => left.has(e.id)).map((e) => e.title);
}

// "4 of 5" and how it went.
export function scoreText(s) {
  return s ? `Last quiz: ${s.right} of ${s.of}` : "";
}

// `storage` is localStorage in the app; tests pass a stand-in.
export function scoreStore(storage) {
  const read = () => {
    try {
      const v = JSON.parse(storage.getItem(KEY) || "[]");
      return Array.isArray(v) ? v.filter((x) => x && typeof x.path === "string" && x.scores && typeof x.scores === "object") : [];
    } catch {
      return [];
    }
  };
  return {
    // The last score at `stop` (a note ID, or END) of path `pathId`: { right, of, at } or null.
    last(pathId, stop) {
      const s = read().find((x) => x.path === pathId)?.scores?.[stop];
      return s && Number.isInteger(s.right) && Number.isInteger(s.of) ? s : null;
    },
    // A finished quiz: `right` of `of`, at `at` (a time in ms).
    set(pathId, stop, right, of, at = Date.now()) {
      const list = read();
      const mine = list.find((x) => x.path === pathId) || { path: pathId, scores: {} };
      mine.scores = { ...mine.scores, [stop]: { right, of, at } };
      const next = [mine, ...list.filter((x) => x.path !== pathId)].slice(0, KEEP);
      try { storage.setItem(KEY, JSON.stringify(next)); } catch { /* not remembered */ }
    },
  };
}

let shared = null;
// The store the screens use, made on first use so tests never touch localStorage.
export function scores() {
  if (!shared) {
    let storage;
    try { storage = globalThis.localStorage; } catch { storage = null; }
    shared = scoreStore(storage || { getItem: () => null, setItem: () => {} });
  }
  return shared;
}

// One run through a quiz: which question it is on, what was picked, the score.
export function quizRun(questions) {
  const picked = questions.map(() => -1);
  let at = 0;
  return {
    get at() { return at; },
    get question() { return questions[at]; },
    get done() { return at >= questions.length; },
    get right() { return picked.filter((p, i) => p === questions[i].answer).length; },
    get of() { return questions.length; },
    picked: (i) => picked[i],
    // Picks choice `c` for the question it is on, once; answers whether it was right.
    pick(c) {
      if (at >= questions.length || picked[at] >= 0) return null;
      picked[at] = c;
      return c === questions[at].answer;
    },
    next() { if (at < questions.length && picked[at] >= 0) at++; },
  };
}
