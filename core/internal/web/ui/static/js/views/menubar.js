// The bar along the top of a desktop window: the app's menus (File, Edit, View,
// Go, Help), the title of what is open in the middle, and a "jump to" button.
// It is also what the desktop app drags the window by. Menus are built when
// they open, so the key hints and the greyed-out items are always current.
import { h } from "../dom.js";
import { icon } from "../icons.js";
import { showMenu, closeMenu } from "../menu.js";
import { bindingOf, formatCombo, runCommand, getCommand } from "../keys.js";

// An item that runs a command, with its key shown beside it.
export function commandItem(id, extra = {}) {
  const c = getCommand(id);
  const key = bindingOf(id);
  return { label: extra.label || c.label, hint: key ? formatCombo(key) : undefined, disabled: c.when ? !c.when() : false, onSelect: () => runCommand(id), ...extra };
}

// menus: [{ label, items: () => [...] }]
export function createMenuBar({ menus, openPalette, quickNote }) {
  const buttons = menus.map((m) => {
    const b = h("button", { class: "menubar-btn", type: "button", role: "menuitem", "aria-haspopup": "menu", "aria-expanded": "false" }, m.label);
    const open = () => {
      b.setAttribute("aria-expanded", "true");
      const r = b.getBoundingClientRect();
      showMenu(m.items(), { x: r.left, y: r.bottom + 2, onClose: () => b.setAttribute("aria-expanded", "false") });
    };
    b.addEventListener("click", () => { if (b.getAttribute("aria-expanded") === "true") closeMenu(); else open(); });
    // Moving along the bar while a menu is open swaps the menu, like a desktop app.
    b.addEventListener("pointerenter", () => { if (buttons.some((x) => x.getAttribute("aria-expanded") === "true") && b.getAttribute("aria-expanded") !== "true") open(); });
    return b;
  });
  const title = h("span", { class: "menubar-title" }, "Styli");
  const jump = h("button", { class: "menubar-jump", type: "button", onclick: openPalette, title: "Go to a note or run a command" },
    icon("search", 14), h("span", {}, "Search or jump to…"));
  const quick = h("button", { class: "menubar-btn menubar-quick", type: "button", onclick: quickNote, title: "Quick note" },
    icon("edit", 14), h("span", {}, "Quick note"));
  // Only the menus are the menu bar (a menubar may hold only menu items); the title, Quick note and search sit beside it.
  const el = h("div", { class: "menubar" },
    h("picture", { class: "menubar-logo" }, h("source", { srcset: "/static/img/styli-mark-dark-bg.svg", media: "(prefers-color-scheme: dark)" }),
      h("img", { src: "/static/img/styli-mark-light-bg.svg", alt: "", width: "20", height: "20" })),
    h("div", { class: "menubar-menus", role: "menubar", "aria-label": "Application menu" }, ...buttons), title, quick, jump);
  // The title follows the page's: the note or folder you are on.
  const tag = document.querySelector("title");
  const sync = () => { title.textContent = document.title.replace(/ — Styli$/, "") || "Styli"; };
  if (tag) new MutationObserver(sync).observe(tag, { childList: true, characterData: true, subtree: true });
  sync();
  return {
    element: el,
    refreshJump(combo) { jump.title = "Go to a note or run a command" + (combo ? ` (${formatCombo(combo)})` : ""); },
    refreshQuick(combo) { quick.title = "Jot something down for the AI to file" + (combo ? ` (${formatCombo(combo)})` : ""); },
  };
}
