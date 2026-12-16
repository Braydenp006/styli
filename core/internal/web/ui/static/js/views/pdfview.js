// Styli's own PDF viewer for attached PDFs and "Open the original PDF" on PDF notebooks,
// built on the vendored pdf.js (loadPdfjs from notebook.js). Pages render lazily as they
// scroll into view so large PDFs stay responsive.
import { h, setChildren } from "../dom.js";
import { icon } from "../icons.js";
import { href } from "../router.js";
import { loadPdfjs } from "./notebook.js";

export const ZOOM_STEPS = [0.5, 0.75, 1, 1.25, 1.5, 2, 2.5, 3];

export function stepZoom(cur, dir) {
  const eps = 1e-6;
  if (dir > 0) return ZOOM_STEPS.find((z) => z > cur + eps) ?? ZOOM_STEPS[ZOOM_STEPS.length - 1];
  for (let i = ZOOM_STEPS.length - 1; i >= 0; i--) {
    if (ZOOM_STEPS[i] < cur - eps) return ZOOM_STEPS[i];
  }
  return ZOOM_STEPS[0];
}

export function clampPage(n, total) {
  const t = Math.max(1, Math.floor(Number(total) || 1));
  const v = Math.floor(Number(n) || 1);
  return Math.max(1, Math.min(t, v));
}

export const isPdfName = (name) => /\.pdf$/i.test(String(name || ""));

