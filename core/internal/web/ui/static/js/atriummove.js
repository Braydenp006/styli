// Moving the atrium to another machine, and replacing one that is gone
// (docs/ATRIUM-HANDOVER.md). Here: the Settings card that moves it, the line at
// the top of every page while it moves or after it moved, a new atrium for a
// device to follow, and the report a replacement atrium keeps on the
// dashboard. The parts that only decide what to say are exported for tests.
import { api, ApiError } from "./api.js";
import { h, setChildren } from "./dom.js";
import { openDialog, UserError } from "./dialogs.js";
import { showToast } from "./toast.js";
import { relativeTime, fullDate } from "./time.js";

const POLL_MS = 15000;
const BUSY_POLL_MS = 2000; // while the atrium moves: the copy shows as it goes

const moving = (phase) => phase === "moving" || phase === "copying";
const files = (n) => `${n} ${n === 1 ? "file" : "files"}`;

// What this computer says while it copies the atrium that moves to it.
// p is the copy's progress (handover.Progress).
export function copyText(p) {
  if (p?.phase === "failed") return `Copying your notes to this computer stopped: ${p.error || "the atrium didn't answer"}. It tries again in a minute.`;
  if (p?.phase === "signing" || p?.phase === "ready") return "This computer has a full copy of your notes and is taking over as the atrium.";
  if (p?.files) return `This computer is taking over as the atrium: ${p.done} of ${files(p.files)} copied and checked.`;
  return "This computer is taking over as the atrium. Copying your notes starts in a moment.";
}

// The question on the computer the atrium wants to move to: who started it, and what a yes does. Nothing is copied
// before the yes. ask is {from, by, since}, the atrium's own words.
export function askText(ask) {
  const when = fullDate(ask.since);
  const by = ask.by ? `the browser “${ask.by}”` : "the Styli window on that computer";
  return `${ask.from ? `“${ask.from}”` : "Your atrium"} wants to move your atrium to this computer. It was started from ${by}${when ? ` on ${when}` : ""}. Only confirm if that was you.`;
}

// The line at the top of every page, or null. move is GET /api/handover (null
// when sync is off); offer is a new atrium this device can follow, if any.
export function moveLine(move, offer) {
  if (move?.role === "atrium") {
    if (moving(move.phase)) return { kind: "moving", text: `Your atrium is moving to ${move.to_name}. Nothing can be changed here until it has.` };
    if (move.phase === "moved") return { kind: "moved", text: `Your atrium has moved to ${move.to_name}. Make changes there. This computer keeps its copy of your notes until you delete it.` };
    return null;
  }
  if (move?.role === "device" && moving(move.phase)) {
    if (move.here && move.ask) return { kind: "ask", text: askText(move.ask), ask: move.ask };
    if (move.here && move.declined) return { kind: "declined", text: "You said no, so nothing is copied to this computer. If your atrium still says it is moving, press Stop the move there." };
    if (move.here) return { kind: "here", text: copyText(move.copy) };
    return { kind: "waiting", text: `Your atrium is moving to ${move.to_name}. What you change here waits, and syncs once it has.` };
  }
  // A move the old atrium signed is followed without asking; only a
  // replacement for a lost atrium waits for the person's tap.
  if (offer && !offer.handover) return { kind: "follow", text: followText(offer) };
  return null;
}

export function followText(o) {
  const when = fullDate(o.at);
  return `Your atrium moved to ${o.name}, confirmed by ${o.by || "another of your devices"}${when ? ` on ${when}` : ""}. Follow it?`;
}

// The follower list once the atrium moved: who already syncs with the new one.
export function followerLine(f) {
  return f.at ? `${f.name} follows the new atrium (${relativeTime(f.at)}).` : `${f.name} hasn't connected since the move. It follows when it next does.`;
}

const btn = (label, kind, onclick) => h("button", { class: `sty-btn sty-btn--${kind}`, type: "button", onclick }, label);
const said = (err) => (err instanceof ApiError ? err.message : "Something went wrong.");

async function loadMove() {
  try {
    return await api.get("/api/handover");
  } catch {
    return null; // sync is off, or the atrium can't be reached: nothing to say here
  }
}

async function loadOffer(look = false) {
  try {
    return (await (look ? api.post("/api/sync/moved") : api.get("/api/sync/moved"))).moved;
  } catch {
    return null; // this is the atrium
  }
}

async function follow(onDone) {
  try {
    const out = await api.post("/api/sync/follow");
    showToast(`This device now syncs with ${out.followed?.name || "the new atrium"}.`);
  } catch (err) {
    showToast(said(err));
  }
  onDone();
}

