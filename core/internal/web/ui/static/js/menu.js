// Pop-up menus, the way the tablet does them: a short list of rows, a closed
// group ("submenu") that opens when tapped, a check mark for the chosen value,
// and one menu open at a time. Used for the plus button, the list's menu, the
// note's menu and the right-click / press-and-hold menu on a file or folder.
//
// An item is one of
//   { label, onSelect, icon?, danger?, checked?, disabled?, hint?, keepOpen? }
//        keepOpen: the menu stays after the choice (for settings you change a few of
//        at once); onSelect then returns the new { checked, hint } to show.
//   { heading: "Sort by" }                 a small caption
//   { separator: true }
//   { label, items: [...] }                a closed group that opens on a tap
import { h } from "./dom.js";
import { icon } from "./icons.js";

let open = null; // the menu on screen: { el, close }

export function closeMenu() {
  open?.close();
}

function row(item, close) {
  if (item.separator) return h("div", { class: "sty-menu-sep", role: "separator" });
  if (item.heading) return h("div", { class: "sty-menu-heading", role: "presentation" }, item.heading);
  if (item.items) {
    const group = h("div", { class: "sty-menu-group", role: "group" }, ...item.items.map((i) => row(i, close)));
    group.hidden = true;
    const head = h("button", { class: "sty-menu-item sty-menu-item--group", type: "button", role: "menuitem", "aria-expanded": "false" },
      h("span", {}, item.label), icon("chevron", 16));
    head.addEventListener("click", () => {
      group.hidden = !group.hidden;
      head.setAttribute("aria-expanded", String(!group.hidden));
    });
    return h("div", { class: "sty-menu-submenu" }, head, group);
  }
  const role = item.checked === undefined ? "menuitem" : "menuitemradio";
  const el = h("button", {
    class: "sty-menu-item" + (item.danger ? " is-danger" : ""), type: "button", role, disabled: item.disabled || false,
    "aria-checked": item.checked === undefined ? false : String(!!item.checked),
  }, item.icon ? icon(item.icon, 18) : null, h("span", { class: "sty-menu-label" }, item.label),
  item.hint !== undefined ? h("span", { class: "sty-menu-hint" }, item.hint) : null,
  item.checked === undefined ? null : h("span", { class: "sty-menu-tick" }, item.checked ? icon("check", 16) : null));
  el.addEventListener("click", () => {
    if (!item.keepOpen) {
      close();
      item.onSelect?.();
      return;
    }
    const now = item.onSelect?.() || {};
    if (now.checked !== undefined) {
      el.setAttribute("aria-checked", String(!!now.checked));
      el.querySelector(".sty-menu-tick")?.replaceChildren(...(now.checked ? [icon("check", 16)] : []));
    }
    if (now.hint !== undefined) el.querySelector(".sty-menu-hint")?.replaceChildren(now.hint);
  });
  return el;
}

// showMenu(items, { anchor }) opens under a button; showMenu(items, { x, y }) at a point.
// onClose runs once when the menu goes away (the menu button uses it to turn back from an X).
// align "start" lines its left edge up with the anchor's, at least as wide (a select box's list).
// keepFocus leaves the focus where it is, so the keyboard stays up while the menu is used; columns: 2 lays the rows out in two.
export function showMenu(items, { anchor, x, y, onClose, align, keepFocus, columns } = {}) {
  closeMenu();
  const previous = document.activeElement;
  const el = h("div", { class: "sty-menu" + (columns === 2 ? " sty-menu--two-col" : ""), role: "menu" });
  const close = () => {
    if (open?.el !== el) return;
    open = null;
    el.remove();
    document.removeEventListener("pointerdown", away, true);
    document.removeEventListener("keydown", keys, true);
    if (!keepFocus) window.removeEventListener("resize", close);
    onClose?.();
    if (!keepFocus && previous && previous.isConnected) previous.focus({ preventScroll: true });
  };
  const away = (e) => { if (!el.contains(e.target) && !anchor?.contains(e.target)) close(); };
  const keys = (e) => {
    if (e.key === "Escape") { e.preventDefault(); close(); return; }
    if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
    const rows = [...el.querySelectorAll("button.sty-menu-item:not(:disabled)")].filter((b) => b.offsetParent !== null);
    if (!rows.length) return;
    e.preventDefault();
    const i = rows.indexOf(document.activeElement);
    rows[(i + (e.key === "ArrowDown" ? 1 : -1) + rows.length) % rows.length].focus();
  };
  // Keep the focus where it is: a tap on a row must not move it, and the window must not move the menu away.
  if (keepFocus) {
    el.addEventListener("pointerdown", (e) => e.preventDefault());
    el.addEventListener("mousedown", (e) => e.preventDefault());
  }
  for (const item of items) el.append(row(item, close));
  const r = anchor?.getBoundingClientRect();
  if (r && align === "start") el.style.minWidth = r.width + "px";
  document.body.append(el);
  // Place it, then pull it back inside the window.
  let left = r ? (align === "start" ? r.left : r.right - el.offsetWidth) : x;
  let top = r ? r.bottom + 6 : y;
  left = Math.max(8, Math.min(left, window.innerWidth - el.offsetWidth - 8));
  if (top + el.offsetHeight > window.innerHeight - 8) top = Math.max(8, (r ? r.top - 6 : y) - el.offsetHeight);
  el.style.left = left + "px";
  el.style.top = top + "px";
  open = { el, close };
  document.addEventListener("pointerdown", away, true);
  document.addEventListener("keydown", keys, true);
  if (!keepFocus) {
    window.addEventListener("resize", close);
    el.querySelector("button.sty-menu-item:not(:disabled)")?.focus({ preventScroll: true });
  }
  return close;
}
