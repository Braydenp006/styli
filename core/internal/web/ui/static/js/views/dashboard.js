// The atrium dashboard: how the atrium is doing, and anything that needs a decision.
// Nothing here changes by itself. The maid never retries something it held
// back, and a missing note is only ever moved to the trash when asked.
import { api, ApiError } from "../api.js";
import { h, setChildren, skeleton, words, nameAt } from "../dom.js";
import { href } from "../router.js";
import { relativeTime, fullDate } from "../time.js";
import { openDialog, UserError } from "../dialogs.js";
import { showToast } from "../toast.js";
import { atriumTabs, soonCard } from "../atriumparts.js";
import { recoveryCard, loadRecovery } from "../atriummove.js";
import { attentionItems, describeJob, describeTimeCheck, describeOffset, baseName, recoveryWhy } from "../attention.js";
import { folderDevices } from "../pairingtext.js";

const POLL_MS = 20000;
let app = { refreshFolders() {} };
let data = null; // { status, missing }
let seq = 0;
let pollTimer = null;
let preview = null; // the last preview result, shown in the maid card until the next load

export const element = h("section", { class: "dashboard" });

export function init(callbacks) {
  app = callbacks;
}

// Tell the sidebar (which shows a count) that what needs attention may have changed.
const changed = () => document.dispatchEvent(new CustomEvent("attention-changed"));

export async function show() {
  document.title = "Atrium dashboard — Styli";
  preview = null;
  drawSkeleton();
  await load();
  clearInterval(pollTimer);
  pollTimer = setInterval(() => {
    if (!element.isConnected) return clearInterval(pollTimer); // the person went elsewhere
    if (document.visibilityState === "visible") load();
  }, POLL_MS);
}

const MAID = "The maid prunes old versions and empties old trash, following your settings.";

// The page before the atrium answers: draw's own layout, with the cards that need no answer as they are.
function drawSkeleton() {
  const card = (title, ...inside) => skeleton(h("section", { class: "dash-card" }, h("h2", {}, title), ...inside), true);
  setChildren(element,
    skeleton(h("div", { class: "dash-head" },
      h("div", { class: "dash-title" }, h("h1", { class: "view-title" }, words("Your Atrium")), h("span", { class: "view-sub" }, words("Atrium · Linux · running · 0.2.1"))),
      h("span", { class: "dash-state" }, words("Nothing needs your attention")))),
    atriumTabs("dashboard"),
    skeleton(h("div", { class: "banner", role: "note" }, h("span", { class: "grow" }, words("This Atrium holds the only full copy of your 100 notes. Make sure your backups include the vault folder: /home/me/Styli"))), true),
    h("div", { class: "dash-grid" },
      card("Cleanup", h("p", { class: "hint" }, MAID), h("p", {}, words("Last ran 3 hours ago.")), h("ul", { class: "plain-list" }, h("li", {}, words("Old versions: Nothing to delete.")), h("li", {}, words("Trash: Nothing to delete."))), h("p", { class: "hint" }, words(describeTimeCheck({ time_check: "off" }))),
        h("div", { class: "card-actions" }, ["See what it would delete", "Run now"].map((name) => h("span", { class: "sty-btn sty-btn--secondary" }, name))), h("p", { class: "hint" }, "Change what it deletes in Settings.")),
      card("Your vault", h("dl", { class: "facts" }, ["Notes", "Attached files", "Vault folder", "System", "Version"].map((name, i) => [h("dt", {}, name), h("dd", {}, nameAt(i))]))),
      card("Devices", h("ul", { class: "device-rows" }, [0, 1, 2].map((i) => h("li", { class: "device-row" }, h("div", { class: "grow" }, h("strong", {}, nameAt(i)), h("div", { class: "hint" }, words("Last seen 3 hours ago.")))))),
        h("div", { class: "card-actions" }, h("span", { class: "sty-btn sty-btn--secondary" }, "Pair or revoke in Settings"))),
      ...soonCards()));
}

