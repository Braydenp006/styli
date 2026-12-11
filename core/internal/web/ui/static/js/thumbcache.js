// PDF thumbnails kept in this browser, so a reload does not fetch part of each PDF again to draw a notebook's cover.
// One picture per notebook, keyed by the PDF's version and page, so a new PDF or a different cover page replaces it.
// Everything is cleared when this browser is signed out (see clearThumbs).
// shortcut: a browser removed from another one, or never opened again, keeps its pictures until it next shows the
// signed-out screen; the browser's own cache already keeps the PDF files the same way.

const DB = "styli-thumbs";
const STORE = "thumbs";
const MAX = 500; // past this many, the oldest go (a cover picture is roughly 50 to 150 KB)

let conn = null;

function open() {
  if (typeof indexedDB === "undefined") return Promise.resolve(null);
  conn ??= new Promise((resolve) => {
    const req = indexedDB.open(DB, 1);
    req.onupgradeneeded = () => {
      const store = req.result.createObjectStore(STORE, { keyPath: "note" });
      store.createIndex("at", "at");
    };
    req.onsuccess = () => {
      const db = req.result;
      db.onversionchange = () => { db.close(); conn = null; }; // another tab is clearing them: let it
      resolve(db);
    };
    req.onerror = req.onblocked = () => resolve(null); // private windows and full disks: draw the cover as before
  });
  return conn;
}

const done = (tx) => new Promise((resolve) => { tx.oncomplete = tx.onerror = tx.onabort = () => resolve(); });

// thumbKey says which picture of a PDF page is wanted, or "" when the page has no PDF version to check it against.
export function thumbKey(page) {
  if (!page || !(page.pdf_page > 0) || !page.source_version) return "";
  return `${page.source_version}#${page.pdf_page}`;
}

// getThumb gives the kept picture (a data URL) of a note's PDF page, if it is still the one wanted.
export async function getThumb(note, key) {
  if (!key) return undefined;
  try {
    const db = await open();
    if (!db) return undefined;
    const req = db.transaction(STORE).objectStore(STORE).get(note);
    const row = await new Promise((resolve) => { req.onsuccess = () => resolve(req.result); req.onerror = () => resolve(undefined); });
    return row?.key === key ? row.picture : undefined;
  } catch {
    return undefined;
  }
}

// putThumb keeps a note's picture in place of any older one, and drops the oldest past MAX.
export async function putThumb(note, key, picture) {
  if (!key) return;
  try {
    const db = await open();
    if (!db) return;
    const tx = db.transaction(STORE, "readwrite");
    const store = tx.objectStore(STORE);
    store.put({ note, key, picture, at: Date.now() });
    const count = store.count();
    count.onsuccess = () => {
      let extra = count.result - MAX;
      if (extra <= 0) return;
      store.index("at").openCursor().onsuccess = (e) => {
        const cur = e.target.result;
        if (!cur || extra-- <= 0) return;
        cur.delete();
        cur.continue();
      };
    };
    await done(tx);
  } catch {
    // only a picture: the next reload draws it again
  }
}

// clearThumbs removes every kept picture, for signing out.
export async function clearThumbs() {
  if (typeof indexedDB === "undefined") return;
  const db = await conn;
  db?.close();
  conn = null;
  await new Promise((resolve) => {
    const req = indexedDB.deleteDatabase(DB);
    req.onsuccess = req.onerror = req.onblocked = () => resolve();
  });
}
