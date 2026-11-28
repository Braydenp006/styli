// The shared Markdown editor: CodeMirror 6 plus optional vim keys. The web UI,
// the Wails desktop app and the tablet's web view all load this one module.
import { EditorState, Compartment } from "@codemirror/state";
import { EditorView, keymap, lineNumbers, drawSelection, highlightActiveLine, placeholder } from "@codemirror/view";
import { defaultKeymap, history, historyKeymap, indentWithTab } from "@codemirror/commands";
import { markdown, markdownKeymap } from "@codemirror/lang-markdown";
import { searchKeymap, highlightSelectionMatches } from "@codemirror/search";
import { syntaxHighlighting, defaultHighlightStyle, indentUnit } from "@codemirror/language";
import { closeBrackets, closeBracketsKeymap } from "@codemirror/autocomplete";
import { vim, Vim } from "@replit/codemirror-vim";

export const DEFAULTS = {
  vim: false, wrap: true, lineNumbers: false, tabSize: 4, fontSize: 16, lineHeight: 1.6,
  font: "mono", readableWidth: true, spellcheck: true, autoPair: true, activeLine: false,
};

// wrapSelection toggles a Markdown mark (**, *, `) round each selection.
function wrapSelection(mark) {
  return (view) => {
    view.dispatch(view.state.changeByRange((r) => {
      const n = mark.length, before = view.state.sliceDoc(r.from - n, r.from), after = view.state.sliceDoc(r.to, r.to + n);
      if (before === mark && after === mark) { // already wrapped: take the marks off
        return { changes: [{ from: r.from - n, to: r.from }, { from: r.to, to: r.to + n }], range: r.extend ? r : { anchor: r.from - n, head: r.to - n } };
      }
      return { changes: [{ from: r.from, insert: mark }, { from: r.to, insert: mark }], range: { anchor: r.from + n, head: r.to + n } };
    }));
    return true;
  };
}

function makeLink(view) {
  view.dispatch(view.state.changeByRange((r) => {
    const text = view.state.sliceDoc(r.from, r.to);
    const ins = `[${text}]()`;
    return { changes: { from: r.from, to: r.to, insert: ins }, range: { anchor: r.from + ins.length - 1 } };
  }));
  return true;
}

const fonts = {
  mono: 'var(--font-mono, "JetBrains Mono"), ui-monospace, monospace',
  sans: 'var(--font-sans, "Inter"), system-ui, sans-serif',
};

function themeFor(s) {
  return EditorView.theme({
    "&": { fontSize: s.fontSize + "px", color: "var(--color-text, inherit)", backgroundColor: "transparent", height: "100%" },
    ".cm-scroller": { fontFamily: fonts[s.font] || fonts.mono, lineHeight: String(s.lineHeight), overflow: "auto" },
    ".cm-content": s.readableWidth ? { maxWidth: "46rem", margin: "0 auto", padding: "1rem 0" } : { padding: "1rem 0" },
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
    tab: new Compartment(), pair: new Compartment(), line: new Compartment(), attrs: new Compartment() };
  const parts = (st) => ({
    vim: st.vim ? vim() : [],
    wrap: st.wrap ? EditorView.lineWrapping : [],
    gutter: st.lineNumbers ? lineNumbers() : [],
    theme: themeFor(st),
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
        syntaxHighlighting(defaultHighlightStyle, { fallback: true }),
        markdown(),
        keymap.of([
          { key: "Mod-s", preventDefault: true, run: () => (opts.onSave && opts.onSave(), true) },
          { key: "Mod-b", run: wrapSelection("**") }, { key: "Mod-i", run: wrapSelection("*") },
          { key: "Mod-e", run: wrapSelection("`") }, { key: "Mod-k", run: makeLink },
          ...markdownKeymap, ...closeBracketsKeymap, ...searchKeymap, ...historyKeymap, indentWithTab, ...defaultKeymap,
        ]),
        c.wrap.of(p.wrap), c.gutter.of(p.gutter), c.theme.of(p.theme), c.tab.of(p.tab), c.pair.of(p.pair),
        c.line.of(p.line), c.attrs.of(p.attrs),
        placeholder(opts.placeholder || ""),
        EditorView.updateListener.of((u) => { if (u.docChanged && opts.onChange) opts.onChange(u.state.doc.toString()); }),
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
    destroy: () => view.destroy(),
  };
}
