// The "Devices" card on the Settings screen: pair a new device with four magic
// words, then check the emoji match on both screens. The device side runs
// `styli join`. Nothing is saved until the person approves on both devices.
import { startDone } from "../startcard.js";
import { api, ApiError } from "../api.js";
import { h, setChildren } from "../dom.js";
import { describeAddresses, describePairing, folderDevices } from "../pairingtext.js";
import { openDialog } from "../dialogs.js";
import { relativeTime } from "../time.js";
import { showToast } from "../toast.js";

const POLL_MS = 1000;

// pairingCard; the card starts a pairing on its own when it is sent a
// "pair-now" event (File, Pair new device), unless one is already open.
export function pairingCard() {
  let body = h("div", { class: "pair-body", "aria-live": "polite" }); // on a device, a second one for pairing (begin)
  const card = h("section", { class: "dash-card settings-card", "aria-labelledby": "pair-title" },
    h("h2", { id: "pair-title" }, "Devices"),
    h("p", { class: "hint", id: "pair-intro" }, "Pair a new device so it can sync with this atrium. You need the device next to you."),
    body);
  const list = h("div", { class: "device-list" });
  card.insertBefore(list, body);
  let timer = null;
  let busy = false;
  let wantStart = false; // asked from the menu: start once the atrium's pairing state is known
  let atrium = false;
  let grant = false; // "Can pair new devices" for the device being paired; kept across redraws while the emoji are up
  card.addEventListener("pair-now", () => { wantStart = true; if (atrium) call("GET", "/api/pairing"); });

  async function call(method, path, body) {
    if (busy) return;
    busy = true;
    try {
      draw(method === "GET" ? await api.get(path) : await api.post(path, body));
    } catch (err) {
      draw(null, err.message);
    } finally {
      busy = false;
    }
  }

  function poll() {
    clearInterval(timer);
    timer = setInterval(() => {
      if (!card.isConnected) return clearInterval(timer); // the person left the screen
      call("GET", "/api/pairing");
    }, POLL_MS);
  }

  // ---- the devices already paired ----

  function drawDevices(devices) {
    if (!devices.length) return setChildren(list);
    const waiting = devices.filter((d) => d.pending).length;
    setChildren(list, waiting ? h("div", { class: "banner" }, h("span", { class: "grow" }, folderDevices(waiting, ""))) : null,
      h("ul", { class: "device-rows", "aria-label": "Paired devices" }, devices.map((d) => {
      const revoked = !!d.revoked_at;
      const name = d.name || "Unnamed device";
      return h("li", { class: "device-row" + (revoked ? " is-revoked" : "") },
        h("div", { class: "grow" },
          h("strong", {}, name), " ", h("code", { title: d.id }, d.id.slice(0, 8)),
          h("div", { class: "hint" }, revoked
            ? `Revoked ${relativeTime(d.revoked_at)}. It can't sync.`
            : d.pending ? `Came with this folder, paired ${relativeTime(d.paired_at)}. It can't sync unless you trust it.`
            : `Paired ${relativeTime(d.paired_at)}. ${d.last_seen ? `Last seen ${relativeTime(d.last_seen)}.` : "Not seen yet."}`),
          revoked && d.ai_undo ? h("div", { class: "hint" }, `The AI still uses an address it set. Undoing that would ${d.ai_undo.join(", and ")}.`) : null,
          revoked || d.pending ? null : toggle(!!d.admin, "Can pair new devices", (on) => change(d, "admin",
            on ? `“${name}” can now pair new devices.` : `“${name}” can no longer pair new devices.`, { on }))),
        revoked
          ? [d.ai_undo ? button("Undo its AI change", "primary", () => change(d, "ai-undo", "Put back.")) : null, button("Restore access", "secondary", () => restore(d, name))]
          : d.pending
            ? h("div", { class: "card-actions" }, button("Don't trust", "secondary", () => change(d, "revoke", `“${name}” can't sync.`)), button("Trust…", "primary", () => trust(d, name)))
            : button("Revoke", "danger", () => revoke(d, name)));
    })));
  }

  async function loadDevices() {
    try {
      drawDevices((await api.get("/api/devices")).devices);
    } catch {
      setChildren(list); // sync is off, or the atrium is unreachable: the pairing part says so
    }
  }

  async function change(d, verb, done, body) {
    try {
      const out = await api.post(`/api/devices/${d.id}/${verb}`, body);
      drawDevices(out.devices);
      showToast(done);
    } catch (err) {
      showToast(err.message);
      loadDevices(); // put the switch back as it is
    }
  }

  let toggles = 0;
  function toggle(checked, label, onChange) {
    const id = `pair-toggle-${++toggles}`;
    const input = h("input", { type: "checkbox", id, checked });
    input.addEventListener("change", () => onChange(input.checked));
    return h("label", { class: "sty-toggle", for: id }, input, h("span", {}), label);
  }

  const trust = (d, name) => openDialog({
    title: `Trust “${name}”?`,
    description: "It gets to read and change every note here. Only trust a device that is yours and still with you. If you don't know it, or you removed it before, don't trust it.",
    submitLabel: "Trust it",
    onSubmit: () => change(d, "trust", `“${name}” can sync now.`),
  });

  const undoField = (d) => h("label", { class: "sty-toggle" }, h("input", { type: "checkbox", name: "ai", checked: true }), h("span", {}),
    `Also undo its change to the AI: ${d.ai_undo.join(", and ")}`);

  const revoke = (d, name) => openDialog({
    title: `Revoke “${name}”?`,
    description: "It stops syncing at once and can't sync with this atrium again unless you restore it here or pair it as a new device. Nothing is deleted: its notes stay on it and here.",
    fields: d.ai_undo ? [undoField(d)] : [],
    submitLabel: "Revoke", danger: true,
    onSubmit: async (data) => {
      await change(d, "revoke", `Revoked “${name}”.`);
      if (data.get("ai")) await change(d, "ai-undo", `Revoked “${name}”, and put back the AI address it changed.`);
    },
  });

  const restore = (d, name) => openDialog({
    title: `Let “${name}” sync again?`,
    description: "It can sync with this atrium again straight away. Its changes from while it was cut off are merged like any other offline edits. If you revoked it because it was lost or stolen, don't restore it.",
    submitLabel: "Restore access",
    onSubmit: () => change(d, "unrevoke", `“${name}” can sync again.`),
  });

  function button(label, kind, onclick) {
    return h("button", { class: `sty-btn sty-btn--${kind}`, type: "button", onclick }, label);
  }

  function draw(st, error) {
    if (error) {
      clearInterval(timer);
      setChildren(body, h("p", { class: "field-error", role: "alert" }, error),
        button("Try again", "secondary", () => call("GET", "/api/pairing")));
      return;
    }
    const text = describePairing(st);
    const where = describeAddresses(st);
    const whereLine = where ? h("p", { class: st.turned_away?.length ? "field-error" : "hint", role: st.turned_away?.length ? "alert" : null }, where) : null;
    const start = () => call("POST", "/api/pairing");
    const restart = button("Restart", "secondary", start);
    const cancel = () => call("POST", "/api/pairing/cancel");
    if (st.phase !== "comparing") grant = false;
    if (["waiting", "checking", "comparing"].includes(st.phase)) wantStart = false; // one is open: show it
    else if (wantStart) {
      wantStart = false;
      setTimeout(start); // after this call has finished
    }
    switch (st.phase) {
      case "waiting":
        poll();
        setChildren(body,
          h("p", {}, "On the new device, type these words where it asks for the magic words (on a computer without the app, run ", h("code", {}, "styli join"), "):"),
          h("p", { class: "pair-words" }, st.words.replaceAll("-", " ")),
          h("p", { class: "hint" }, text.detail),
          whereLine,
          h("div", { class: "banner-actions" }, restart, button("Cancel", "ghost", cancel)));
        return;
      case "checking":
        poll();
        setChildren(body, h("p", {}, text.headline), whereLine, h("div", { class: "banner-actions" }, restart, button("Cancel", "ghost", cancel)));
        return;
      case "comparing":
        poll();
        setChildren(body,
          h("p", {}, h("strong", {}, text.headline)),
          h("p", {}, "Check that the device shows these six symbols, in this order:"),
          h("ol", { class: "pair-emoji", "aria-label": st.emoji.map((e) => e.name).join(", ") },
            st.emoji.map((e) => h("li", {}, h("span", { class: "pair-emoji-char", "aria-hidden": "true" }, e.char), h("span", { class: "pair-emoji-name" }, e.name)))),
          h("p", { class: "hint" }, text.detail),
          whereLine,
          st.atrium_approved || !atrium ? null : st.first_device
            ? h("p", { class: "hint" }, "This is the first device paired with this atrium, so it can pair new devices too.")
            : h("div", { class: "setting" },
              toggle(grant, "This device can pair new devices too", (on) => { grant = on; }),
              h("p", { class: "sty-help" }, "It could then let any device in. You can change this later in the device list.")),
          h("div", { class: "banner-actions" },
            st.atrium_approved ? null : button("They match", "secondary", () => call("POST", "/api/pairing/approve", { admin: grant })),
            button("They don't match", "danger", cancel)));
        return;
      default: // idle, or a pairing that has ended
        clearInterval(timer);
        if (st.phase === "paired") startDone("pair");
        loadDevices();
        setChildren(body,
          text.headline ? h("p", { class: st.phase === "paired" ? "" : "field-error", role: st.phase === "paired" ? "status" : "alert" }, text.headline) : null,
          text.detail ? h("p", { class: "hint" }, text.detail) : null,
          h("div", { class: "banner-actions" }, button(st.phase === "idle" ? "Pair new device" : st.phase === "paired" ? "Pair another device" : "Restart pairing", "secondary", start)));
    }
  }

  begin();
  return card;

  // On a device (it has paired with an atrium) the card shows how its sync is
  // going; only the atrium lists devices. It pairs new devices too when the
  // atrium lets it (Can pair new devices): the calls go on to the atrium.
  async function begin() {
    try {
      const st = await api.get("/api/sync");
      const syncBody = body;
      body = h("div", { class: "pair-body", "aria-live": "polite" });
      card.append(body);
      showSync(st, syncBody);
      try {
        draw(await api.get("/api/pairing"));
      } catch (err) {
        if (!(err instanceof ApiError) || err.code !== "not_admin") draw(null, err.message);
        // without the switch, nothing to show
      }
    } catch (err) {
      if (!(err instanceof ApiError) || err.code !== "not_device") return draw(null, err.message);
      atrium = true;
      loadDevices();
      call("GET", "/api/pairing");
    }
  }

  function showSync(st, out) {
    card.querySelector("#pair-intro").textContent = `This device syncs with the atrium at ${st.atrium}.`;
    const waiting = st.waiting || [];
    setChildren(out,
      h("p", {}, st.last_sync ? `Last synced ${relativeTime(st.last_sync)}.` : "Not synced yet."),
      st.error ? h("p", { class: "field-error", role: "alert" }, `Can't sync right now: ${st.error}`) : null,
      waiting.length
        ? h("div", {},
          h("p", {}, waiting.length === 1 ? "1 note can't sync yet. Nothing is lost: it stays on this device." : `${waiting.length} notes can't sync yet. Nothing is lost: they stay on this device.`),
          h("ul", { class: "device-rows" }, waiting.map((w) => h("li", { class: "device-row" },
            h("div", { class: "grow" }, h("strong", {}, w.path || w.id), h("div", { class: "hint" }, w.reason))))))
        : null);
    setTimeout(async () => {
      if (!card.isConnected) return; // the person left the screen
      try { showSync(await api.get("/api/sync"), out); } catch { /* the next look at Settings tries again */ }
    }, 5000);
  }
}
