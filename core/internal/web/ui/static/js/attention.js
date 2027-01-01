// What needs the person's attention on the atrium, and how to say it. Pure
// functions, so they are tested without a browser.

// Turn the maid's last run, the list of missing notes, the device changes
// that could not be finished and the recovery candidates into the things to
// show: { kind, ... } where kind is "missing", "failed", "recovery", "clock",
// "held" or "error".
// A held-back cleanup is one item however many jobs were held, because one
// approval covers them all.
export function attentionItems({ run, missing = [], failed = [], recovery = [], rollback = [], devices = [] }) {
  const items = missing.map((m) => ({ kind: "missing", id: m.id, paths: m.paths }));
  for (const f of failed) items.push({ kind: "failed", name: f.name, notePath: f.note_path || "", at: f.at, reason: f.reason });
  for (const c of recovery) items.push({ kind: "recovery", key: c.key, notePath: c.note_path || c.files[0] || "", why: c.why, from: c.from });
  const waiting = devices.filter((d) => d.pending);
  if (waiting.length) items.unshift({ kind: "devices", names: waiting.map((d) => d.name || "Unnamed device") });
  const asking = rollback.filter((r) => !r.chosen);
  const following = rollback.filter((r) => r.chosen).map((r) => r.device);
  if (asking.length) items.unshift({ kind: "rollback", lines: asking.map(rollbackLine), following });
  else if (following.length) items.unshift({ kind: "rollback", lines: [], following });
  if (!run) return items;
  if (run.time_check === "wrong") items.push({ kind: "clock", offsetSeconds: run.clock_offset_seconds });
  const held = [];
  for (const [job, label] of [["history", "old versions"], ["trash", "items in the trash"]]) {
    const r = run[job];
    if (r.held_back) held.push({ job, label, wouldDelete: r.would_delete, total: r.total });
    if (r.error) items.push({ kind: "error", job, message: r.error });
  }
  if (held.length) items.push({ kind: "held", jobs: held });
  return items;
}

// What one device found to differ since the atrium was rolled back.
export function rollbackLine({ device, newer, only, back }) {
  const notes = (n) => `${n} ${n === 1 ? "note" : "notes"}`;
  const parts = [];
  if (newer) parts.push(`has another version of ${notes(newer)}`);
  if (only) parts.push(`has ${notes(only)} that ${only === 1 ? "is" : "are"} not here`);
  if (back) parts.push(`had deleted ${notes(back)} that ${back === 1 ? "is" : "are"} back here`);
  return `${device} ${parts.length > 1 ? parts.slice(0, -1).join(", ") + " and " + parts.at(-1) : parts[0]}.`;
}

// Why a recovery candidate exists, in one sentence.
export function recoveryWhy({ why, from }) {
  if (why === "replaced") return "Another version was chosen after a rollback. This one is kept.";
  if (why === "attachment_replaced") return "A PDF or picture in this note was replaced. This is how the note was before.";
  return why === "deleted_while_changed"
    ? `Deleted everywhere from ${from}, which hadn't seen this newer version.`
    : `Changed on ${from} after it was deleted everywhere.`;
}

// "about 3 hours behind": how far this computer's clock is from the time
// server's. The server reports the time server's clock minus ours.
export function describeOffset(seconds) {
  const abs = Math.abs(seconds);
  const [n, unit] = abs < 3600 ? [Math.max(1, Math.round(abs / 60)), "minute"] : abs < 48 * 3600 ? [Math.round(abs / 3600), "hour"] : [Math.round(abs / 86400), "day"];
  return `about ${n} ${unit}${n === 1 ? "" : "s"} ${seconds > 0 ? "behind" : "ahead of"}`;
}

const NOUN = { history: ["old version", "old versions"], trash: ["item", "items"] };

// One line about what a cleanup job did on the last run.
export function describeJob(job, r) {
  const [one, many] = NOUN[job];
  const where = job === "history" ? "" : " from the trash";
  if (r.error) return `Failed: ${r.error}`;
  if (r.held_back) return `Held back: it would delete ${r.would_delete} of ${r.total}.`;
  if (r.skipped) return `Skipped: ${r.skipped.replace(/^./, (c) => c.toLowerCase())}.`;
  if (r.deleted) return `Deleted ${r.deleted} ${r.deleted === 1 ? one : many}${where}.`;
  return "Nothing to delete.";
}

// The line about the clock check.
export function describeTimeCheck(run) {
  switch (run?.time_check) {
    case "ok":
      return "This computer's clock was checked against the time server and matches.";
    case "wrong":
      return `This computer's clock is ${describeOffset(run.clock_offset_seconds)} the time server.`;
    case "unreachable":
      return "The time server could not be reached, so the maid relied on its other safety checks.";
    case "off":
      return "The time check is off. Turn it on in Settings to compare this computer's clock with a time server before anything is deleted.";
    default:
      return "";
  }
}

export const baseName = (path) => path.slice(path.lastIndexOf("/") + 1);
