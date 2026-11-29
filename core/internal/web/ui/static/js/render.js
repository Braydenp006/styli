import { api } from "./api.js";
import { renderHtml } from "./rendermd.js";

// Show Markdown in el. The server turns it into HTML (see mdrender in the Go
// code): raw HTML in a note is dropped there, and the page's Content-Security-
// Policy would stop any script anyway. renderHtml (shared with the tablet, which gets the
// same HTML from the embedded core) then puts it on the page.
export async function renderMarkdown(el, text) {
  const { html } = await api.post("/api/render", { text });
  renderHtml(el, html);
}

export { renderMath } from "./rendermd.js";
