// The settings form and the settings the atrium stores, converted both ways.
// Pure functions, so they are tested without a browser.
//
// The form keeps everything as text and booleans, the way the inputs hold it.
// toSettings checks the text and turns it into what the atrium accepts, or says
// what is wrong with which field. The limits mirror the atrium's own checks, so a
// mistake is caught here with a friendly message before the atrium has to refuse it.

// [smallest, largest, what it is, the unit]
const LIMITS = {
  windowMinutes: [0, 10080, "How long to combine saves", " minutes"],
  maxVersions: [0, 100000, "The most versions to keep", ""],
  maxAgeDays: [0, 36500, "The number of days", " days"],
  perPeriod: [0, 1000, "The number of versions per period", ""],
  trashDays: [0, 36500, "How long to keep the trash", " days"],
  deviceDays: [0, 36500, "How long to keep the trash on this device", " days"],
  aiIdleMinutes: [0, 1440, "Wait before converting", " minutes"],
  aiLinkHour: [0, 23, "The hour", ""],
};

export const NAME_MAX = 100;
export const DEFAULT_TIME_SERVER = "pool.ntp.org";

// The kinds of notebook the reader can be told to expect, and how each is named. The atrium's default is "page", and it
// is stored by leaving the setting out. A kind this screen does not know is shown, and saved, as the default.
export const PROFILE_LABELS = { page: "Page", slides: "Slides", textbook: "Textbook", none: "Don't convert" };
export const DEFAULT_PROFILE = "page";

// The default kind for PDF notebooks. The atrium's default is "slides", and it is stored by leaving the setting out.
export const DEFAULT_PDF_PROFILE = "slides";

// The PDF presets while none are saved (settings.PresetTemplates in the core). They are stored by leaving pdf_presets out.
export const PRESET_TEMPLATES = [
  { id: "slides", name: "Lecture slides", kind: "slides", folder: "", manual: false },
  { id: "textbook", name: "Textbook", kind: "textbook", folder: "", manual: false },
];
export const PRESET_KINDS = ["slides", "textbook", "none"];

// The form keeps the presets as one JSON string, so a change is seen like any other field's.
const presetsText = (list) => JSON.stringify(list.map((p) => ({
  id: String(p.id ?? ""), name: String(p.name ?? ""), kind: PRESET_KINDS.includes(p.kind) ? p.kind : "slides",
  folder: String(p.folder ?? ""), manual: p.manual === true,
})));

// A new preset's id, from its name: a-z, 0-9 and "-", at most 40, not one of taken.
export function presetId(name, taken) {
  const base = String(name).toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 34) || "preset";
  let id = base;
  for (let n = 2; taken.includes(id); n++) id = `${base}-${n}`;
  return id;
}

// A preset's folder: "" or a path from the top whose parts are not empty, hidden or a notebook, as the atrium checks.
export function presetFolderOK(f) {
  if (f === "") return true;
  if (f.length > 200 || /[\\:]/.test(f) || hasControl(f)) return false;
  return f.split("/").every((part) => part !== "" && !part.startsWith(".") && !part.toLowerCase().endsWith(".ink"));
}

// The kind of notebook stored (`""` or absent) as the dropdown's value.
export const profileFormValue = (name) => (PROFILE_LABELS[name] ? name : DEFAULT_PROFILE);

// What to store for the dropdown's value: the default kind is stored as absent.
export const profileSetting = (value) => (PROFILE_LABELS[value] && value !== DEFAULT_PROFILE ? value : "");

// How alike two notes must be before the AI puts them together. The usual value is the atrium's own default, and it is
// stored by leaving the setting out.
export const LINK_THRESHOLD_MIN = 0.3;
export const LINK_THRESHOLD_MAX = 0.99;
export const LINK_THRESHOLD_USUAL = 0.75;