export function createPdfPane() {
  const back = h("a", { class: "sty-btn sty-btn--ghost pdfv-back", href: "#/" }, icon("back", 16), "Back to note");
  const titleEl = h("span", { class: "pdfv-title" }, "PDF");
  const prevBtn = h("button", { class: "sty-btn sty-btn--ghost pdfv-icon-btn", type: "button", "aria-label": "Previous page" }, "‹");
  const pageInput = h("input", { class: "sty-input pdfv-page-input", type: "number", min: "1", value: "1", "aria-label": "Page number" });
  const totalEl = h("span", { class: "pdfv-total" }, "/ 1");
  const nextBtn = h("button", { class: "sty-btn sty-btn--ghost pdfv-icon-btn", type: "button", "aria-label": "Next page" }, "›");
  const zoomOutBtn = h("button", { class: "sty-btn sty-btn--ghost pdfv-icon-btn", type: "button", "aria-label": "Zoom out" }, "−");
  const zoomLabel = h("button", { class: "sty-btn sty-btn--ghost pdfv-zoom-btn", type: "button", title: "Reset zoom" }, "100%");
  const zoomInBtn = h("button", { class: "sty-btn sty-btn--ghost pdfv-icon-btn", type: "button", "aria-label": "Zoom in" }, "+");
  const dlLink = h("a", { class: "sty-btn sty-btn--ghost", download: "" }, "Download");

  const bar = h("div", { class: "pdfv-bar" },
    h("div", { class: "pdfv-group" }, back, titleEl),
    h("div", { class: "pdfv-group" }, prevBtn, pageInput, totalEl, nextBtn),
    h("div", { class: "pdfv-group" }, zoomOutBtn, zoomLabel, zoomInBtn, dlLink),
  );
  const stack = h("div", { class: "pdfv-pages" });
  const pane = h("section", { class: "vault-pdf", "aria-label": "PDF viewer" }, bar, stack);

  let seq = 0;
  let doc = null;
  let total = 0;
  let current = 1;
  let zoom = 1;
  let figs = [];
  let observer = null;
  let rendered = new Map(); // pageNum -> zoom rendered at

  function teardown() {
    observer?.disconnect();
    observer = null;
    figs = [];
    rendered = new Map();
    if (doc) {
      const old = doc;
      doc = null;
      old.destroy?.().catch?.(() => {});
    }
  }

  function updateControls() {
    pageInput.max = String(Math.max(1, total));
    if (document.activeElement !== pageInput) pageInput.value = String(current);
    totalEl.textContent = `/ ${Math.max(1, total)}`;
    prevBtn.disabled = current <= 1;
    nextBtn.disabled = total <= 1 || current >= total;
    zoomLabel.textContent = `${Math.round(zoom * 100)}%`;
    zoomOutBtn.disabled = zoom <= ZOOM_STEPS[0];
    zoomInBtn.disabled = zoom >= ZOOM_STEPS[ZOOM_STEPS.length - 1];
  }

  function goTo(n) {
    if (!total) return;
    current = clampPage(n, total);
    updateControls();
    figs[current - 1]?.scrollIntoView?.({ block: "start" });
  }

  async function drawPage(pageNum, mySeq) {
    if (!doc || mySeq !== seq) return;
    if (rendered.get(pageNum) === zoom) return;
    const fig = figs[pageNum - 1];
    if (!fig) return;
    const canvas = fig.querySelector("canvas");
    if (!canvas) return;
    rendered.set(pageNum, zoom);
    try {
      const page = await doc.getPage(pageNum);
      if (mySeq !== seq) return;
      const base = page.getViewport({ scale: 1 });
      const avail = Math.max(280, Math.min(920, (stack.clientWidth || 760) - 32));
      const cssW = Math.round(avail * zoom);
      const cssScale = cssW / base.width;
      const dpr = Math.min(window.devicePixelRatio || 1, 2);
      const vp = page.getViewport({ scale: cssScale * dpr });
      canvas.width = Math.max(1, Math.round(vp.width));
      canvas.height = Math.max(1, Math.round(vp.height));
      canvas.style.width = `${cssW}px`;
      canvas.style.height = `${Math.round(base.height * cssScale)}px`;
      const ctx = canvas.getContext("2d");
      ctx.fillStyle = "#ffffff";
      ctx.fillRect(0, 0, canvas.width, canvas.height);
      await page.render({ canvasContext: ctx, viewport: vp }).promise;
    } catch {
      if (mySeq === seq) rendered.delete(pageNum);
    }
  }

  function setZoom(next) {
    if (next === zoom || !doc) return;
    zoom = next;
    rendered = new Map();
    updateControls();
    const mySeq = seq;
    // Re-render pages currently near the viewport.
    const box = pane.getBoundingClientRect();
    figs.forEach((fig, idx) => {
      const r = fig.getBoundingClientRect();
      if (r.bottom >= box.top - 400 && r.top <= box.bottom + 400) drawPage(idx + 1, mySeq);
    });
  }

  prevBtn.addEventListener("click", () => goTo(current - 1));
  nextBtn.addEventListener("click", () => goTo(current + 1));
  pageInput.addEventListener("change", () => goTo(pageInput.value));
  pageInput.addEventListener("keydown", (e) => { if (e.key === "Enter") { goTo(pageInput.value); pageInput.blur(); } });
  zoomOutBtn.addEventListener("click", () => setZoom(stepZoom(zoom, -1)));
  zoomInBtn.addEventListener("click", () => setZoom(stepZoom(zoom, 1)));
  zoomLabel.addEventListener("click", () => setZoom(1));

  document.addEventListener("keydown", (e) => {
    if (!pane.offsetParent) return; // hidden
    if (e.target && /^(INPUT|TEXTAREA|SELECT)$/.test(e.target.tagName)) return;
    if (e.metaKey || e.ctrlKey || e.altKey) return;
    if (e.key === "ArrowLeft" || e.key === "PageUp") { e.preventDefault(); goTo(current - 1); }
    else if (e.key === "ArrowRight" || e.key === "PageDown") { e.preventDefault(); goTo(current + 1); }
    else if (e.key === "+" || e.key === "=") { e.preventDefault(); setZoom(stepZoom(zoom, 1)); }
    else if (e.key === "-") { e.preventDefault(); setZoom(stepZoom(zoom, -1)); }
    else if (e.key === "0") { e.preventDefault(); setZoom(1); }
  });

  async function show(noteId, fileIndex, title) {
    const mySeq = ++seq;
    teardown();
    total = 0;
    current = 1;
    zoom = 1;
    const url = `/api/notes/${encodeURIComponent(noteId)}/files/${fileIndex}`;
    back.href = href.note(noteId);
    dlLink.href = url;
    titleEl.textContent = title || "PDF";
    document.title = `${title || "PDF"} — Styli`;
    updateControls();
    setChildren(stack, h("p", { class: "view-sub" }, "Loading PDF…"));

    try {
      const lib = await loadPdfjs();
      if (mySeq !== seq) return;
      const loaded = await lib.getDocument({ url, isEvalSupported: false }).promise;
      if (mySeq !== seq) { loaded.destroy?.().catch?.(() => {}); return; }
      doc = loaded;
      total = doc.numPages || 1;
      updateControls();

      // Use page 1's aspect ratio for initial placeholder sizing so scrolling stays steady.
      let ratio = 1.294;
      try {
        const p1 = await doc.getPage(1);
        const vp1 = p1.getViewport({ scale: 1 });
        if (vp1.width > 0) ratio = vp1.height / vp1.width;
      } catch { /* fallback to Letter aspect */ }
      if (mySeq !== seq) return;

      const avail = Math.max(280, Math.min(920, (stack.clientWidth || 760) - 32));
      figs = [];
      for (let i = 1; i <= total; i++) {
        const canvas = h("canvas", {
          class: "pdfv-canvas",
          style: `width: ${avail}px; height: ${Math.round(avail * ratio)}px`,
        });
        const fig = h("figure", { class: "pdfv-figure", "data-page": String(i) },
          canvas,
          h("figcaption", { class: "pdfv-caption" }, `Page ${i} of ${total}`),
        );
        figs.push(fig);
      }
      setChildren(stack, ...figs);

      observer = new IntersectionObserver((entries) => {
        if (mySeq !== seq) return;
        let topVisible = null;
        for (const entry of entries) {
          const p = Number(entry.target.dataset.page);
          if (entry.isIntersecting) {
            drawPage(p, mySeq);
            if (topVisible === null || p < topVisible) topVisible = p;
          }
        }
        if (topVisible !== null && topVisible !== current) {
          current = topVisible;
          updateControls();
        }
      }, { rootMargin: "400px 0px" });
      figs.forEach((f) => observer.observe(f));
      drawPage(1, mySeq);
    } catch (err) {
      if (mySeq !== seq) return;
      setChildren(stack, h("div", { class: "empty" },
        h("h2", {}, "Could not open this PDF"),
        h("p", {}, err?.message || "This PDF could not be drawn in the viewer."),
        h("p", {}, h("a", { class: "sty-btn sty-btn--primary", href: url, download: "" }, "Download PDF")),
      ));
    }
  }

  return { pane, show };
}
