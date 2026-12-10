// Themed select boxes. A <select>'s list is drawn by the system (in the
// desktop window, GTK's own theme), which CSS cannot reach. Every select on the
// page gets a button in the app's style that opens the app's own menu; the
// select stays, hidden, so the code that made it still reads its value, sets
// it and hears "change" as before. Touch screens keep the system's picker,
// which suits a finger better.
import { h } from "./dom.js";
import { icon } from "./icons.js";
import { showMenu } from "./menu.js";

const valueOf = Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, "value");

function theme(select) {
  if (select.dataset.themed || select.multiple) return;
  select.dataset.themed = "1";
  const label = h("span", { class: "sty-select-label" });
  const btn = h("button", { class: select.className + " sty-select", type: "button", "aria-haspopup": "menu", title: select.title || null },
    label, icon("chevron", 14));
  const sync = () => {
    const opt = select.selectedOptions[0];
    label.textContent = opt ? opt.textContent : "";
    btn.disabled = select.disabled;
    const name = select.getAttribute("aria-label") || select.labels?.[0]?.textContent || "";
    btn.setAttribute("aria-label", name ? `${name}: ${label.textContent}` : label.textContent);
  };
  // The code that made the select may set its value, options or disabled later.
  Object.defineProperty(select, "value", { configurable: true, get() { return valueOf.get.call(this); }, set(v) { valueOf.set.call(this, v); sync(); } });
  new MutationObserver(sync).observe(select, { childList: true, subtree: true, attributes: true, attributeFilter: ["disabled", "selected"] });
  select.addEventListener("change", sync);
  select.addEventListener("focus", () => btn.focus()); // its <label> still points at it

  const open = () => {
    showMenu([...select.options].map((o) => ({
      label: o.textContent, checked: o.selected, disabled: o.disabled,
      onSelect: () => {
        if (o.selected) return;
        select.value = o.value;
        select.dispatchEvent(new Event("input", { bubbles: true }));
        select.dispatchEvent(new Event("change", { bubbles: true }));
      },
    })), { anchor: btn, align: "start" });
    document.querySelector('.sty-menu [aria-checked="true"]')?.focus({ preventScroll: true });
  };
  btn.addEventListener("click", open);
  btn.addEventListener("keydown", (e) => { if (e.key === "ArrowDown" || e.key === "ArrowUp") { e.preventDefault(); open(); } });

  select.classList.add("sty-select-native");
  select.tabIndex = -1;
  select.setAttribute("aria-hidden", "true");
  select.after(btn);
  sync();
}

// themeSelects themes every select in root now and every one added later.
export function themeSelects(root = document.body) {
  if (window.matchMedia("(pointer: coarse)").matches) return;
  const scan = (n) => {
    if (n.nodeType !== 1) return;
    if (n.tagName === "SELECT") theme(n);
    else n.querySelectorAll?.("select").forEach(theme);
  };
  scan(root);
  new MutationObserver((list) => { for (const m of list) m.addedNodes.forEach(scan); }).observe(root, { childList: true, subtree: true });
}
