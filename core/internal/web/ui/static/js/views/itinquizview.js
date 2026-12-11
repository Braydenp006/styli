// The quiz dialog: a few questions the reader writes on a path's stops, one at
// a time. A new set every time; nothing about it is saved but the last score,
// on this device (itinquiz.js). `stop` is the stop's note ID, or END for the
// whole path. `titleOf(id)` names a stop for the link under each answer.
import { api, ApiError } from "../api.js";
import { h, setChildren } from "../dom.js";
import { href } from "../router.js";
import { quizRun, scores } from "../itinquiz.js";

const LETTERS = ["A", "B", "C", "D"];

export function openQuiz({ pathId, stop, notes, focus, heading, titleOf, onDone }) {
  const titleId = "itin-quiz-title";
  const content = h("div", { class: "itin-quiz-body", "aria-live": "polite" });
  const close = h("button", { class: "sty-btn sty-btn--ghost", type: "button", onclick: () => dlg.close() }, "Close");
  const dlg = h("dialog", { class: "dialog itin-quiz", "aria-labelledby": titleId },
    h("div", { class: "dialog-form" },
      h("h2", { id: titleId }, heading),
      content,
      h("div", { class: "dialog-actions" }, close)));
  let seq = 0; // a late answer for a dialog already closed or restarted is dropped
  dlg.addEventListener("close", () => { seq++; dlg.remove(); onDone?.(); });
  document.body.append(dlg);
  dlg.showModal();
  start();

  async function start() {
    const mine = ++seq;
    setChildren(content, h("p", { class: "dialog-text" }, "Writing your questions…"));
    try {
      const r = await api.post("/api/itineraria/quiz", { notes, focus });
      if (mine !== seq) return;
      if (!r.questions?.length) throw new Error("none");
      ask(quizRun(r.questions), r.skip || []);
    } catch (err) {
      if (mine !== seq) return;
      setChildren(content,
        h("p", { class: "dialog-error", role: "alert" }, err instanceof ApiError ? err.message : "Something went wrong."),
        h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: start }, "Try again"));
    }
  }

  function ask(run, skip) {
    if (run.done) { finish(run, skip); return; }
    const q = run.question;
    const why = h("div", { class: "itin-quiz-why" });
    const next = h("button", {
      class: "sty-btn sty-btn--primary", type: "button", hidden: true,
      onclick: () => { run.next(); ask(run, skip); },
    }, run.at === run.of - 1 ? "See my score" : "Next question");
    const choices = q.choices.map((text, c) => h("button", {
      class: "sty-btn sty-btn--secondary itin-quiz-choice", type: "button",
      onclick: () => {
        const right = run.pick(c);
        if (right === null) return;
        choices.forEach((b, k) => {
          b.disabled = true;
          if (k === q.answer) b.classList.add("is-right");
          else if (k === c) b.classList.add("is-wrong");
        });
        const title = q.note ? titleOf(q.note) : "";
        setChildren(why,
          h("p", { class: right ? "itin-quiz-mark is-right" : "itin-quiz-mark is-wrong" },
            right ? "Right." : `Not quite. The answer is ${LETTERS[q.answer]}.`),
          q.why ? h("p", {}, q.why) : null,
          title ? h("a", { href: href.note(q.note), onclick: () => dlg.close() }, `Read ${title}`) : null);
        next.hidden = false;
        next.focus();
      },
    }, h("span", { class: "itin-quiz-letter" }, LETTERS[c]), text));
    setChildren(content,
      h("p", { class: "itin-quiz-count" }, `Question ${run.at + 1} of ${run.of}`),
      h("p", { class: "itin-quiz-question" }, q.question),
      h("div", { class: "itin-quiz-choices" }, ...choices),
      why, next);
    choices[0]?.focus();
  }

  function finish(run, skip) {
    scores().set(pathId, stop, run.right, run.of);
    const left = skip.map(titleOf).filter(Boolean);
    setChildren(content,
      h("p", { class: "itin-quiz-score" }, `You got ${run.right} of ${run.of}.`),
      left.length ? h("p", { class: "dialog-text" }, `Left out because they are locked or empty: ${left.join(", ")}.`) : null,
      h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: start }, "New questions"));
    content.querySelector("button")?.focus();
  }
}
