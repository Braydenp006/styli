// Long-range repulsion for the Nexus layout: an exact O(n^2) sum and a
// Barnes-Hut approximation over a quadtree. Nodes are plain { x, y } objects;
// the force vectors are added to the fx / fy arrays given by the caller.

const MIN_CELL = 1e-3;
const MAX_DEPTH = 32;

function makeCell(x0, y0, size, depth) {
  return { x0, y0, size, depth, count: 0, cx: 0, cy: 0, single: -1, items: null, kids: null };
}

function splittable(c) {
  return c.size >= MIN_CELL && c.depth < MAX_DEPTH;
}

function split(c) {
  const half = c.size * 0.5;
  const kids = new Array(4);
  for (let k = 0; k < 4; k++) {
    kids[k] = makeCell(c.x0 + (k & 1 ? half : 0), c.y0 + (k & 2 ? half : 0), half, c.depth + 1);
  }
  c.kids = kids;
}

function kidOf(c, x, y) {
  const half = c.size * 0.5;
  return c.kids[(x >= c.x0 + half ? 1 : 0) | (y >= c.y0 + half ? 2 : 0)];
}

function inside(c, x, y) {
  return x >= c.x0 && x <= c.x0 + c.size && y >= c.y0 && y <= c.y0 + c.size;
}

// Insert node idx, subdividing down from c. A cell keeps at most one node
// unless it cannot be split any more, in which case it holds a bucket.
function place(c, xs, ys, idx) {
  for (;;) {
    if (c.items) {
      c.items.push(idx);
      return;
    }
    if (c.kids) {
      c = kidOf(c, xs[idx], ys[idx]);
      continue;
    }
    if (c.single < 0) {
      c.single = idx;
      return;
    }
    if (!splittable(c)) {
      c.items = [c.single, idx];
      c.single = -1;
      return;
    }
    const prev = c.single;
    c.single = -1;
    split(c);
    place(kidOf(c, xs[prev], ys[prev]), xs, ys, prev);
  }
}

// Fill in count and centre of mass for every cell.
function aggregate(c, xs, ys) {
  if (c.items) {
    const items = c.items;
    let sx = 0;
    let sy = 0;
    for (let m = 0; m < items.length; m++) {
      sx += xs[items[m]];
      sy += ys[items[m]];
    }
    c.count = items.length;
    c.cx = sx / c.count;
    c.cy = sy / c.count;
    return;
  }
  if (c.single >= 0) {
    c.count = 1;
    c.cx = xs[c.single];
    c.cy = ys[c.single];
    return;
  }
  let sx = 0;
  let sy = 0;
  let n = 0;
  if (c.kids) {
    for (let k = 0; k < 4; k++) {
      const kid = c.kids[k];
      aggregate(kid, xs, ys);
      sx += kid.cx * kid.count;
      sy += kid.cy * kid.count;
      n += kid.count;
    }
  }
  c.count = n;
  c.cx = n ? sx / n : 0;
  c.cy = n ? sy / n : 0;
}

function pair(acc, strength, dx, dy, d2, iLess) {
  if (d2 < 1) {
    d2 = 1;
    if (dx === 0 && dy === 0) {
      dx = iLess ? -1 : 1;
      dy = 0;
    }
  }
  acc.x += (strength * dx) / d2;
  acc.y += (strength * dy) / d2;
}

function bulk(acc, weight, dx, dy, d2, i) {
  if (d2 < 1) {
    d2 = 1;
    if (dx === 0 && dy === 0) {
      dx = i & 1 ? -1 : 1;
      dy = 0;
    }
  }
  acc.x += (weight * dx) / d2;
  acc.y += (weight * dy) / d2;
}

function visit(c, i, xi, yi, strength, theta2, xs, ys, acc) {
  if (c.count === 0) return;
  if (c.kids) {
    if (!inside(c, xi, yi)) {
      const dx = xi - c.cx;
      const dy = yi - c.cy;
      const d2 = dx * dx + dy * dy;
      if (c.size * c.size < theta2 * d2) {
        bulk(acc, strength * c.count, dx, dy, d2, i);
        return;
      }
    }
    for (let k = 0; k < 4; k++) visit(c.kids[k], i, xi, yi, strength, theta2, xs, ys, acc);
    return;
  }
  if (c.items) {
    const items = c.items;
    for (let m = 0; m < items.length; m++) {
      const j = items[m];
      if (j === i) continue;
      const dx = xi - xs[j];
      const dy = yi - ys[j];
      pair(acc, strength, dx, dy, dx * dx + dy * dy, i < j);
    }
    return;
  }
  const j = c.single;
  if (j < 0 || j === i) return;
  const dx = xi - xs[j];
  const dy = yi - ys[j];
  pair(acc, strength, dx, dy, dx * dx + dy * dy, i < j);
}

// Every ordered pair, added straight into fx / fy. O(n^2).
export function repelExact(nodes, strength, fx, fy) {
  const n = nodes.length;
  for (let i = 0; i < n; i++) {
    const xi = nodes[i].x;
    const yi = nodes[i].y;
    let ax = 0;
    let ay = 0;
    for (let j = 0; j < n; j++) {
      if (j === i) continue;
      let dx = xi - nodes[j].x;
      let dy = yi - nodes[j].y;
      let d2 = dx * dx + dy * dy;
      if (d2 < 1) {
        d2 = 1;
        if (dx === 0 && dy === 0) {
          dx = i < j ? -1 : 1;
          dy = 0;
        }
      }
      ax += (strength * dx) / d2;
      ay += (strength * dy) / d2;
    }
    fx[i] += ax;
    fy[i] += ay;
  }
}

// Barnes-Hut approximation: far cells act as one point of their total weight.
export function repelQuad(nodes, strength, theta, fx, fy) {
  const n = nodes.length;
  if (n === 0) return;

  const xs = new Float64Array(n);
  const ys = new Float64Array(n);
  let minX = Infinity;
  let minY = Infinity;
  let maxX = -Infinity;
  let maxY = -Infinity;
  for (let i = 0; i < n; i++) {
    const x = nodes[i].x;
    const y = nodes[i].y;
    xs[i] = x;
    ys[i] = y;
    if (x < minX) minX = x;
    if (x > maxX) maxX = x;
    if (y < minY) minY = y;
    if (y > maxY) maxY = y;
  }

  const root = makeCell(minX, minY, Math.max(maxX - minX, maxY - minY), 0);
  for (let i = 0; i < n; i++) place(root, xs, ys, i);
  aggregate(root, xs, ys);

  const theta2 = theta * theta;
  const acc = { x: 0, y: 0 };
  for (let i = 0; i < n; i++) {
    acc.x = 0;
    acc.y = 0;
    visit(root, i, xs[i], ys[i], strength, theta2, xs, ys, acc);
    fx[i] += acc.x;
    fy[i] += acc.y;
  }
}
