// Pieces shared by the Atrium pages (dashboard, conflicts): the tab strip under
// the title, and the "Coming soon" cards for features that are not built yet.
import { h } from "./dom.js";
import { href } from "./router.js";

// current: "dashboard", "conflicts" or "activity".
export function atriumTabs(current) {
  const tab = (name, label, to) =>
    h("a", { class: "atr-tab", href: to, "aria-current": current === name ? "page" : null }, label);
  return h("nav", { class: "atr-tabs", "aria-label": "Atrium" }, tab("dashboard", "Overview", href.dashboard()), tab("conflicts", "Conflicts", href.conflicts()), tab("activity", "Activity", href.activity()));
}

// One disabled button for a feature that is not built yet.
export function soonButton(label) {
  return h("span", { class: "soon-btn" }, h("button", { class: "sty-btn sty-btn--secondary", type: "button", disabled: true, "aria-disabled": "true" }, label), h("span", { class: "soon-tag" }, "Coming soon"));
}

// A card whose buttons are real but disabled, so nothing can be clicked or sent.
export function soonCard(title, blurb, labels) {
  const id = "soon-" + title.toLowerCase().replace(/\W+/g, "-");
  return h("section", { class: "dash-card dash-card--soon", "aria-labelledby": id },
    h("h2", { id }, title, h("span", { class: "soon-tag" }, "Coming soon")),
    h("p", { class: "hint" }, blurb),
    h("div", { class: "card-actions" },
      labels.map((l) => h("button", { class: "sty-btn sty-btn--secondary", type: "button", disabled: true, "aria-disabled": "true" }, l))));
}
