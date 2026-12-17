// The shared Markdown editor: CodeMirror 6 plus optional vim keys. The web UI,
// the Wails desktop app and the tablet's web view all load this one module.
import { EditorState, Compartment } from "@codemirror/state";
import { EditorView, keymap, lineNumbers, drawSelection, highlightActiveLine, placeholder } from "@codemirror/view";
import { defaultKeymap, history, historyKeymap, indentWithTab, undo, redo } from "@codemirror/commands";
import { markdown, markdownKeymap, markdownLanguage } from "@codemirror/lang-markdown";
import { documentLook, documentClass } from "./doc.js";
import * as cmd from "./commands.js";
import { searchKeymap, highlightSelectionMatches } from "@codemirror/search";
import { syntaxHighlighting, HighlightStyle, indentUnit } from "@codemirror/language";
import { tags as t } from "@lezer/highlight";
import { closeBrackets, closeBracketsKeymap } from "@codemirror/autocomplete";
import { vim, Vim } from "@replit/codemirror-vim";

// Colours come from the page's tokens, so they follow light and dark (the stock
// highlight style is fixed light-mode colours and is hard to read on dark).
const highlight = HighlightStyle.define([
  { tag: [t.heading, t.strong], color: "var(--honey-text)", fontWeight: "700" },
  { tag: t.emphasis, fontStyle: "italic" },
  { tag: t.strikethrough, textDecoration: "line-through" },
  { tag: [t.link, t.url], color: "var(--honey-text)" },
  { tag: [t.monospace, t.keyword, t.string], color: "var(--ink)" },
  { tag: [t.processingInstruction, t.meta, t.contentSeparator, t.punctuation, t.comment], color: "var(--ink-muted)" },
  { tag: t.quote, color: "var(--ink-muted)", fontStyle: "italic" },
]);

// The editor's own shortcuts, in CodeMirror's spelling. The host passes the
// person's choices in settings.keys (same names); a name missing there keeps its default.
export const DEFAULT_KEYS = {
  save: "Mod-s", bold: "Mod-b", italic: "Mod-i", strike: "Mod-Shift-x", code: "Mod-e", link: "Mod-k",
  h0: "Mod-Alt-0", h1: "Mod-Alt-1", h2: "Mod-Alt-2", h3: "Mod-Alt-3",
  number: "Mod-Shift-7", bullet: "Mod-Shift-8", task: "Mod-Shift-9", quote: "Mod-Shift-.",
};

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

function keyExt(keys, opts) {
  const k = { ...DEFAULT_KEYS, ...(keys || {}) };
  const runs = {
    save: () => (opts.onSave && opts.onSave(), true),
    bold: (v) => cmd.wrap(v, "**"), italic: (v) => cmd.wrap(v, "*"), strike: (v) => cmd.wrap(v, "~~"), code: (v) => cmd.wrap(v, "`"), link: cmd.link,
    h0: (v) => cmd.heading(v, 0), h1: (v) => cmd.heading(v, 1), h2: (v) => cmd.heading(v, 2), h3: (v) => cmd.heading(v, 3),
    number: (v) => cmd.list(v, "number"), bullet: (v) => cmd.list(v, "bullet"), task: (v) => cmd.list(v, "task"), quote: (v) => cmd.list(v, "quote"),
  };
  return keymap.of(Object.entries(runs).filter(([name]) => k[name]).map(([name, run]) => ({ key: k[name], preventDefault: true, run })));
}

// Scrolls the closest scrollable ancestor of the editor so the caret is on screen (see the listener in createEditor).
// CodeMirror scrolls only its own scroller; where the page around the editor is what scrolls (the editor page's
// #scroll, the web UI's note view), it is the one that has to move.
function followCaret(u) {
  if (!(u.docChanged || u.selectionSet) || !u.view.hasFocus) return;
  const at = u.view.coordsAtPos(u.state.selection.main.head);
  if (!at) return;
  let el = u.view.contentDOM.parentElement;
  while (el && el !== document.body) {
    if (/(auto|scroll)/.test(getComputedStyle(el).overflowY) && el.scrollHeight > el.clientHeight + 1) break;
    el = el.parentElement;
  }
  if (!el || el === document.body) return;
  const r = el.getBoundingClientRect();
  const vv = window.visualViewport;
  const bottom = Math.min(r.bottom, vv ? vv.height + vv.offsetTop : window.innerHeight);
  const pad = 24;
  if (at.bottom > bottom - pad) el.scrollTop += at.bottom - (bottom - pad);
  else if (at.top < r.top + pad) el.scrollTop -= r.top + pad - at.top;
}

// createEditor(parent, { doc, settings, onChange(text), onSave(), onQuit() }) -> handle
export function createEditor(parent, opts = {}) {
  let s = { ...DEFAULTS, ...(opts.settings || {}) };
  const c = { vim: new Compartment(), wrap: new Compartment(), gutter: new Compartment(), theme: new Compartment(),
    tab: new Compartment(), doc: new Compartment(), hl: new Compartment(), keys: new Compartment(), pair: new Compartment(), line: new Compartment(), attrs: new Compartment() };
  const parts = (st) => ({
    vim: st.vim ? vim() : [],
    wrap: st.wrap ? EditorView.lineWrapping : [],
    gutter: st.lineNumbers ? lineNumbers() : [],
    theme: themeFor(st),
    hl: st.docMode ? [] : syntaxHighlighting(highlight), // Document mode draws its own formatting
    doc: st.docMode ? [documentLook, documentClass] : [],
    tab: [EditorState.tabSize.of(st.tabSize), indentUnit.of(" ".repeat(st.tabSize))],
    keys: keyExt(st.keys, opts),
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
        c.keys.of(p.keys), // the person's shortcuts come first
        keymap.of([
          ...markdownKeymap, ...closeBracketsKeymap, ...searchKeymap, ...historyKeymap, indentWithTab, ...defaultKeymap,
        ]),
        c.wrap.of(p.wrap), c.gutter.of(p.gutter), c.doc.of(p.doc), c.theme.of(p.theme), c.tab.of(p.tab), c.pair.of(p.pair),
        c.line.of(p.line), c.attrs.of(p.attrs),
        placeholder(opts.placeholder || ""),
        EditorView.updateListener.of((u) => {
          if (u.docChanged && opts.onChange) opts.onChange(u.state.doc.toString());
          if ((u.docChanged || u.selectionSet) && opts.onState) opts.onState(cmd.stateAt(u.state));
        }),
        // The page scrolls, not CodeMirror's own scroller (the editor grows to its content): left alone, Enter at
        // the bottom of the screen moves the caret out of sight and nothing follows it. The nearest ancestor that
        // really scrolls is scrolled so the caret line stays on screen — above the on-screen keyboard too, whose
        // height the visual viewport reports (WebKit pans the page for a moment, but never scrolls our container).
        EditorView.updateListener.of(followCaret),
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
