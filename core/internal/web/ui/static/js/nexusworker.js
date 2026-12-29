// Settles a Nexus map off the page's thread, so the app stays smooth and the map is ready when opened.
// In: { id, count, seeds, topics, start, fixed, steps }: start (x, y of each note in turn) and fixed (1 for a
// pinned note) are null for a whole new layout. Out: { id, xy }, the settled x, y of each note in turn.
// In: { find, nodes, seeds }: Out: { topics }, the topic of each note in turn, for a map big enough to work out here.
import { initLayout, settleSome, settleSteps, findTopics } from "./nexuslayout.js";

self.onmessage = ({ data }) => {
  if (data.find) {
    self.postMessage({ topics: findTopics(data.nodes, data.seeds, 1) });
    return;
  }
  const { id, count, seeds, topics, start, fixed, steps } = data;
  const state = initLayout(count, seeds, 1, topics);
  if (start) {
    state.nodes.forEach((nd, i) => {
      nd.x = start[2 * i];
      nd.y = start[2 * i + 1];
      nd.fixed = !!(fixed && fixed[i]);
    });
  }
  const total = steps || settleSteps(count);
  settleSome(state, 0, total, total);
  const xy = new Float64Array(count * 2);
  state.nodes.forEach((nd, i) => {
    xy[2 * i] = nd.x;
    xy[2 * i + 1] = nd.y;
  });
  self.postMessage({ id, xy }, [xy.buffer]);
};
