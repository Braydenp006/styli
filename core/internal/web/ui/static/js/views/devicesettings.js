// The two parts of Settings that belong to this device only and take effect at
// once (no Save button): how the Markdown editor behaves, and the keyboard
// shortcuts. Neither is sent to the atrium.
import { a11y, setA11y } from "../a11y.js";
import { h, setChildren } from "../dom.js";
import { STORAGE_CHOICES, storageChoiceOf, parseCacheGb } from "../settingsform.js";
import { loadMdSettings, saveMdSettings, MD_DEFAULTS } from "../mdsettings.js";
import { NEXUS_PALETTES, nexusPalette, setNexusPalette, stopVars, FADE_NAMES, nexusFade, setNexusFade, pathSuggestions, setPathSuggestions } from "../nexuspalette.js";
import { inWindow, lockWindow } from "../desktopapp.js";
import { SCHEMES, SLOTS, CUSTOM, palette, resetCustom, setCustom, setTheme, themes } from "../themes.js";
import { emptyPage, showArtCard } from "../artcards.js";
import { startCard, startRows } from "../startcard.js";
import { startMini, startTour } from "../tour.js";
import { updateLines } from "../updates.js";
import { allCommands, bindingOf, comboFromEvent, formatCombo, conflictWith, setBinding, resetBinding, resetAll, isCustom, captureKeys, onBindingsChange } from "../keys.js";

let nextId = 0;
const uid = () => `dev-setting-${++nextId}`;

function card(title, intro, ...children) {
  const titleId = uid();
  return h("section", { class: "dash-card settings-card", "aria-labelledby": titleId, id: "card-" + title.toLowerCase().replace(/\W+/g, "-") },
    h("h2", { id: titleId }, title), intro ? h("p", { class: "hint" }, intro) : null, ...children);
}

// ---- look and feel: a colour scheme for light and one for dark ----
export function lookCard() {
  const body = h("div", {});
  const part = (dark) => {
    const t = themes();
    const on = dark ? t.dark : t.light;
    const label = dark ? "Dark mode" : "Light mode";
    const chips = [...SCHEMES.map((s) => [s[0], s[1]]), [CUSTOM, "Make your own"]].map(([id, name]) => {
      const p = palette(dark, id);
      return h("button", { class: "palette-opt theme-opt", type: "button", role: "radio", "data-id": id, "aria-checked": String(id === on), onclick: () => { setTheme(dark, id); draw(`${dark}-${id}`); } },
        h("span", { class: "palette-dots", "aria-hidden": "true" }, ["bg", "surface", "honey"].map((k) => h("span", { class: "palette-dot", style: `background: ${p[k]}` }))), name);
    });
    const own = on !== CUSTOM ? null : h("div", { class: "theme-own" },
      SLOTS.map(([slot, name]) => {
        const id = uid();
        const input = h("input", { type: "color", id, value: "#" + t.custom[dark ? "dark" : "light"][slot] });
        input.addEventListener("input", () => setCustom(dark, slot, input.value)); // drawn as it is picked
        return h("div", { class: "theme-slot" }, h("label", { for: id }, name), input);
      }),
      h("button", { class: "link-button", type: "button", onclick: () => { resetCustom(dark); draw(`${dark}-${CUSTOM}`); } }, "Reset custom colours"));
    return [h("h3", {}, label), h("div", { class: "palette-opts theme-opts", role: "radiogroup", "aria-label": label }, chips), own];
  };
  const draw = (focus) => {
    setChildren(body, part(false), part(true));
    if (focus) { const [d, id] = focus.split("-"); body.querySelectorAll(".theme-opts")[d === "true" ? 1 : 0].querySelector(`[data-id="${id}"]`)?.focus(); }
  };
  draw();
  return card("Look and feel", "Choose a colour scheme for light mode and dark mode separately. Styli follows your computer's light or dark setting. Changes apply at once.", body);
}

