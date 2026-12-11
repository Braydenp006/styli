// Atrium lock: the screen over the desktop window while it is locked. The app
// underneath is hidden and made inert, not thrown away, so a note being
// written comes back as it was, and its waiting save goes through on unlock.
import { api, ApiError } from "../api.js";
import { h } from "../dom.js";
import { quitApp } from "../desktopapp.js";

let screen = null; // the lock screen while it shows

// watchWindowLock shows the lock screen whenever the window locks. If it is
// locked now, it waits for the unlock before the app loads. On a device, or
// an atrium without the lock, it does nothing.
export async function watchWindowLock(root) {
  let state;
  try {
    state = await rawLockState();
  } catch {
    return; // no atrium lock here
  }
  window.addEventListener("styli:window-locked", () => showLock(root));
  if (state.locked) {
    showLock(root);
    await new Promise((resolve) => window.addEventListener("styli:window-unlocked", resolve, { once: true }));
  }
}

// rawLockState asks without api.js's waiting, which would wait for ever
// here. It throws when the window has no atrium lock.
async function rawLockState() {
  const res = await fetch("/api/window/lock");
  if (!res.ok) throw new Error("no atrium lock");
  return res.json();
}

function showLock(root) {
  if (screen) return;
  root.hidden = true;
  root.inert = true;
  const pwId = "window-lock-password";
  const errorId = "window-lock-error";
  const input = h("input", { class: "sty-input", id: pwId, type: "password", autocomplete: "current-password",
    required: true, "aria-describedby": `${pwId}-help ${errorId}` });
  const error = h("p", { class: "field-error", id: errorId, role: "alert", hidden: true });
  const submit = h("button", { class: "sty-btn sty-btn--primary", type: "submit" }, "Unlock");
  const form = h("form", { class: "signin-form", novalidate: true, onsubmit: async (e) => {
    e.preventDefault();
    error.hidden = true;
    input.removeAttribute("aria-invalid");
    submit.disabled = true;
    try {
      await api.post("/api/window/unlock", { password: input.value });
      hideLock(root);
    } catch (err) {
      submit.disabled = false;
      error.textContent = err instanceof ApiError ? err.message : "Something went wrong.";
      error.hidden = false;
      if (err.code === "wrong_password") {
        input.setAttribute("aria-invalid", "true");
        input.select();
      }
      input.focus();
    }
  } },
  h("input", { type: "text", name: "username", autocomplete: "username", value: "Styli atrium", hidden: true, tabindex: "-1" }),
  h("label", { class: "sty-field", for: pwId },
    h("span", {}, "Your atrium's password"),
    input,
    h("span", { class: "sty-help", id: `${pwId}-help` }, "Forgotten it? Quit Styli, then start it with ", h("code", {}, "--clear-password"), ". That removes the password and turns this lock off.")),
  error,
  h("div", { class: "banner-actions" },
    h("button", { class: "sty-btn", type: "button", onclick: quitApp }, "Quit Styli"),
    submit));
  screen = h("main", { class: "signin window-lock", tabindex: "-1" },
    h("div", { class: "signin-card dash-card" },
      h("div", { class: "signin-brand", "aria-hidden": "true" },
        h("picture", {},
          h("source", { srcset: "/static/img/styli-mark-dark-bg.svg", media: "(prefers-color-scheme: dark)" }),
          h("img", { src: "/static/img/styli-mark-light-bg.svg", alt: "", width: "32", height: "32" })),
        h("span", {}, "STYLI")),
      h("h1", { class: "signin-title" }, "Styli is locked"),
      h("p", { class: "hint" }, "Your notes keep syncing while it's locked."),
      form));
  document.body.append(screen);
  document.title = "Locked · Styli";
  input.focus();
}

function hideLock(root) {
  screen?.remove();
  screen = null;
  root.hidden = false;
  root.inert = false;
  document.title = "Styli";
  window.dispatchEvent(new CustomEvent("styli:window-unlocked"));
}
