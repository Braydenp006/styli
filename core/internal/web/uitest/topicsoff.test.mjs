// The topics a big Nexus map works out off the page's thread (topicsoff.js), tried with a stand-in for the worker
// so nothing here needs a browser.
import test from "node:test";
import assert from "node:assert/strict";
import { topicsOff, FEW } from "../ui/static/js/topicsoff.js";
import { findTopics } from "../ui/static/js/nexuslayout.js";

// A map of n notes in a chain, with a few longer links so the topics are not just one long run.
function graph(n) {
  const nodes = Array.from({ length: n }, (_, i) => ({ id: i, title: `note ${i}`, folder: "work" }));
  const seeds = [];
  for (let i = 0; i + 1 < n; i++) seeds.push({ a: i, b: i + 1, score: 0.4 + (i % 3) * 0.2 });
  for (let i = 0; i + 4 < n; i += 7) seeds.push({ a: i, b: i + 4, score: 0.9 });
  return { nodes, seeds };
}

// Stands in for a Worker: onmessage is the page's, postMessage is the thread's.
function fake(onPost) {
  const calls = { posts: [], terminated: 0 };
  const worker = {
    onmessage: null,
    onerror: null,
    terminate() {
      calls.terminated++;
    },
    postMessage(msg) {
      calls.posts.push(msg);
      onPost(msg, worker);
    },
  };
  return { worker, calls };
}

test("a map below FEW is worked out on the page, and no worker is made", async () => {
  const { nodes, seeds } = graph(FEW - 1);
  let made = 0;
  const found = await topicsOff(nodes, seeds, () => {
    made++;
    throw new Error("no worker needed");
  });
  assert.equal(made, 0);
  assert.deepEqual(found, findTopics(nodes, seeds, 1));
});

test("a big map posts once, with only the ids, and the worker's answer comes back", async () => {
  const { nodes, seeds } = graph(400);
  const answer = [0, 0, 1, -1];
  const { worker, calls } = fake((_msg, w) => w.onmessage({ data: { topics: answer } }));
  const found = await topicsOff(nodes, seeds, () => worker);
  assert.equal(calls.posts.length, 1);
  assert.deepEqual(calls.posts[0], { find: true, nodes: nodes.map((n) => ({ id: n.id })), seeds });
  assert.deepEqual(found, answer);
  assert.equal(calls.terminated, 1);
});

test("the worker working the topics out for real gives what the page itself gives", async () => {
  const { nodes, seeds } = graph(400);
  const { worker } = fake((msg, w) => w.onmessage({ data: { topics: findTopics(msg.nodes, msg.seeds, 1) } }));
  assert.deepEqual(await topicsOff(nodes, seeds, () => worker), findTopics(nodes, seeds, 1));
});

test("a worker that cannot be made leaves the page to do the topics", async () => {
  const { nodes, seeds } = graph(400);
  const found = await topicsOff(nodes, seeds, () => {
    throw new Error("workers are not allowed here");
  });
  assert.deepEqual(found, findTopics(nodes, seeds, 1));
});

test("a worker that fails is stopped, and the page does the topics", async () => {
  const { nodes, seeds } = graph(400);
  const { worker, calls } = fake((_msg, w) => w.onerror(new Error("the thread died")));
  const found = await topicsOff(nodes, seeds, () => worker);
  assert.deepEqual(found, findTopics(nodes, seeds, 1));
  assert.equal(calls.terminated, 1);
});
