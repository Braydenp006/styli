// A handwritten note's conflicts: for each page changed on two devices at once, both versions as pictures, and the
// choices. The atrium does the choosing (POST .../clash/settle) only if both are still as they were shown.
import { api, ApiError } from "../api.js";
import { h, setChildren } from "../dom.js";
import { href } from "../router.js";
import { showToast } from "../toast.js";
import { parseMarkers, clashCount, resolveClash } from "../markers.js";

const darkNow = () => matchMedia("(prefers-color-scheme: dark)").matches;
const dark = () => (darkNow() ? "&dark=1" : "");

// The choices a clash has, as the tablet offers them.
function choices(c) {
  if (c.deleted) return c.page_index >= 0 ? [["keep", "Keep the page"], ["delete", "Delete the page everywhere", true]] : [["delete", "Delete the page everywhere", true]];
  if (c.page_index < 0) return [["device", "Keep this version"], ["atrium", "Do not keep it"]];
  if (c.cover) return [["atrium", "Keep the atrium's"], ["device", "Keep the device's"]];
  return [["atrium", "Keep the atrium's"], ["device", "Keep the device's"], ["both", "Keep both as two pages"]];
}

const sentence = (c) => {
  const it = c.cover ? "The cover" : "A page";
  if (c.deleted) return `${it} was deleted on one device and changed on another${c.page_index >= 0 ? "." : ", and is not in the note any more."}`;
  return c.page_index < 0 ? `${it} was changed on two devices at once. The atrium's version is not in the note any more.` : `${it} was changed on two devices at once.`;
};

function shot(label, src) {
  return h("figure", { class: "clash-shot" }, h("figcaption", {}, label),
    h("img", { class: "nb-page", loading: "lazy", decoding: "async", alt: label, src }));
}

