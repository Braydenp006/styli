// A handwritten note (a notebook), shown as pictures the atrium draws from its page logs: view only, pages one under
// another in reading order. The atrium also turns it into a PDF (the Export as PDF link).
import { api, ApiError } from "../api.js";
import { h, setChildren } from "../dom.js";
import { describeAIProgress, PROFILE_LABELS } from "../settingsform.js";

const darkNow = () => matchMedia("(prefers-color-scheme: dark)").matches;

// Pure helpers for the notebook conversion bar and polling lifecycle.
export const CONVERT_SLOW_MS = 15000; // while it is not converting: it may begin by itself

export const convertProgressText = (p) => describeAIProgress(p);

// How long until the next look, in milliseconds: 0 is not at all. A notebook that is not being converted may begin to be by itself.
export function convertPollDelay({ state, onScreen, visible = true }) {
  if (!onScreen || !visible || !state?.reader) return 0;
  return state.converting ? 2000 : CONVERT_SLOW_MS;
}

// The reason line under the convert buttons. The lock wins over every other reason; "" is nothing to say.
export const AI_LOCK_REASON = "The AI is kept out of this notebook. It will not read it or change its Markdown.";

export function convertReason({ state, noReaderReason = "", postponed = false }) {
  if (state?.locked) return AI_LOCK_REASON;
  if (state && !state.reader) return noReaderReason || "No reader is set up yet. Add one in Settings, AI.";
  if (state?.retrying) return "The reader gave no good answer. It is tried again by itself.";
  if (state?.waiting || postponed) return "The reader will come back once you leave this notebook alone";
  return "";
}

// What to send to PUT /api/notes/{id}/ai-lock: the other of locked and unlocked. A state without `locked` is unlocked.
export const nextLockValue = (state) => !state?.locked;

// What to send to PUT /api/notes/{id}/ai-pin: the other of kept here and free to be filed. Absent `pinned` is not kept.
export const nextPinValue = (state) => !state?.pinned;

// A folder as plain words: "." and "" are the top level of the vault.
export function folderLabel(dir) {
  const path = typeof dir === "string" ? dir.trim() : "";
  return path === "" || path === "." ? "Top level" : path;
}

// One line of the list of what the AI moved: "Maths: from Top level to Algebra".
export function moveText(move) {
  const title = typeof move?.title === "string" ? move.title.trim() : "";
  return `${title || "Untitled"}: from ${folderLabel(move?.from)} to ${folderLabel(move?.to)}`;
}

// The kinds of notebook the reader can be told to expect, as the bar's select shows them: the default first, then one per
// kind the atrium lists, named in sentence case. `current` is the notebook's own kind, absent when it follows the default;
// one the list does not know is shown as the default.
export function profileOptions(profiles, current = "") {
  const kinds = (Array.isArray(profiles) ? profiles : []).filter((p) => typeof p === "string" && p !== "");
  const chosen = kinds.includes(current) ? current : "";
  return [
    { value: "", label: "Default", selected: chosen === "" },
    ...kinds.map((p) => ({ value: p, label: PROFILE_LABELS[p] || p.charAt(0).toUpperCase() + p.slice(1), selected: p === chosen })),
  ];
}

// wasBusy: it was converting, or waiting to, when it was last looked at.
export function convertOutcome({ wasBusy, state, hasUnsavedEdits }) {
  const ended = Boolean(wasBusy && !state?.converting && !state?.waiting && !state?.retrying);
  return { reload: ended && !hasUnsavedEdits, notifyNewVersion: ended && Boolean(hasUnsavedEdits) };
}

// ---- related notes: the notes the AI found to be about the same thing ----

// How many notes the panel lists at most: a short list, the closest first.
export const RELATED_MAX = 5;

// The line that stands next to the list (or in its place while it is empty): how many pairs the AI still has to look at.
// "" is nothing to say.
export function relatedWaitingText(waiting) {
  const n = Number(waiting) || 0;
  if (n <= 0) return "";
  return `Looking for related notes: ${n} ${n === 1 ? "pair" : "pairs"} to check.`;
}

