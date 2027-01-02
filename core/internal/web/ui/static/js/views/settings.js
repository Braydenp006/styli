// The settings screen. One form with one Save bar: several of these settings
// decide what gets deleted, so nothing takes effect while you are typing.
// Saving never deletes anything itself; afterwards the screen shows what the
// next cleanup would delete under the new settings.
import { api, ApiError } from "../api.js";
import { h, setChildren, skeleton, words, nameAt } from "../dom.js";
import { href } from "../router.js";
import { openDialog } from "../dialogs.js";
import { showToast } from "../toast.js";
import { toForm, toSettings, sameForm, describeAIProgress, describeAIConverting, describeAILinking, describeLinkNow, plainHttpElsewhere, NAME_MAX, PROFILE_LABELS, PRESET_KINDS, presetId } from "../settingsform.js";
import { browsersCard } from "./browsers.js";
import { pairingCard } from "./pairing.js";
import { changeAtriumCard } from "../atriummove.js";
import { startTour } from "../tour.js";
import { icon, pathIcon } from "../icons.js";
import { SECTIONS, sectionFits } from "../settingsnav.js";
import { developersCard, lookCard, markdownCard, shortcutsCard, nexusCard, accessibilityCard, storageCard, desktopCard, windowLockCard } from "./devicesettings.js";
import { importCard } from "../importnotes.js";
import { startCard } from "../startcard.js";

const AI_POLL_MS = 2000;

let saved = null; // the form values as the atrium has them
let form = null; // the form values as they are on screen
let fields = {}; // form key -> its input
let seq = 0;
let place = { device: false, offline: false }; // a device's page (the desktop app), and whether its atrium is away
let nextId = 0;

let aiCard = null;
let aiStatus = null;
let aiState = null;
let aiError = null;
let aiFinishedNotice = "";
let aiStopBusy = false;
let aiStopRequested = false;
let aiStopError = "";
let aiTimer = null;
let aiLoading = false;
let aiSeq = 0;
let paneObserver = null;
let linkNowBtn = null;
let linkNowReason = null;
let aiLinkError = "";
let presetsBox = null; // the list of PDF presets, redrawn whenever the list changes

export const element = h("form", { class: "settings-view", novalidate: true, autocomplete: "off" });
element.addEventListener("submit", (e) => { e.preventDefault(); save(); });

const dirty = () => !!form && !sameForm(form, saved);
export const isDirty = dirty;

// Warn before the tab closes with unsaved changes.
window.addEventListener("beforeunload", (e) => {
  if (element.isConnected && dirty()) { e.preventDefault(); e.returnValue = ""; }
});
document.addEventListener("visibilitychange", () => { if (aiCard) syncAIPoll(); });
window.addEventListener("hashchange", () => { if (aiCard) syncAIPoll(); });

// Called by the app before it leaves this screen.
export async function canLeave(nextRoute) {
  if (!dirty() || !element.isConnected || nextRoute?.name === "settings") return true;
  return openDialog({
    title: "Leave without saving?",
    description: "You have changes to your settings that haven't been saved.",
    submitLabel: "Leave without saving",
    onSubmit: async () => {},
  });
}

let section = null; // a part to scroll to once drawn, from #/settings/keys
export async function show(route) {
  section = route?.section ?? null;
  if (dirty()) { // unsaved edits stay: coming back to this tab must not reload over them
    const keys = section === "keys" && element.querySelector("#card-keyboard-shortcuts");
    if (keys) showGroup(keys);
    if (section === "pair") pairNow();
    syncAIPoll();
    return;
  }
  const mine = ++seq;
  document.title = "Settings — Styli";
  stopAIPoll();
  drawSkeleton();
  try {
    const s = await api.get("/api/settings");
    if (mine !== seq) return;
    place = { device: !!s.is_device, offline: !!s.atrium_offline };
    saved = toForm(s);
    form = { ...saved };
    draw();
  } catch (err) {
    if (mine !== seq) return;
    saved = form = null;
    setChildren(element, h("h1", { class: "view-title" }, "Settings"), errorBanner(err, show));
  }
}

// The page before the settings are read: its list of sections, and the one that will show.
function drawSkeleton() {
  const listed = (it) => (shownTitles?.size ? shownTitles.has(it.title) : !["Storage", "Desktop app", "Atrium lock"].includes(it.title));
  const title = section === "keys" ? "Keyboard shortcuts" : section === "pair" ? "Devices" : activeGroup ?? "Look and feel";
  setChildren(element, h("h1", { class: "view-title" }, "Settings"), h("p", { class: "view-sub" }, INTRO),
    h("div", { class: "settings-body" },
      skeleton(h("div", { class: "settings-nav" }, h("div", { class: "sty-search" }, icon("search", 18), h("input", { type: "search", placeholder: "Search settings" })), h("p", { class: "hint" }),
        SECTIONS.map(({ group, items }) => h("div", { class: "settings-navgroup" }, h("h3", {}, group), h("div", { class: "settings-navcard" },
          items.filter(listed).map((it) => h("span", { class: "settings-navbtn", "aria-current": String(it.title === title) }, pathIcon(it.icon, 20), h("span", {}, it.title), icon("chevron", 14)))))))),
      h("div", { class: "settings-groups" }, skeleton(title === "Look and feel" ? lookCard()
        : card(title, null, [0, 1, 2, 3].map((i) => h("div", { class: "setting" }, h("span", {}, nameAt(i)), h("span", { class: "sty-help" }, words("What this setting changes, in a few words."))))), true))));
}
const INTRO = "Sections marked “Whole atrium” change every device and are saved together. The rest stay on this one.";

// ---- building the form ----

function id() { return `setting-${++nextId}`; }