// ---- for developers: each drawn page as it looks, without waiting for its moment ----
export function developersCard() {
  const btn = (label, onclick) => h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick }, label);
  const empty = (kind) => () => {
    const dlg = h("dialog", { class: "artcard emptycard", "aria-label": "Preview" }, emptyPage(kind, kind === "audire" ? { onRecord: () => dlg.close() } : {}),
      h("button", { class: "sty-btn sty-btn--ghost emptycard-close", type: "button", onclick: () => dlg.close() }, "Close"));
    dlg.addEventListener("close", () => dlg.remove());
    document.body.append(dlg);
    dlg.showModal();
  };
  return card("For developers", "Shows each of Styli's drawn pages as it looks, without waiting for its moment.",
    h("h3", {}, "First start"),
    h("p", { class: "sty-help" }, "The welcome as a new person sees it, on a made-up library. Your notes are left alone and nothing is kept."),
    h("div", { class: "banner-actions" }, btn("Try the welcome", () => startTour({ fromIntro: true, asTrial: true }))),
    h("h3", {}, "Mini tours"),
    h("p", { class: "sty-help" }, "One for each row of Where to next. They run over sample notes, and nothing is recorded, imported or paired."),
    h("ul", { class: "start-list" }, startRows({ run: (id) => startMini(id, { asTrial: true }), trial: true })),
    h("h3", {}, "Cards"),
    h("div", { class: "banner-actions" }, btn("113 notes", () => showArtCard("milestone113")), btn("1,000 notes", () => showArtCard("milestone1000")),
      btn("Crash", () => showArtCard("crash")), btn("Update", () => showArtCard("update")), btn("Where to next?", () => startCard({ all: true }))),
    h("h3", {}, "Empty pages"),
    h("div", { class: "banner-actions" }, btn("Trash", empty("trash")), btn("Audire", empty("audire")), btn("Nexus", empty("nexus"))));
}

// ---- the Markdown editor ----
export function markdownCard() {
  const s = { ...MD_DEFAULTS, ...loadMdSettings() };
  const apply = (patch) => {
    Object.assign(s, patch);
    saveMdSettings(patch);
    window.dispatchEvent(new CustomEvent("styli:md-settings", { detail: patch })); // open editors follow at once
  };
  const toggle = (key, label, help) => {
    const id = uid();
    const input = h("input", { type: "checkbox", id, checked: !!s[key] });
    input.addEventListener("change", () => apply({ [key]: input.checked }));
    return h("div", { class: "setting" }, h("label", { class: "sty-toggle", for: id }, input, h("span", {}), label), help ? h("p", { class: "sty-help" }, help) : null);
  };
  const select = (key, label, options, numeric = false) => {
    const id = uid();
    const el = h("select", { class: "sty-input", id }, options.map(([v, l]) => h("option", { value: v, selected: String(s[key]) === String(v) }, l)));
    el.addEventListener("change", () => apply({ [key]: numeric ? Number(el.value) : el.value }));
    return h("div", { class: "sty-field setting" }, h("label", { for: id }, label), el);
  };
  const size = () => {
    const id = uid();
    const el = h("input", { class: "sty-input narrow", id, type: "number", min: "11", max: "28", value: String(s.fontSize) });
    el.addEventListener("change", () => {
      const n = Math.min(28, Math.max(11, Math.round(Number(el.value)) || MD_DEFAULTS.fontSize));
      el.value = String(n);
      apply({ fontSize: n });
    });
    return h("div", { class: "sty-field setting" }, h("label", { for: id }, "Text size"), el, h("span", { class: "sty-help" }, "11 to 28 pixels."));
  };
  return card("Markdown editor", "How notes are written on this device. Changes apply at once and are not sent anywhere.",
    select("mode", "Open notes as", [["document", "Document"], ["markdown", "Markdown"]]),
    toggle("vim", "Vim keys", "Normal, insert and visual modes, and :w to save."),
    select("pageWidth", "Page width", [["narrow", "Narrow"], ["medium", "Medium"], ["wide", "Wide"], ["full", "Full width"]]),
    select("font", "Font", [["mono", "Monospace"], ["sans", "Sans-serif"]]),
    size(),
    select("tabSize", "Tab size", [[2, "2 spaces"], [4, "4 spaces"], [8, "8 spaces"]], true),
    toggle("wrap", "Wrap long lines"), toggle("lineNumbers", "Line numbers"), toggle("spellcheck", "Check spelling"),
    toggle("autoPair", "Close brackets and quotes automatically"), toggle("activeLine", "Highlight the current line"));
}