async function load() {
  const mine = ++seq;
  try {
    const [status, missing, devices, recovering] = await Promise.all([
      api.get("/api/status"), api.get("/api/missing"),
      api.get("/api/devices").then((r) => r.devices, () => null), // 404 when sync is off
      loadRecovery(), // null unless this atrium replaced a lost one
    ]);
    if (mine !== seq) return;
    data = { status, missing: missing.missing, devices, recovering };
    draw();
  } catch (err) {
    if (mine !== seq) return;
    if (data) return; // keep showing what we had; the next poll tries again
    setChildren(element, h("h1", { class: "view-title" }, "Atrium dashboard"), errorBanner(err, load));
  }
}

function draw() {
  const { status } = data;
  const hub = status.hub;
  const run = status.last_maid_run;
  const items = attentionItems({ run, missing: data.missing, failed: status.failed_commits, recovery: status.recovery, rollback: status.rollback, devices: data.devices || [] });
  document.dispatchEvent(new CustomEvent("attention-count", { detail: items.length })); // keeps the sidebar badge in step

  setChildren(element,
    h("div", { class: "dash-head" },
      h("div", { class: "dash-title" },
        h("h1", { class: "view-title" }, hub.name || "Your Atrium"),
        h("span", { class: "view-sub" }, `Atrium · ${hub.os} · running${hub.version ? " · " + hub.version : ""}`)),
      h("span", { class: "dash-state " + (items.length ? "dash-state--bad" : "dash-state--good"), role: "status" },
        items.length ? `${items.length} ${items.length === 1 ? "thing needs" : "things need"} your attention` : "Nothing needs your attention")),
    atriumTabs("dashboard"),
    h("div", { class: "banner", role: "note" },
      h("span", { class: "grow" },
        `This Atrium holds the only full copy of your ${hub.notes} ${hub.notes === 1 ? "note" : "notes"}${hub.files ? ` and ${hub.files} attached ${hub.files === 1 ? "file" : "files"}` : ""}. Make sure your backups include the vault folder: `,
        h("code", {}, hub.vault), ".")),
    items.length ? attentionCard(items) : null,
    recoveryCard(data.recovering, load),
    h("div", { class: "dash-grid" }, maidCard(status), vaultCard(hub), devicesCard(data.devices), ...soonCards()));
}

// ---- what needs attention ----

function attentionCard(items) {
  return h("section", { class: "dash-card dash-card--attention", "aria-labelledby": "attention-title" },
    h("h2", { id: "attention-title" }, "Needs your attention"),
    h("ul", { class: "attention-list" }, items.map((item) => h("li", { class: "attention-item" }, ...itemBody(item)))));
}

