// Puts the HTML the Go core made from a note's Markdown (internal/mdrender) on the page. Raw HTML in a note is dropped
// there, and the page's Content-Security-Policy would stop any script anyway, which is why setting innerHTML here is
// acceptable: it is the only place in the UI that does, apart from Mermaid's diagram pictures (see mermaid.js).
// Shared by the web UI and the tablet's editor page.
import { renderDiagrams } from "./mermaid.js";

export function renderHtml(el, html) {
  el.innerHTML = html;
  for (const a of el.querySelectorAll("a[href]")) {
    // The core empties links it will not allow (javascript: and the like).
    // An empty href would reload this page when clicked, so show the text only.
    // Links that cannot be read, or that would hand off to another app (intent:,
    // blob:, custom handlers), are shown the same way: only web, mail and this
    // page's own links stay links.
    const url = linkTarget(a.getAttribute("href"));
    if (!url) {
      const span = document.createElement("span");
      span.className = "dead-link";
      span.title = "This link was removed because it isn't safe";
      span.append(...a.childNodes);
      a.replaceWith(span);
      continue;
    }
    if (url.origin !== location.origin) {
      a.target = "_blank";
      a.rel = "noopener noreferrer";
    }
  }
  renderMath(el);
  // Diagrams draw a moment later, once Mermaid has loaded; the rest of the note is already on the page.
  renderDiagrams(el).catch(() => {});
}

// linkTarget is where a link goes, or null when it should not be a link.
function linkTarget(href) {
  if (href === "") return null;
  let url;
  try {
    url = new URL(href, location.href);
  } catch {
    return null;
  }
  if (url.origin === location.origin && url.protocol === location.protocol) return url;
  return ["http:", "https:", "mailto:"].includes(url.protocol) ? url : null;
}

// The server marks math as <span class="math ..."> holding the TeX as text;
// KaTeX turns it into typeset math. If KaTeX did not load, or a formula is
// broken, the TeX source stays visible instead of disappearing.
export function renderMath(root) {
  const found = root.querySelectorAll(".math");
  if (!found.length) return;
  if (!window.katex) { // KaTeX is large, so a page fetches it the first time a note has maths
    loadKatex().then(() => { if (root.isConnected !== false) renderMath(root); }, () => {});
    return;
  }
  for (const el of found) {
    try {
      window.katex.render(el.textContent, el, {
        displayMode: el.classList.contains("math-display"),
        throwOnError: false,
        trust: false,
        strict: "ignore",
        maxExpand: 1000,
        maxSize: 10, // em: no glyph or box bigger than this, so maths cannot cover the page
      });
    } catch {
      // leave the source text as it is
    }
  }
}

let katexLoading = null;
function loadKatex() {
  if (!katexLoading) {
    katexLoading = new Promise((resolve, reject) => {
      const tag = document.createElement("script");
      tag.src = "/static/vendor/katex/katex.min.js";
      tag.onload = () => (window.katex ? resolve() : reject(new Error("no katex")));
      tag.onerror = () => { katexLoading = null; reject(new Error("katex did not load")); };
      document.head.append(tag);
    });
  }
  return katexLoading;
}