async function answerMove(ask, yes, onDone) {
  try {
    await api.post("/api/handover/answer", { yes, since: ask.since });
    showToast(yes ? "Confirmed. This computer copies your notes now." : "Not moved. Nothing was copied.");
  } catch (err) {
    showToast(said(err));
  }
  onDone();
}

const askButtons = (ask, onDone) => h("div", { class: "banner-actions" },
  btn("Confirm", "primary", () => answerMove(ask, true, onDone)),
  btn("Don't move it here", "secondary", () => answerMove(ask, false, onDone)));

// ---- the line at the top of every page ----

// moveLineElement is mounted once, above the page; it hides itself when there
// is nothing to say.
export function moveLineElement() {
  const el = h("div", { class: "banner move-line", role: "status", hidden: true, style: "margin: var(--space-2) var(--space-4) 0" });
  let timer = null;
  let shown = "";
  async function refresh() {
    const [move, offer] = await Promise.all([loadMove(), loadOffer()]);
    const line = moveLine(move, offer);
    el.hidden = !line;
    const now = line ? JSON.stringify(line) : "";
    if (line && now !== shown) { // drawn again only when it changed, so a button keeps its focus
      setChildren(el, h("span", { class: "grow" }, line.text),
        line.kind === "follow" ? h("div", { class: "banner-actions" }, btn("Follow", "primary", () => follow(refresh))) : null,
        line.kind === "ask" ? askButtons(line.ask, () => { document.dispatchEvent(new CustomEvent("atrium-move-changed")); refresh(); }) : null);
    }
    shown = now;
    clearTimeout(timer);
    timer = setTimeout(tick, line && line.kind !== "moved" && line.kind !== "follow" ? BUSY_POLL_MS : POLL_MS);
  }
  function tick() {
    if (document.visibilityState === "visible") refresh();
    else timer = setTimeout(tick, POLL_MS);
  }
  refresh();
  return el;
}

// ---- Settings, Atrium: Change atrium ----

