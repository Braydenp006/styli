// The Nexus and Itinerarium tabs: placeholders, like the tablet's, until the
// phases that build them (phase 5).
import { h } from "../dom.js";

export function view(title, text) {
  return h("div", { class: "empty" }, h("h2", {}, title), h("p", {}, text), h("p", {}, "This arrives in a later phase."));
}
