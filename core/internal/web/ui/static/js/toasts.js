// Notifications in the top right: a stack of toasts fed by the activity feed.
// While the signed-in app is visible it asks /api/activity every few seconds.
// The first look only notes the newest event, so nothing old pops up; after
// that each new ai, conflict, failed or rollback event becomes a toast. The
// pure functions at the top are tested in uitest/toasts.test.mjs.
import { api } from "./api.js";
import { h } from "./dom.js";

const POLL_MS = 5000;
const MAX_VISIBLE = 4;
// The least time between two looks. Timer ticks or visibility changes that
// arrive in a rush (a dozen /api/activity requests were once seen at once in
// the desktop window) then make one request, not one each.
export const MIN_GAP_MS = 2000;

export const KIND_LABELS = { ai: "AI reading", conflict: "Conflict", failed: "Failed change", rollback: "Rollback", aiaddress: "AI address" };
const TOAST_KINDS = new Set(["ai", "conflict", "failed", "rollback", "aiaddress"]);

// The time of the newest event in the feed, which is newest first.
export function newestEventTime(events) {
  return (Array.isArray(events) ? events[0] : null)?.time ?? null;
}

// The events after lastSeen that become toasts, oldest first, so the stack
// reads in the order things happened. No lastSeen yet (the first look) or an
// unreadable one means nothing is new yet.
export function selectNewEvents(events, lastSeen) {
  if (lastSeen == null) return [];
  const seen = Date.parse(lastSeen);
  if (!Number.isFinite(seen)) return [];
  return (Array.isArray(events) ? events : [])
    .filter((e) => TOAST_KINDS.has(e?.kind) && Date.parse(e?.time) > seen)
    .reverse();
}

// Consecutive events with the same text become one toast with a count. The
// kind of a merged toast is that of the newest event in the run.
export function mergeToasts(events) {
  const out = [];
  for (const e of Array.isArray(events) ? events : []) {
    const last = out[out.length - 1];
    if (last && last.text === e.text) {
      last.count += 1;
      last.kind = e.kind;
    } else {
      out.push({ text: e.text, kind: e.kind, count: 1 });
    }
  }
  return out;
}

// How long a toast stays: a conflict or a failed change needs longer to read.
export function toastDurationMs(kind) {
  return kind === "conflict" || kind === "failed" ? 15000 : 8000;
}

// Whether enough time has passed since the last look to ask again.
export function pollDue(lastAt, now) {
  return lastAt == null || now - lastAt >= MIN_GAP_MS;
}

// ---- the stack itself ----

let region = null;
let pollTimer = null;
let pollBusy = false;
let pollSeq = 0;
let lastPollAt = null;
let lastSeen = null;
let stopped = false;
const pending = new Map(); // toast element -> its dismiss function

export function mountToasts() {
  if (region?.isConnected) return region;
  stopped = false;
  lastSeen = null;
  lastPollAt = null;
  region = h("div", { class: "notifs", role: "region", "aria-label": "Notifications" });
  document.body.append(region);
  document.addEventListener("visibilitychange", onVisibility);
  globalThis.addEventListener?.("styli:signed-out", stopToasts); // api.js fires this when the atrium says login_required, too
  poll(); // the first look only records the newest event time
  pollTimer = setInterval(() => { if (document.visibilityState === "visible") poll(); }, POLL_MS);
  return region;
}

// Sign-out ends it: no more polling, and the stack goes.
export function stopToasts() {
  stopped = true;
  if (pollTimer != null) { clearInterval(pollTimer); pollTimer = null; }
  document.removeEventListener("visibilitychange", onVisibility);
  globalThis.removeEventListener?.("styli:signed-out", stopToasts);
  for (const dismiss of [...pending.values()]) dismiss();
  region?.remove();
  region = null;
}

function onVisibility() {
  if (!stopped && document.visibilityState === "visible") poll();
}

async function poll() {
  if (stopped || pollBusy || !pollDue(lastPollAt, Date.now())) return;
  pollBusy = true;
  lastPollAt = Date.now();
  const mine = ++pollSeq;
  try {
    const res = await api.get(lastSeen == null ? "/api/activity?limit=1" : "/api/activity?since=" + encodeURIComponent(lastSeen));
    if (stopped || mine !== pollSeq) return;
    const events = Array.isArray(res?.events) ? res.events : [];
    const fresh = selectNewEvents(events, lastSeen);
    lastSeen = newestEventTime(events) ?? lastSeen;
    for (const t of mergeToasts(fresh)) addToast(t);
  } catch (err) {
    if (err?.code === "login_required") stopToasts(); // api.js has already fired styli:signed-out
  } finally {
    if (mine === pollSeq) pollBusy = false;
  }
}

function addToast({ text, kind, count }) {
  if (!region) return;
  while (region.children.length >= MAX_VISIBLE) pending.get(region.firstElementChild)?.();
  const el = h("div", { class: "notif notif--" + kind, role: kind === "failed" ? "alert" : "status" },
    h("div", { class: "notif-body" },
      h("span", { class: "notif-kind" }, KIND_LABELS[kind] || kind),
      h("span", { class: "notif-text" }, String(text ?? "")),
      count > 1 ? h("span", { class: "notif-count" }, `×${count}`) : null),
    h("button", { class: "notif-close", type: "button", "aria-label": "Dismiss" }, "×"));
  // The timer pauses while the toast is hovered or focused, and carries on
  // from where it was when that ends.
  const held = () => el.matches(":hover") || el.contains(document.activeElement);
  let handle = null;
  let endsAt = 0;
  let remaining = toastDurationMs(kind);
  const dismiss = () => {
    if (handle != null) clearTimeout(handle);
    pending.delete(el);
    el.remove();
  };
  const begin = () => { endsAt = Date.now() + remaining; handle = setTimeout(dismiss, remaining); };
  const pause = () => {
    if (handle == null) return;
    clearTimeout(handle);
    handle = null;
    remaining = Math.max(0, endsAt - Date.now());
  };
  const resume = () => {
    if (handle != null || held()) return;
    if (remaining <= 0) return dismiss();
    begin();
  };
  pending.set(el, dismiss);
  el.addEventListener("mouseenter", pause);
  el.addEventListener("mouseleave", resume);
  el.addEventListener("focusin", pause);
  el.addEventListener("focusout", resume);
  el.querySelector(".notif-close").addEventListener("click", dismiss);
  region.append(el);
  begin();
}
