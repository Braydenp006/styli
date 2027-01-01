// The first thing the page runs: it decides between signing in and the app.
// The atrium's web UI is for trusted browsers only; the page itself holds no
// notes, so it loads for anyone and asks the atrium who this is first.
import "./a11y.js"; // the outlines and motion settings, on <html> before anything draws
import { api, onConfirmPassword } from "./api.js";
import { openDialog } from "./dialogs.js";
import { h } from "./dom.js";
import { parseRoute } from "./router.js";
import { showJoin, showSignedOut } from "./views/signin.js";
import { themeSelects } from "./selectmenu.js";
import { inWindow } from "./desktopapp.js";

const root = document.getElementById("app");
themeSelects(document.body);
const route = parseRoute(location.hash);

// In the desktop app's window, a link to anywhere else opens in the system
// browser: followed here, it would replace the app with no way back.
if (inWindow) {
  document.addEventListener("click", (e) => {
    const a = e.target.closest?.("a[href]");
    if (!a || e.defaultPrevented) return;
    const u = new URL(a.href, location.href);
    if (u.origin === location.origin) return;
    e.preventDefault();
    if (["http:", "https:", "mailto:"].includes(u.protocol)) api.post("/api/open-link", { url: u.href }).catch(() => {});
  });
}

// A link pasted into a tab that already shows the atrium changes only the part
// after "#", which loads nothing: start the page over, so the link opens.
window.addEventListener("hashchange", () => {
  if (parseRoute(location.hash).name === "join") location.reload();
});

// The desktop app's first run: join an atrium or become one. Only the window's
// setup handler answers this; everywhere else it is a 404 and the app goes on.
const inSetup = inWindow && await api.get("/api/setup").then((m) => m.setup === true, () => false);

// Atrium lock: the window on the atrium can be locked behind its password.
// The lock screen covers the app; locked at start, the app loads only after
// the unlock, and locked later, every call waits for it (see api.js).
if (inWindow && !inSetup) {
  const { watchWindowLock } = await import("./views/windowlock.js");
  await watchWindowLock(root);
}

if (inSetup) {
  const { showSetup } = await import("./views/setup.js");
  showSetup(root);
} else if (route.name === "join") {
  showJoin(root, route.token);
} else {
  let signedIn = true;
  try {
    await api.get("/api/session");
  } catch (err) {
    // 401: not signed in. Anything else (a device, whose page needs no
    // sign-in, or an atrium that can't be reached) goes on to the app, which
    // shows its own errors.
    signedIn = err.code !== "login_required";
  }
  if (signedIn) {
    // Signed out while using the app (removed from another browser, or the
    // session ended): every later call fails, so show how to sign in again.
    window.addEventListener("styli:signed-out", () => showSignedOut(root), { once: true });
    onConfirmPassword(confirmPassword);
    await import("./shell.js");
    // The first time this device opens the app: the tour on an empty notes folder (its last step offers importing), or
    // else bringing notes over from another app.
    import("./tour.js").then((m) => m.maybeOfferTour()).catch(() => false)
      .then(async (toured) => (await import("./importnotes.js")).offerImportOnce(toured));
  } else {
    showSignedOut(root);
  }
}

// Steps that change who can reach the atrium or how it works, move it or delete for good ask for its password, at most
// once every 10 minutes.
function confirmPassword() {
  return openDialog({
    title: "Enter the atrium's password",
    description: "Pairing, changing settings, moving your atrium and deleting for good need the password. You won't be asked again for 10 minutes.",
    fields: [h("label", { class: "sty-field" }, "Password",
      h("input", { class: "sty-input", name: "password", type: "password", autocomplete: "current-password", required: true }))],
    submitLabel: "Continue",
    onSubmit: (data) => api.post("/api/confirm", { password: data.get("password") }),
  });
}