function field({ key, label, help, type = "text", width = "", suffix, step, min, max }) {
  const inputId = id();
  const helpId = id();
  const input = h("input", {
    class: "sty-input" + (width ? " " + width : ""), id: inputId, type: step ? "number" : "text", value: form[key],
    autocomplete: "off", spellcheck: "false",
    inputmode: type === "number" ? (step ? "decimal" : "numeric") : false,
    step: step ?? false, min: min ?? false, max: max ?? false,
    "aria-describedby": help ? helpId : false,
    maxlength: step ? false : type === "number" ? "7" : key.endsWith("Name") ? String(NAME_MAX * 2) : key === "aiServer" || key === "aiFilingServer" || key === "aiLinkingServer" ? "300" : "255",
  });
  input.addEventListener("input", () => { form[key] = input.value; touched(); });
  fields[key] = input;
  const error = h("span", { class: "field-error", id: id(), role: "alert", hidden: true });
  input.dataset.errorId = error.id;
  return h("div", { class: "sty-field setting" },
    h("label", { for: inputId }, label),
    suffix ? h("div", { class: "input-row" }, input, h("span", { class: "input-suffix" }, suffix)) : input,
    help ? h("span", { class: "sty-help", id: helpId }, help) : null,
    error);
}

// plainHttpWarning warns, under a reader's address, when notes would cross the network unencrypted.
function plainHttpWarning(key) {
  const note = h("p", { class: "hint field-warning", role: "status" });
  const update = () => {
    const warn = plainHttpElsewhere(form[key]);
    note.hidden = !warn;
    note.textContent = warn ? "This address uses plain http to another machine, so your notes and page pictures cross the network unencrypted. Use https for a reader on another computer." : "";
  };
  fields[key]?.addEventListener("input", update);
  update();
  return note;
}

function toggle({ key, label, help }) {
  const inputId = id();
  const helpId = id();
  const input = h("input", { type: "checkbox", id: inputId, checked: form[key], "aria-describedby": help ? helpId : false });
  input.addEventListener("change", () => { form[key] = input.checked; touched(); });
  fields[key] = input;
  return h("div", { class: "setting" },
    h("label", { class: "sty-toggle", for: inputId }, input, h("span", {}), label),
    help ? h("span", { class: "sty-help", id: helpId }, help) : null);
}

function select({ key, label, options, onChange }) {
  const inputId = id();
  const input = h("select", { class: "sty-input", id: inputId }, options.map(([value, text]) => h("option", { value, selected: form[key] === value }, text)));
  input.addEventListener("change", () => { form[key] = input.value; onChange?.(); touched(); });
  fields[key] = input;
  return h("div", { class: "sty-field setting" }, h("label", { for: inputId }, label), input);
}

// The PDF presets: what the tablet offers when you add a PDF. Each change writes the whole
// list back as one JSON string, so it is seen like any other field's.
function presetsField() {
  const input = h("input", { type: "hidden", value: form.aiPdfPresets ?? "" });
  fields.aiPdfPresets = input;
  const error = h("span", { class: "field-error", id: id(), role: "alert", hidden: true });
  input.dataset.errorId = error.id;
  return h("div", { class: "setting" }, input, error);
}

const readPresets = () => {
  try {
    const list = JSON.parse(form.aiPdfPresets || "[]");
    return Array.isArray(list) ? list : [];
  } catch {
    return [];
  }
};

function editPresets(change) {
  const list = readPresets();
  change(list);
  form.aiPdfPresets = JSON.stringify(list); // the preset being edited has no field of its own
  touched();
}

function presetRow(preset, index, count) {
  const nameId = id();
  const kindId = id();
  const folderId = id();
  const manualId = id();
  const name = h("input", { class: "sty-input", id: nameId, type: "text", value: preset.name ?? "", maxlength: "60", autocomplete: "off", spellcheck: "false" });
  // Typing does not redraw: the cursor stays where it is.
  name.addEventListener("input", () => editPresets((l) => { if (l[index]) l[index].name = name.value; }));
  const kind = h("select", { class: "sty-input", id: kindId },
    PRESET_KINDS.map((k) => h("option", { value: k, selected: preset.kind === k }, PROFILE_LABELS[k])));
  kind.addEventListener("change", () => editPresets((l) => { if (l[index]) l[index].kind = kind.value; }));
  const folder = h("input", { class: "sty-input", id: folderId, type: "text", value: preset.folder ?? "", placeholder: "The folder you are in", autocomplete: "off", spellcheck: "false" });
  folder.addEventListener("input", () => editPresets((l) => { if (l[index]) l[index].folder = folder.value; }));
  const manual = h("input", { type: "checkbox", id: manualId, checked: preset.manual === true });
  manual.addEventListener("change", () => editPresets((l) => { if (l[index]) l[index].manual = manual.checked; }));
  const remove = h("button", { class: "sty-btn sty-btn--secondary", type: "button", disabled: count < 2 }, "Remove");
  remove.addEventListener("click", () => { editPresets((l) => l.splice(index, 1)); drawPresets(); });
  return h("div", { class: "setting" },
    h("div", { class: "sty-field" }, h("label", { for: nameId }, "Name"), name),
    h("div", { class: "sty-field" }, h("label", { for: kindId }, "The AI writes"), kind),
    h("div", { class: "sty-field" }, h("label", { for: folderId }, "Folder"), folder),
    h("div", { class: "setting" }, h("label", { class: "sty-toggle", for: manualId }, manual, h("span", {}), "Only when I ask")),
    h("div", { class: "banner-actions" }, remove));
}

