// Follows the caret while the person types: CodeMirror scrolls only its own scroller, and here the scroller is
// sized to its content — the page around the editor is what scrolls (the editor page's #scroll, the web UI's
// note view). After each change or cursor move, every ancestor that scrolls is scrolled so the caret line stays
// on screen, the visible bottom being the visual viewport's (the on-screen keyboard takes its height out of it).
// A second pass runs after the frame: on iOS the keyboard's arrival moves the page around the view while the
// synchronous pass runs, and the settled geometry is the one the caret must be visible in. The padding the caret
// keeps from the edge is exported (CARET_PAD) so the tests follow its tuning.

const PAD = 80; // the caret keeps this much clear of the edge, so Enter leaves a few lines below before the next follow

export const CARET_PAD = PAD;

export function followCaret(u) {
  if (!(u.docChanged || u.selectionSet)) return;
  move(u.view);
  requestAnimationFrame(() => move(u.view));
}

// Scrolls every scrollable ancestor of the editor so the caret is on screen. Returns true if something moved.
export function move(view) {
  const at = view.coordsAtPos(view.state.selection.main.head);
  if (!at) return false;
  let any = false;
  let el = view.contentDOM.parentElement;
  while (el && el !== document.body) {
    if (/(auto|scroll)/.test(getComputedStyle(el).overflowY) && el.scrollHeight > el.clientHeight + 1) {
      const r = el.getBoundingClientRect();
      const vv = window.visualViewport;
      const bottom = Math.min(r.bottom, vv ? vv.height + vv.offsetTop : window.innerHeight);
      if (at.bottom > bottom - PAD) { el.scrollTop += at.bottom - (bottom - PAD); any = true; }
      else if (at.top < r.top + PAD) { el.scrollTop -= r.top + PAD - at.top; any = true; }
    }
    el = el.parentElement;
  }
  return any;
}
