// What only the desktop app's window has: knowing it is the window, and Quit
// Styli, which closes the app for real when it keeps running with its window
// closed.
import { api } from "./api.js";

export const inWindow = location.protocol === "wails:" || location.host === "wails.localhost";

export function quitApp() {
  return api.post("/api/window/quit").catch(() => {});
}
