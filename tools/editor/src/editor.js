// The shared Markdown editor: CodeMirror 6 plus optional vim keys. The web UI,
// the Wails desktop app and the tablet's web view all load this one module.
import { EditorState, Compartment } from "@codemirror/state";
import { EditorView, keymap, lineNumbers, drawSelection, highlightActiveLine, placeholder } from "@codemirror/view";
import { defaultKeymap, history, historyKeymap, indentWithTab, undo, redo } from "@codemirror/commands";
import { markdown, markdownKeymap, markdownLanguage } from "@codemirror/lang-markdown";
import { documentLook, documentClass } from "./doc.js";
import * as cmd from "./commands.js";
import { searchKeymap, highlightSelectionMatches } from "@codemirror/search";
import { syntaxHighlighting, defaultHighlightStyle, indentUnit } from "@codemirror/language";
import { closeBrackets, closeBracketsKeymap } from "@codemirror/autocomplete";
import { vim, Vim } from "@replit/codemirror-vim";

export const DEFAULTS = {
  vim: false, wrap: true, lineNumbers: false, tabSize: 4, fontSize: 16, lineHeight: 1.6,
  font: "mono", docMode: true, spellcheck: true, autoPair: true, activeLine: false,
};

const fonts = {
  mono: 'var(--font-mono, "JetBrains Mono"), ui-monospace, monospace',
  sans: 'var(--font-sans, "Inter"), system-ui, sans-serif',
};

function themeFor(s) {
  return EditorView.theme({
    "&": { fontSize: s.fontSize + "px", color: "var(--color-text, inherit)", backgroundColor: "transparent", height: "100%" },
    ".cm-scroller": { fontFamily: fonts[s.font] || fonts.mono, lineHeight: String(s.lineHeight), overflow: "auto" },
    ".cm-content": { padding: "0.5rem 0" },
    "&.cm-focused": { outline: "none" },
    ".cm-gutters": { backgroundColor: "transparent", border: "none", color: "var(--color-text-muted, #888)" },
    ".cm-activeLine": { backgroundColor: "color-mix(in srgb, currentColor 6%, transparent)" },
    ".cm-cursor": { borderLeftColor: "currentColor" },
    ".cm-fat-cursor": { background: "color-mix(in srgb, currentColor 55%, transparent) !important", color: "inherit !important" },
    ".cm-panels": { backgroundColor: "var(--color-surface, #fff)", color: "inherit" },
  });
}

