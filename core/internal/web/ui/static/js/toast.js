import { h } from "./dom.js";

let region = null;

// A short message at the top of the screen, optionally with one action
// (for example Undo). Swipe up to dismiss. Screen readers hear it through the live region.
export function showToast(message, { actionLabel, onAction, ms = 8000 } = {}) {
  if (!region) {
    region = h("div", { class: "toast-region", role: "status", "aria-live": "polite" });
    document.body.append(region);
  }
  const toast = h("div", { class: "toast" }, h("span", {}, message));
  const remove = () => toast.remove();
  if (actionLabel) {
    toast.append(h("button", { class: "sty-btn sty-btn--ghost", type: "button", onclick: () => { remove(); onAction?.(); } }, actionLabel));
  }
  // Swipe up to dismiss
  let startY = null;
  toast.addEventListener("pointerdown", (e) => { if (!e.target.closest("button")) startY = e.clientY; });
  toast.addEventListener("pointermove", (e) => {
    if (startY === null) return;
    const dy = e.clientY - startY;
    if (dy < 0) toast.style.transform = `translateY(${dy}px)`;
  });
  const endSwipe = (e) => {
    if (startY === null) return;
    const dy = e.clientY - startY;
    startY = null;
    if (dy < -24) remove();
    else toast.style.transform = "";
  };
  toast.addEventListener("pointerup", endSwipe);
  toast.addEventListener("pointercancel", () => { startY = null; toast.style.transform = ""; });
  region.append(toast);
  setTimeout(remove, ms);
}