// Why two notes were put together, as a sentence: the atrium sends it in lower case.
export function relatedReasonText(reason) {
  const text = typeof reason === "string" ? reason.trim() : "";
  return text === "" ? "" : text.charAt(0).toUpperCase() + text.slice(1);
}

// What the panel shows for GET /api/notes/{id}/related: the rows, how many pairs still wait, and `show`, which is false
// when there is nothing found and nothing waiting (the feature may be off, and then the panel says nothing at all).
export function relatedPanel(res) {
  const rows = (Array.isArray(res?.related) ? res.related : []).slice(0, RELATED_MAX);
  const waiting = Number(res?.waiting) || 0;
  return { rows, waiting, waitingText: relatedWaitingText(waiting), show: rows.length > 0 || waiting > 0 };
}

// pdf.js (vendored) draws the original PDF page that an imported PDF's page has behind its ink. It is big, so it is
// loaded the first time such a page comes into view.
let pdfjs = null;
export async function loadPdfjs() {
  pdfjs ||= await import("../../vendor/pdfjs/pdf.min.mjs");
  pdfjs.GlobalWorkerOptions.workerSrc = new URL("../../vendor/pdfjs/pdf.worker.min.mjs", import.meta.url).href;
  return pdfjs;
}

// The PDF of the notebook `id`: every page, or only `pages` (page indexes, as /pages lists them) when given.
export const exportHref = (id, pages) => `/api/notes/${encodeURIComponent(id)}/export.pdf${pages ? `?pages=${pages.join(",")}` : ""}`;

// Choosing pages for a PDF of some of them. `chosen` is a Set of page indexes; `order` is every page's index in the
// notebook's order, which is the order the PDF has them in, whatever order they were clicked in.
export const chosenInOrder = (order, chosen) => order.filter((i) => chosen.has(i));
export function toggleChosen(chosen, index) {
  const out = new Set(chosen);
  if (out.has(index)) out.delete(index); else out.add(index);
  return out;
}
export const chosenText = (n) => (n === 0 ? "Click the pages to export" : n === 1 ? "1 page chosen" : `${n} pages chosen`);

