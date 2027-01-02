// A tiny helper for building elements without innerHTML, so text from notes,
// file names and the server can never turn into markup.
//
//   h("a", { class: "sty-nav-item", href: "#/trash" }, "Trash")
//   h("button", { onclick: save }, "Save")
export function h(tag, props = {}, ...children) {
  const el = document.createElement(tag);
  for (const [key, value] of Object.entries(props || {})) {
    if (value === false || value == null) continue;
    if (key.startsWith("on") && typeof value === "function") {
      el.addEventListener(key.slice(2), value);
    } else if (key === "class") {
      el.className = value;
    } else if (value === true) {
      el.setAttribute(key, "");
    } else {
      el.setAttribute(key, String(value));
    }
  }
  append(el, children);
  return el;
}

function append(el, children) {
  for (const child of children.flat(Infinity)) {
    if (child == null || child === false) continue;
    el.append(child instanceof Node ? child : document.createTextNode(String(child)));
  }
}

// Replace everything inside el.
export function setChildren(el, ...children) {
  el.replaceChildren();
  append(el, children);
}

// Grey bars in the place of words: [text] is only as long as the words that come, and wraps where they will.
export const words = (text) => h("span", { class: "sk-words" }, text);
const NAMES = ["Lecture notes", "Ideas", "Meeting with the team", "Reading list", "Plans"]; // as long as real names are
export const nameAt = (i) => words(NAMES[i % NAMES.length]);

// Stand-ins for [n] things while they load: make(i) draws one with the classes of the real one and bars for its words,
// so it lies exactly where the real one lands. A screen reader hears "Loading" and nothing of the drawing.
export const skeletons = (n, make) => Array.from({ length: n }, (_, i) => skeleton(make(i), i > 0));
export function skeleton(el, silent = false) {
  el.classList.add("is-skeleton");
  el.inert = true; // nothing in it can be pressed or tabbed to
  el.setAttribute("aria-hidden", "true");
  return silent ? el : [h("span", { class: "sr-only", role: "status" }, "Loading"), el];
}
