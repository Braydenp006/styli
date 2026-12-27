// What a recording is written up as: Styli's kinds (a meeting, hours, a to-do list) and the person's own templates, the
// one the AI picked, and the one a note is written as now. The Record dialog and a note's
// recording strip both ask here, so the two offer the same choices in the same order.
import { api } from "./api.js";
import { h, setChildren } from "./dom.js";
import { icon } from "./icons.js";
import { renderHtml } from "./rendermd.js";

export const CHOOSE = "Let Styli choose";

// loadKinds is the kinds the atrium offers, as [{ name, example (Markdown), own }].
export function loadKinds() {
  return api.get("/api/audire/kinds");
}

// writtenAs is what a note's written-up part says it was written as: "" while it has not been written up, a
// spoken note's kind, or "Meeting".
export function writtenAs(section) {
  if (!section || section.plain) return "";
  return section.spoken ? section.as : "Meeting";
}

// orderKinds is the kinds with the one the AI picked first, the rest keeping their order. A best that is none of
// them leaves them as they are. Neither the list nor the kinds in it are changed.
export function orderKinds(kinds, best) {
  const list = [...(kinds || [])];
  const at = list.findIndex((k) => k.name === best);
  if (at > 0) list.unshift(...list.splice(at, 1));
  return list;
}

// startKind is what a picker starts on: the kind the atrium recommended when it is one of the kinds, else Let Styli
// choose. A recommendation for a kind that is no longer offered is not kept.
export function startKind(kinds, best = "") {
  return (kinds || []).some((k) => k.name === best) ? best : "";
}

// kindPicker is what to write a recording up as, as one form field named "as", where "" is Let Styli choose. Under
// Let Styli choose is the list of the kinds, folded away, the recommended one first, each row saying whether it is
// the person's own, the one recommended, or the one in use now; below the list is the example of the kind picked.
// The checked one is where startKind says: the recommended kind, or Let Styli choose.
export function kindPicker(kinds, { best = "", current = "" } = {}) {
  const list = orderKinds(kinds, best);
  const pick = startKind(list, best);
  const chip = (cls, text) => h("span", { class: cls ? `sty-chip ${cls}` : "sty-chip" }, text);
  const choose = h("label", { class: "choice" },
    h("input", { type: "radio", name: "as", value: "", checked: pick === "" }),
    h("span", {},
      h("span", { class: "kind-head" }, h("strong", {}, CHOOSE), best === "" ? chip("kind-best", "Recommended") : null),
      h("span", { class: "hint" }, "Listens to what you say and picks the kind that fits.")));
  const row = (k) => h("label", { class: "kind-row" },
    h("input", { type: "radio", name: "as", value: k.name, checked: k.name === pick }),
    h("span", { class: "kind-row-name" }, k.name),
    k.own ? chip("", "Yours") : null,
    k.name === best ? chip("kind-best", "Recommended") : null,
    current !== "" && k.name === current ? chip("", "In use now") : null);
  const picked = h("span", { class: "kind-summary-name" }, list.find((k) => k.name === pick)?.name || "Choose a kind");
  const chevron = icon("chevron", 14);
  chevron.classList.add("kind-chevron");
  const details = h("details", { class: "kind-list" },
    h("summary", {}, picked, chevron),
    h("div", { class: "kind-rows" }, list.map(row)));
  const example = h("div", { class: "kind-example", inert: true, "aria-hidden": "true", hidden: true });
  const fieldset = h("fieldset", { class: "choices kind-picker" },
    h("legend", { class: "sr-only" }, "Write it as"),
    choose,
    h("h3", { class: "kind-sub" }, "Pick yourself"),
    details,
    example);

  // An example is rendered the first time its kind is picked and kept as html, so going back to that kind asks the
  // atrium for nothing. Only the answer for the kind still picked may reach the preview.
  const examples = new Map();
  let want = 0;
  function showExample(name) {
    const asked = ++want;
    const kind = list.find((k) => k.name === name);
    example.hidden = !kind;
    if (!kind) return;
    if (examples.has(name)) {
      renderHtml(example, examples.get(name));
      return;
    }
    setChildren(example, h("p", { class: "hint" }, "Loading its example…"));
    api.post("/api/render", { text: kind.example || "" })
      .then(({ html }) => {
        examples.set(name, html);
        if (asked === want) renderHtml(example, html);
      })
      .catch(() => { if (asked === want) setChildren(example); }); // the kind's name is enough
  }

  function select(value) {
    picked.textContent = list.find((k) => k.name === value)?.name || "Choose a kind";
    showExample(value);
  }

  fieldset.addEventListener("change", (e) => {
    if (e.target.name === "as") select(e.target.value);
  });
  // A row picked with a pointer folds the list away. The arrow keys pick with detail 0, so they leave it open.
  details.addEventListener("click", (e) => {
    if (e.detail > 0 && e.target.closest?.("label.kind-row")) details.open = false;
  });
  showExample(pick);
  return fieldset;
}
