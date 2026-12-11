// What only the desktop app's window has: knowing it is the window, and Quit
// Styli, which closes the app for real when it keeps running with its window
// closed.
import { api } from "./api.js";

export const inWindow = location.protocol === "wails:" || location.host === "wails.localhost";

export function quitApp() {
  return api.post("/api/window/quit").catch(() => {});
}

// lockWindow is Lock Styli (atrium lock): the lock screen comes up as the
// window locks. Without a password it says what to do first.
export async function lockWindow() {
  try {
    await api.post("/api/window/lock");
    window.dispatchEvent(new CustomEvent("styli:window-locked")); // the app also says so; this needs no wait
  } catch (err) {
    const { showToast } = await import("./toast.js");
    showToast(err.message);
  }
}