function itemBody(item) {
  switch (item.kind) {
    case "missing": {
      const name = baseName(item.paths[0]).replace(/\.[^.]+$/, ""); // “Sets”, not “Sets.md”
      return [
        h("div", { class: "attention-text" },
          h("strong", {}, `“${name}” is missing from your vault`),
          h("p", {}, "Gone from your vault folder: ", item.paths.join(", ")),
          h("p", { class: "hint" }, "If you put the file back, this clears by itself. Until you decide, nothing is deleted.")),
        h("div", { class: "attention-actions" },
          h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => trashMissing(item, name) }, "Move to trash…")),
      ];
    }
    case "failed": {
      const name = item.notePath ? `“${baseName(item.notePath).replace(/\.[^.]+$/, "")}”` : "a note";
      return [
        h("div", { class: "attention-text" },
          h("strong", {}, `A change from a device to ${name} could not be finished`),
          h("p", {}, `${fullDate(item.at)}. Reason: ${item.reason}.`),
          h("p", { class: "hint" }, "Nothing was lost. The old text is in the note's saved versions, and the device still has its copy and will send it again.")),
        h("div", { class: "attention-actions" },
          h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: (e) => dismissFailed(item, e.currentTarget) }, "Dismiss")),
      ];
    }
    case "recovery": {
      const name = item.notePath ? `“${baseName(item.notePath).replace(/\.[^.]+$/, "")}”` : "a note";
      return [
        h("div", { class: "attention-text" },
          h("strong", {}, `A version of ${name} is kept for you to review`),
          h("p", {}, recoveryWhy(item)),
          h("p", { class: "hint" }, "The delete stands. This version stays until you restore it or delete it for good; nothing removes it on its own.")),
        h("div", { class: "attention-actions" },
          h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => { location.hash = href.trash(); } }, "Review in trash")),
      ];
    }
    case "devices":
      return [
        h("div", { class: "attention-text" },
          h("strong", {}, item.names.length === 1 ? "A device came with this folder" : `${item.names.length} devices came with this folder`),
          h("p", {}, item.names.join(", ")),
          h("p", { class: "hint" }, folderDevices(item.names.length))),
        h("div", { class: "attention-actions" },
          h("a", { class: "sty-btn sty-btn--secondary", href: href.settings() }, "Look in Settings")),
      ];
    case "rollback":
      return [
        h("div", { class: "attention-text" },
          h("strong", {}, item.lines.length ? "Rollback detected" : "Finishing a rollback"),
          item.lines.length ? h("p", {}, "This Atrium was put back to an older version, from a backup or a snapshot. ", item.lines.join(" ")) : null,
          item.following.length ? h("p", {}, `Your choice is made. ${item.following.join(", ")} will follow when connected.`) : null,
          item.lines.length ? h("p", { class: "hint" }, "Nothing is overwritten until you choose: these notes wait, and everything else keeps syncing. Devices that have not connected yet may add to this, and will follow your choice.") : null),
        item.lines.length ? h("div", { class: "attention-actions" },
          h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => chooseRollback("devices", item) }, "Use the devices' versions…"),
          h("button", { class: "sty-btn sty-btn--danger", type: "button", onclick: () => chooseRollback("atrium", item) }, "Roll back the devices…")) : null,
      ];
    case "held": {
      const lines = item.jobs.map((j) => `${j.wouldDelete} of ${j.total} ${j.label} (${Math.round((100 * j.wouldDelete) / Math.max(1, j.total))}%)`);
      return [
        h("div", { class: "attention-text" },
          h("strong", {}, item.jobs.length > 1 ? "The maid held back two cleanups" : "The maid held back a cleanup"),
          h("p", {}, "It would delete ", lines.join(" and "), ". That is more than usual, so it stopped and deleted nothing."),
          h("p", { class: "hint" }, "If you do nothing, nothing is deleted. The maid checks again at its next run.")),
        h("div", { class: "attention-actions" },
          h("button", { class: "sty-btn sty-btn--danger", type: "button", onclick: () => approveHeld(item) }, "Delete them now…")),
      ];
    }
    case "clock":
      return [
        h("div", { class: "attention-text" },
          h("strong", {}, "This computer's clock looks wrong"),
          h("p", {}, `It is ${describeOffset(item.offsetSeconds)} the time server, so the maid deleted nothing, to be safe.`),
          h("p", { class: "hint" }, "Fix the clock, then run the cleanup again. Nothing is deleted while the clock is wrong, even if you approve a held-back cleanup.")),
        h("div", { class: "attention-actions" },
          h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: (e) => runMaid(e.currentTarget) }, "Run the cleanup again")),
      ];
    default: // error
      return [
        h("div", { class: "attention-text" },
          h("strong", {}, item.job === "history" ? "Cleaning up old versions failed" : "Emptying the old trash failed"),
          h("p", {}, item.message)),
        h("div", { class: "attention-actions" },
          h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: (e) => runMaid(e.currentTarget) }, "Try again")),
      ];
  }
}

