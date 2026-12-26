// What a recording is written up as: Styli's kinds (a meeting, hours, a to-do list) and the person's own templates, the
// one the AI picked, and the one a note is written as now. The Record dialog and a note's
// recording strip both ask here, so the two offer the same choices in the same order.
import { api } from "./api.js";
import { h } from "./dom.js";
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

// kindCards is the choices of what to write a recording up as: Let Styli choose, then the kinds with the recommended
// one first. Each kind shows its name, whether it is the person's own, its example as Markdown renders it, and which
// one is in use now. It is a form field named "as": "" is Let Styli choose. The checked one is the recommended one,
// or Let Styli choose when nothing is recommended.
export function kindCards(kinds, { best = "", current = "" } = {}) {
  const cards = orderKinds(kinds, best);
  const pick = cards.some((k) => k.name === best) ? best : "";
  const card = (value, name, { hint = "", own = false, example = "" } = {}) => h("label", { class: "choice kind-card" },
    h("input", { type: "radio", name: "as", value, checked: value === pick }),
    h("span", { class: "kind-text" },
      h("span", { class: "kind-head" },
        h("strong", {}, name),
        own ? h("span", { class: "sty-chip" }, "Yours") : null,
        value === pick ? h("span", { class: "sty-chip kind-best" }, "Recommended") : null,
        current !== "" && value === current ? h("span", { class: "sty-chip" }, "In use now") : null),
      hint ? h("span", { class: "hint" }, hint) : null,
      example ? exampleBox(example) : null));
  return h("fieldset", { class: "choices kind-cards" },
    h("legend", { class: "sr-only" }, "Write it as"),
    card("", CHOOSE, { hint: "Listens to what you say and picks the kind that fits." }),
    ...cards.map((k) => card(k.name, k.name, { own: !!k.own, example: k.example })));
}

// A kind's example, as the atrium renders its Markdown: small and cut short, and neither read out nor tabbed into.
function exampleBox(markdown) {
  const box = h("div", { class: "kind-example", inert: true, "aria-hidden": "true" });
  api.post("/api/render", { text: markdown })
    .then(({ html }) => { renderHtml(box, html); })
    .catch(() => { /* the kind's name is enough */ });
  return box;
}