function drawPresets() {
  if (!presetsBox) return;
  const list = readPresets();
  const add = h("button", { class: "sty-btn sty-btn--secondary", type: "button" }, "Add preset");
  add.addEventListener("click", () => {
    editPresets((l) => l.push({ id: presetId("New preset", l.map((p) => p.id)), name: "New preset", kind: "slides", folder: "", manual: false }));
    drawPresets();
  });
  const parts = list.map((preset, i) => presetRow(preset, i, list.length));
  parts.push(h("div", { class: "banner-actions" }, add));
  if (list.length) {
    const offeredId = id();
    const current = list.some((p) => p.id === form.aiDefaultPdfPreset) ? form.aiDefaultPdfPreset : list[0].id;
    const offered = h("select", { class: "sty-input", id: offeredId },
      list.map((p) => h("option", { value: p.id, selected: p.id === current }, p.name)));
    offered.addEventListener("change", () => { form.aiDefaultPdfPreset = offered.value; touched(); });
    parts.push(h("div", { class: "sty-field setting" }, h("label", { for: offeredId }, "Offered first"), offered));
  }
  setChildren(presetsBox, ...parts);
}

function card(title, intro, ...children) {
  const titleId = id();
  return h("section", { class: "dash-card settings-card", "aria-labelledby": titleId },
    h("h2", { id: titleId }, title), intro ? h("p", { class: "hint" }, intro) : null, ...children);
}

let bar;
let nav;
let notice;
let errorSlot;
let deviceDaysField;
let hubOption; // the "use the atrium's setting" choice, whose label shows the atrium's number

const hubTrashText = () => (Number(saved.trashDays) === 0 ? "until deleted by hand" : `${saved.trashDays} days`);