function chooseRollback(keep, item) {
  const devices = keep === "devices";
  return openDialog({
    title: devices ? "Use the devices' versions?" : "Roll back the devices too?",
    description: item.lines.join(" ") + " " + (devices
      ? "The devices' versions replace the ones here, notes that are only on a device come back, and notes deleted since are deleted everywhere again. A note edited here since the rollback keeps both versions. Everything replaced is kept."
      : "Every device goes back to the versions here. Notes made since go to each device's trash, notes deleted since come back, and edits that never synced are kept as a conflict. Everything replaced is kept."),
    submitLabel: devices ? "Use the devices' versions" : "Roll back the devices",
    danger: !devices,
    onSubmit: async () => {
      await api.post("/api/rollback", { keep });
      showToast("Each device follows when it next connects.");
      changed();
      load();
    },
  });
}

async function dismissFailed(item, button) {
  button.disabled = true;
  try {
    await api.post(`/api/sync/failed/${encodeURIComponent(item.name)}/dismiss`);
  } catch (err) {
    if (!(err instanceof ApiError && err.code === "not_found")) {
      button.disabled = false;
      showToast(err.message);
      return;
    }
  }
  changed();
  load();
}

function trashMissing(item, name) {
  return openDialog({
    title: `Move “${name}” to the trash everywhere?`,
    description: "Its file is already gone from your vault folder. This takes it off your notes list on every device. You can bring it back from the trash.",
    submitLabel: "Move to trash everywhere",
    onSubmit: async () => {
      try {
        await api.post(`/api/notes/${encodeURIComponent(item.id)}/trash`);
      } catch (err) {
        if (!(err instanceof ApiError && err.code === "not_found")) throw err; // already gone is fine
      }
      showToast(`Moved “${name}” to the trash everywhere.`, { actionLabel: "See trash", onAction: () => { location.hash = href.trash(); } });
      app.refreshFolders();
      document.dispatchEvent(new CustomEvent("trash-changed"));
      changed();
      load();
    },
  });
}

function approveHeld(item) {
  const what = item.jobs.map((j) => j.job === "history"
    ? `${j.wouldDelete} older versions of your notes (the notes themselves are not touched)`
    : `${j.wouldDelete} items from the trash`);
  return openDialog({
    title: "Delete them now?",
    description: `This deletes ${what.join(" and ")} for good. It can't be undone.`,
    submitLabel: "Delete for good",
    danger: true,
    onSubmit: async () => {
      const result = await api.post("/api/maid/run", { force: true });
      if (result.time_check === "wrong") throw new UserError("The clock looks wrong, so nothing was deleted. Fix the clock first.");
      preview = null;
      document.dispatchEvent(new CustomEvent("trash-changed"));
      changed();
      load();
    },
  });
}

// ---- the maid ----

function maidCard(status) {
  const run = status.last_maid_run;
  const busy = status.maid_running;
  const lines = run
    ? [
        h("p", {}, "Last ran ", h("time", { datetime: run.time, title: fullDate(run.time) }, relativeTime(run.time)), "."),
        h("ul", { class: "plain-list" },
          h("li", {}, h("strong", {}, "Old versions: "), describeJob("history", run.history)),
          h("li", {}, h("strong", {}, "Trash: "), describeJob("trash", run.trash))),
        h("p", { class: "hint" }, describeTimeCheck(run)),
      ]
    : [h("p", {}, "It has not run yet. The maid runs about a minute after the Atrium starts, then once a day.")];
  const previewBox = h("div", { class: "preview-box", role: "status", "aria-live": "polite" });
  if (preview) setChildren(previewBox, previewText(preview));
  const previewBtn = h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: async (e) => {
    const button = e.currentTarget; // currentTarget is cleared once the handler yields, so keep it
    button.disabled = true;
    try { preview = await api.get("/api/maid/preview"); setChildren(previewBox, previewText(preview)); }
    catch (err) { setChildren(previewBox, err instanceof ApiError ? err.message : "Couldn't check."); }
    button.disabled = false;
  } }, "See what it would delete");
  return h("section", { class: "dash-card", "aria-labelledby": "maid-title" },
    h("h2", { id: "maid-title" }, "Cleanup"),
    h("p", { class: "hint" }, MAID),
    ...lines,
    previewBox,
    h("div", { class: "card-actions" }, previewBtn,
      h("button", { class: "sty-btn sty-btn--secondary", type: "button", disabled: busy, onclick: (e) => runMaid(e.currentTarget) }, busy ? "Running…" : "Run now")),
    h("p", { class: "hint" }, "Change what it deletes in ", h("a", { href: href.settings() }, "Settings"), "."));
}

