import test from 'node:test';
import assert from 'node:assert/strict';

import { repelExact, repelQuad } from '../ui/static/js/nexusquad.js';

function mulberry32(seed) {
  let a = seed >>> 0;
  return function random() {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

function randomNodes(n, box, seed) {
  const rnd = mulberry32(seed);
  const nodes = new Array(n);
  for (let i = 0; i < n; i++) {
    nodes[i] = { x: (rnd() - 0.5) * box, y: (rnd() - 0.5) * box };
  }
  return nodes;
}

function exact(nodes, strength) {
  const fx = new Float64Array(nodes.length);
  const fy = new Float64Array(nodes.length);
  repelExact(nodes, strength, fx, fy);
  return { fx, fy };
}

function quad(nodes, strength, theta) {
  const fx = new Float64Array(nodes.length);
  const fy = new Float64Array(nodes.length);
  repelQuad(nodes, strength, theta, fx, fy);
  return { fx, fy };
}

test('theta 0 reproduces the exact sum', () => {
  const nodes = randomNodes(200, 2000, 1);
  const want = exact(nodes, 1);
  const got = quad(nodes, 1, 0);
  for (let i = 0; i < nodes.length; i++) {
    assert.ok(Math.abs(want.fx[i] - got.fx[i]) <= 1e-9, `fx[${i}] ${want.fx[i]} vs ${got.fx[i]}`);
    assert.ok(Math.abs(want.fy[i] - got.fy[i]) <= 1e-9, `fy[${i}] ${want.fy[i]} vs ${got.fy[i]}`);
  }
});

test('theta 0.8 is within 5% for at least 95% of the nodes', () => {
  const nodes = randomNodes(400, 2000, 2);
  const want = exact(nodes, 1);
  const got = quad(nodes, 1, 0.8);
  let close = 0;
  for (let i = 0; i < nodes.length; i++) {
    const err = Math.hypot(got.fx[i] - want.fx[i], got.fy[i] - want.fy[i]);
    const len = Math.hypot(want.fx[i], want.fy[i]);
    if (err <= 0.05 * len + 1e-12) close++;
  }
  assert.ok(close >= 0.95 * nodes.length, `${close} of ${nodes.length} nodes within 5%`);
});

// Each group is a thin column, so the forces inside a group cancel in x: what
// is left of fx is the pull of the other group, which must point outwards.
test('two distant groups push each other apart', () => {
  const rnd = mulberry32(3);
  const nodes = [];
  for (let i = 0; i < 50; i++) {
    const y = -49 + 2 * i;
    nodes.push({ x: -1000 + (rnd() - 0.5) * 0.002, y });
  }
  for (let i = 0; i < 50; i++) {
    const y = -49 + 2 * i;
    nodes.push({ x: 1000 + (rnd() - 0.5) * 0.002, y });
  }

  const want = exact(nodes, 1);
  const got = quad(nodes, 1, 0.8);
  for (let i = 0; i < 50; i++) {
    assert.ok(want.fx[i] < 0, `exact fx[${i}] = ${want.fx[i]}`);
    assert.ok(got.fx[i] < 0, `quad fx[${i}] = ${got.fx[i]}`);
  }
});

test('coincident nodes give finite, non-zero forces', () => {
  const nodes = [];
  for (let i = 0; i < 20; i++) nodes.push({ x: 7, y: -3 });

  for (const got of [exact(nodes, 1), quad(nodes, 1, 0.8), quad(nodes, 1, 0)]) {
    let nonZero = 0;
    for (let i = 0; i < nodes.length; i++) {
      assert.ok(Number.isFinite(got.fx[i]), `fx[${i}] = ${got.fx[i]}`);
      assert.ok(Number.isFinite(got.fy[i]), `fy[${i}] = ${got.fy[i]}`);
      if (got.fx[i] !== 0 || got.fy[i] !== 0) nonZero++;
    }
    assert.ok(nonZero > 0, 'all forces are zero');
  }
});

test('empty input is a no-op', () => {
  const fx = new Float64Array(0);
  const fy = new Float64Array(0);
  repelExact([], 1, fx, fy);
  repelQuad([], 1, 0.8, fx, fy);
  assert.equal(fx.length, 0);
});

test('1500 nodes are laid out quickly', () => {
  const nodes = randomNodes(1500, 2000, 5);
  const fx = new Float64Array(nodes.length);
  const fy = new Float64Array(nodes.length);
  const times = [];
  for (let k = 0; k < 15; k++) {
    fx.fill(0);
    fy.fill(0);
    const t0 = process.hrtime.bigint();
    repelQuad(nodes, 1, 0.8, fx, fy);
    times.push(Number(process.hrtime.bigint() - t0) / 1e6);
  }
  times.sort((a, b) => a - b);
  assert.ok(times[7] < 6, `median ${times[7].toFixed(2)} ms`);
});
