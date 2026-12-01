// A handwritten note (a notebook), shown as pictures the atrium draws from its page logs: view only, pages one under
// another in reading order. The atrium also turns it into a PDF (the Export as PDF link).
import { api, ApiError } from "../api.js";
import { h, setChildren } from "../dom.js";
import { describeAIProgress } from "../settingsform.js";

const darkNow = () => matchMedia("(prefers-color-scheme: dark)").matches;

// Pure helpers for the notebook conversion bar and polling lifecycle.
export const CONVERT_SLOW_MS = 15000; // while it is not converting: it may begin by itself

export const convertProgressText = (p) => describeAIProgress(p);

// How long until the next look, in milliseconds: 0 is not at all. A notebook that is not being converted may begin to be by itself.
export function convertPollDelay({ state, onScreen, visible = true }) {
  if (!onScreen || !visible || !state?.reader) return 0;
  return state.converting ? 2000 : CONVERT_SLOW_MS;
}

// wasBusy: it was converting, or waiting to, when it was last looked at.
export function convertOutcome({ wasBusy, state, hasUnsavedEdits }) {
  const ended = Boolean(wasBusy && !state?.converting && !state?.waiting && !state?.retrying);
  return { reload: ended && !hasUnsavedEdits, notifyNewVersion: ended && Boolean(hasUnsavedEdits) };
}

// pdf.js (vendored) draws the original PDF page that an imported PDF's page has behind its ink. It is big, so it is
// loaded the first time such a page comes into view.
let pdfjs = null;
async function loadPdfjs() {
  pdfjs ||= await import("../../vendor/pdfjs/pdf.min.mjs");
  pdfjs.GlobalWorkerOptions.workerSrc = new URL("../../vendor/pdfjs/pdf.worker.min.mjs", import.meta.url).href;
  return pdfjs;
}

export const exportHref = (id) => `/api/notes/${encodeURIComponent(id)}/export.pdf`;

// notebookView is the pages of the notebook `note`; its element can be put anywhere, and it loads by itself.
export function notebookView(note) {
  const root = h("div", { class: "nb-pages" }, h("p", { class: "view-sub", role: "status" }, "Loading…"));
  const base = `/api/notes/${encodeURIComponent(note.id)}`;

  async function load() {
    let res;
    try {
      res = await api.get(`${base}/pages`);
    } catch (err) {
      setChildren(root, h("div", { class: "banner banner--danger", role: "alert" },
        h("span", { class: "grow" }, err instanceof ApiError ? err.message : "The pages could not be loaded."),
        h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: load }, "Try again")));
      return;
    }
    const widest = Math.max(1, ...res.pages.map((p) => p.width));
    const docs = new Map(); // each original PDF, opened once for this view
    const open = (source) => {
      if (!docs.has(source)) docs.set(source, loadPdfjs().then((lib) => lib.getDocument({ url: `${base}/files/${source}`, isEvalSupported: false }).promise));
      return docs.get(source);
    };
    const seen = new IntersectionObserver((entries) => {
      for (const e of entries) if (e.isIntersecting) { seen.unobserve(e.target); e.target.draw(); }
    }, { rootMargin: "600px" });
    const out = [];
    if (res.conflict) {
      out.push(h("div", { class: "banner", role: "status" },
        "Two devices changed this notebook at once. What is shown here is the atrium's version. ",
        h("a", { href: "#/conflicts" }, "Choose which version of each page to keep")));
    }
    if (!res.pages.length) out.push(h("p", { class: "view-sub" }, "This notebook has no pages yet."));
    res.pages.forEach((p, i) => {
      const caption = [`Page ${i + 1} of ${res.pages.length}`];
      const behind = p.pdf_page > 0 && p.source >= 0 && !p.error;
      const body = p.error
        ? h("div", { class: "nb-broken", style: `aspect-ratio: ${p.width} / ${p.height}` }, p.error)
        : h("img", {
          class: "nb-page", loading: "lazy", decoding: "async", alt: `Page ${i + 1}, handwritten`,
          width: Math.round(p.width / 10), height: Math.round(p.height / 10),
          src: `${base}/pages/${p.index}?v=${p.version.slice(0, 16)}${darkNow() ? "&dark=1" : ""}${behind ? "&behind=1" : ""}`,
        });
      if (behind) return out.push(pdfFigure(p, body, i, res.pages.length, widest, open, seen));
      out.push(h("figure", { class: "nb-figure", style: `width: ${(100 * p.width / widest).toFixed(1)}%` }, body, h("figcaption", {}, caption.join(" "))));
    });
    if (res.pdf >= 0) {
      out.push(h("p", { class: "view-sub" }, "This note was made from a PDF. ",
        h("a", { href: `${base}/files/${res.pdf}`, target: "_blank", rel: "noopener noreferrer" }, "Open the original PDF"), "."));
    }
    setChildren(root, ...out);
  }

  load();
  return root;
}

// A page of an imported PDF: the original page on a canvas, with the ink (a picture with a clear background) over it.
// If the original cannot be drawn, the page is asked for again with its own paper, which says the original is missing.
function pdfFigure(p, img, i, count, widest, open, seen) {
  const canvas = h("canvas", { class: "nb-under", "aria-hidden": "true" });
  const stack = h("div", { class: "nb-stack", style: `aspect-ratio: ${p.width} / ${p.height}` }, canvas, img);
  const fig = h("figure", { class: "nb-figure", style: `width: ${(100 * p.width / widest).toFixed(1)}%` }, stack, h("figcaption", {}, `Page ${i + 1} of ${count}`));
  stack.draw = async () => {
    try {
      const page = await (await open(p.source)).getPage(p.pdf_page);
      const first = page.getViewport({ scale: 1 });
      const scale = Math.min(3, (stack.clientWidth * (window.devicePixelRatio || 1)) / first.width);
      const vp = page.getViewport({ scale });
      canvas.width = Math.ceil(vp.width);
      canvas.height = Math.ceil(vp.height);
      await page.render({ canvas, viewport: vp }).promise;
    } catch {
      canvas.remove();
      stack.classList.add("is-plain");
      img.src = img.src.replace("&behind=1", "");
    }
  };
  seen.observe(stack);
  return fig;
}
