// Summing up a list of notes: the reader writes the sentences, and they are
// saved as a new Markdown note beside what was summed up.
import { api, ApiError } from "./api.js";

const MAX_NOTES = 60;

export function summaryName(name) {
  return "Summary of " + name;
}

// The summary note: a heading, one paragraph per sentence, and a line saying where it came from.
export function summaryMarkdown(name, sourceLine, text) {
  const paragraphs = text.split("\n").map((line) => line.trim()).filter((line) => line).join("\n\n");
  return "# Summary of " + name + "\n\n" + paragraphs + "\n\n" + sourceLine + "\n";
}

// fileName makes a title safe as a file name on every system: the characters
// Windows refuses become "-", and a trailing dot or space goes.
export function fileName(name) {
  return name.replace(/[<>:"/\\|?*\u0000-\u001f]/g, "-").replace(/[. ]+$/, "") || "Untitled";
}

// The link target of a note: its file name, with the spaces escaped.
export function noteLink(path) {
  return path.slice(path.lastIndexOf("/") + 1).replace(/ /g, "%20");
}

// Asks for a summing up of ids and saves it in folder ("" is the top level).
// A name already taken gets a number, so nothing is overwritten.
export async function sumUp(ids, folder, name, sourceLine) {
  const { text } = await api.post("/api/paths/overview", { notes: ids.slice(0, MAX_NOTES) });
  const body = summaryMarkdown(name, sourceLine, text || "");
  const base = summaryName(fileName(name));
  const dir = folder ? folder + "/" : "";
  for (let n = 1; n <= 9; n++) {
    const path = dir + base + (n === 1 ? "" : " " + n) + ".md";
    try {
      const note = await api.post("/api/notes", { path, text: body });
      return note.id;
    } catch (err) {
      if (!(err instanceof ApiError) || err.status !== 409) throw err;
    }
  }
  throw new ApiError(409, "name_taken", "There are already too many summaries of " + name + " here.");
}
