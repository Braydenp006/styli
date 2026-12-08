// Notes near the mouse lean gently away from it and ease back when it moves on, so the map feels slightly alive.
// Only the drawing moves: the layout's own positions are never changed. Everything is in screen pixels.

export const LEAN_RADIUS = 90; // how far from the mouse notes feel it
export const LEAN_MAX = 6; // the most a note moves, right beside the mouse
export const LEAN_EASE = 9; // how quickly a note follows (per second); higher is snappier

// How far a note at (px, py) wants to lean with the mouse at (mx, my): away from it, strongest close by, none past
// the radius. mx null means no mouse on the map.
export function leanTarget(px, py, mx, my, radius = LEAN_RADIUS, max = LEAN_MAX) {
  if (mx == null || my == null) return { x: 0, y: 0 };
  const dx = px - mx;
  const dy = py - my;
  const d = Math.hypot(dx, dy);
  if (d >= radius) return { x: 0, y: 0 };
  if (d < 0.5) return { x: 0, y: -max }; // right under the mouse: up, so it never divides by zero
  const s = max * (1 - d / radius) ** 2;
  return { x: (dx / d) * s, y: (dy / d) * s };
}

// Moves off (a { x, y } lean, changed in place) towards target over dt seconds, easing without overshoot.
export function stepLean(off, target, dt, ease = LEAN_EASE) {
  const k = 1 - Math.exp(-ease * Math.max(dt, 0));
  off.x += (target.x - off.x) * k;
  off.y += (target.y - off.y) * k;
  return off;
}
