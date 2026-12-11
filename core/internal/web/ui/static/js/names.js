// Turn what someone typed into a safe file name (without the .md). The server
// checks again; this just avoids sending names it would refuse.
export function noteFileName(typed) {
  let name = typed
    .replace(/[\u0000-\u001f\u007f\\/:<>"|?*]+/g, " ") // control characters and the characters a path can't hold on some system
    .replace(/\s+/g, " ")
    .replace(/^[.\s]+/, "") // a leading dot would make the file hidden, and hidden files are ignored
    .slice(0, 120)
    .trim()
    .replace(/[.\s]+$/, ""); // Windows drops a trailing dot or space
  if (!name) return "Untitled";
  const stem = name.split(".")[0]; // Windows keeps CON, NUL, COM1 and the like for devices, with any extension
  if (/^(con|prn|aux|nul|com[0-9¹²³]|lpt[0-9¹²³])$/i.test(stem.trim())) name = stem.trim() + "-1" + name.slice(stem.length);
  return name;
}

// Normalise a typed folder: "a\b//c/" becomes "a/b/c". Returns null for
// anything that can't be a folder name here (a part that starts with a dot).
export function folderPath(typed) {
  const parts = typed.trim().replace(/\\/g, "/").split("/").map((s) => s.trim()).filter(Boolean);
  if (parts.some((p) => p.startsWith(".") || /[\u0000-\u001f\u007f:]/.test(p))) return null;
  return parts.join("/");
}

// The first "# Heading" line of a note, if it has one.
export function titleOf(text) {
  for (const line of text.split("\n", 200)) {
    if (line.startsWith("# ") && line.slice(2).trim()) return line.slice(2).trim();
  }
  return null;
}