export function clashItem(c, { onSettled, reload }) {
  const title = c.title || c.path.slice(c.path.lastIndexOf("/") + 1).replace(/\.[^.]+$/, "") || "Handwritten note";
  const base = `/api/notes/${encodeURIComponent(c.id)}`;
  const body = h("div", { class: "clash-list" });
  const state = { clashes: c.clashes ?? [], // left out when only the text clashes
    text: c.text ?? "", version: c.version ?? "" }; // text: the notebook's Markdown, when it has markers
  const markers = () => (state.text ? parseMarkers(state.text).filter((p) => p.type === "clash") : []);

  const side = (label, lines) => h("div", { class: "clash-side" }, h("strong", {}, label), h("pre", {}, lines.join("\n") || "(nothing)"));

  // Keeps one copy (or both) of text clash i. It works on the Markdown this screen showed: if that changed since,
  // nothing is written and the list is loaded again. The replaced text is kept as a version (settle).
  async function settleText(i, choice) {
    const nb = await api.get(`${base}/markdown`);
    const next = nb.exists && nb.text === state.text ? resolveClash(nb.text, i, choice) : null;
    if (next === null) {
      showToast("This note changed. Showing it as it is now.");
      reload();
      return;
    }
    const res = await api.put(`${base}/markdown`, { text: next, base: nb.version, settle: true });
    state.text = next;
    state.version = res.version;
    if (!markers().length && !state.clashes.length) {
      await api.delete(`${base}/conflict`);
      showToast(`“${title}” is settled.`);
      onSettled(false);
      return;
    }
    draw();
  }

  function textClash(p, i) {
    const buttons = [["Keep device copy", "device"], ["Keep atrium copy", "atrium"], ["Keep both", "both"]].map(([label, choice]) =>
      h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: async () => {
        buttons.forEach((b) => { b.disabled = true; });
        try {
          await settleText(i, choice);
        } catch (err) {
          buttons.forEach((b) => { b.disabled = false; });
          showToast(err instanceof ApiError ? err.message : "Couldn't save the note.");
        }
      } }, label));
    return h("div", { class: "clash-one" },
      h("p", { class: "view-sub" }, "The text was changed on two devices at once."),
      h("div", { class: "clash" }, side("Device copy", p.mine), side("Atrium copy", p.theirs)),
      h("div", { class: "banner-actions clash-actions", role: "group", "aria-label": `Text clash ${i + 1}` }, buttons));
  }

  function draw() {
    const texts = markers().map(textClash);
    if (!state.clashes.length && texts.length) {
      setChildren(body, ...texts);
      return;
    }
    if (!state.clashes.length) {
      setChildren(body,
        h("p", { class: "view-sub" }, "A picture or a PDF was changed on two devices. Both are kept in the note's folder."),
        markButton());
      return;
    }
    setChildren(body, ...texts, ...state.clashes.map(one));
  }

  function markButton() {
    const b = h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: async () => {
      b.disabled = true;
      try {
        await api.delete(`${base}/conflict`);
        showToast(`“${title}” is settled.`);
        onSettled(false);
      } catch (err) {
        b.disabled = false;
        showToast(err instanceof ApiError ? err.message : "Couldn't mark it as settled.");
      }
    } }, "Mark as settled");
    return b;
  }

  function one(k) {
    const q = `copy=${encodeURIComponent(k.copy)}&copy_version=${k.copy_version}&page=${encodeURIComponent(k.page)}&page_version=${k.page_version}`;
    const pictures = [];
    if (k.page_index >= 0) pictures.push(shot(k.deleted ? "As it is now" : "The atrium's", `${base}/pages/${k.page_index}?v=${k.page_version.slice(0, 16)}${dark()}`));
    pictures.push(shot(k.deleted ? "When it was deleted, or before" : "The device's", `${base}/pages/${k.copy_index}?v=${k.copy_version.slice(0, 16)}${dark()}`));
    const buttons = [];
    const lock = (on) => buttons.forEach((b) => { b.disabled = on; });
    const choose = async (choice) => {
      lock(true);
      try {
        const res = await api.post(`${base}/clash/settle`, { copy: k.copy, copy_version: k.copy_version, page: k.page, page_version: k.page_version, choice });
        state.clashes = res.clashes;
        if (!res.clashes.length && !res.conflict && !markers().length) { showToast(`“${title}” is settled.`); onSettled(false); return; }
        draw();
      } catch (err) {
        showToast(err instanceof ApiError ? err.message : "Nothing was changed.");
        if (err instanceof ApiError && err.status === 409) { reload(); return; } // it changed: show it as it is now
        lock(false);
      }
    };
    for (const [choice, label, danger] of choices(k)) {
      const b = h("button", { class: "sty-btn sty-btn--secondary" + (danger ? " sty-btn--danger" : ""), type: "button", onclick: () => {
        if (choice === "delete" && !confirm("Delete this page everywhere? It is removed from the note on every device; its file is put aside in the note's folder.")) return;
        choose(choice);
      } }, label);
      buttons.push(b);
    }
    const merge = h("div", { class: "clash-merge", hidden: true });
    if (k.can_merge) {
      const show = h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => {
        // The atrium makes the preview itself; if the two cannot be put together, there is no merge to offer.
        const img = h("img", { class: "nb-page", alt: "Merged together", src: `${base}/clash/merged?${q}${dark()}` });
        img.onerror = () => { merge.hidden = true; show.remove(); showToast("These two cannot be merged together."); };
        const go = h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => choose("merge") }, "Merge together");
        buttons.push(go);
        setChildren(merge, h("figure", { class: "clash-shot" }, h("figcaption", {}, "Merged together"), img), go);
        merge.hidden = false;
        show.hidden = true;
      } }, "Preview merging together");
      buttons.push(show);
      return h("div", { class: "clash-one" }, h("p", { class: "view-sub" }, sentence(k)),
        h("div", { class: "clash-pair" }, pictures), h("div", { class: "banner-actions clash-actions", role: "group" }, buttons), merge);
    }
    return h("div", { class: "clash-one" }, h("p", { class: "view-sub" }, sentence(k)),
      h("div", { class: "clash-pair" }, pictures), h("div", { class: "banner-actions clash-actions", role: "group" }, buttons));
  }

  draw();
  return h("li", { class: "trash-item conflict-item" },
    h("div", { class: "trash-item-text" },
      h("span", { class: "note-item-title" }, title),
      h("span", { class: "note-item-meta" }, [markers().length ? `${markers().length} text ${markers().length === 1 ? "clash" : "clashes"}` : "", state.clashes.length ? `${state.clashes.length} ${state.clashes.length === 1 ? "page" : "pages"} to settle` : ""].filter(Boolean).join(", ") || "Attached file"),
      body),
    h("div", { class: "trash-actions" }, h("a", { class: "sty-btn sty-btn--secondary", href: href.note(c.id) }, "Open note")));
}
