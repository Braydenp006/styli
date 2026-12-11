// Small pure helpers for the Tabularium: which folders are directly inside
// another, a colour for a folder, and the parts of a path. Tested without a browser.

// The folders directly inside `folder` ("" is the top), from the server's flat list.
export function childFolders(all, folder) {
  const prefix = folder ? folder + "/" : "";
  return all.filter((p) => p.startsWith(prefix) && !p.slice(prefix.length).includes("/") && p.length > prefix.length).sort(byName);
}

export const byName = (a, b) => a.localeCompare(b, undefined, { sensitivity: "base", numeric: true });

// A handwritten notebook is the folder Name.ink/ (its path is a file inside it), so it counts as one item, not a folder.
const asItem = (p) => p.replace(/(\.ink)\/[^/]*$/, "$1");
export const dirname = (p) => { p = asItem(p); return p.includes("/") ? p.slice(0, p.lastIndexOf("/")) : ""; };
export const basename = (p) => { p = asItem(p); return p.slice(p.lastIndexOf("/") + 1); };

// Folder colours come from a small palette, picked by the folder's name so a
// folder keeps its colour (the tablet lets you choose; the web UI does not yet).
const PALETTE = ["var(--honey)", "#8B6BBF", "#D9782B", "#5E9E73", "#4F7FC4", "#8A8478"];
export function folderColor(path) {
  let n = 0;
  for (const ch of path) n = (n * 31 + ch.codePointAt(0)) >>> 0;
  return PALETTE[n % PALETTE.length];
}

// "Docs/Week 1" -> [{ name: "Tabularium", path: "" }, { name: "Docs", path: "Docs" }, { name: "Week 1", path: "Docs/Week 1" }]
export function crumbs(folder) {
  const out = [{ name: "Tabularium", path: "" }];
  let acc = "";
  for (const part of folder.split("/").filter(Boolean)) {
    acc = acc ? acc + "/" + part : part;
    out.push({ name: part, path: acc });
  }
  return out;
}

// Where a new note goes from the New note dialog: a typed folder wins;
// otherwise the Inbox when the AI filer is on, else the top level.
export function newNoteFolder(folder, filerOn) {
  if (folder) return folder;
  return filerOn === true ? "Inbox" : "";
}

// The first lines of a note for its cover: hidden comments are dropped, and
// blank lines never come first or twice in a row.
export function coverText(text, lines = 14) {
  const out = [];
  for (const l of dropComments(text).split("\n")) {
    const t = l.trimEnd();
    if (!t && (!out.length || !out[out.length - 1])) continue;
    out.push(t);
    if (out.length >= lines) break;
  }
  return out.join("\n");
}

// dropComments removes <!-- ... --> comments in one pass. A regular expression
// does the same, but slows to a crawl on text with many "<!--" and no "-->".
function dropComments(text) {
  let out = "";
  let i = 0;
  for (;;) {
    const start = text.indexOf("<!--", i);
    if (start < 0) break;
    const end = text.indexOf("-->", start + 4);
    if (end < 0) break; // an unclosed comment is kept as text, as the expression kept it
    out += text.slice(i, start);
    i = end + 3;
  }
  return out + text.slice(i);
}
