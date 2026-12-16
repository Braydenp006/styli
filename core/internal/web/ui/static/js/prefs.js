// What the Tabularium remembers on this device only: pinned notes and folders,
// recently opened notes, the view options, and whether the offer to bring in
// notes from other apps was made. Nothing here is a note, and it is
// never sent anywhere. Storage may be blocked (a private window), so every read
// and write is guarded and the screen works without it.
const KEY = "styli.tabularium";
const RECENT_MAX = 12;

function read() {
  try {
    const v = JSON.parse(localStorage.getItem(KEY) || "{}");
    const list = (x) => (Array.isArray(x) ? x.filter((s) => typeof s === "string") : []);
    return {
      pinNotes: list(v.pinNotes), pinFolders: list(v.pinFolders), recent: list(v.recent),
      sort: v.sort === "name" ? "name" : "edited",
      pinnedOpen: v.pinnedOpen !== false, recentOpen: v.recentOpen !== false,
      titles: v.titles && typeof v.titles === "object" && !Array.isArray(v.titles) ? v.titles : {},
      tabs: list(v.tabs), treeOpen: list(v.treeOpen), treeHidden: v.treeHidden === true,
      colors: v.colors && typeof v.colors === "object" && !Array.isArray(v.colors) ? v.colors : {},
      nexusUsed: v.nexusUsed === true,
      importOffered: v.importOffered === true,
      daily: v.daily !== false,
    };
  } catch {
    return { pinNotes: [], pinFolders: [], recent: [], sort: "edited", pinnedOpen: true, recentOpen: true, titles: {}, tabs: [], treeOpen: [], treeHidden: false, colors: {}, nexusUsed: false, importOffered: false, daily: true };
  }
}

let state = read();

function write() {
  try { localStorage.setItem(KEY, JSON.stringify(state)); } catch { /* not remembered; nothing else to do */ }
}

export const prefs = {
  get: () => state,
  set(patch) { state = { ...state, ...patch }; write(); },
  togglePin(kind, key) { // kind: "notes" or "folders"
    const f = kind === "notes" ? "pinNotes" : "pinFolders";
    state = { ...state, [f]: state[f].includes(key) ? state[f].filter((k) => k !== key) : [...state[f], key] };
    write();
    return state[f].includes(key);
  },
  // Remember the titles of pinned, recent and open notes, so Pinned, Recent and
  // the tabs can name them without asking the atrium. Titles of other notes
  // listed are not kept: they would stay in the browser after sign-out.
  seen(notes) {
    const keep = new Set([...state.pinNotes, ...state.recent, ...state.tabs]);
    const titles = {};
    for (const [id, t] of Object.entries(state.titles)) if (keep.has(id)) titles[id] = t;
    let changed = Object.keys(titles).length !== Object.keys(state.titles).length;
    for (const n of notes) {
      if (!keep.has(n.id)) continue;
      const t = n.title || n.path.slice(n.path.lastIndexOf("/") + 1).replace(/\.[^.]+$/, "");
      if (titles[n.id] !== t) { titles[n.id] = t; changed = true; }
    }
    if (!changed) return;
    state = { ...state, titles };
    write();
  },
  // Forget everything that names a note or folder, on sign-out: only the view
  // options stay. The next person at this browser sees nothing of the vault.
  forget() {
    state = { ...read(), pinNotes: [], pinFolders: [], recent: [], titles: {}, tabs: [], treeOpen: [], colors: {} };
    write();
  },
  opened(id) {
    state = { ...state, recent: [id, ...state.recent.filter((x) => x !== id)].slice(0, RECENT_MAX) };
    write();
  },
};