function draw() {
  stopAIPoll();
  aiSeq++;
  aiLoading = false;
  fields = {};
  const deviceDays = field({ key: "deviceDays", label: "Days to keep items on this device", type: "number", width: "narrow", suffix: "days" });
  deviceDaysField = deviceDays;
  const deviceMode = select({
    key: "deviceMode", label: "Trash on this device",
    options: [["hub", ""], ["days", "Keep for a number of days"], ["forever", "Keep until I delete them"]],
    onChange: syncDeviceDays,
  });
  hubOption = fields.deviceMode.querySelector("option[value=hub]");

  nav = h("nav", { class: "settings-nav", "aria-label": "Settings sections" });
  errorSlot = h("div", { class: "slot" });
  notice = h("div", { class: "slot", role: "status", "aria-live": "polite" });
  bar = h("div", { class: "save-bar", role: "region", "aria-label": "Unsaved changes", hidden: true },
    h("span", {}, "You have unsaved changes."),
    h("div", { class: "save-bar-actions" },
      h("button", { class: "sty-btn sty-btn--ghost", type: "button", onclick: discard }, "Discard"),
      h("button", { class: "sty-btn sty-btn--primary", type: "submit" }, "Save changes")));

  aiStatus = h("div", { class: "ai-status" });
  const linkReasonId = id();
  linkNowBtn = h("button", { class: "sty-btn sty-btn--secondary", type: "button", "aria-describedby": linkReasonId, onclick: linkNow }, "Find related notes now");
  linkNowReason = h("span", { class: "hint", id: linkReasonId });
  aiCard = card("AI", "Turn handwritten notebooks into Markdown using a local AI model (the reader). Leave both the address and model empty to turn the reader off.",
    field({ key: "aiServer", label: "Reader address",
      help: "An OpenAI-compatible server on your own network, with http or https, such as localhost:11434/v1 for Ollama." }),
    plainHttpWarning("aiServer"),
    field({ key: "aiModel", label: "Model",
      help: "The reader's context length must be 8192 or more (for Ollama, OLLAMA_CONTEXT_LENGTH)." }),
    field({ key: "aiIdleMinutes", label: "Wait before converting, in minutes", type: "number", width: "narrow",
      help: "How long a notebook must be left alone before the reader converts it. 0 means 20 minutes." }),
    select({ key: "aiProfile", label: "Default kind of notebook", options: Object.entries(PROFILE_LABELS) }),
    select({ key: "aiPdfProfile", label: "Default kind of PDF notebook", options: Object.entries(PROFILE_LABELS) }),
    h("p", { class: "hint" }, "Slides keeps each slide's text with your notes under it. Textbook keeps only what you highlighted and wrote, with page numbers. Don't convert leaves your notes on the PDF."),
    h("h3", {}, "PDF presets"),
    h("p", { class: "hint" }, "When you add a PDF on the tablet, you choose one of these. A preset says what the AI writes, which folder the notebook goes in, and whether to read it only when you ask."),
    presetsBox = h("div", { class: "pdf-presets" }),
    presetsField(),
    h("h3", {}, "Filing"),
    toggle({ key: "aiFilerOn", label: "Let the AI file notes" }),
    h("p", { class: "hint" }, "When this is on, the AI files notes you put in the Inbox folder and handwritten notebooks you leave at the top level, using the reader. It never moves a note you moved yourself, a note you keep in its folder, or a locked note, and it asks at the top of the Tabularium before it makes a new folder. Everything it moves is listed under Activity, with Undo."),
    toggle({ key: "aiFileQuickNotes", label: "File quick notes",
      help: "On by default, even when the AI doesn't file other notes: quick notes wait in the Quick notes folder until the reader files them, once you've left them alone for the wait above. Off, they stay in Quick notes." }),
    field({ key: "aiFilingServer", label: "Filing reader address",
      help: "Leave empty to use the reader above." }),
    plainHttpWarning("aiFilingServer"),
    field({ key: "aiFilingModel", label: "Filing model",
      help: "Leave empty to use the reader above." }),
    h("h3", {}, "Linking"),
    toggle({ key: "aiLinkerOn", label: "Find related notes",
      help: "Looks for notes about the same thing and lists them under each note. It changes nothing in your notes." }),
    field({ key: "aiLinkingServer", label: "Linking reader address",
      help: "An OpenAI-compatible server on your own network that can embed text, with http or https, such as localhost:11434/v1 for Ollama. Leave both empty to turn linking off." }),
    plainHttpWarning("aiLinkingServer"),
    field({ key: "aiLinkingModel", label: "Linking model",
      help: "An embedding model, for example nomic-embed-text. Notes are sent only to this address. Each likely pair is then checked by the filing reader, or the conversion reader if filing is empty." }),
    field({ key: "aiLinkThreshold", label: "How alike notes must be", type: "number", width: "narrow", step: "0.01", min: "0.30", max: "0.99",
      help: "Higher finds fewer, closer notes. 0.75 suits most." }),
    toggle({ key: "aiLinkNightly", label: "Find related notes every night",
      help: "Once a night the atrium looks through every note, as “Find related notes now” does, so the day stays free for reading your notebooks." }),
    field({ key: "aiLinkHour", label: "Hour to start, 0 to 23", type: "number", width: "narrow", step: "1", min: "0", max: "23",
      help: "In the atrium's own time. 3 is three in the morning." }),
    toggle({ key: "aiPathOrderByAI", label: "Let the AI choose the order of suggested paths",
      help: "Off, a suggested path goes from the oldest note to the newest. On, the reader puts the notes in the order it thinks reads best." }),
    h("div", { class: "ai-link-now" },
      h("div", { class: "banner-actions" }, linkNowBtn),
      linkNowReason),
    aiStatus);
  fields.aiLinkerOn.addEventListener("change", syncLinkNow); // the button's state follows the switch on the form

  setChildren(element,
    h("h1", { class: "view-title" }, "Settings"),
    h("p", { class: "view-sub" }, INTRO),
    errorSlot, notice,

    h("div", { class: "settings-body" }, nav, h("div", { class: "settings-groups" },
    lookCard(),
    markdownCard(),
    shortcutsCard(),
    nexusCard(),
    accessibilityCard(),
    storageCard(api),
    desktopCard(api),
    windowLockCard(api),
    importCard(),

    card("This Atrium", null,
      field({ key: "hubName", label: "Atrium name", help: "Shown at the top of the Atrium dashboard." })),

    card("Version history", "Older versions of a note let you look back and restore. Each note can still turn history off for itself.",
      toggle({ key: "historyOn", label: "Keep older versions of notes" }),
      field({ key: "windowMinutes", label: "Combine saves made within", type: "number", width: "narrow", suffix: "minutes",
        help: "Edits made within this time are saved as one version. 0 keeps every save as its own version." }),
      h("h3", {}, "Limits on old versions"),
      h("p", { class: "hint" }, "Leave a limit empty, or at 0, to switch it off. Saving deletes nothing: the maid applies these limits when it next runs, and asks you first if it would delete a lot. A note's newest version is never deleted."),
      field({ key: "maxVersions", label: "Keep at most this many versions of each note", type: "number", width: "narrow" }),
      field({ key: "maxAgeDays", label: "Delete versions older than", type: "number", width: "narrow", suffix: "days" }),
      h("div", { class: "field-row" },
        field({ key: "perPeriod", label: "Keep at most this many versions for each finished", type: "number", width: "narrow" }),
        select({ key: "period", label: "Period", options: [["day", "day"], ["week", "week"], ["month", "month"]] })),
      h("p", { class: "sty-help" }, "For example, 1 per day: today's versions all stay, and from tomorrow only the last version of each day is kept.")),

    card("Trash", null,
      field({ key: "trashDays", label: "Keep items in the trash for", type: "number", width: "narrow", suffix: "days",
        help: "The maid deletes what is older than this. 0 keeps everything until you delete it yourself." })),

    card("Time check", "Before the maid deletes anything, it can ask a time server whether this computer's clock is right, and delete nothing if it isn't. A wrong clock could otherwise make it delete the wrong things.",
      toggle({ key: "timeOn", label: "Check the clock before deleting anything",
        help: "This contacts the server below. It sends none of your notes: it only tells that server this address asked for the time." }),
      field({ key: "timeServer", label: "Time server", help: "A name or address, like pool.ntp.org. Use your router's address to keep the check on your own network." })),

    aiCard,

    // Who may reach the atrium is decided on its own page only, never from a device.
    place.device ? null : card("Sign-in attempts", "After 10 wrong links or passwords in a minute, the atrium waits a minute before taking more. This only matters when the atrium is open to a network others use.",
      toggle({ key: "signInPerAddress", label: "Count wrong tries for each network address",
        help: "Wrong tries from one address then make only that address wait, instead of every browser. Leave this off if the atrium sits behind a reverse proxy: every browser then has the proxy's address." })),
    place.device ? null : card("Changes from devices", "Paired phones, tablets and laptops can change the settings under Atrium.",
      toggle({ key: "devicesNeedPassword", label: "Ask for the atrium's password first",
        help: "A device then asks for the password before its first change, and again after 10 minutes. Set a password under Browsers first." })),

    browsersCard(),
    pairingCard(),
    changeAtriumCard(),
    // localAICard() (../localai.js) is left out while On-device AI is hidden: nothing on the desktop runs it yet (docs/LOCAL-AI.md).

    card("This device", null,
      field({ key: "deviceName", label: "Device name", help: "How this device is shown in the Atrium." }),
      deviceMode, deviceDays),

    card("About", "How Styli treats your notes, how usable it is for everyone, and the open-source software it is built with.",
      h("div", { class: "banner-actions", style: "margin-bottom: var(--space-2)" },
        h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => startTour({ fromIntro: false }) }, "Replay tour"),
        h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => startCard({ all: true }) }, "Where to next?")),
      legalDoc("privacy", "Privacy policy"),
      legalDoc("accessibility", "Accessibility statement"),
      legalDoc("licences", "Open-source licences")),
    developersCard())),
    bar);
  drawPresets();
  drawAIStatus();
  buildNav();
  if (place.offline) showAtriumAway();
  if (section === "pair") pairNow();
  observePane();
  syncDeviceDays();
}