// changeAtriumCard is the Settings card: on the atrium it moves the atrium to
// another of your computers; on a desktop device it can make this computer
// the atrium when the old one is gone.
export function changeAtriumCard() {
  const body = h("div", { "aria-live": "polite" });
  const card = h("section", { class: "dash-card settings-card", "aria-labelledby": "move-title" },
    h("h2", { id: "move-title" }, "Change atrium"), body);
  let timer = null;

  async function refresh() {
    const move = await loadMove();
    draw(move);
    clearTimeout(timer);
    timer = setTimeout(() => { if (card.isConnected) refresh(); }, moving(move?.phase) ? BUSY_POLL_MS : POLL_MS);
  }

  function draw(move) {
    if (!move) return setChildren(body, h("p", { class: "hint" }, "Sync is off on this computer, so there is no atrium to change."));
    if (move.role === "atrium") return drawAtrium(move);
    return drawDevice(move);
  }

  function drawAtrium(move) {
    if (moving(move.phase)) {
      return setChildren(body,
        h("p", {}, `Moving to ${move.to_name} since ${relativeTime(move.since)}.`),
        h("p", { class: "hint" }, move.phase === "copying"
          ? `${move.to_name} is copying your notes and checking each one. Your other devices keep working and send their changes once it has finished.`
          : `Waiting for ${move.to_name}. Open Styli on it and press Confirm; then it sends what it has and starts copying. On a computer with no screen, run “styli take-over” there instead.`),
        h("div", { class: "banner-actions" }, btn("Stop the move", "secondary", stop)));
    }
    if (move.phase === "moved") {
      return setChildren(body,
        h("p", {}, `Your atrium moved to ${move.to_name} ${relativeTime(move.since)}. Make changes there.`),
        move.followers.length
          ? h("ul", { class: "device-rows", "aria-label": "Your devices" }, move.followers.map((f) => h("li", { class: "device-row" }, h("span", { class: "grow" }, followerLine(f)))))
          : null,
        h("p", { class: "hint" }, "This computer only tells your devices where the atrium went. Its copy of your notes stays as it was; delete it once every device follows, if you like."));
    }
    const hosts = move.hosts;
    return setChildren(body,
      h("p", { class: "hint" }, "Move the atrium to another of your computers, with every note, its history and your settings. Your devices follow by themselves."),
      hosts.length
        ? h("ul", { class: "device-rows", "aria-label": "Computers that can be the atrium" }, hosts.map((d) => h("li", { class: "device-row" },
            h("div", { class: "grow" }, h("strong", {}, d.name), d.last_seen ? h("div", { class: "hint" }, `Last seen ${relativeTime(d.last_seen)}.`) : null),
            btn("Move here…", "secondary", () => begin(d)))))
        : h("p", {}, "None of your devices can take over yet. Install the Styli desktop app on the other computer, pair it, and keep it open until it has synced."));
  }

  function drawDevice(move) {
    const parts = [];
    const line = moveLine(move, null);
    if (line?.kind === "ask") parts.push(h("p", {}, "Your atrium wants to move to this computer. Answer at the top of this page."));
    else if (line?.kind === "declined") parts.push(h("p", {}, line.text));
    else if (move.here && moving(move.phase)) parts.push(h("p", {}, copyText(move.copy)));
    else if (moving(move.phase)) parts.push(h("p", {}, `Your atrium is moving to ${move.to_name}.`));
    else parts.push(h("p", { class: "hint" }, "To move your atrium to this computer, open Settings on your atrium and choose this computer under Change atrium."));
    if (move.can_recover_here || move.can_confirm) {
      parts.push(h("h3", {}, "My atrium is gone"),
        h("p", { class: "hint" }, "If your atrium can't be started again, this computer can take its place, or confirm a replacement atrium you started on another machine."),
        h("div", { class: "banner-actions" },
          move.can_recover_here ? btn("Make this computer the atrium…", "secondary", recoverHere) : null,
          move.can_confirm ? btn("Confirm a new atrium…", "secondary", confirmNew) : null));
    }
    setChildren(body, ...parts);
  }

  const begin = (d) => openDialog({
    title: `Move your atrium to “${d.name}”?`,
    description: `${d.name} asks you to confirm there first. Then it copies every note, checks each one, and takes over. Until it has, nothing can be changed here, and your devices keep their changes and send them afterwards. Keep Styli open on both computers. You can stop the move until the copy is checked.`,
    submitLabel: "Move the atrium",
    onSubmit: async () => {
      try {
        draw(await api.post("/api/handover", { to: d.id }));
      } catch (err) {
        throw new UserError(said(err));
      }
      document.dispatchEvent(new CustomEvent("atrium-move-changed"));
      refresh();
    },
  });

  async function stop() {
    try {
      draw(await api.post("/api/handover/cancel"));
      showToast("The move is stopped. This computer is still your atrium.");
    } catch (err) {
      showToast(said(err));
    }
    document.dispatchEvent(new CustomEvent("atrium-move-changed"));
  }

  const recoverHere = () => openDialog({
    title: "Make this computer your atrium?",
    description: "Only do this if your old atrium is gone for good: stop it and don't start it again. This computer gets a new key and starts as the atrium from the notes it holds; nothing is deleted. Then confirm it on one of your other devices with the words it shows (on the tablet: Settings, Sync, Confirm a new atrium). Your other devices offer to follow it.",
    submitLabel: "Make this the atrium",
    danger: true,
    onSubmit: async () => {
      try {
        await api.post("/api/sync/recover-here");
      } catch (err) {
        throw new UserError(said(err));
      }
      setChildren(body, h("p", { role: "status" }, "Starting again as your atrium…"));
      setTimeout(() => location.reload(), 4000);
    },
  });

  const confirmNew = () => {
    const addr = h("input", { class: "sty-input", type: "text", placeholder: "192.168.1.10 or my-atrium.local", autocomplete: "off" });
    const words = h("input", { class: "sty-input", type: "text", placeholder: "four magic words", autocomplete: "off" });
    const status = h("p", { class: "hint", role: "status" }, "");
    const emojiRow = h("div", { class: "emoji-row", hidden: true, style: "font-size: 1.75rem; letter-spacing: 0.25em; margin: var(--space-2) 0" });
    const emojiActions = h("div", { class: "banner-actions", hidden: true },
      btn("They match", "primary", () => answerConfirm(true)),
      btn("They don't match", "secondary", () => answerConfirm(false)));
    let poll = null;
    let closeDlg = null;

    async function answerConfirm(match) {
      emojiActions.hidden = true;
      status.textContent = match ? "Confirming…" : "Cancelling…";
      try {
        await api.post("/api/sync/confirm/answer", { match });
      } catch (err) {
        status.textContent = said(err);
      }
    }

    async function check() {
      try {
        const { confirm: c } = await api.get("/api/sync/confirm");
        if (!c) return;
        if (c.state === "emoji") {
          status.textContent = "Check that these emoji match the new atrium:";
          emojiRow.textContent = (c.emoji || []).map((e) => e.char).join(" ");
          emojiRow.title = (c.emoji || []).map((e) => e.name).join(", ");
          emojiRow.hidden = false;
          emojiActions.hidden = false;
        } else if (c.state === "done") {
          clearInterval(poll);
          showToast("New atrium confirmed. This computer now syncs with it.");
          if (closeDlg) closeDlg();
          refresh();
          return;
        } else if (c.state === "failed") {
          clearInterval(poll);
          emojiRow.hidden = true;
          emojiActions.hidden = true;
          status.textContent = c.message || "Confirmation failed.";
        }
      } catch (err) {
        clearInterval(poll);
        status.textContent = said(err);
      }
    }

    closeDlg = openDialog({
      title: "Confirm a new atrium",
      description: "On the replacement atrium, open Settings, Devices, Pair new device. Enter its address and the four words it shows.",
      body: h("div", { class: "stack" },
        h("label", { class: "sty-label" }, "New atrium address", addr),
        h("label", { class: "sty-label" }, "Magic words", words),
        status, emojiRow, emojiActions),
      submitLabel: "Connect",
      onCancel: () => {
        clearInterval(poll);
        api.post("/api/sync/confirm/cancel").catch(() => {});
      },
      onSubmit: async () => {
        const a = addr.value.trim();
        const w = words.value.trim();
        if (!a) throw new UserError("Enter the new atrium's address.");
        if (!w) throw new UserError("Enter the four magic words.");
        emojiRow.hidden = true;
        emojiActions.hidden = true;
        status.textContent = "Connecting to the new atrium…";
        try {
          await api.post("/api/sync/confirm", { addr: a, typed: true, words: w });
        } catch (err) {
          status.textContent = "";
          throw new UserError(said(err));
        }
        clearInterval(poll);
        poll = setInterval(check, 500);
        check();
        return false; // keep the dialog open while confirming emoji
      },
    });
  };

  document.addEventListener("atrium-move-changed", () => { if (card.isConnected) refresh(); });
  refresh();
  return card;
}