// The threshold field as the number to store: {} means the usual value, which is saved by leaving the field out.
// { value } is another number, and { error } says what is wrong with what was typed.
export function linkThresholdSetting(text) {
  const t = String(text ?? "").trim();
  if (t === "") return {}; // empty is the usual value
  if (!/^\d+(\.\d+)?$/.test(t)) return { error: "Enter a number between 0.30 and 0.99, like 0.75." };
  const n = Number(t);
  if (n < LINK_THRESHOLD_MIN || n > LINK_THRESHOLD_MAX) {
    return { error: `How alike notes must be works from ${LINK_THRESHOLD_MIN.toFixed(2)} to ${LINK_THRESHOLD_MAX.toFixed(2)}. ${LINK_THRESHOLD_USUAL} suits most notes.` };
  }
  return n === LINK_THRESHOLD_USUAL ? {} : { value: n };
}

// A stored threshold as the field holds it: the usual value when it is absent.
export const linkThresholdFormValue = (n) => (typeof n === "number" && n !== LINK_THRESHOLD_USUAL ? String(n) : String(LINK_THRESHOLD_USUAL));

const utf8Bytes = (s) => new TextEncoder().encode(s).length;
const hasControl = (s) => /[\x00-\x1f\x7f]/.test(s);

// What the atrium returned (GET /api/settings) as form values.
export function toForm(s) {
  const h = s.hub;
  const own = s.device.trash_retention_days;
  const ai = h.ai ?? {};
  const conv = ai.conversion ?? {};
  const filing = ai.filing ?? {};
  const linking = ai.linking ?? {};
  const { conversion: _conv, filing: _filing, linking: _linking, filer_on: filerOn, idle_minutes: _idle,
    default_profile: profile, default_pdf_profile: pdfProfile, linker_on: linkerOn, link_threshold: threshold,
    link_nightly: linkNightly, link_hour: linkHour, path_order_by_ai: pathOrderByAI, quick_notes_stay: quickStay,
    pdf_presets: pdfPresets, default_pdf_preset: defaultPdfPreset, ...aiRest } = ai;
  return {
    hubName: h.name,
    historyOn: h.history.on,
    windowMinutes: String(h.history.window_minutes),
    maxVersions: String(h.history.max_versions),
    maxAgeDays: String(h.history.max_age_days),
    perPeriod: String(h.history.per_period),
    period: h.history.period || "day",
    trashDays: String(h.trash_retention_days),
    timeOn: h.time_check.on,
    signInPerAddress: h.signin_per_address === true,
    devicesNeedPassword: h.devices_need_password === true,
    timeServer: h.time_check.server || DEFAULT_TIME_SERVER,
    aiServer: conv.server || "",
    aiModel: conv.model || "",
    aiIdleMinutes: String(ai.idle_minutes ?? 0),
    aiProfile: profileFormValue(profile),
    aiPdfProfile: PROFILE_LABELS[pdfProfile] ? pdfProfile : DEFAULT_PDF_PROFILE,
    aiFilerOn: filerOn === true,
    aiFileQuickNotes: quickStay !== true,
    aiFilingServer: filing.server || "",
    aiFilingModel: filing.model || "",
    aiLinkerOn: linkerOn === true,
    aiLinkingServer: linking.server || "",
    aiLinkingModel: linking.model || "",
    aiLinkThreshold: linkThresholdFormValue(threshold),
    aiLinkNightly: linkNightly === true,
    aiLinkHour: String(linkHour ?? 0),
    aiPathOrderByAI: pathOrderByAI === true,
    aiPdfPresets: presetsText(Array.isArray(pdfPresets) && pdfPresets.length ? pdfPresets : PRESET_TEMPLATES),
    aiDefaultPdfPreset: typeof defaultPdfPreset === "string" ? defaultPdfPreset : "",
    aiRest,
    deviceName: s.device.name,
    deviceMode: own == null ? "hub" : own === 0 ? "forever" : "days",
    deviceDays: own == null || own === 0 ? "30" : String(own),
  };
}

function wholeNumber(text, key, errors) {
  const [min, max, what, unit] = LIMITS[key];
  const t = String(text).trim();
  if (t === "") return 0; // an empty optional limit means off
  if (!/^\d+$/.test(t)) {
    errors[key] = `${what}: enter a whole number, like 30.`;
    return 0;
  }
  const n = Number(t);
  if (n < min || n > max) errors[key] = `${what} must be between ${min} and ${max}${unit}.`;
  return n;
}

