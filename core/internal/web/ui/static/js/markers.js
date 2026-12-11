// Reads the conflict markers a sync merge writes into a note:
//   <<<<<<< this device / ======= / >>>>>>> atrium
// Returns [{ type: "same", lines } | { type: "clash", mine, theirs }].
// A marker without its other two halves is treated as plain text, so a note
// that only mentions "=======" is never mangled.
import { splitLines } from "./diff.js";

export function parseMarkers(text) {
  const lines = splitLines(text);
  // The next "=======" and ">>>>>>>" line at or after each line, worked out once,
  // so a note full of unmatched "<<<<<<<" lines is read in one pass.
  const nextMid = new Array(lines.length + 1).fill(-1);
  const nextEnd = new Array(lines.length + 1).fill(-1);
  for (let i = lines.length - 1; i >= 0; i--) {
    nextMid[i] = lines[i] === "=======" ? i : nextMid[i + 1];
    nextEnd[i] = lines[i].startsWith(">>>>>>>") ? i : nextEnd[i + 1];
  }
  const parts = [];
  let same = [];
  for (let i = 0; i < lines.length; i++) {
    const clash = lines[i].startsWith("<<<<<<<") ? readClash(lines, i, nextMid, nextEnd) : null;
    if (!clash) { same.push(lines[i]); continue; }
    if (same.length) parts.push({ type: "same", lines: same });
    same = [];
    parts.push({ type: "clash", mine: clash.mine, theirs: clash.theirs, raw: lines.slice(i, clash.end + 1) });
    i = clash.end;
  }
  if (same.length) parts.push({ type: "same", lines: same });
  return parts;
}

function readClash(lines, start, nextMid, nextEnd) {
  const mid = nextMid[start + 1];
  if (mid < 0) return null;
  const end = nextEnd[mid + 1];
  if (end < 0) return null;
  return { mine: lines.slice(start + 1, mid), theirs: lines.slice(mid + 1, end), end };
}

export const clashCount = (parts) => parts.filter((p) => p.type === "clash").length;

// resolveClash settles the clash at index (0 for the first) by keeping
// "device" (the side between <<<<<<< and =======), "atrium", or "both"
// (device's lines, then the atrium's). Everything else, other clashes
// included, stays exactly as it was. Returns null if there is no such clash.
export function resolveClash(text, index, choice) {
  const parts = parseMarkers(text);
  const clashes = parts.filter((p) => p.type === "clash");
  const target = clashes[index];
  if (!target || !["device", "atrium", "both"].includes(choice)) return null;
  const out = [];
  for (const p of parts) {
    if (p.type === "same") out.push(...p.lines);
    else if (p !== target) out.push(...p.raw);
    else if (choice === "device") out.push(...p.mine);
    else if (choice === "atrium") out.push(...p.theirs);
    else out.push(...p.mine, ...p.theirs);
  }
  const eol = text.includes("\r\n") ? "\r\n" : "\n";
  return out.join(eol) + (out.length && /\n$/.test(text) ? eol : "");
}