// createEditor(parent, { doc, settings, onChange(text), onSave(), onQuit() }) -> handle
export function createEditor(parent, opts = {}) {
  let s = { ...DEFAULTS, ...(opts.settings || {}) };
  const c = { vim: new Compartment(), wrap: new Compartment(), gutter: new Compartment(), theme: new Compartment(),
    tab: new Compartment(), doc: new Compartment(), hl: new Compartment(), pair: new Compartment(), line: new Compartment(), attrs: new Compartment() };
  const parts = (st) => ({
    vim: st.vim ? vim() : [],
    wrap: st.wrap ? EditorView.lineWrapping : [],
    gutter: st.lineNumbers ? lineNumbers() : [],
    theme: themeFor(st),
    hl: st.docMode ? [] : syntaxHighlighting(defaultHighlightStyle, { fallback: true }), // Document mode draws its own formatting
    doc: st.docMode ? [documentLook, documentClass] : [],
    tab: [EditorState.tabSize.of(st.tabSize), indentUnit.of(" ".repeat(st.tabSize))],
    pair: st.autoPair ? closeBrackets() : [],
    line: st.activeLine ? highlightActiveLine() : [],
    attrs: EditorView.contentAttributes.of({ spellcheck: String(st.spellcheck), autocapitalize: "sentences", "aria-label": "Note text" }),
  });
  const p = parts(s);
  const view = new EditorView({
    parent,
    state: EditorState.create({
      doc: opts.doc || "",
      extensions: [
        c.vim.of(p.vim), // first, so vim sees keys before the other keymaps
        history(), drawSelection(), highlightSelectionMatches(),
        c.hl.of(p.hl),
        markdown({ base: markdownLanguage }),
        keymap.of([
          { key: "Mod-s", preventDefault: true, run: () => (opts.onSave && opts.onSave(), true) },
          { key: "Mod-b", run: (v) => cmd.wrap(v, "**") }, { key: "Mod-i", run: (v) => cmd.wrap(v, "*") },
          { key: "Mod-Shift-x", run: (v) => cmd.wrap(v, "~~") }, { key: "Mod-e", run: (v) => cmd.wrap(v, "`") }, { key: "Mod-k", run: cmd.link },
          { key: "Mod-Alt-0", run: (v) => cmd.heading(v, 0) }, { key: "Mod-Alt-1", run: (v) => cmd.heading(v, 1) },
          { key: "Mod-Alt-2", run: (v) => cmd.heading(v, 2) }, { key: "Mod-Alt-3", run: (v) => cmd.heading(v, 3) },
          { key: "Mod-Shift-7", run: (v) => cmd.list(v, "number") }, { key: "Mod-Shift-8", run: (v) => cmd.list(v, "bullet") },
          { key: "Mod-Shift-9", run: (v) => cmd.list(v, "task") }, { key: "Mod-Shift-.", run: (v) => cmd.list(v, "quote") },
          ...markdownKeymap, ...closeBracketsKeymap, ...searchKeymap, ...historyKeymap, indentWithTab, ...defaultKeymap,
        ]),
        c.wrap.of(p.wrap), c.gutter.of(p.gutter), c.doc.of(p.doc), c.theme.of(p.theme), c.tab.of(p.tab), c.pair.of(p.pair),
        c.line.of(p.line), c.attrs.of(p.attrs),
        placeholder(opts.placeholder || ""),
        EditorView.updateListener.of((u) => {
          if (u.docChanged && opts.onChange) opts.onChange(u.state.doc.toString());
          if ((u.docChanged || u.selectionSet) && opts.onState) opts.onState(cmd.stateAt(u.state));
        }),
      ],
    }),
  });
  // :w saves and :q / :wq ask the host to close; both are no-ops if the host gave no hook.
  Vim.defineEx("write", "w", () => opts.onSave && opts.onSave());
  Vim.defineEx("quit", "q", () => opts.onQuit && opts.onQuit());
  Vim.defineEx("wq", "wq", () => { opts.onSave && opts.onSave(); opts.onQuit && opts.onQuit(); });

  return {
    view,
    getText: () => view.state.doc.toString(),
    setText: (t) => view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: t } }),
    focus: () => view.focus(),
    setSettings(next) {
      s = { ...s, ...next };
      const q = parts(s);
      view.dispatch({ effects: Object.keys(c).map((k) => c[k].reconfigure(q[k])) });
    },
    // Toolbar commands: bold, italic, strike, code, link, heading (0 to 3), bullet, number, task, quote, rule, table, codeblock.
    exec(name, arg) {
      const run = {
        bold: (v) => cmd.wrap(v, "**"), italic: (v) => cmd.wrap(v, "*"), strike: (v) => cmd.wrap(v, "~~"), code: (v) => cmd.wrap(v, "`"),
        link: cmd.link, heading: (v) => cmd.heading(v, arg), bullet: (v) => cmd.list(v, "bullet"), number: (v) => cmd.list(v, "number"),
        task: (v) => cmd.list(v, "task"), quote: (v) => cmd.list(v, "quote"), rule: cmd.rule, table: cmd.table, codeblock: cmd.codeBlock,
      }[name];
      return run ? run(view) : false;
    },
    undo: () => undo(view), redo: () => redo(view),
    state: () => cmd.stateAt(view.state),
    destroy: () => view.destroy(),
  };
}
