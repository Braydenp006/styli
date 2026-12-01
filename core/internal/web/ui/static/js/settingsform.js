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
};

export const NAME_MAX = 100;
export const DEFAULT_TIME_SERVER = "pool.ntp.org";

const utf8Bytes = (s) => new TextEncoder().encode(s).length;
const hasControl = (s) => /[\x00-\x1f\x7f]/.test(s);

// What the atrium returned (GET /api/settings) as form values.
export function toForm(s) {
  const h = s.hub;
  const own = s.device.trash_retention_days;
  const ai = h.ai ?? {};
  const conv = ai.conversion ?? {};
  const { conversion: _conv, idle_minutes: _idle, ...aiRest } = ai;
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
    timeServer: h.time_check.server || DEFAULT_TIME_SERVER,
    aiServer: conv.server || "",
    aiModel: conv.model || "",
    aiIdleMinutes: String(ai.idle_minutes ?? 0),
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
  if (aiServer && !aiModel) {
    errors.aiModel = "Enter a model name, or clear the reader address to turn the reader off.";
  } else if (!aiServer && aiModel) {
    errors.aiServer = "Enter the reader address, or clear the model to turn the reader off.";
  }
  if (aiServer) {
    let ok = false;
    try {
      const u = new URL(aiServer);
      ok = (u.protocol === "http:" || u.protocol === "https:") && !!u.hostname;
    } catch {
      ok = false;
    }
    if (!ok || hasControl(aiServer)) errors.aiServer = "Enter a full address starting with http or https and a host name.";
    else if (utf8Bytes(aiServer) > 300) errors.aiServer = "The reader address must be 300 characters or fewer.";
  }
  if (aiModel && (hasControl(aiModel) || utf8Bytes(aiModel) > 200)) {
    errors.aiModel = "The model name must be 200 characters or fewer, with no control characters.";
  }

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
      ai: {
        ...(f.aiRest || {}),
        conversion: { server: aiServer, model: aiModel },
        idle_minutes: aiIdleMinutes,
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
