import test from 'node:test';
import assert from 'node:assert/strict';

import { mergeSmallTopics } from '../ui/static/js/nexustopics.js';

const edge = (a, b, score) => ({ a, b, score });

test('a lone topic folds into the topic it links to', () => {
  const topics = [0, 0, 0, 1, 1, 1, 2];
  const edges = [
    edge(0, 1, 0.9),
    edge(1, 2, 0.9),
    edge(0, 2, 0.9),
    edge(3, 4, 0.9),
    edge(4, 5, 0.9),
    edge(3, 5, 0.9),
    edge(6, 0, 0.9),
  ];

  assert.deepEqual(mergeSmallTopics(topics, edges, 2), [0, 0, 0, 1, 1, 1, 0]);
});

test('a small topic linked equally to two topics joins the lower one', () => {
  const topics = [0, 0, 0, 1, 1, 1, 2];
  const edges = [edge(6, 3, 0.5), edge(6, 0, 0.5)];

  assert.deepEqual(mergeSmallTopics(topics, edges, 3), [0, 0, 0, 1, 1, 1, 0]);
});

test('the strongest link wins over the weaker one', () => {
  const topics = [0, 0, 0, 1, 1, 1, 2, 2];
  const edges = [edge(6, 3, 0.9), edge(6, 0, 0.2)];

  assert.deepEqual(mergeSmallTopics(topics, edges, 3), [1, 1, 1, 0, 0, 0, 0, 0]);
});

test('a chain of small topics folds step by step into the big topic', () => {
  const topics = [0, 0, 0, 0, 1, 1, 2];
  const edges = [edge(6, 4, 0.5), edge(4, 0, 0.5)];

  assert.deepEqual(mergeSmallTopics(topics, edges, 4), [0, 0, 0, 0, 0, 0, 0]);
});

test('an isolated small topic stays and the result is renumbered by size', () => {
  const topics = [2, 2, -1, 0, 0, 0, 1, 1, 1];
  const edges = [edge(0, 1, 0.5)];

  assert.deepEqual(
    mergeSmallTopics(topics, edges, 3),
    [2, 2, -1, 0, 0, 0, 1, 1, 1],
  );
});

test('-1 notes stay alone, the input is untouched and minSize 1 only renumbers', () => {
  const topics = [0, -1, 0, 1];
  const edges = [edge(1, 0, 0.9), edge(1, 3, 0.9)];
  const before = topics.slice();

  assert.deepEqual(mergeSmallTopics(topics, edges, 2), [0, -1, 0, 1]);
  assert.deepEqual(topics, before);

  const loose = [1, 1, -1, 0];
  const looseBefore = loose.slice();

  assert.deepEqual(mergeSmallTopics(loose, [], 1), [0, 0, -1, 1]);
  assert.deepEqual(loose, looseBefore);
});