// ---- the dashboard: an atrium that replaced a lost one ----

// recoveryCard is the dashboard card of a replacement atrium (GET
// /api/sync/recovery), or null when this atrium replaced none or its report is
// closed and lost nothing. onChange redraws the dashboard.
export function recoveryCard(report, onChange) {
  if (!report) return null;
  const title = "Replacing your old atrium";
  const card = (...children) => h("section", { class: "dash-card", "aria-labelledby": "recovery-report-title" },
    h("h2", { id: "recovery-report-title" }, title), ...children);
  if (report.recovering) {
    return card(
      h("p", {}, "This atrium is waiting to be confirmed on one of your devices."),
      h("p", { class: "hint" }, "Open Settings, Devices, Pair new device here, and type the words it shows on one of your devices (on the tablet: Settings, Sync, Confirm a new atrium). That device confirms this atrium instead of pairing. Your other devices then offer to follow it."));
  }
  const confirmed = report.by ? `Confirmed by ${report.by}${report.confirmed ? ` ${relativeTime(report.confirmed)}` : ""}.` : "Confirmed.";
  const notes = (n) => `${n} ${n === 1 ? "note" : "notes"}`;
  if (report.closed) {
    if (!report.missing.length) return null;
    return card(
      h("p", {}, `${notes(report.missing.length)} that your devices knew of came back from none of them:`),
      h("ul", {}, report.missing.map((n) => h("li", {}, n.path || n.id))),
      h("p", { class: "hint" }, "If you have a backup of your old atrium, they may be in it."));
  }
  const close = () => openDialog({
    title: "Is every device back?",
    description: report.waiting.length
      ? `${report.waiting.map((d) => d.name).join(", ")} ${report.waiting.length === 1 ? "hasn't" : "haven't"} synced with this atrium yet. Once you say every device is back, the notes none of them sent are listed as lost.`
      : "Once you say every device is back, the notes none of them sent are listed as lost.",
    submitLabel: "Every device is back",
    onSubmit: async () => {
      try {
        await api.post("/api/sync/recovery/close");
      } catch (err) {
        throw new UserError(said(err));
      }
      onChange();
    },
  });
  return card(
    h("p", {}, `${confirmed} Your devices are sending back what they hold.`),
    report.devices.length ? h("p", { class: "hint" }, `Back so far: ${report.devices.map((d) => d.name).join(", ")}.`) : null,
    report.waiting.length ? h("p", { class: "hint" }, `Not back yet: ${report.waiting.map((d) => d.name).join(", ")}.`) : null,
    h("div", { class: "card-actions" }, btn("Every device is back…", "secondary", close)));
}

// loadRecovery is the report, or null when this atrium replaced none.
export async function loadRecovery() {
  try {
    return await api.get("/api/sync/recovery");
  } catch {
    return null;
  }
}