// notebookView is the pages of the notebook `note`; its element can be put anywhere, and it loads by itself.
// Its startChoosing() lets the reader click pages and export only those as a PDF.
export function notebookView(note) {
  const root = h("div", { class: "nb-pages" }, h("p", { class: "view-sub", role: "status" }, "Loading…"));
  const base = `/api/notes/${encodeURIComponent(note.id)}`;
  let order = []; // the readable pages' indexes, in the notebook's order
  let chosen = null; // a Set while pages are being chosen; null otherwise
  const status = h("span", { class: "grow", role: "status", "aria-live": "polite" });
  const exportBtn = h("button", { class: "sty-btn sty-btn--primary", type: "button", onclick: () => {
    const pages = chosenInOrder(order, chosen || new Set());
    if (!pages.length) return;
    stopChoosing();
    location.assign(exportHref(note.id, pages));
  } }, "Export");
  const bar = h("div", { class: "nb-choose-bar", hidden: true },
    status,
    h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => stopChoosing() }, "Cancel"),
    exportBtn);
  const wrap = h("div", { class: "nb-view" }, bar, root);

  // Shows which pages are ticked, and how many.
  function drawChosen() {
    root.classList.toggle("is-choosing", !!chosen);
    for (const fig of root.querySelectorAll(".nb-figure[data-index]")) {
      const on = !!chosen && chosen.has(Number(fig.dataset.index));
      fig.classList.toggle("is-chosen", on);
      if (chosen) { fig.setAttribute("tabindex", "0"); fig.setAttribute("role", "checkbox"); fig.setAttribute("aria-checked", String(on)); }
      else { fig.removeAttribute("tabindex"); fig.removeAttribute("role"); fig.removeAttribute("aria-checked"); }
    }
    bar.hidden = !chosen;
    const n = chosen ? chosenInOrder(order, chosen).length : 0;
    status.textContent = chosenText(n);
    exportBtn.disabled = n === 0;
    exportBtn.textContent = n > 1 ? `Export ${n} pages` : "Export";
  }
  function stopChoosing() { chosen = null; drawChosen(); }
  wrap.startChoosing = () => { chosen = new Set(); drawChosen(); bar.scrollIntoView?.({ block: "nearest" }); };
  wrap.stopChoosing = stopChoosing;
  const pick = (fig) => { if (chosen && fig) { chosen = toggleChosen(chosen, Number(fig.dataset.index)); drawChosen(); } };
  root.addEventListener("click", (e) => {
    const fig = chosen && e.target.closest(".nb-figure[data-index]");
    if (fig) { e.preventDefault(); pick(fig); }
  });
  wrap.addEventListener("keydown", (e) => {
    if (!chosen) return;
    if (e.key === "Escape") { stopChoosing(); return; }
    const fig = (e.key === " " || e.key === "Enter") && e.target.closest?.(".nb-figure[data-index]");
    if (fig) { e.preventDefault(); pick(fig); }
  });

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
    order = res.pages.filter((p) => !p.error).map((p) => p.index);
    if (chosen) chosen = new Set(chosenInOrder(order, chosen)); // a page that went away since is not chosen any more
    res.pages.forEach((p, i) => {
      const caption = [`Page ${i + 1} of ${res.pages.length}`];
      const behind = p.pdf_page > 0 && p.source >= 0 && !p.error;
      const body = p.error
        ? h("div", { class: "nb-broken", style: `aspect-ratio: ${p.width} / ${p.height}` }, p.error)
        : h("img", {
          class: "nb-page", loading: "lazy", decoding: "async", alt: p.text ? `Page ${i + 1} of ${res.pages.length}: ${p.text}` : `Page ${i + 1} of ${res.pages.length}, handwritten, not turned into text yet`,
          width: Math.round(p.width / 10), height: Math.round(p.height / 10),
          src: `${base}/pages/${p.index}?v=${p.version.slice(0, 16)}${darkNow() ? "&dark=1" : ""}${behind ? "&behind=1" : ""}`,
        });
      // A page that cannot be read cannot be exported, so it cannot be chosen (it has no data-index).
      const idx = p.error ? null : p.index;
      if (behind) return out.push(pdfFigure(p, body, i, res.pages.length, widest, open, seen, idx));
      out.push(h("figure", { class: "nb-figure", "data-index": idx, style: `width: ${(100 * p.width / widest).toFixed(1)}%` }, body, h("figcaption", {}, caption.join(" "))));
    });
    if (res.pdf >= 0) {
      out.push(h("p", { class: "view-sub" }, "This note was made from a PDF. ",
        h("a", { href: `${base}/files/${res.pdf}`, target: "_blank", rel: "noopener noreferrer" }, "Open the original PDF"), "."));
    }
    setChildren(root, ...out);
    drawChosen();
    showWanted();
  }

  // Opens at page n (counted from 1), from a search hit, once the pages are there.
  let wanted = 0;
  function showWanted() {
    const fig = wanted ? root.querySelectorAll(".nb-figure")[wanted - 1] : null;
    if (fig) { fig.scrollIntoView?.({ block: "start" }); wanted = 0; }
  }
  wrap.goToPage = (n) => { wanted = n; showWanted(); };

  load();
  return wrap;
}

// A page of an imported PDF: the original page on a canvas, with the ink (a picture with a clear background) over it.
// If the original cannot be drawn, the page is asked for again with its own paper, which says the original is missing.
function pdfFigure(p, img, i, count, widest, open, seen, idx) {
  const canvas = h("canvas", { class: "nb-under", "aria-hidden": "true" });
  const stack = h("div", { class: "nb-stack", style: `aspect-ratio: ${p.width} / ${p.height}` }, canvas, img);
  const fig = h("figure", { class: "nb-figure", "data-index": idx, style: `width: ${(100 * p.width / widest).toFixed(1)}%` }, stack, h("figcaption", {}, `Page ${i + 1} of ${count}`));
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
