// Works a Nexus map's topics out where the page does not have to wait for them: a small map on the page itself,
// which is sooner than a worker takes to start, and a big one on the worker's thread. Either way the caller gets
// the same answer, and never a rejection, because a map with no topics is worse than a slow one.
import { findTopics } from "./nexuslayout.js";

export const FEW = 300; // below this the page does it itself, sooner than a worker starts

export function topicsOff(nodes, seeds, make = () => new Worker(new URL("./nexusworker.js", import.meta.url), { type: "module" })) {
  return new Promise((resolve) => {
    const direct = () => findTopics(nodes, seeds, 1);
    if (!Array.isArray(nodes) || nodes.length < FEW) {
      resolve(direct());
      return;
    }
    let worker = null;
    let done = false;
    const off = () => {
      const w = worker;
      worker = null;
      if (!w) return;
      try {
        w.terminate();
      } catch {
        // it may already be gone
      }
    };
    const settle = (found) => {
      if (done) return;
      done = true;
      resolve(found);
    };
    try {
      worker = make();
    } catch {
      settle(direct()); // no worker: the page does it after all
      return;
    }
    if (!worker) {
      settle(direct());
      return;
    }
    worker.onmessage = ({ data }) => {
      const found = data?.topics;
      off();
      settle(found);
    };
    worker.onerror = () => {
      off();
      settle(direct());
    };
    worker.postMessage({ find: true, nodes: nodes.map((n) => ({ id: n.id })), seeds });
  });
}
