// "Document" mode: the same Markdown text, shown formatted as you type. The
// symbols (#, **, [](), -) hide until the cursor is on them. The text itself
// is never changed by this layer, so nothing in a note can be lost by it.
import { syntaxTree } from "@codemirror/language";
import { Decoration, ViewPlugin, WidgetType, EditorView } from "@codemirror/view";
import { blocks, inlineMathIn, imageParts, MathWidget, ImageWidget } from "./extras.js";

class Bullet extends WidgetType {
  eq(o) { return o instanceof Bullet; }
  toDOM() { const s = document.createElement("span"); s.className = "cm-bullet"; s.textContent = "•"; return s; }
}
class Rule extends WidgetType {
  eq(o) { return o instanceof Rule; }
  toDOM() { const s = document.createElement("span"); s.className = "cm-hr"; return s; }
}
class Check extends WidgetType {
  constructor(done, from) { super(); this.done = done; this.from = from; }
  eq(o) { return o instanceof Check && o.done === this.done && o.from === this.from; }
  toDOM(view) {
    const i = document.createElement("input");
    i.type = "checkbox";
    i.className = "cm-task";
    i.checked = this.done;
    i.addEventListener("mousedown", (e) => {
      e.preventDefault();
      view.dispatch({ changes: { from: this.from + 1, to: this.from + 2, insert: this.done ? " " : "x" } });
    });
    return i;
  }
  ignoreEvent() { return false; }
}

// Nodes that can hold a table or a maths block, so they are walked into rather than skipped.
const OUTER = new Set(["Document", "Blockquote", "BulletList", "OrderedList", "ListItem"]);

const hide = Decoration.replace({});
const mk = (cls, attrs) => Decoration.mark({ class: cls, attributes: attrs });
const line = (cls) => Decoration.line({ class: cls });

function build(view) {
  const out = [];
  const { state } = view;
  const sel = state.selection.ranges;
  const touches = (from, to) => sel.some((r) => r.from <= to && r.to >= from);
  const lineTouches = (pos) => { const l = state.doc.lineAt(pos); return touches(l.from, l.to); };
  const add = (from, to, d) => { if (to >= from) out.push(d.range(from, to)); };
  // Tables and display maths are drawn by the blocks field (extras.js); their lines are left alone
  // here, since a maths block's lines are TeX, where * and _ are not Markdown.
  const items = state.field(blocks, false)?.items || [];
  const inItem = (pos) => items.some((b) => b.from <= pos && b.to >= pos);
  for (const { from, to } of view.visibleRanges) {
    // Inline maths: drawn unless the cursor is on it. Markdown marks inside it are TeX, not formatting.
    const maths = inlineMathIn(state, from, to);
    // A node inside a formula, or across its edge (a * in "$a*b$ and *c*"), is TeX; one holding a whole formula is fine.
    const inMath = (a, b) => maths.some((x) => x.from < b && x.to > a && !(a <= x.from && b >= x.to));
    for (const x of maths) if (!touches(x.from, x.to)) add(x.from, x.to, Decoration.replace({ widget: new MathWidget(x.tex, x.display) }));
    syntaxTree(state).iterate({
      from, to,
      enter(n) {
        const name = n.name;
        if ((inItem(n.from) && !OUTER.has(name)) || inMath(n.from, n.to)) return false;
        let m;
        if (name === "Image") {
          const p = imageParts(state, n.node);
          if (p && !touches(n.from, n.to)) add(n.from, n.to, Decoration.replace({ widget: new ImageWidget(p.src, p.alt) }));
          return false;
        }
        if ((m = /^ATXHeading([1-6])$/.exec(name))) {
          add(state.doc.lineAt(n.from).from, state.doc.lineAt(n.from).from, line("cm-h" + m[1]));
        } else if (name === "HeaderMark" && n.node.parent?.name.startsWith("ATXHeading")) {
          if (!lineTouches(n.from)) add(n.from, Math.min(n.to + 1, state.doc.lineAt(n.from).to), hide); // the # and its space
        } else if (name === "StrongEmphasis") add(n.from, n.to, mk("cm-strong"));
        else if (name === "Emphasis") add(n.from, n.to, mk("cm-em"));
        else if (name === "Strikethrough") add(n.from, n.to, mk("cm-strike"));
        else if (name === "InlineCode") add(n.from, n.to, mk("cm-icode"));
        else if (name === "EmphasisMark" || name === "StrikethroughMark" || name === "CodeMark") {
          const p = n.node.parent;
          if (p && !touches(p.from, p.to) && p.name !== "FencedCode") add(n.from, n.to, hide);
        } else if (name === "Link") {
          const url = n.node.getChild("URL");
          const href = url ? state.sliceDoc(url.from, url.to) : "";
          add(n.from, n.to, mk("cm-link", { "data-url": href }));
          if (!touches(n.from, n.to)) {
            for (let c = n.node.firstChild; c; c = c.nextSibling) {
              if (c.name === "LinkMark" || c.name === "URL" || c.name === "LinkTitle") add(c.from, c.to, hide);
            }
          }
        } else if (name === "ListMark" && n.node.parent?.parent?.name === "BulletList") {
          if (!lineTouches(n.from)) add(n.from, n.to, Decoration.replace({ widget: new Bullet() }));
        } else if (name === "TaskMarker") {
          const text = state.sliceDoc(n.from, n.to);
          add(n.from, n.to, Decoration.replace({ widget: new Check(/\[[xX]\]/.test(text), n.from) }));
        } else if (name === "QuoteMark") {
          if (!lineTouches(n.from)) add(n.from, Math.min(n.to + 1, state.doc.lineAt(n.from).to), hide);
        } else if (name === "Blockquote") {
          for (let p = n.from; p <= n.to;) { const l = state.doc.lineAt(p); add(l.from, l.from, line("cm-quote")); p = l.to + 1; }
        } else if (name === "HorizontalRule") {
          if (!lineTouches(n.from)) add(n.from, n.to, Decoration.replace({ widget: new Rule() }));
        } else if (name === "CommentBlock") {
          const l = state.doc.lineAt(n.from); // the app's own mark over a write-up is never for the person to see
          if (l.text.startsWith("<!-- styli:audire ")) add(l.from, l.to, hide);
        } else if (name === "FencedCode") {
          for (let p = n.from; p <= n.to;) { const l = state.doc.lineAt(p); add(l.from, l.from, line("cm-codeblock")); p = l.to + 1; }
        }
      },
    });
  }
  return Decoration.set(out, true);
}

const plugin = ViewPlugin.fromClass(class {
  constructor(view) { this.decorations = build(view); }
  update(u) {
    if (u.docChanged || u.viewportChanged || u.selectionSet || syntaxTree(u.startState) !== syntaxTree(u.state)) this.decorations = build(u.view);
  }
}, {
  decorations: (v) => v.decorations,
  eventHandlers: {
    // Ctrl or Cmd click opens a link; a plain click just puts the cursor in it.
    mousedown(e) {
      const a = e.target.closest?.(".cm-link");
      const url = a?.getAttribute("data-url") || "";
      if ((e.ctrlKey || e.metaKey) && /^(https?:|mailto:)/i.test(url)) { e.preventDefault(); window.open(url, "_blank", "noopener,noreferrer"); }
    },
  },
});

// Document view: the field that draws tables and display maths, then the plugin for everything else.
export const documentLook = [blocks, plugin];

export const documentClass = EditorView.editorAttributes.of({ class: "cm-doc" });