// legalDoc is one of the documents under About, fetched from the core the first
// time it is opened. "# " and "## " lines are headings (the first, the title,
// is the summary already), and blank lines part paragraphs.
function legalDoc(name, label) {
  const body = h("div", { class: "legal-doc" });
  let asked = false;
  return h("details", {
    class: "legal",
    ontoggle: async (e) => {
      if (!e.currentTarget.open || asked) return;
      asked = true;
      setChildren(body, h("p", { class: "hint" }, "Loading…"));
      try {
        const r = await fetch(`/api/legal/${name}`);
        if (!r.ok) throw new Error(`${r.status}`);
        const paras = (await r.text()).trim().split(/\n{2,}/).map((s) => s.trim()).filter(Boolean).slice(1);
        setChildren(body, paras.map((p, idx) => {
          const mdHead = /^(#{1,2})\s+(.*)$/.exec(p);
          const eqHead = /^==\s*(.*?)\s*==$/.exec(p);
          if (mdHead || eqHead) return h("h3", { class: "legal-head" }, mdHead ? mdHead[2] : eqHead[1]);
          if (p.startsWith("Last updated")) return h("p", { class: "legal-meta" }, p);
          const lines = p.split("\n").map((l) => l.trim()).filter(Boolean);
          if (lines.length && lines.every((l) => l.startsWith("- ") || l.startsWith("* "))) {
            return h("ul", { class: "legal-list" }, ...lines.map((l) => h("li", {}, l.slice(2).trim())));
          }
          if (name === "licences" && idx > 0 && (p.startsWith("Copyright") || p.startsWith("Permission ") || p.startsWith("Redistribution ") || lines.length >= 3)) {
            return h("div", { class: "legal-licence" }, p);
          }
          return h("p", {}, p);
        }));
      } catch {
        asked = false;
        setChildren(body, h("p", { class: "hint" }, "This could not be loaded. Close it and open it again to try once more."));
      }
    },
  }, h("summary", {}, label), body);
}

// pairNow opens the Devices section and has it start a pairing (File, Pair
// new device). The address goes back to #/settings, so a reload doesn't
// start another.
function pairNow() {
  section = null;
  history.replaceState(null, "", href.settings());
  const card = element.querySelector("#pair-title")?.closest(".settings-card");
  if (!card) return;
  showGroup(card);
  card.dispatchEvent(new CustomEvent("pair-now"));
}

// On a device whose atrium can't be reached, the Atrium sections show the settings this device last heard, and can't be
// changed: a change is never kept to send later, where it could land over a newer one.
function showAtriumAway() {
  setChildren(notice, h("p", { class: "hint" }, "Can't reach your atrium. The sections marked “Whole atrium” show the settings this device last heard; connect to change them."));
  for (const c of element.querySelectorAll(".settings-card")) {
    if (!c.classList.contains("is-shared")) continue;
    for (const el of c.querySelectorAll("input, select, textarea, button")) el.disabled = true;
  }
}

// ---- the list of sections: one is shown at a time ----
let activeGroup = null; // the title of the section on show, kept while the form is redrawn
let shownTitles = null; // the sections this atrium or device has, as last listed in this browser
try { shownTitles = new Set(JSON.parse(localStorage.getItem("styli-sections"))); } catch { /* nothing kept */ }
let query = ""; // what the search over the list holds
const groupTitle = (c) => c.querySelector("h2").textContent;

function showGroup(card) {
  activeGroup = groupTitle(card);
  for (const c of element.querySelectorAll(".settings-card")) c.classList.toggle("is-off", c !== card); // not "hidden": some cards show and hide themselves
  for (const b of nav.querySelectorAll(".settings-navbtn")) b.setAttribute("aria-current", String(b.dataset.title === activeGroup));
  syncAIPoll();
}

function buildNav() {
  const cards = [...element.querySelectorAll(".settings-card")];
  const byTitle = new Map(cards.map((c) => [groupTitle(c), c]));
  shownTitles = new Set(byTitle.keys());
  try { localStorage.setItem("styli-sections", JSON.stringify([...shownTitles])); } catch { /* no room: the usual list next time */ }
  const find = h("input", { type: "search", placeholder: "Search settings", "aria-label": "Search settings", value: query });
  const none = h("p", { class: "hint", role: "status" });
  const groups = SECTIONS.map(({ group, items }) => {
    const btns = items.filter((it) => byTitle.has(it.title)).map((it) => {
      const c = byTitle.get(it.title);
      if (it.shared && !c.classList.contains("is-shared")) {
        c.classList.add("is-shared");
        c.querySelector("h2").after(h("span", { class: "sty-chip settings-scope" }, "Whole atrium"));
      }
      return { it, el: h("button", { class: "settings-navbtn", type: "button", "data-title": it.title, onclick: () => showGroup(c) },
        pathIcon(it.icon, 20), h("span", {}, it.title), icon("chevron", 14)) };
    });
    return { btns, el: h("div", { class: "settings-navgroup" }, h("h3", {}, group), h("div", { class: "settings-navcard" }, btns.map((b) => b.el))) };
  });
  const filter = () => {
    query = find.value;
    for (const g of groups) {
      for (const b of g.btns) b.el.hidden = !sectionFits(b.it, query);
      g.el.hidden = g.btns.every((b) => b.el.hidden);
    }
    none.textContent = groups.every((g) => g.el.hidden) ? "No settings match." : "";
  };
  find.addEventListener("input", filter);
  find.addEventListener("keydown", (e) => {
    if (e.key === "Enter") { e.preventDefault(); nav.querySelector(".settings-navbtn:not([hidden])")?.click(); } // not a save
  });
  setChildren(nav, h("label", { class: "sty-search" }, icon("search", 18), find), none, groups.map((g) => g.el));
  filter();
  const want = section === "keys" ? "Keyboard shortcuts" : section === "pair" ? "Devices" : activeGroup;
  showGroup(byTitle.get(want) || cards[0]);
  // A card that takes itself away (Browsers, on a device) also leaves the list.
  groupsObserver?.disconnect();
  groupsObserver = new MutationObserver(() => { if (element.querySelectorAll(".settings-card").length !== cards.length) buildNav(); });
  groupsObserver.observe(element.querySelector(".settings-groups"), { childList: true });
}
let groupsObserver = null;

function syncDeviceDays() {
  deviceDaysField.hidden = form.deviceMode !== "days";
  hubOption.textContent = `Use the Atrium's setting (${hubTrashText()})`;
}

// ---- changing and saving ----

function touched() {
  bar.hidden = !dirty();
  setChildren(notice); // a "Saved" message is about the last save, not this edit
  for (const input of Object.values(fields)) clearError(input);
}

function discard() {
  form = { ...saved };
  setValues();
  touched();
}

function setValues() {
  for (const [key, input] of Object.entries(fields)) {
    if (input.type === "checkbox") input.checked = form[key];
    else input.value = form[key];
  }
  syncDeviceDays();
  drawPresets();
}

function clearError(input) {
  const slot = input.dataset?.errorId && document.getElementById(input.dataset.errorId);
  if (slot) slot.hidden = true;
  input.removeAttribute("aria-invalid");
}

function showErrors(errors) {
  let first = null;
  for (const [key, message] of Object.entries(errors)) {
    const input = fields[key];
    const slot = document.getElementById(input.dataset.errorId);
    slot.textContent = message;
    slot.hidden = false;
    input.setAttribute("aria-invalid", "true");
    first ||= input;
  }
  const card = first?.closest(".settings-card");
  if (card) showGroup(card); // the mistake may be in a section that is not on show
  first?.focus();
}

async function save() {
  setChildren(errorSlot);
  setChildren(notice);
  const out = toSettings(form);
  if (out.errors) {
    // A hidden "days" box that is not in use must not block saving; toSettings already ignores it.
    return showErrors(out.errors);
  }
  const wasReaderOff = !saved.aiServer && !saved.aiModel;
  const buttons = bar.querySelectorAll("button");
  buttons.forEach((b) => (b.disabled = true));
  try {
    saved = toForm(await api.put("/api/settings/hub", out.hub)); // the atrium part is saved first, and shown as saved even if the device part fails
    bar.hidden = !dirty();
    saved = toForm(await api.put("/api/settings/device", out.device));
  } catch (err) {
    setChildren(errorSlot, errorBanner(err, save, "Your changes haven't been fully saved."));
    buttons.forEach((b) => (b.disabled = false));
    if (saved.aiServer && aiOnScreen()) refreshAI({ force: true });
    return;
  }
  const turnedReaderOn = wasReaderOff && !!saved.aiServer;
  form = { ...saved };
  setValues();
  bar.hidden = true;
  buttons.forEach((b) => (b.disabled = false));
  showToast("Settings saved.");
  await showPreview();
  if (turnedReaderOn) {
    const st = await refreshAI({ force: true });
    if (st && st.held > 0) {
      await askConvertAll(st.held, { cancelLabel: "Only from now on" });
    } else if (!st && aiError && !aiError.noReader && !aiOnScreen()) {
      setChildren(errorSlot, errorBanner(new ApiError(0, "ai", aiError.message), () => refreshAI({ force: true })));
    }
  } else if (aiOnScreen() || !saved.aiServer) {
    await refreshAI({ force: true });
  }
}

// ---- the AI reader status, convert-all prompt, progress polling and finding related notes ----

const aiOnScreen = () => !!aiCard && aiCard.isConnected && !aiCard.classList.contains("is-off") && !aiCard.closest("[hidden]");
const canPollAI = () => aiOnScreen() && document.visibilityState !== "hidden";

function observePane() {
  paneObserver?.disconnect();
  paneObserver = null;
  const pane = element.closest("[data-note]");
  if (!pane) return;
  paneObserver = new MutationObserver(syncAIPoll);
  paneObserver.observe(pane, { attributes: true, attributeFilter: ["hidden"] });
}

function stopAIPoll() {
  clearTimeout(aiTimer);
  aiTimer = null;
}

function scheduleAIPoll() {
  stopAIPoll();
  if ((!aiState?.converting && !aiState?.linking) || !canPollAI()) return;
  aiTimer = setTimeout(() => {
    aiTimer = null;
    if (!canPollAI()) return;
    refreshAI();
  }, AI_POLL_MS);
}

function syncAIPoll() {
  if (!canPollAI()) {
    stopAIPoll();
    return;
  }
  refreshAI();
}

async function refreshAI({ force = false } = {}) {
  if (aiLoading && !force) return null;
  const mine = ++aiSeq;
  aiLoading = true;
  try {
    const st = await api.get("/api/ai");
    if (mine !== aiSeq) return null;
    applyAIState(st);
    return st;
  } catch (err) {
    if (mine !== aiSeq) return null;
    stopAIPoll();
    if (err instanceof ApiError && err.code === "no_reader") {
      aiState = null;
      aiError = { message: err.message, noReader: true };
    } else {
      aiError = { message: err instanceof ApiError ? err.message : "Something went wrong.", noReader: false };
    }
    drawAIStatus();
    return null;
  } finally {
    if (mine === aiSeq) aiLoading = false;
  }
}

function applyAIState(st) {
  const wasConverting = !!aiState?.converting;
  aiError = null;
  aiState = st;
  if (!st.converting) aiStopError = "";
  if (st.converting) {
    aiFinishedNotice = "";
  } else if (aiStopRequested && wasConverting) {
    aiStopRequested = false;
    const left = st.held || 0;
    aiFinishedNotice = left > 0
      ? `Stopped. ${left} ${left === 1 ? "notebook was" : "notebooks were"} left unconverted.`
      : "Stopped. No notebooks were left unconverted.";
  } else if (wasConverting && st.total > 0) {
    const ok = st.total - (st.failed || 0);
    aiFinishedNotice = st.failed > 0
      ? `Converted ${ok} of ${st.total} ${st.total === 1 ? "page" : "pages"} (${st.failed} failed).`
      : `Finished converting ${st.total} ${st.total === 1 ? "page" : "pages"}.`;
  }
  drawAIStatus();
  scheduleAIPoll();
}

function drawAIStatus() {
  if (!aiStatus) return;
  syncLinkNow();
  if (aiError) {
    aiStatus.dataset.held = "0";
    if (aiError.noReader) {
      setChildren(aiStatus, h("p", { class: "hint" }, aiError.message));
      return;
    }
    setChildren(aiStatus, h("div", { class: "ai-status-error" },
      h("p", { class: "field-error", role: "alert" }, aiError.message),
      h("div", { class: "banner-actions" },
        h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => refreshAI({ force: true }) }, "Try again"))));
    return;
  }
  if (!aiState) {
    aiStatus.dataset.held = "0";
    setChildren(aiStatus);
    return;
  }
  const held = aiState.held || 0;
  const shownHeld = aiState.reader && held > 0 ? held : 0;
  const linkingText = describeAILinking(aiState);
  const existingLinking = aiStatus.querySelector(".ai-linking-status");
  const existingProgress = aiStatus.querySelector("progress");
  const errShown = !!aiStatus.querySelector(".ai-link-error");
  // Update the status in place while polling so keyboard focus isn't lost every 2 s.
  if (aiState.converting && existingProgress && errShown === !!aiLinkError && Number(aiStatus.dataset.held || 0) === shownHeld && !!existingLinking === !!linkingText) {
    const text = describeAIProgress(aiState);
    if (aiState.total > 0) {
      existingProgress.max = aiState.total;
      existingProgress.value = aiState.done;
    } else {
      existingProgress.max = 1;
      existingProgress.removeAttribute("value");
    }
    existingProgress.setAttribute("aria-valuetext", text);
    existingProgress.textContent = text;
    aiStatus.querySelector(".ai-progress-text").textContent = text;
    const label = aiStatus.querySelector(".ai-progress-head label");
    if (label) label.textContent = describeAIConverting(aiState);
    const stopBtn = aiStatus.querySelector(".ai-stop");
    if (stopBtn) stopBtn.disabled = aiStopBusy;
    if (linkingText) existingLinking.textContent = linkingText;
    return;
  }
  if (!aiState.converting && linkingText && existingLinking && errShown === !!aiLinkError && Number(aiStatus.dataset.held || 0) === shownHeld) {
    existingLinking.textContent = linkingText; // only how many pairs are left changes while it runs
    return;
  }

  aiStatus.dataset.held = String(shownHeld);
  const parts = [];
  if (aiState.converting) {
    const progressId = id();
    const text = describeAIProgress(aiState);
    const attrs = { class: "sty-progress", id: progressId, max: String(aiState.total > 0 ? aiState.total : 1), "aria-valuetext": text };
    if (aiState.total > 0) attrs.value = String(aiState.done);
    parts.push(h("div", { class: "ai-progress" },
      h("div", { class: "ai-progress-head" },
        h("label", { for: progressId }, describeAIConverting(aiState)),
        h("span", { class: "ai-progress-text" }, text),
        h("button", { class: "sty-btn sty-btn--secondary ai-stop", type: "button", disabled: aiStopBusy, onclick: stopConvertAll }, "Stop")),
      h("progress", attrs, text),
      aiStopError ? h("p", { class: "field-error", role: "alert" }, aiStopError) : null));
    if (linkingText) parts.push(h("p", { class: "hint ai-linking-status" }, linkingText));
  } else {
    if (linkingText) parts.push(h("p", { class: "hint ai-linking-status", role: "status" }, linkingText));
    if (aiFinishedNotice) parts.push(h("p", { class: "hint", role: "status" }, aiFinishedNotice));
  }
  if (shownHeld > 0) {
    const msg = shownHeld === 1 ? "1 notebook has not been converted yet." : `${shownHeld} notebooks have not been converted yet.`;
    parts.push(h("div", { class: "ai-convert-all" },
      h("p", { class: "hint" }, msg),
      h("div", { class: "banner-actions" },
        h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => askConvertAll(shownHeld, { cancelLabel: "Cancel" }) }, "Convert all notebooks"),
        h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => askConvertAndLink(shownHeld) }, "Convert all and find related notes"))));
  }
  if (aiLinkError) parts.push(h("p", { class: "field-error ai-link-error", role: "alert" }, aiLinkError));
  setChildren(aiStatus, ...parts);
}