function previewText(p) {
  const v = p.history.would_delete;
  const t = p.trash.would_delete;
  if (p.trash.skipped && !v) return "Nothing to delete right now. " + p.trash.skipped.replace(/^./, (c) => c.toUpperCase()) + ".";
  if (!v && !t) return "Nothing to delete right now.";
  return `It would delete ${v} old ${v === 1 ? "version" : "versions"} and ${t} ${t === 1 ? "item" : "items"} from the trash.`;
}

async function runMaid(button) {
  button.disabled = true;
  try {
    await api.post("/api/maid/run", { force: false });
    preview = null;
    document.dispatchEvent(new CustomEvent("trash-changed"));
    changed();
    await load();
  } catch (err) {
    showToast(err instanceof ApiError ? err.message : "Couldn't run the cleanup.");
    button.disabled = false;
  }
}

// ---- the vault ----

function vaultCard(hub) {
  return h("section", { class: "dash-card", "aria-labelledby": "vault-title" },
    h("h2", { id: "vault-title" }, "Your vault"),
    h("dl", { class: "facts" },
      h("dt", {}, "Notes"), h("dd", {}, String(hub.notes)),
      h("dt", {}, "Attached files"), h("dd", {}, String(hub.files)),
      h("dt", {}, "Vault folder"), h("dd", {}, h("code", {}, hub.vault)),
      h("dt", {}, "System"), h("dd", {}, hub.os),
      hub.version ? [h("dt", {}, "Version"), h("dd", {}, hub.version)] : null));
}

// ---- devices, and what is not built yet ----

function devicesCard(devices) {
  const rows = (devices || []).map((d) => {
    const revoked = !!d.revoked_at;
    return h("li", { class: "device-row" + (revoked ? " is-revoked" : "") },
      h("div", { class: "grow" },
        h("strong", {}, d.name || "Unnamed device"),
        h("div", { class: "hint" }, revoked
          ? `Revoked ${relativeTime(d.revoked_at)}. It can't sync.`
          : d.pending ? "Came with this folder. It can't sync unless you trust it."
          : d.last_seen ? `Last seen ${relativeTime(d.last_seen)}.` : "Not seen yet.")));
  });
  return h("section", { class: "dash-card", "aria-labelledby": "devices-title" },
    h("h2", { id: "devices-title" }, "Devices"),
    devices === null ? h("p", { class: "hint" }, "Sync is off on this Atrium, so no devices can pair.")
      : rows.length ? h("ul", { class: "device-rows", "aria-label": "Paired devices" }, rows)
      : h("p", { class: "hint" }, "No devices are paired yet."),
    h("div", { class: "card-actions" }, h("a", { class: "sty-btn sty-btn--secondary", href: href.settings() }, "Pair or revoke in Settings")));
}

function soonCards() {
  return [
    soonCard("AI queue", "Handwriting waiting to be read, what is running now, and which machine is doing the work.", ["Pause queue", "Choose reader model", "Add a worker machine"]),
    soonCard("On-device AI", "Read handwriting, write up Audire recordings and find related notes with a model on this computer.", ["Choose a model"]),
    soonCard("Backups", "Back up the vault folder from here. For now, backing it up is up to you.", ["Back up the vault now"]),
  ];
}

function errorBanner(err, retry) {
  return h("div", { class: "banner banner--danger", role: "alert" },
    h("span", { class: "grow" }, err instanceof ApiError ? err.message : "Something went wrong."),
    h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: retry }, "Try again"));
}
