// Templates: a note in the top-level Templates folder is copied into the open
// folder under a new name, with the title, date and time filled in.
import { api, ApiError } from "./api.js";
import { h } from "./dom.js";
import { href } from "./router.js";
import { showToast } from "./toast.js";
import { openDialog, textField, UserError } from "./dialogs.js";
import { fileName } from "./sumup.js";

export const TEMPLATES_FOLDER = "Templates";

const pad = (n) => String(n).padStart(2, "0");

// The local date of d as YYYY-MM-DD.
export function isoDate(d) {
  return d.getFullYear() + "-" + pad(d.getMonth() + 1) + "-" + pad(d.getDate());
}

// The local time of d as HH:MM, 24-hour.
export function hourMinute(d) {
  return pad(d.getHours()) + ":" + pad(d.getMinutes());
}

// Fills in {{title}}, {{date}} and {{time}}; every other part of the text is left alone.
export function fillTemplate(text, { title, date, time }) {
  return text.split("{{title}}").join(title).split("{{date}}").join(date).split("{{time}}").join(time);
}

// Makes a note in folder ("" is the top level) from a note in Templates.
export async function newFromTemplate(folder) {
  const { notes } = await api.get("/api/notes?folder=Templates&limit=200");
  const templates = (notes || []).filter((n) => !n.notebook && n.path.endsWith(".md"));
  if (!templates.length) {
    showToast("Make a folder called Templates and put notes in it to use them as templates.");
    return;
  }
  const select = h("label", { class: "sty-field" },
    "Template",
    h("select", { class: "sty-input", name: "template" },
      templates.map((n) => h("option", { value: n.id }, n.title || n.path.slice(n.path.lastIndexOf("/") + 1, -3)))));
  const nameField = textField({ label: "Name", name: "name", required: true });
  await openDialog({
    title: "New from template",
    submitLabel: "Create",
    fields: [select, nameField],
    onSubmit: async (formData) => {
      const name = String(formData.get("name") || "").trim();
      if (!name) throw new UserError("Give the new note a name.");
      const t = await api.get("/api/notes/" + encodeURIComponent(String(formData.get("template"))));
      const now = new Date();
      const text = fillTemplate(t.text || "", { title: name, date: isoDate(now), time: hourMinute(now) });
      const path = (folder ? folder + "/" : "") + fileName(name) + ".md";
      let made;
      try {
        made = await api.post("/api/notes", { path, text });
      } catch (err) {
        if (err instanceof ApiError && err.status === 409) throw new UserError("Something with that name is already there.");
        throw err;
      }
      location.hash = href.note(made.id);
    },
  });
}
