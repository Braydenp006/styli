// The new folders the AI would make, asked at the top of the Tabularium: it never makes one without a yes.
import { api } from "./api.js";
import { h, setChildren } from "./dom.js";

// changed() runs after a yes, when a note has moved.
export function createFolderAsks(changed) {
  const said = h("p", { class: "fv-asks-status", role: "status", "aria-live": "polite" });
  const list = h("ul", { class: "fv-asks-list" });
  const element = h("section", { class: "fv-asks", hidden: true, "aria-label": "New folders the AI asks about" }, list, said);
  let seq = 0;

  async function load() {
    const mine = ++seq;
    const { asks = [] } = await api.get("/api/ai/folders").catch(() => ({})); // an older atrium: nothing is asked
    if (mine !== seq) return;
    setChildren(list, asks.map(row));
    element.hidden = !asks.length;
  }

  function row(a) {
    const answer = async (yes) => {
      for (const b of buttons) b.disabled = true;
      said.textContent = "";
      try {
        await api.post(`/api/ai/folders/${encodeURIComponent(a.id)}/${yes ? "accept" : "dismiss"}`);
      } catch (err) {
        said.textContent = err.message;
        for (const b of buttons) b.disabled = false;
        return;
      }
      if (yes) changed();
      await load();
    };
    const buttons = [
      h("button", { class: "sty-btn sty-btn--secondary", type: "button", "aria-label": `No, leave ${a.title} where it is`, onclick: () => answer(false) }, "No"),
      h("button", { class: "sty-btn sty-btn--primary", type: "button", "aria-label": `Yes, make the folder ${a.folder}`, onclick: () => answer(true) }, "Make it")];
    return h("li", { class: "fv-ask" }, h("p", {}, `Make a new folder “${a.folder}” for “${a.title}”?`), h("div", { class: "fv-ask-buttons" }, buttons));
  }

  return { element, load };
}