// ---- the Nexus ----
export function nexusCard() {
  // Every palette shows its five colours, as a strip and as dots, so they can be compared before picking.
  const opts = NEXUS_PALETTES.map(([id, label]) => {
    const vars = stopVars(id);
    const strip = h("span", { class: "palette-strip", "aria-hidden": "true", style: `background: linear-gradient(to right, ${vars.map((v) => `var(${v})`).join(", ")})` });
    const dots = h("span", { class: "palette-dots", "aria-hidden": "true" }, vars.map((v) => h("span", { class: "palette-dot", style: `background: var(${v})` })));
    return h("button", { class: "palette-opt", type: "button", role: "radio", "data-id": id, "aria-checked": String(nexusPalette() === id), onclick: () => pick(id) }, strip, dots, label);
  });
  const group = h("div", { class: "palette-opts", role: "radiogroup", "aria-label": "Topic colours" }, opts);
  function pick(id) {
    setNexusPalette(id);
    for (const o of opts) o.setAttribute("aria-checked", String(o.dataset.id === id));
  }

  // Paths (from the itinerarium, now the Nexus's): suggestions on or off, and how faint the rest of the map gets.
  const suggestId = uid();
  const suggestHelp = uid();
  const suggest = h("input", { type: "checkbox", id: suggestId, checked: pathSuggestions(), "aria-describedby": suggestHelp });
  suggest.addEventListener("change", () => setPathSuggestions(suggest.checked));
  const fades = FADE_NAMES.map((name, i) => h("button", { class: "sty-chip", type: "button", role: "radio", "aria-checked": String(nexusFade() === i), onclick: () => fade(i) }, name));
  function fade(i) {
    setNexusFade(i);
    fades.forEach((b, k) => b.setAttribute("aria-checked", String(k === i)));
  }
  return card("Nexus", "How the Nexus colours its topics and shows a picked path, on this device. Linked topics get neighbouring shades. Changes apply at once.",
    h("div", { class: "setting" }, h("p", { class: "sty-help" }, "Topic colours"), group),
    h("h3", {}, "Paths"),
    h("div", { class: "setting" },
      h("label", { class: "sty-toggle", for: suggestId }, suggest, h("span", {}), "Suggested paths"),
      h("span", { class: "sty-help", id: suggestHelp }, "The Paths section offers paths put together from notes that belong together. Nothing is saved until you accept one.")),
    h("div", { class: "setting" }, h("p", { class: "sty-help" }, "Notes off a picked path"),
      h("div", { class: "chip-row", role: "radiogroup", "aria-label": "Notes off a picked path" }, fades)),
    h("p", { class: "hint" }, "The order of suggested paths is set by the atrium, under AI."));
}

// ---- accessibility ----
// This browser's own outlines and motion settings (../a11y.js): each follows the system until set here.
export function accessibilityCard() {
  const row = (label, key, names, values) => {
    const chips = names.map((name, i) => h("button", { class: "sty-chip", type: "button", role: "radio", "aria-checked": String(a11y()[key] === values[i]),
      onclick: () => {
        setA11y({ [key]: values[i] });
        chips.forEach((b, k) => b.setAttribute("aria-checked", String(k === i)));
      } }, name));
    return h("div", { class: "setting" }, h("p", { class: "sty-help" }, label), h("div", { class: "chip-row", role: "radiogroup", "aria-label": label }, chips));
  };
  return card("Accessibility", "These follow your system's accessibility settings until you change them here. They are kept in this browser only.",
    row("Outlines on buttons and fields", "outlines", ["Match more contrast", "Always", "Never"], ["", "on", "off"]),
    row("Motion", "motion", ["Match reduce motion", "Reduce motion", "Full motion"], ["", "reduce", "full"]));
}

