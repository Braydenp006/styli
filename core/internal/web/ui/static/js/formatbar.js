// The formatting toolbar over the editor: undo, redo, paragraph style, bold and the rest. Shared by the web UI's note
// screen and the tablet's editor page. getEd() gives the editor (from editor.js createEditor) once it exists.
import { h } from "./dom.js";
import { icon } from "./icons.js";

export function createFormatBar(getEd) {
  const b = (name, label, content, arg) => h("button", { class: "fmt-btn", type: "button", "data-fmt": name + (arg ?? ""), title: label, "aria-label": label, "aria-pressed": "false",
    onmousedown: (e) => e.preventDefault(), // keep the cursor in the text
    onclick: () => getEd().exec(name, arg) }, content);
  const heading = h("select", { class: "fmt-select", "aria-label": "Paragraph style", title: "Paragraph style (Ctrl+Alt+1 to 3)",
    onchange: (e) => { getEd().exec("heading", Number(e.target.value)); getEd().focus(); } },
  ...[["0", "Paragraph"], ["1", "Heading 1"], ["2", "Heading 2"], ["3", "Heading 3"], ["4", "Heading 4"]].map(([v, l]) => h("option", { value: v }, l)));
  const sep = () => h("span", { class: "fmt-sep", role: "separator" });
  const element = h("div", { class: "fmt-bar", role: "toolbar", "aria-label": "Formatting" },
    b("undo", "Undo (Ctrl+Z)", icon("undo", 18)), b("redo", "Redo (Ctrl+Shift+Z)", icon("redo", 18)), sep(), heading, sep(),
    b("bold", "Bold (Ctrl+B)", h("strong", {}, "B")), b("italic", "Italic (Ctrl+I)", h("em", {}, "I")), b("strike", "Strikethrough (Ctrl+Shift+X)", h("s", {}, "S")),
    b("code", "Code (Ctrl+E)", "</>"), b("link", "Link (Ctrl+K)", icon("link", 18)), sep(),
    b("bullet", "Bulleted list (Ctrl+Shift+8)", icon("bullets", 18)), b("number", "Numbered list (Ctrl+Shift+7)", icon("numbers", 18)),
    b("task", "Checklist (Ctrl+Shift+9)", icon("tasks", 18)), b("quote", "Quote (Ctrl+Shift+.)", icon("quote", 18)), sep(),
    b("table", "Insert a table", icon("table", 18)), b("rule", "Insert a divider", icon("rule", 18)), b("codeblock", "Insert a code block", "{ }"));
  // Shows which formats are on at the cursor (st comes from the editor's onState).
  const update = (st) => {
    for (const btn of element.querySelectorAll("[data-fmt]")) {
      const key = btn.dataset.fmt;
      if (st[key] !== undefined) btn.setAttribute("aria-pressed", String(!!st[key]));
    }
    heading.value = String(Math.min(st.heading, 4));
  };
  return { element, update };
}
