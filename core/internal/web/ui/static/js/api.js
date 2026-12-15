// Talking to the atrium. Every call returns parsed JSON, or throws an ApiError
// whose message is safe to show the user.

export class ApiError extends Error {
  constructor(status, code, message) {
    super(message);
    this.status = status; // 0 means the atrium could not be reached
    this.code = code;
  }
}

// askPassword (set by onConfirmPassword) asks the person for the atrium's password when an admin step needs it
// (403 "confirm_password"), and resolves true once it was accepted. Calls that need it at the same time share one ask.
let askPassword = null;
let asking = null;

export function onConfirmPassword(fn) {
  askPassword = fn;
}

// The first-run tour (tour.js) answers the screens' reads from its sample while a step shows it, so they draw the
// sample and never the vault; anything it doesn't answer goes to the atrium as usual. Nothing is written meanwhile.
let tourAnswer = null;
export function answerFromTour(fn) { tourAnswer = fn; }

async function request(method, path, body, retried = false) {
  if (tourAnswer) {
    if (method !== "GET") return null;
    const a = tourAnswer(path);
    if (a !== undefined) return structuredClone(a);
  }
  let res;
  try {
    res = await fetch(path, {
      method,
      headers: body === undefined ? {} : { "Content-Type": "application/json" },
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch {
    throw new ApiError(0, "offline", "Can't reach your atrium. Check that it is running, then try again.");
  }
  if (res.status === 204) return null;
  let data = null;
  try {
    data = await res.json();
  } catch {
    // not JSON: fall through to the generic message below
  }
  if (res.status === 423 && data?.code === "window_locked") {
    // The desktop window is locked (atrium lock): wait for the unlock, then
    // send the same call again, so a save made as it locked is not lost.
    // The call is kept in memory only, never on disk.
    globalThis.dispatchEvent?.(new CustomEvent("styli:window-locked"));
    await new Promise((resolve) => globalThis.addEventListener("styli:window-unlocked", resolve, { once: true }));
    return request(method, path, body);
  }
  if (!res.ok) {
    if (res.status === 401 && data?.code === "login_required") {
      globalThis.dispatchEvent?.(new CustomEvent("styli:signed-out")); // app.js shows how to sign in again
    }
    if (res.status === 403 && data?.code === "confirm_password" && askPassword && !retried) {
      asking ??= Promise.resolve(askPassword()).finally(() => { asking = null; });
      if (await asking) return request(method, path, body, true);
      throw new ApiError(403, "confirm_password", "Not done: this needs the atrium's password.");
    }
    throw new ApiError(res.status, data?.code ?? "error", data?.error ?? `Something went wrong (${res.status}).`);
  }
  return data;
}

export const api = {
  get: (path) => request("GET", path),
  post: (path, body = {}) => request("POST", path, body),
  put: (path, body = {}) => request("PUT", path, body),
  delete: (path) => request("DELETE", path, {}), // the write guard wants a JSON content type
};
