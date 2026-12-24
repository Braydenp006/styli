// Updating the desktop app: the update page once for each new version, the progress after Update Now, and the lines in
// Settings, Desktop app. The checks and the work are in Go (core/internal/update); only the window has these routes.
import { api } from "./api.js";
import { h, setChildren } from "./dom.js";
import { showArtCard } from "./artcards.js";
import { showToast } from "./toast.js";

const get = () => api.get("/api/window/update");

const TOLD = "styli.update.failed"; // the version whose failure was said, so it is said once

/** Shows the update page when a new version is out, or says that one didn't start. Asked with the badges, away from notes. */
export async function offerUpdate() {
  if (document.querySelector("dialog[open]")) return;
  const s = await get().catch(() => null);
  if (!s) return;
  if (s.failed && localStorage.getItem(TOLD) !== s.failed) {
    localStorage.setItem(TOLD, s.failed);
    showToast(`Styli ${s.failed} didn't start, so version ${s.version} is back. Your notes are as they were.`);
  }
  if (s.offer && await showArtCard("update", installUpdate)) api.post("/api/window/update/offered", {}).catch(() => {}); // once: Settings keeps the button
}

const mb = (n) => (n / 1048576).toFixed(1);

/** What the progress line says, and how much of the bar is full. */
export function progress(s) {
  if (s.phase === "downloading") return { text: s.size ? `Downloading, ${mb(s.done)} of ${mb(s.size)} MB` : "Downloading…", part: s.size ? s.done / s.size : 0 };
  if (s.phase === "installing") return { text: "Checking and putting it in place…", part: 1 };
  return { text: "Saving your work and opening the new version…", part: 1 };
}

/** Update Now: downloads, checks and puts the new version in place, then the app closes and opens again. */
export async function installUpdate() {
  const bar = h("progress", { class: "sty-progress", max: "1", value: "0", "aria-label": "Update" });
  const line = h("p", { class: "dialog-text", role: "status" }, "Starting…");
  const close = h("button", { class: "sty-btn sty-btn--secondary", type: "button", hidden: true, onclick: () => dlg.close() }, "Close");
  const title = h("h2", { id: "update-title" }, "Updating Styli");
  const dlg = h("dialog", { class: "dialog", "aria-labelledby": "update-title" }, h("div", { class: "dialog-form" }, title, line, bar, h("div", { class: "dialog-actions" }, close)));
  let over = false;
  const stop = (why) => { over = true; title.textContent = "Styli wasn't updated"; line.textContent = why; bar.hidden = true; close.hidden = false; close.focus(); };
  dlg.addEventListener("cancel", (e) => { if (!over) e.preventDefault(); }); // it can't be stopped half way
  dlg.addEventListener("close", () => dlg.remove());
  document.body.append(dlg);
  dlg.showModal();
  try { await api.post("/api/window/update/install", {}); } catch (err) { return stop(err.message); }
  for (let started = false; !over;) {
    await new Promise((r) => setTimeout(r, 400));
    const s = await get().catch(() => null); // the app is closing
    if (!s) continue;
    if (s.phase) started = true;
    else if (s.error) return stop(sentence(s.error));
    else if (started) return dlg.close();
    else continue;
    const p = progress(s);
    if (line.textContent !== p.text) line.textContent = p.text;
    bar.value = p.part;
  }
}

const sentence = (s) => s[0].toUpperCase() + s.slice(1) + (/[.!?]$/.test(s) ? "" : ".");

/** The update lines of Settings, Desktop app, with its [toggle]; nothing where the window has no updater. */
export function updateLines(toggle) {
  const box = h("div", { class: "update-lines" });
  const draw = (s, said = "") => {
    const btn = (label, kind, run) => h("button", { class: `sty-btn sty-btn--${kind}`, type: "button", onclick: run }, label);
    const check = async (e) => {
      e.currentTarget.disabled = true;
      try { const now = await api.post("/api/window/update/check", {}); draw(now, now.available ? "" : "This is the newest version."); } catch (err) { draw(s, err.message); }
      box.querySelector("button")?.focus(); // the one pressed is drawn again
    };
    setChildren(box, h("div", { class: "setting" }, h("p", {}, h("strong", {}, `Styli ${s.version}`)),
      !s.supported ? h("p", { class: "sty-help" }, "This copy was built from the source, so it doesn't update itself.") : [
        s.available ? h("p", {}, `Version ${s.available} is out.`) : null,
        s.failed && s.failed === s.available ? h("p", { class: "sty-help" }, `It didn't start last time, so version ${s.version} was put back.`) : null,
        h("p", { class: "sty-help", role: "status" }, said),
        h("div", { class: "banner-actions" }, s.available ? btn("Update Now", "primary", installUpdate) : btn("Check now", "secondary", check))]),
      s.supported ? toggle(s.auto, "Check for updates", "Twice a day, Styli looks at its public release page on GitHub. Nothing about you or your notes is sent, and nothing is installed until you press Update Now.",
          (on) => api.put("/api/window/update", { auto: on }).then((now) => draw(now, "Saved."), (err) => draw(s, `Not saved: ${err.message}`))) : null);
  };
  get().then(draw, () => box.remove());
  return box;
}