// ---- keyboard shortcuts ----
export function shortcutsCard() {
  const rows = h("div", { class: "keys-table" });
  const filter = h("input", { class: "sty-input", type: "search", placeholder: "Find a shortcut", "aria-label": "Find a shortcut" });
  const note = h("p", { class: "hint", role: "status", "aria-live": "polite" });
  let waiting = null; // the command id being given a new key
  let message = null; // { id, text, take? }

  const groups = () => {
    const q = filter.value.trim().toLowerCase();
    const by = new Map();
    for (const c of allCommands()) {
      if (q && !c.label.toLowerCase().includes(q) && !c.group.toLowerCase().includes(q)) continue;
      if (!by.has(c.group)) by.set(c.group, []);
      by.get(c.group).push(c);
    }
    return by;
  };

  function draw() {
    setChildren(rows, [...groups()].map(([name, list]) => h("div", { class: "keys-group" },
      h("h3", {}, name), list.map((c) => row(c)))));
  }

  function row(c) {
    const key = bindingOf(c.id);
    const on = waiting === c.id;
    const btn = c.fixed
      ? h("span", { class: "key-fixed", title: "This shortcut can't be changed" }, formatCombo(key))
      : h("button", { class: "key-btn" + (on ? " is-waiting" : ""), type: "button", "aria-label": `Change the shortcut for ${c.label}`, onclick: () => listen(c.id) },
        on ? "Press the new keys…" : key ? formatCombo(key) : "Not set");
    return h("div", { class: "keys-row" },
      h("span", { class: "keys-label" }, c.label),
      btn,
      c.fixed ? null : h("span", { class: "keys-actions" },
        key ? h("button", { class: "link-button", type: "button", onclick: () => { setBinding(c.id, null); message = null; } }, "Remove") : null,
        isCustom(c.id) ? h("button", { class: "link-button", type: "button", onclick: () => { resetBinding(c.id); message = null; } }, "Reset") : null),
      message?.id === c.id ? h("p", { class: "keys-msg", role: "alert" }, message.text,
        message.take ? [" ", h("button", { class: "link-button", type: "button", onclick: message.take }, `Take it from “${message.takeLabel}”`)] : null) : null);
  }

  // Waits for the next key press and gives it to the command.
  function listen(id) {
    stop();
    waiting = id;
    message = null;
    captureKeys(true);
    window.addEventListener("keydown", onKey, true);
    draw();
  }
  function stop() {
    waiting = null;
    captureKeys(false);
    window.removeEventListener("keydown", onKey, true);
  }
  function onKey(e) {
    e.preventDefault();
    e.stopPropagation();
    if (e.key === "Escape") { stop(); return draw(); }
    const combo = comboFromEvent(e);
    if (!combo) return; // only a modifier so far: keep waiting
    const id = waiting;
    const plain = !/^(Mod|Alt)\+/.test(combo) && !/^(Shift\+)?F\d+$/.test(combo);
    if (plain) { message = { id, text: "Use Ctrl, Alt or ⌘ with the key (or one of the F keys), so typing isn't affected." }; stop(); return draw(); }
    const other = conflictWith(id, combo);
    stop();
    if (other) {
      message = { id, text: `${formatCombo(combo)} is already used by “${other.label}”.`, takeLabel: other.label,
        take: other.fixed ? null : () => { setBinding(other.id, null); setBinding(id, combo); message = null; } };
      return draw();
    }
    setBinding(id, combo);
    message = null;
  }

  const off = onBindingsChange(() => draw());
  filter.addEventListener("input", draw);
  const reset = h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => { stop(); resetAll(); message = null; note.textContent = "Every shortcut is back to its default."; } }, "Reset all shortcuts");
  draw();
  const el = card("Keyboard shortcuts", "Click a shortcut, then press the keys you want. Browsers keep a few keys for themselves (Ctrl+N, Ctrl+W, Ctrl+Tab); those work in the desktop app, or you can give the command other keys here.",
    h("div", { class: "keys-tools" }, filter, reset), note, rows);
  el.addEventListener("remove", off);
  return el;
}

