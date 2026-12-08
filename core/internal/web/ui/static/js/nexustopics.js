// Topic merging for the Nexus graph. Pure data helpers, no imports.

const MIN_WEIGHT = 0.05;

function linkWeight(score) {
  const value = Number(score);
  if (!Number.isFinite(value)) return MIN_WEIGHT;
  return Math.max(Math.min(Math.max(value, 0), 1), MIN_WEIGHT);
}

function pairKey(a, b) {
  return a < b ? `${a}|${b}` : `${b}|${a}`;
}

function splitKey(key) {
  const cut = key.indexOf('|');
  return [Number(key.slice(0, cut)), Number(key.slice(cut + 1))];
}

export function mergeSmallTopics(topics, edges, minSize) {
  const noteCount = topics.length;
  const groups = new Map();
  for (let note = 0; note < noteCount; note += 1) {
    const topic = topics[note];
    if (topic === -1) continue;
    const list = groups.get(topic);
    if (list) list.push(note);
    else groups.set(topic, [note]);
  }

  const weights = new Map();
  for (const edge of edges || []) {
    if (!edge) continue;
    const a = edge.a;
    const b = edge.b;
    if (!Number.isInteger(a) || !Number.isInteger(b)) continue;
    if (a < 0 || a >= noteCount || b < 0 || b >= noteCount || a === b) continue;
    const topicA = topics[a];
    const topicB = topics[b];
    if (topicA === -1 || topicB === -1 || topicA === topicB) continue;
    const key = pairKey(topicA, topicB);
    weights.set(key, (weights.get(key) || 0) + linkWeight(edge.score));
  }

  const neighbours = () => {
    const map = new Map();
    for (const [key, weight] of weights) {
      const [x, y] = splitKey(key);
      if (!groups.has(x) || !groups.has(y)) continue;
      if (!map.has(x)) map.set(x, new Map());
      if (!map.has(y)) map.set(y, new Map());
      map.get(x).set(y, weight);
      map.get(y).set(x, weight);
    }
    return map;
  };

  while (true) {
    const adjacent = neighbours();
    let source = -1;
    let sourceSize = 0;
    for (const [topic, list] of groups) {
      if (list.length >= minSize) continue;
      if (!adjacent.has(topic)) continue;
      const tied = source !== -1 && list.length === sourceSize && topic > source;
      if (source === -1 || list.length < sourceSize || tied) {
        source = topic;
        sourceSize = list.length;
      }
    }
    if (source === -1) break;

    let target = -1;
    let bestWeight = -1;
    for (const [other, weight] of adjacent.get(source)) {
      const tied = target !== -1 && weight === bestWeight && other < target;
      if (target === -1 || weight > bestWeight || tied) {
        target = other;
        bestWeight = weight;
      }
    }
    if (target === -1) break;

    const moved = groups.get(source);
    const kept = groups.get(target);
    groups.delete(source);
    kept.push(...moved);
    kept.sort((left, right) => left - right);

    for (const key of [...weights.keys()]) {
      const [x, y] = splitKey(key);
      if (x !== source && y !== source) continue;
      const other = x === source ? y : x;
      const weight = weights.get(key);
      weights.delete(key);
      if (other === target) continue;
      const key2 = pairKey(target, other);
      weights.set(key2, (weights.get(key2) || 0) + weight);
    }
  }

  const order = [...groups.entries()].map(([topic, list]) => ({
    topic,
    size: list.length,
    first: list[0],
  }));
  order.sort((left, right) => right.size - left.size || left.first - right.first);

  const renumbered = new Map();
  order.forEach((entry, index) => renumbered.set(entry.topic, index));

  const result = new Array(noteCount).fill(-1);
  for (const [topic, list] of groups) {
    const value = renumbered.get(topic);
    for (const note of list) result[note] = value;
  }
  return result;
}
