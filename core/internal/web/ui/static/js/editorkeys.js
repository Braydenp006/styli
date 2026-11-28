// The editor's shortcuts as commands, so they appear in Settings and the
// Edit menu and can be given other keys. The editor itself does the work (it
// listens for its own keys); these entries say what they are called, what they
// start as, and how to read the person's choices back in its spelling.
import { defineCommand, bindingOf, toCodeMirror } from "./keys.js";

// [name, label, default combo, argument]
const EDITOR = [
  ["bold", "Bold", "Mod+b"], ["italic", "Italic", "Mod+i"], ["strike", "Strikethrough", "Mod+Shift+x"], ["code", "Code", "Mod+e"], ["link", "Link", "Mod+k"],
  ["h0", "Paragraph", "Mod+Alt+0", 0], ["h1", "Heading 1", "Mod+Alt+1", 1], ["h2", "Heading 2", "Mod+Alt+2", 2], ["h3", "Heading 3", "Mod+Alt+3", 3],
  ["number", "Numbered list", "Mod+Shift+7"], ["bullet", "Bulleted list", "Mod+Shift+8"], ["task", "Checklist", "Mod+Shift+9"], ["quote", "Quote", "Mod+Shift+."],
  ["save", "Save", "Mod+s"],
];

// run(name, arg) does an editor action on the note in front (the workspace gives it).
export function defineEditorCommands(run, hasNote) {
  for (const [name, label, keys, arg] of EDITOR) {
    const exec = name.startsWith("h") && name.length === 2 ? ["heading", arg] : [name];
    defineCommand({ id: "editor." + name, label, group: "Writing", keys, scope: "editor", when: hasNote, run: name === "save" ? () => run("save") : () => run(exec[0], exec[1]) });
  }
  defineCommand({ id: "editor.undo", label: "Undo", group: "Writing", keys: "Mod+z", scope: "editor", fixed: true, when: hasNote, run: () => run("undo") });
  defineCommand({ id: "editor.redo", label: "Redo", group: "Writing", keys: "Mod+Shift+z", scope: "editor", fixed: true, when: hasNote, run: () => run("redo") });
}

// The person's choices as the editor wants them: { bold: "Mod-b", ... } ("" for no key).
export function editorKeyMap() {
  const out = {};
  for (const [name] of EDITOR) {
    const b = bindingOf("editor." + name);
    out[name] = b ? toCodeMirror(b) : "";
  }
  return out;
}
