// What the Devices card says at each step of pairing. Pure, so it is tested
// without a browser.

// "4 minutes", "1 minute", "less than a minute"
export function minutesLeft(expires, now = new Date()) {
  const ms = new Date(expires) - now;
  if (!(ms > 60000)) return "less than a minute";
  const n = Math.floor(ms / 60000);
  return `${n} minute${n === 1 ? "" : "s"}`;
}

// { headline, detail } for a pairing status from /api/pairing.
export function describePairing(st, now = new Date()) {
  const name = st.device_name ? `“${st.device_name}”` : "The device";
  switch (st.phase) {
    case "idle":
      return { headline: "", detail: "" };
    case "waiting":
      return { headline: "", detail: `The words work once, for the next ${minutesLeft(st.expires, now)}. If they are typed wrong, new words are needed.` };
    case "checking":
      return { headline: `${name} is trying the words…`, detail: "" };
    case "comparing":
      return {
        headline: `The words matched. ${name} wants to join.`,
        detail: st.atrium_approved
          ? "You confirmed here. Now confirm on the device."
          : st.device_approved
            ? "The device has confirmed. If the symbols match, confirm here too."
            : "Confirm on both devices. If the symbols differ, someone may be trying to get in: choose “They don't match”.",
      };
    case "paired":
      return { headline: `${name} is paired and can sync now.`, detail: "" };
    default: // failed, cancelled, expired
      return { headline: st.reason || "The pairing ended.", detail: "Nothing was saved." };
  }
}

// Who has reached this pairing, for the line under the words: the address it
// is kept to, and any other addresses that tried and were turned away. "" when
// nothing has reached it yet.
export function describeAddresses(st) {
  const parts = [];
  if (st.addr) parts.push(`Kept to the device at ${st.addr}.`);
  const away = st.turned_away || [];
  if (away.length === 1) parts.push(`A device at ${away[0]} also tried and was turned away. If that wasn't yours, restart for new words.`);
  else if (away.length > 1) parts.push(`Devices at ${away.join(", ")} also tried and were turned away. If those weren't yours, restart for new words.`);
  return parts.join(" ");
}

// What typing a suggested word does to the magic words field: the word being
// typed (the last one) becomes the whole word, followed by a space for the
// next. The words before it stay as they were typed.
export function completeLast(typed, word) {
  const m = /^(.*?)([^\s,.\-]*)$/s.exec(typed);
  return `${m[1]}${word} `;
}

// The line under the magic words field, from POST /api/setup/words:
// { kind: "problem" | "reads" | "", text }. "reads" shows only when what was
// typed is not already the four whole words, so beginnings are spelled out.
export function wordsLine(reading, typed) {
  if (!reading) return { kind: "", text: "" };
  if (reading.problem) return { kind: "problem", text: reading.problem };
  if (!reading.ready) return { kind: "", text: "" };
  const whole = reading.words.join(" ");
  const asTyped = typed.toLowerCase().split(/[\s,.\-]+/).filter(Boolean).join(" ");
  return whole === asTyped ? { kind: "", text: "" } : { kind: "reads", text: `Reads as: ${whole}` };
}

// Devices the notes folder brought that this atrium doesn't know: a folder from someone else, or an old copy of this one.
// where is how to get to them from here.
export const folderDevices = (n, where = " in Settings, Devices") => n === 1
  ? `This folder brought a paired device this atrium doesn't know. It can't sync until you trust it${where}.`
  : `This folder brought ${n} paired devices this atrium doesn't know. They can't sync until you trust them${where}.`;
