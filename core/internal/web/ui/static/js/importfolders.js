// Bringing in a whole folder of notes from another app. Everything here is
// plain text: the folder list says what was found and the summary says what
// came in.

export const APP_LABELS = {
  obsidian: "Obsidian vault",
  logseq: "Logseq graph",
  joplin: "Joplin export",
  markdown: "Markdown folder",
  notability: "Notability notes",
  samsung: "Samsung Notes",
  goodnotes: "GoodNotes notebooks",
  collanote: "CollaNote notes",
  evernote: "Evernote exports",
  notion: "Notion export",
};

// plural says a count with its noun: "1 note", "2 notes".
export function plural(n, one) {
  return `${n} ${n === 1 ? one : `${one}s`}`;
}

// sizeText is a folder's size in the roundest figure that still helps.
export function sizeText(bytes) {
  if (bytes < 1e6) return "under 1 MB";
  if (bytes < 1e9) return `${Math.round(bytes / 1e6)} MB`;
  return `${(bytes / 1e9).toFixed(1)} GB`;
}

// foundLine is one folder found on this computer: {path,name,app,notes,bytes,can_import,why}.
export function foundLine(f) {
  return `${f.name}: ${APP_LABELS[f.app] ?? f.app}, ${plural(f.notes, "note")}, ${sizeText(f.bytes)}`;
}

// folderSummary is what bringing a folder in came to, in a sentence.
export function folderSummary(r) {
  const parts = [];
  if (r.md_notes > 0) parts.push(plural(r.md_notes, "note"));
  if (r.notebooks > 0) parts.push(plural(r.notebooks, "notebook"));
  if (r.files > 0) parts.push(plural(r.files, "other file"));
  let out = `Brought in ${r.folder}: ${parts.length ? parts.join(", ") : "nothing"}.`;
  if (r.links_kept > 0) out += ` ${plural(r.links_kept, "link")} named notes that weren't in the folder, so they stay as written.`;
  if (r.renamed > 0) out += ` ${plural(r.renamed, "name")} changed so every device can hold them.`;
  if (r.skipped?.length) out += ` Left out: ${r.skipped.join(", ")}.`;
  return out;
}