// An address and a model go together: both empty leaves that reader off, one without the other is an error on the field
// it is missing from. The reader above, the filing reader and the linking reader are all checked the same way.
function checkReader(server, model, serverKey, modelKey, errors) {
  if (server && !model) {
    errors[modelKey] = "Enter a model name, or clear the reader address to turn the reader off.";
  } else if (!server && model) {
    errors[serverKey] = "Enter the reader address, or clear the model to turn the reader off.";
  }
  if (server) {
    let ok = false;
    let extra = false;
    try {
      const u = new URL(server);
      ok = (u.protocol === "http:" || u.protocol === "https:") && !!u.hostname;
      extra = !!(u.username || u.password) || /[?#]/.test(server);
    } catch {
      ok = false;
    }
    if (!ok || hasControl(server)) errors[serverKey] = "Enter a full address starting with http or https and a host name.";
    else if (extra) errors[serverKey] = "Leave out any user name, password, ? or #. Put an API key in its own field.";
    else if (utf8Bytes(server) > 300) errors[serverKey] = "The reader address must be 300 characters or fewer.";
  }
  if (model && (hasControl(model) || utf8Bytes(model) > 200)) {
    errors[modelKey] = "The model name must be 200 characters or fewer, with no control characters.";
  }
}

// Returns { hub, device } to send, or { errors } keyed by form field.
export function toSettings(f) {
  const errors = {};
  const name = f.hubName.trim();
  const deviceName = f.deviceName.trim();
  if ([...name].length > NAME_MAX) errors.hubName = `The atrium name can have at most ${NAME_MAX} characters.`;
  if ([...deviceName].length > NAME_MAX) errors.deviceName = `The device name can have at most ${NAME_MAX} characters.`;

  const windowMinutes = wholeNumber(f.windowMinutes, "windowMinutes", errors);
  const maxVersions = wholeNumber(f.maxVersions, "maxVersions", errors);
  const maxAgeDays = wholeNumber(f.maxAgeDays, "maxAgeDays", errors);
  const perPeriod = wholeNumber(f.perPeriod, "perPeriod", errors);
  const trashDays = wholeNumber(f.trashDays, "trashDays", errors);

  const server = f.timeServer.trim();
  if (f.timeOn && !server) errors.timeServer = "Enter the time server to check against, or turn the time check off.";
  if (server && !/^[A-Za-z0-9.\-:\[\]]{1,255}$/.test(server)) errors.timeServer = "A time server is a name or address like pool.ntp.org, with an optional :port.";

  const aiServer = (f.aiServer ?? "").trim();
  const aiModel = (f.aiModel ?? "").trim();
  const aiIdleMinutes = wholeNumber(f.aiIdleMinutes ?? "", "aiIdleMinutes", errors);
  const aiProfile = profileSetting(f.aiProfile);
  const aiPdfProfile = PROFILE_LABELS[f.aiPdfProfile] && f.aiPdfProfile !== DEFAULT_PDF_PROFILE ? f.aiPdfProfile : "";
  checkReader(aiServer, aiModel, "aiServer", "aiModel", errors);

  const aiFilerOn = f.aiFilerOn === true;
  const aiFilingServer = (f.aiFilingServer ?? "").trim();
  const aiFilingModel = (f.aiFilingModel ?? "").trim();
  checkReader(aiFilingServer, aiFilingModel, "aiFilingServer", "aiFilingModel", errors);

  const aiLinkerOn = f.aiLinkerOn === true;
  const aiLinkingServer = (f.aiLinkingServer ?? "").trim();
  const aiLinkingModel = (f.aiLinkingModel ?? "").trim();
  checkReader(aiLinkingServer, aiLinkingModel, "aiLinkingServer", "aiLinkingModel", errors);
  const linkThreshold = linkThresholdSetting(f.aiLinkThreshold ?? "");
  if (linkThreshold.error) errors.aiLinkThreshold = linkThreshold.error;
  const aiLinkNightly = f.aiLinkNightly === true;
  const aiLinkHour = wholeNumber(f.aiLinkHour ?? "", "aiLinkHour", errors);

  let presets = [];
  try { presets = JSON.parse(f.aiPdfPresets ?? presetsText(PRESET_TEMPLATES)).map((p) => ({ ...p, name: String(p.name ?? "").trim(), folder: String(p.folder ?? "").trim().replace(/^\/+|\/+$/g, "") })); } catch { presets = []; }
  if (!presets.length) errors.aiPdfPresets = "Keep at least one PDF preset.";
  else if (presets.some((p) => !p.name || p.name.length > 60 || hasControl(p.name))) errors.aiPdfPresets = "Each PDF preset needs a name of 60 characters or fewer.";
  else if (presets.some((p) => !presetFolderOK(p.folder))) errors.aiPdfPresets = "A preset's folder is a path from the top, such as Courses/Biology, with no part starting with a dot.";
  const presetsOut = presetsText(presets);
  const defaultPreset = presets.slice(1).some((p) => p.id === f.aiDefaultPdfPreset) ? f.aiDefaultPdfPreset : "";

  let deviceDays = null;
  if (f.deviceMode === "days") deviceDays = wholeNumber(f.deviceDays, "deviceDays", errors);
  if (f.deviceMode === "forever") deviceDays = 0;

  if (Object.keys(errors).length) return { errors };
  return {
    hub: {
      name,
      history: {
        on: f.historyOn,
        window_minutes: windowMinutes,
        max_versions: maxVersions,
        max_age_days: maxAgeDays,
        per_period: perPeriod,
        period: perPeriod > 0 ? f.period : "",
      },
      trash_retention_days: trashDays,
      time_check: { on: f.timeOn, server },
      // Sent as false too: the atrium keeps any field left out, so leaving it out could never switch it off. A device's
      // page sends them unchanged, and its core sends on only what changed (web/atriumsettings.go).
      signin_per_address: f.signInPerAddress === true,
      devices_need_password: f.devicesNeedPassword === true,
      ai: {
        ...(f.aiRest || {}),
        ...(aiProfile ? { default_profile: aiProfile } : {}),
        ...(aiPdfProfile ? { default_pdf_profile: aiPdfProfile } : {}),
        conversion: { server: aiServer, model: aiModel },
        filing: { server: aiFilingServer, model: aiFilingModel },
        filer_on: aiFilerOn,
        // Quick notes are filed by default, so only turning that off is stored.
        ...(f.aiFileQuickNotes === false ? { quick_notes_stay: true } : {}),
        idle_minutes: aiIdleMinutes,
        linker_on: aiLinkerOn,
        linking: { server: aiLinkingServer, model: aiLinkingModel },
        ...(linkThreshold.value === undefined ? {} : { link_threshold: linkThreshold.value }),
        // Defaults (off, midnight) are stored by leaving them out; the hour is kept while the switch is off.
        ...(aiLinkNightly ? { link_nightly: true } : {}),
        ...(aiLinkHour ? { link_hour: aiLinkHour } : {}),
        ...(f.aiPathOrderByAI === true ? { path_order_by_ai: true } : {}),
        // The templates, and the first preset as the default, are stored by leaving them out; folder and manual only when set.
        ...(presetsOut === presetsText(PRESET_TEMPLATES) ? {} : {
          pdf_presets: JSON.parse(presetsOut).map(({ folder, manual, ...p }) => ({ ...p, ...(folder ? { folder } : {}), ...(manual ? { manual } : {}) })),
        }),
        ...(defaultPreset ? { default_pdf_preset: defaultPreset } : {}),
      },
    },
    device: { name: deviceName, trash_retention_days: deviceDays },
  };
}

export function sameForm(a, b) {
  return Object.keys(a).every((k) => k === "aiRest" || a[k] === b[k]);
}

// Progress text for converting notebooks, e.g. "12 of 40 pages" or "12 of 40 pages (2 failed)".
export function describeAIProgress(p) {
  const done = Number(p?.done) || 0;
  const total = Number(p?.total) || 0;
  const failed = Number(p?.failed) || 0;
  const pages = `${done} of ${total} ${total === 1 ? "page" : "pages"}`;
  return failed > 0 ? `${pages} (${failed} failed)` : pages;
}

// The label over the convert-all progress: which notebook the reader is on,
// when the atrium says so. A long title is cut at 40 characters.
export function describeAIConverting(p) {
  const title = typeof p?.current === "string" ? p.current.trim() : "";
  if (!title) return "Converting notebooks";
  const chars = [...title];
  const shown = chars.length > 40 ? `${chars.slice(0, 40).join("")}…` : title;
  return `Converting “${shown}”`;
}

// The status line while the AI finds related notes, from GET /api/ai: empty when it
// is not. While notebooks are still being read, the reader's own bar stays and this
// says the related notes come after it, muted under the bar.
export function describeAILinking(p) {
  const trouble = typeof p?.link_trouble === "string" ? p.link_trouble.trim() : "";
  if (trouble) return `Finding related notes is stuck: ${trouble}`; // shown with or without "Find related notes now"
  if (p?.linking !== true) return "";
  if (p.converting === true) return "Related notes are found once reading is done";
  const waiting = Number(p?.link_waiting) || 0;
  return waiting > 0
    ? `Finding related notes: ${waiting} ${waiting === 1 ? "pair" : "pairs"} to check`
    : "Finding related notes";
}

// Whether "Find related notes now" can be used, and why not. linkerOn is the switch's
// current value on the form; linking is whether the AI is already finding related notes.
export function describeLinkNow({ linkerOn, linking } = {}) {
  if (linkerOn !== true) return { disabled: true, reason: "Turn on “Find related notes” above to use this." };
  if (linking === true) return { disabled: true, reason: "Already finding related notes." };
  return { disabled: false, reason: "" };
}

// The storage choices a device offers (Settings, Storage): id, label, the kinds kept on the atrium only, help.
export const STORAGE_CHOICES = [
  ["default", "Default", ["markdown", "ink", "pdf"], "Keeps the notes you make here. Other notes stay on the atrium until you open or download them."],
  ["text", "Keep text on this device", ["ink", "pdf"], "Also keeps every Markdown note, so they can be read and searched offline. Notebooks and PDFs stay on the atrium until you open them."],
  ["full", "Full sync", [], "Keeps every note on this device. Choosing it downloads every note that is not here yet."],
];

// The choice whose kinds are exactly these, or null.
export function storageChoiceOf(kinds) {
  const k = [...(kinds || [])].sort().join(",");
  return STORAGE_CHOICES.find(([, , ks]) => [...ks].sort().join(",") === k)?.[0] ?? null;
}

// A limit typed in GB as MiB: empty or 0 is no limit (0); null if it is not a number from 0 to 100000.
export function parseCacheGb(text) {
  const t = String(text).trim();
  if (t === "") return 0;
  if (!/^\d+(\.\d+)?$/.test(t)) return null;
  const gb = Number(t);
  return gb > 100000 ? null : Math.round(gb * 1024);
}

// plainHttpElsewhere says whether a reader address is plain http to a machine other than this one.
export function plainHttpElsewhere(server) {
  let u;
  try { u = new URL(String(server || "").trim()); } catch { return false; }
  if (u.protocol !== "http:") return false;
  const host = u.hostname.replace(/^\[|\]$/g, "");
  return !(host === "localhost" || host.endsWith(".localhost") || host === "::1" || /^127\./.test(host));
}

// What the desktop app's join steps send for this computer's storage: the
// choice and the room for opened notes typed in GB, as cache_limit_mb (MiB).
// Full sync keeps every note, so its room is 0 whatever was typed. null if the
// room is not a number of GB.
export function joinStorage(storage, roomGb) {
  if (storage === "full") return { storage, cache_limit_mb: 0 };
  const mb = parseCacheGb(roomGb ?? "");
  return mb === null ? null : { storage, cache_limit_mb: mb };
}
