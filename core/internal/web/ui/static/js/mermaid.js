// Draws a note's ```mermaid blocks as diagrams in the Read view. The Go core leaves them as
// <pre><code class="language-mermaid"> holding the diagram's text; this swaps each for the picture Mermaid draws.
// Shared by the web UI and the tablet's editor page.
//
// Mermaid is big (about 3.5 MB), so it is only fetched, from the atrium itself, the first time a note has a diagram.
// It runs in its strict mode: text in a diagram is escaped, and clicks, links and scripts in diagrams are turned off,
// because notes are untrusted (they can come from a PDF, the AI reader or any file dropped into the vault). If a
// diagram cannot be drawn, its code stays on the page with one line saying why, so nothing in the note disappears.

export const MERMAID_SRC = "/static/vendor/mermaid/mermaid.min.js";

// Mermaid's own caps: longer diagrams are refused (and shown as code) instead of freezing the page.
const MAX_TEXT = 50000;
const MAX_EDGES = 500;
const MAX_ERROR = 200;

export function mermaidBlocks(root) {
  return [...root.querySelectorAll("pre > code.language-mermaid")];
}

// Mermaid's colours, from the app's tokens (the CSS variables in tokens.css), so a diagram looks like the rest of
// Styli in light and dark mode. get(name) reads one variable, e.g. get("--ink") → "#1E1B17".
export function mermaidTheme(get, dark) {
  const v = (name, fallback) => (get(name) || "").trim() || fallback;
  const ink = v("--ink", dark ? "#F3ECDF" : "#1E1B17");
  const muted = v("--ink-muted", dark ? "#B8AD99" : "#5C5346");
  const surface = v("--surface", dark ? "#24201B" : "#FFFDF8");
  const sidebar = v("--sidebar", dark ? "#201C17" : "#EDE5D5");
  const border = v("--border", dark ? "#3A332A" : "#E2D9C6");
  const honey = v("--honey", dark ? "#E0AE57" : "#C8902E");
  const bg = v("--bg", dark ? "#1A1713" : "#F6F1E7");
  return {
    darkMode: dark,
    fontFamily: v("--font-mono", "ui-monospace, monospace"),
    fontSize: "13px",
    background: surface,
    primaryColor: sidebar,
    primaryTextColor: ink,
    primaryBorderColor: honey,
    secondaryColor: border,
    secondaryTextColor: ink,
    secondaryBorderColor: muted,
    tertiaryColor: bg,
    tertiaryTextColor: ink,
    tertiaryBorderColor: border,
    lineColor: muted,
    textColor: ink,
    noteBkgColor: bg,
    noteTextColor: ink,
    noteBorderColor: honey,
  };
}

export function mermaidConfig(themeVariables) {
  return {
    startOnLoad: false,
    securityLevel: "strict",
    theme: "base",
    themeVariables,
    fontFamily: themeVariables.fontFamily,
    maxTextSize: MAX_TEXT,
    maxEdges: MAX_EDGES,
    suppressErrorRendering: true, // a broken diagram throws here instead of Mermaid drawing its error picture
    // Keys a note's own %%{init}%% line may not change: Mermaid's defaults, plus
    // the raw CSS ones, since themeCSS can position the diagram over Styli's UI.
    secure: ["secure", "securityLevel", "startOnLoad", "maxTextSize", "suppressErrorRendering", "maxEdges",
      "themeCSS", "fontFamily", "altFontFamily"],
  };
}

// The one line shown under a diagram that could not be drawn: Mermaid's own message, first line only, kept short.
export function diagramError(err) {
  let msg = String((err && (err.message || err.str)) || err || "").split("\n").map((s) => s.trim()).find(Boolean) || "";
  if (msg.length > MAX_ERROR) msg = msg.slice(0, MAX_ERROR - 1) + "…";
  return msg ? `This diagram couldn't be drawn: ${msg}` : "This diagram couldn't be drawn.";
}

let loading = null;

// Fetches Mermaid once per page. A failed fetch is forgotten, so the next note with a diagram tries again.
export function loadMermaid(doc = document, win = window) {
  if (win.mermaid) return Promise.resolve(win.mermaid);
  if (!loading) {
    loading = new Promise((resolve, reject) => {
      const s = doc.createElement("script");
      s.src = MERMAID_SRC;
      s.onload = () => (win.mermaid ? resolve(win.mermaid) : reject(new Error("the diagram library did not start")));
      s.onerror = () => reject(new Error("the diagram library did not load"));
      doc.head.append(s);
    }).catch((err) => { loading = null; throw err; });
  }
  return loading;
}

function currentTheme(win) {
  const style = win.getComputedStyle(win.document.documentElement);
  const dark = !!(win.matchMedia && win.matchMedia("(prefers-color-scheme: dark)").matches);
  return mermaidTheme((n) => style.getPropertyValue(n), dark);
}

function markBroken(pre, text) {
  const doc = pre.ownerDocument;
  const next = pre.nextElementSibling;
  if (next && next.classList.contains("diagram-error")) next.remove();
  const p = doc.createElement("p");
  p.className = "diagram-error";
  p.setAttribute("role", "note");
  p.textContent = text;
  pre.after(p);
}

let count = 0;

// Draws every Mermaid block under root. Returns once all are drawn or marked as broken; renderHtml does not wait
// for it, so the rest of the note shows at once. load and win are swapped out in tests.
export async function renderDiagrams(root, { load = loadMermaid, win = window } = {}) {
  const codes = mermaidBlocks(root);
  if (!codes.length) return;
  let mermaid;
  try {
    mermaid = await load();
    mermaid.initialize(mermaidConfig(currentTheme(win)));
  } catch (err) {
    for (const code of codes) markBroken(code.parentElement, diagramError(err));
    return;
  }
  for (const code of codes) {
    const pre = code.parentElement;
    try {
      const { svg } = await mermaid.render(`styli-mermaid-${++count}`, code.textContent);
      const fig = pre.ownerDocument.createElement("figure");
      fig.className = "mermaid-diagram";
      // The SVG comes from Mermaid in strict mode, which escapes the diagram's text and runs it through DOMPurify;
      // the page's Content-Security-Policy would stop any script in it anyway.
      fig.innerHTML = svg;
      const next = pre.nextElementSibling;
      if (next && next.classList.contains("diagram-error")) next.remove();
      pre.replaceWith(fig);
    } catch (err) {
      markBroken(pre, diagramError(err));
    }
  }
}