// Ends "convert all". The page being read right now may finish first, so the notice comes when the bar goes.
async function stopConvertAll() {
  if (aiStopBusy) return;
  aiStopBusy = true;
  aiStopError = "";
  drawAIStatus();
  try {
    const st = await api.post("/api/ai/stop");
    aiStopRequested = true;
    aiStopBusy = false;
    applyAIState(st);
  } catch (err) {
    aiStopBusy = false;
    aiStopError = err instanceof ApiError ? err.message : "Couldn't stop converting. Try again.";
    aiStatus.dataset.held = "-1"; // forces a full redraw so the error shows
    drawAIStatus();
  }
}

function askConvertAll(held, { cancelLabel = "Only from now on" } = {}) {
  const title = held === 1
    ? "Convert the 1 notebook you already have?"
    : `Convert the ${held} notebooks you already have?`;
  return openChoiceDialog({
    title,
    description: "The reader will turn your existing handwritten pages into Markdown in the background.",
    submitLabel: "Convert all now",
    cancelLabel,
    onSubmit: async () => {
      const st = await api.post("/api/ai/convert-all");
      applyAIState(st);
    },
  });
}

// "Convert all and find related notes": read what is not converted yet, then compare every
// note. Nothing is converted again while the reader is already at it, and a refusal that
// only says nothing is held is ignored: the point is the comparing.
function askConvertAndLink(held) {
  const title = held === 1
    ? "Convert the 1 notebook you already have and find related notes?"
    : `Convert the ${held} notebooks you already have and find related notes?`;
  return openChoiceDialog({
    title,
    description: "Read every notebook that is not converted yet, then find which notes are related. This can take a while on a large vault.",
    submitLabel: "Start",
    cancelLabel: "Cancel",
    onSubmit: async () => {
      aiLinkError = "";
      const now = aiState;
      let started = false;
      if (now && (Number(now.held) > 0 || now.converting !== true)) {
        try {
          applyAIState(await api.post("/api/ai/convert-all"));
          started = true;
        } catch (err) {
          if (!isNothingHeld(err)) throw err;
        }
      }
      try {
        applyAIState(await api.post("/api/ai/link-now"));
      } catch (err) {
        if (err instanceof ApiError && err.code === "no_linker") {
          aiLinkError = [started ? "Conversion did start." : "", err.message, linkerHint()].filter(Boolean).join(" ");
          drawAIStatus();
          return; // the dialog closes and the card says what is missing
        }
        throw err;
      }
    },
  });
}

