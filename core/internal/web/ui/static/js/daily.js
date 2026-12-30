// Today's note: one note a day in the Daily folder, made from Templates/Daily.md
// when there is one, or with just a title line when there is not.
import { api, ApiError } from "./api.js";
import { href } from "./router.js";
import { startDone } from "./startcard.js";
import { showToast } from "./toast.js";
import { isoDate, hourMinute, fillTemplate } from "./templates.js";

export const DAILY_FOLDER = "Daily";

// The note for d: Daily/YYYY-MM-DD.md.
export const dailyPath = (d) => DAILY_FOLDER + "/" + isoDate(d) + ".md";

// Fills the template in for d; without one, the note is its title line and a blank line.
export function dailyText(template, d) {
  if (typeof template === "string" && template) {
    return fillTemplate(template, { title: isoDate(d), date: isoDate(d), time: hourMinute(d) });
  }
  return "# " + isoDate(d) + "\n\n";
}

// Opens today's note, making it first if it is not there yet.
export async function openToday() {
  try {
    const now = new Date();
    const path = dailyPath(now);
    const { notes } = await api.get("/api/notes?folder=Daily&limit=500");
    const there = (notes || []).find((n) => n.path === path);
    if (there) {
      location.hash = href.note(there.id);
      startDone("daily");
      return;
    }
    const t = (await api.get("/api/notes?folder=Templates&limit=200")).notes.find((n) => n.path === "Templates/Daily.md");
    const text = t ? (await api.get("/api/notes/" + encodeURIComponent(t.id))).text : "";
    const made = await api.post("/api/notes", { path, text: dailyText(text, now) });
    location.hash = href.note(made.id);
    startDone("daily");
  } catch (err) {
    showToast(err instanceof ApiError ? err.message : "Something went wrong.");
  }
}