// ---- what this device keeps (only on a device: the atrium holds every note) ----
export function storageCard(api) {
  const status = h("p", { class: "hint", role: "status", "aria-live": "polite" });
  const body = h("div", {});
  const el = card("Storage", "What this device keeps of notes made on other devices. Changes apply at once.", body, status);
  const put = async (patch) => {
    try { draw(await api.put("/api/settings/device", patch)); status.textContent = "Saved."; } catch (err) { status.textContent = `Not saved: ${err.message}`; }
  };
  function draw(s) {
    if (!s.is_device) { el.remove(); return; }
    const d = s.device;
    const chosen = storageChoiceOf(d.online_only);
    const name = uid();
    const radios = STORAGE_CHOICES.map(([id, label, kinds, help]) => {
      const rid = uid();
      const input = h("input", { type: "radio", name, id: rid, checked: chosen === id });
      input.addEventListener("change", () => put({ online_only: kinds }));
      return h("div", { class: "setting" }, h("label", { for: rid }, input, " ", label), h("p", { class: "sty-help" }, help));
    });
    const gbId = uid();
    const gb = h("input", { class: "sty-input narrow", id: gbId, type: "text", inputmode: "decimal", value: d.cache_limit_mb ? String(Math.round((d.cache_limit_mb / 1024) * 10) / 10) : "" });
    const saveGb = h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => {
      const mb = parseCacheGb(gb.value);
      if (mb === null) { status.textContent = "Enter a number of GB, or leave it empty for no limit."; return; }
      put({ cache_limit_mb: mb });
    } }, "Save limit");
    const maidId = uid();
    const maid = h("input", { type: "checkbox", id: maidId, checked: !d.maid_off });
    maid.addEventListener("change", () => put({ maid_off: !maid.checked }));
    const w = s.hub.history.window_minutes;
    const histories = [["hub", "As the atrium", null], ["all", "Keep all", { on: true, window_minutes: w }], ["90", "90 days", { on: true, window_minutes: w, max_age_days: 90 }], ["30", "30 days", { on: true, window_minutes: w, max_age_days: 30 }]];
    const own = d.history;
    const current = !own ? "hub" : own.on && !own.max_versions && !own.per_period ? ({ 0: "all", 90: "90", 30: "30" })[own.max_age_days || 0] ?? "" : "";
    const histId = uid();
    const hist = h("select", { class: "sty-input", id: histId }, current === "" ? h("option", { value: "", selected: true }, "Your own settings") : null,
      histories.map(([v, l]) => h("option", { value: v, selected: v === current }, l)));
    hist.addEventListener("change", () => { const pick = histories.find(([v]) => v === hist.value); if (pick) put({ history: pick[2] }); });
    setChildren(body,
      h("fieldset", { class: "setting" }, h("legend", {}, "What this device keeps"), radios),
      h("h3", {}, "Room for opened notes"),
      h("p", { class: "hint" }, "Notes you open that are not kept here stay for later. When they take more than this, the ones opened longest ago are removed from this device; the atrium keeps them."),
      h("div", { class: "sty-field setting" }, h("label", { for: gbId }, "Limit in GB"), gb, saveGb, h("span", { class: "sty-help" }, "Empty for no limit.")),
      h("h3", {}, "Cleanup on this device"),
      h("div", { class: "setting" }, h("label", { class: "sty-toggle", for: maidId }, maid, h("span", {}), "Clean up old trash and versions"),
        h("p", { class: "sty-help" }, "Once a day, deletes trash and old versions on this device. Off keeps everything here until you delete it. How long trash is kept is under “This device”.")),
      h("div", { class: "sty-field setting" }, h("label", { for: histId }, "Version history on this device"), hist));
  }
  api.get("/api/settings").then(draw, (err) => { status.textContent = `Could not load: ${err.message}`; });
  return el;
}

// ---- the desktop app: keep running with the window closed, open at sign-in ----
// Only in the desktop app's window; both are off until turned on here.
export function desktopCard(api) {
  if (!inWindow) return null;
  const status = h("p", { class: "hint", role: "status", "aria-live": "polite" });
  const body = h("div", {});
  const el = card("Desktop app", "How Styli runs on this computer. Changes apply at once.", body, updateLines((...a) => toggle(...a)), status);
  const put = async (patch) => {
    try { draw(await api.put("/api/window/background", patch)); status.textContent = "Saved."; } catch (err) { status.textContent = `Not saved: ${err.message}`; reload(); }
  };
  const toggle = (checked, label, help, onChange, disabled = false) => {
    const id = uid();
    const input = h("input", { type: "checkbox", id, checked, disabled });
    input.addEventListener("change", () => onChange(input.checked));
    return h("div", { class: "setting" }, h("label", { class: "sty-toggle", for: id }, input, h("span", {}), label), h("p", { class: "sty-help" }, help));
  };
  function draw(s) {
    setChildren(body,
      toggle(s.keep_running, "Keep syncing when the window is closed",
        "Closing the window hides it, and your notes keep syncing. Open Styli again to bring the window back, or choose File, Quit Styli to stop it. If this computer is your atrium, your other devices can keep syncing with it.",
        (on) => put({ keep_running: on })),
      toggle(s.open_at_login, "Open Styli when I sign in",
        s.open_at_login_supported
          ? "Styli starts when you sign in to this computer. With the setting above on, it starts with the window hidden."
          : "Not available on this system yet.",
        (on) => put({ open_at_login: on }), !s.open_at_login_supported));
  }
  // A card that cannot load takes itself away, as the Storage card does.
  const reload = () => api.get("/api/window/background").then(draw, () => el.remove());
  reload();
  return el;
}