const isNothingHeld = (err) => err instanceof ApiError && (err.code === "nothing_held" || /held/i.test(err.message));

// Where the switch is, for a linker refusal while the switch on the form is off.
const linkerHint = () => (form?.aiLinkerOn === false ? "The “Find related notes” switch is in the Linking section on this page." : "");

async function linkNow() {
  if (linkNowBtn?.disabled) return;
  aiLinkError = "";
  try {
    applyAIState(await api.post("/api/ai/link-now"));
  } catch (err) {
    aiLinkError = err instanceof ApiError && err.code === "no_linker"
      ? [err.message, linkerHint()].filter(Boolean).join(" ")
      : err instanceof ApiError ? err.message : "Something went wrong.";
  }
  drawAIStatus();
}

// The "Find related notes now" button follows the switch on the form and the linking state.
function syncLinkNow() {
  if (!linkNowBtn) return;
  const d = describeLinkNow({ linkerOn: form?.aiLinkerOn === true, linking: aiState?.linking === true });
  linkNowBtn.disabled = d.disabled;
  setChildren(linkNowReason, d.reason || null);
}

function openChoiceDialog({ title, description, submitLabel, cancelLabel, onSubmit }) {
  return new Promise((resolve) => {
    const titleId = id();
    const error = h("p", { class: "dialog-error", role: "alert", hidden: true });
    const submit = h("button", { class: "sty-btn sty-btn--primary", type: "submit" }, submitLabel);
    const cancel = h("button", { class: "sty-btn sty-btn--ghost", type: "button", onclick: () => dlg.close() }, cancelLabel);
    const dlgForm = h("form", { class: "dialog-form", method: "dialog" },
      h("h2", { id: titleId }, title),
      description ? h("p", { class: "dialog-text" }, description) : null,
      error,
      h("div", { class: "dialog-actions" }, cancel, submit));
    const dlg = h("dialog", { class: "dialog", "aria-labelledby": titleId }, dlgForm);
    dlgForm.addEventListener("submit", async (e) => {
      e.preventDefault();
      submit.disabled = cancel.disabled = true;
      error.hidden = true;
      try {
        await onSubmit();
        dlg.close("ok");
        return;
      } catch (err) {
        error.textContent = err instanceof ApiError ? err.message : "Something went wrong.";
        error.hidden = false;
      }
      submit.disabled = cancel.disabled = false;
    });
    dlg.addEventListener("close", () => {
      dlg.remove();
      resolve(dlg.returnValue === "ok");
    });
    document.body.append(dlg);
    dlg.showModal();
  });
}

// What the next cleanup would delete under the settings just saved.
async function showPreview() {
  try {
    const p = await api.get("/api/maid/preview");
    const v = p.history.would_delete;
    const t = p.trash.would_delete;
    setChildren(notice, h("div", { class: "banner" },
      h("span", { class: "grow" },
        v + t === 0
          ? "Saved. With these settings, the next cleanup would delete nothing."
          : `Saved. With these settings, the next cleanup would delete ${v} old ${v === 1 ? "version" : "versions"} and ${t} ${t === 1 ? "item" : "items"} from the trash. Nothing is deleted until it runs, and it asks you first if that is a lot.`),
      h("a", { href: href.dashboard() }, "See the dashboard")));
  } catch {
    setChildren(notice, h("div", { class: "banner" }, "Saved."));
  }
}

function errorBanner(err, retry, lead) {
  return h("div", { class: "banner banner--danger", role: "alert" },
    h("span", { class: "grow" }, lead ? `${lead} ` : "", err instanceof ApiError ? err.message : "Something went wrong."),
    h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: retry }, "Try again"));
}
