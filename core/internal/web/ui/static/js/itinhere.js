// "You are here" on a path: the stop whose note was opened last from the path,
// on this device only. It is kept in the browser's storage, never in the path's
// file, so two devices can be at different stops without a sync conflict.
// Storage may be blocked (a private window); then nothing is remembered.
const KEY = "styli.itinerarium.here";
const KEEP = 50; // paths remembered; the one left alone longest goes first

// `storage` is localStorage in the app; tests pass a stand-in.
export function hereStore(storage) {
  const read = () => {
    try {
      const v = JSON.parse(storage.getItem(KEY) || "[]");
      return Array.isArray(v) ? v.filter((x) => x && typeof x.path === "string" && typeof x.note === "string") : [];
    } catch {
      return [];
    }
  };
  return {
    // The note ID of the stop this device is at on path `pathId`, or "".
    at(pathId) {
      return read().find((x) => x.path === pathId)?.note || "";
    },
    // Opening stop `noteId` of path `pathId` puts this device there.
    set(pathId, noteId) {
      const list = [{ path: pathId, note: noteId }, ...read().filter((x) => x.path !== pathId)].slice(0, KEEP);
      try { storage.setItem(KEY, JSON.stringify(list)); } catch { /* not remembered */ }
    },
  };
}

let shared = null;
// The store the screens use, made on first use so tests never touch localStorage.
export function here() {
  if (!shared) {
    let storage;
    try { storage = globalThis.localStorage; } catch { storage = null; }
    shared = hereStore(storage || { getItem: () => null, setItem: () => {} });
  }
  return shared;
}