// ---- atrium lock: the window on the atrium behind its password ----
// On the atrium's window: the three switches and Lock now. On a device's
// window: a button that locks the atrium's window, if the atrium allows it.
// Anywhere else, or if neither answers, the card takes itself away.
export function windowLockCard(api) {
  if (!inWindow) return null;
  const status = h("p", { class: "hint", role: "status", "aria-live": "polite" });
  const body = h("div", {});
  const el = card("Atrium lock", "Lock the atrium's window behind its password. Your notes keep syncing while it's locked.", body, status);
  const toggle = (checked, label, help, onChange, disabled = false) => {
    const id = uid();
    const input = h("input", { type: "checkbox", id, checked, disabled });
    input.addEventListener("change", () => onChange(input.checked));
    return h("div", { class: "setting" }, h("label", { class: "sty-toggle", for: id }, input, h("span", {}), label), h("p", { class: "sty-help" }, help));
  };

  // This window is the atrium's.
  let current = null;
  const put = async (patch) => {
    try { drawAtrium(await api.put("/api/window/lock", { ...settingsOf(current), ...patch })); status.textContent = "Saved."; }
    catch (err) { status.textContent = `Not saved: ${err.message}`; reloadAtrium(); }
  };
  const settingsOf = (s) => ({ on_system_lock: s.on_system_lock, every: s.every, remote: s.remote });
  function drawAtrium(s) {
    current = s;
    if (!s.available) {
      setChildren(body, h("p", {}, "Set a password for your atrium first, under Browsers. The window then unlocks with it."));
      return;
    }
    const everyId = uid();
    const every = h("select", { class: "sty-input", id: everyId },
      [["", "Never"], ["day", "Every day"], ["week", "Every week"], ["month", "Every month"]].map(([v, l]) => h("option", { value: v, selected: v === s.every }, l)));
    every.addEventListener("change", () => put({ every: every.value }));
    const lockNow = h("button", { class: "sty-btn", type: "button", onclick: lockWindow }, "Lock now");
    setChildren(body,
      toggle(s.on_system_lock, "Lock when this computer locks",
        s.system_lock_supported ? "Styli locks too when you lock this computer or its screensaver starts." : "Not available on this system yet.",
        (on) => put({ on_system_lock: on }), !s.system_lock_supported && !s.on_system_lock),
      h("div", { class: "sty-field setting" }, h("label", { for: everyId }, "Lock on a timer"), every,
        h("span", { class: "sty-help" }, "Counted from the last time you unlocked it.")),
      toggle(s.remote, "Let my other devices lock it",
        "A paired device can lock this window from its settings. Only the password here unlocks it.",
        (on) => put({ remote: on })),
      h("div", { class: "banner-actions" }, lockNow));
  }
  const reloadAtrium = () => api.get("/api/window/lock").then(drawAtrium);

  // This window is a device's.
  function drawDevice(s) {
    if (!s.available || !s.remote) {
      setChildren(body, h("p", {}, s.available
        ? "Your atrium doesn't let other devices lock its window. Turn that on in Settings on the atrium."
        : "Your atrium has no password yet, so its window can't be locked."));
      return;
    }
    const btn = h("button", { class: "sty-btn", type: "button", onclick: async () => {
      btn.disabled = true;
      try { drawDevice(await api.post("/api/atrium-window/lock")); status.textContent = "The atrium's window is locked."; }
      catch (err) { status.textContent = err.message; btn.disabled = false; }
    } }, s.locked ? "Locked" : "Lock the atrium's window");
    btn.disabled = s.locked;
    setChildren(body, h("p", {}, "Lock the atrium's window from here, if you left it open. Only its password unlocks it."), h("div", { class: "banner-actions" }, btn));
  }

  reloadAtrium().catch(() => api.get("/api/atrium-window").then(drawDevice, () => el.remove()));
  return el;
}
