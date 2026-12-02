// Pieces shared by the Atrium pages (dashboard, conflicts): the tab strip under
// the title, and the "Coming soon" cards for features that are not built yet.
import { h } from "./dom.js";
import { href } from "./router.js";

const ORDER = ["dashboard", "conflicts", "activity"];

// current: "dashboard", "conflicts" or "activity".
export function atriumTabs(current) {
  const tab = (name, label, to) =>
    h("a", { class: "atr-tab", href: to, "data-name": name, "aria-current": current === name ? "page" : null }, label);
  return h("nav", { class: "atr-tabs", "aria-label": "Atrium" }, tab("dashboard", "Overview", href.dashboard()), tab("conflicts", "Conflicts", href.conflicts()), tab("activity", "Activity", href.activity()),
    h("span", { class: "atr-ink", "aria-hidden": "true" }));
}

// Called once a page is on screen: puts the underline under its tab and, coming
// from another tab, slides the underline across and the page in from that side.
export function slideTabs(page, from, to) {
  const nav = page.querySelector(".atr-tabs");
  const at = (name) => nav?.querySelector(`[data-name="${name}"]`);
  const target = at(to);
  if (!target || !target.offsetWidth) return; // not laid out yet: the tab's own border shows instead
  const place = (t) => `translateX(${t.offsetLeft}px) scaleX(${t.offsetWidth})`;
  const ink = nav.querySelector(".atr-ink");
  ink.style.transform = place(target);
  nav.classList.add("has-ink");
  const old = at(from);
  if (!old || from === to || window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
  const opts = { duration: 160, easing: "cubic-bezier(.2, .8, .2, 1)" };
  ink.animate([{ transform: place(old) }, { transform: place(target) }], opts);
  const dx = (ORDER.indexOf(to) > ORDER.indexOf(from) ? 1 : -1) * 32;
  for (let el = nav.nextElementSibling; el; el = el.nextElementSibling) {
    el.animate([{ transform: `translateX(${dx}px)`, opacity: 0 }, { transform: "none", opacity: 1 }], opts);
  }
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
