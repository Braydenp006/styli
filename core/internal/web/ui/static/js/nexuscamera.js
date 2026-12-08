// Pure camera maths for the Nexus canvas. A view is { scale, x, y } and draws a
// world point (wx, wy) at screen (width/2 + x + wx*scale, height/2 + y + wy*scale),
// so x and y are the world offset of the screen centre. No DOM, no imports.

// Focus animations run a little under the label fade so the label lands with the view.
export const FOCUS_MS = 650;
export const LABEL_MS = 220;

// Cubic ease-in-out. Values outside 0..1 are clamped so a tween can be driven
// past its ends without overshooting.
export function easeInOut(t) {
  const c = t <= 0 ? 0 : t >= 1 ? 1 : t;
  return c < 0.5 ? 4 * c * c * c : 1 - (-2 * c + 2) ** 3 / 2;
}

// Tweens between two views. The scale moves geometrically so a zoom feels even
// all the way through, and the world point under the screen centre moves in a
// straight line, which keeps the pan linear in world space.
export function tweenView(from, to, t) {
  const e = easeInOut(t);
  if (e <= 0) return { scale: from.scale, x: from.x, y: from.y };
  if (e >= 1) return { scale: to.scale, x: to.x, y: to.y };
  const scale = from.scale * (to.scale / from.scale) ** e;
  const fromX = -from.x / from.scale;
  const fromY = -from.y / from.scale;
  const toX = -to.x / to.scale;
  const toY = -to.y / to.scale;
  const cx = fromX + (toX - fromX) * e;
  const cy = fromY + (toY - fromY) * e;
  return { scale, x: -cx * scale, y: -cy * scale };
}

// The view that puts world point { x, y } at `scale`, `offsetX` pixels left of
// the screen centre.
export function focusView(point, scale, offsetX = 0) {
  return { scale, x: -offsetX - point.x * scale, y: -point.y * scale };
}
