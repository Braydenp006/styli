// Audire: recording into notes (docs/audire-and-nexus-paths-plan.md, Part 4). The desktop window records: its
// recorder routes exist there only, so a browser on the atrium can never turn the microphone on. Browsers list and
// play the recordings and write the notes up, as every app does.
//
// This module keeps the recorder's state for the screens that show it (the Audire page, a note's recording strip,
// the floating bar), asks it again while something is going on, and starts, pauses, marks and stops recordings.
import { api, ApiError } from "./api.js";
import { h, setChildren } from "./dom.js";
import { href } from "./router.js";
import { showToast } from "./toast.js";
import { openDialog } from "./dialogs.js";
import { inWindow } from "./desktopapp.js";
import { loadKinds, kindCards } from "./writeitas.js";

export const CHAT_LINE = "Just so you know, I'm recording this to take notes.";

// stamp is a time as a person reads it: "4:12", or "1:02:03" past an hour (as audire.Stamp).
export function stamp(ms) {
  const s = Math.max(0, Math.floor(ms / 1000));
  const pad = (n) => String(n).padStart(2, "0");
  return s >= 3600 ? `${Math.floor(s / 3600)}:${pad(Math.floor(s / 60) % 60)}:${pad(s % 60)}` : `${Math.floor(s / 60)}:${pad(s % 60)}`;
}

// markLink is the timestamp link Mark puts in the note: "[12:41](Dec%2013%2014.02.opus#t=761)" (as audire.Link).
export function markLink(audio, ms) {
  // Escaped as Go's url.PathEscape escapes it: "$&+:=@" stay, "!'()*" do not.
  const name = encodeURIComponent(audio)
    .replace(/[!'()*]/g, (c) => "%" + c.charCodeAt(0).toString(16).toUpperCase())
    .replace(/%(24|26|2B|3A|3D|40)/g, (_, x) => String.fromCharCode(parseInt(x, 16)));
  return `[${stamp(ms)}](${name}#t=${Math.max(0, Math.floor(ms / 1000))})`;
}

// timeLink reads a timestamp link's address: { audio, seconds }, or null for any other link.
export function timeLink(hrefText) {
  const m = /^(?:\.\/)?([^/?#]+\.opus)#t=([0-9]+(?:\.[0-9]+)?)$/i.exec(hrefText || "");
  if (!m) return null;
  let audio = m[1];
  try { audio = decodeURIComponent(audio); } catch { /* keep it as written */ }
  return { audio, seconds: Number(m[2]) };
}

// ---- the recorder's state ----

let status = null; // the last /api/audire/recorder answer; null where this app can't record
let timer = null;
const listeners = new Set();

export const canRecordHere = () => inWindow;
export const recorder = () => status;

// onRecorder calls fn now and whenever the recorder's state changes; it answers a function that stops that.
export function onRecorder(fn) {
  listeners.add(fn);
  fn(status);
  return () => listeners.delete(fn);
}

function set(next) {
  status = next;
  for (const fn of listeners) fn(status);
  schedule();
}

// refreshRecorder asks the recorder where it stands (in the desktop window; elsewhere it stays null).
export async function refreshRecorder() {
  if (!inWindow) return null;
  try {
    set(await api.get("/api/audire/recorder"));
  } catch (err) {
    if (err instanceof ApiError && err.status === 404) set(null); // an older desktop app: no recorder
    else schedule();
  }
  return status;
}

// While something is going on the state is asked for again: quickly while recording, for the time and the level.
function schedule() {
  clearTimeout(timer);
  timer = null;
  if (!status) return;
  const busy = status.download && !status.download.over;
  const working = status.jobs.some((j) => !j.error);
  const ms = status.live ? 500 : busy || working ? 1500 : 0;
  if (ms) timer = setTimeout(refreshRecorder, ms);
}

async function act(fn) {
  try {
    const r = await fn();
    await refreshRecorder();
    return r;
  } catch (err) {
    showToast(err instanceof ApiError ? err.message : "Something went wrong.");
    await refreshRecorder();
    return null;
  }
}

// ---- starting ----

// startRecording asks how to record (and, the first time on this computer, says to let people know), then records
// into note id, or into a new note in the Audire folder (or in folder, one of its folders) when id is empty, and opens it.
export async function startRecording(id = "", folder = "") {
  const st = await refreshRecorder();
  if (!st) {
    showToast("Recording works in the Styli app on your computer, tablet or phone.");
    return;
  }
  if (st.live) {
    showToast("A recording is going already. Stop it first.");
    return;
  }
  if (!st.can_record) {
    missingDialog();
    return;
  }
  const echo = h("p", { class: "hint audire-echo", hidden: true },
    "This records everyone you hear through this computer, not only you. Use headphones on a call, or what the others say comes through your microphone too and is written down twice.");
  const choice = (value, title, text, checked) => h("label", { class: "choice" },
    h("input", { type: "radio", name: "source", value, checked, onchange: () => { echo.hidden = value !== "call"; } }),
    h("span", {}, h("strong", {}, title), h("span", { class: "hint" }, text)));
  const sources = h("fieldset", { class: "choices" },
    h("legend", { class: "sr-only" }, "What to record"),
    choice("mic", "Microphone only", "A meeting in the room, a lecture, your own voice.", true),
    st.call_audio ? choice("call", "Microphone and this computer's sound", "A call: you on the microphone, everyone else through this computer.", false) : null);
  // A new recording can be written up as one of the atrium's kinds. The kinds are fetched the first time this is
  // opened, so the dialog opens at once.
  const kindSummary = h("span", {}, "Write it as: Let Styli choose");
  const kindPick = id ? null : h("details", { class: "kind-pick" }, h("summary", {}, kindSummary),
    h("div", { class: "kind-pick-body" }, h("p", { class: "hint" }, "Loading the kinds…")));
  if (kindPick) {
    let asked = false;
    kindPick.addEventListener("toggle", async () => {
      if (!kindPick.open || asked) return;
      asked = true;
      const box = kindPick.lastElementChild;
      try {
        const cards = kindCards(await loadKinds(), { best: "" });
        setChildren(box, cards);
        cards.addEventListener("change", () => {
          const on = cards.querySelector('input[name="as"]:checked');
          kindSummary.textContent = `Write it as: ${(on && on.value) || "Let Styli choose"}`;
        });
      } catch (err) {
        setChildren(box, h("p", { class: "dialog-error" }, err instanceof ApiError ? err.message : "Couldn't load them."));
      }
    });
  }
  const copied = h("span", { class: "hint", role: "status" });
  const notice = st.notice_seen ? null : h("div", { class: "audire-notice" },
    h("strong", {}, "Let people know you're recording."),
    h("p", { class: "hint" }, "Recording people may need their permission, and the rules differ by place: in some, everyone in the conversation has to agree. Styli keeps your recordings on your own devices."),
    h("div", { class: "audire-notice-actions" },
      h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: async () => {
        try { await navigator.clipboard.writeText(CHAT_LINE); copied.textContent = "Copied. Paste it into the call's chat."; } catch { copied.textContent = CHAT_LINE; }
      } }, "Copy a line for the chat"), copied));
  const later = st.can_transcribe ? null
    : h("p", { class: "hint" }, "No speech model is set up yet, so the recording will wait for its transcript. Pick one under Settings on the Audire screen.");
  let started = null;
  const ok = await openDialog({
    title: id ? "Record into this note" : "New recording",
    fields: [sources, kindPick, echo, notice, later],
    submitLabel: "Start recording",
    onSubmit: async (form) => {
      if (!st.notice_seen) await api.post("/api/audire/recorder/notice");
      const as = String(form.get("as") || "");
      let note = id;
      // A new note, written up as the kind chosen (if one was), put in the open folder before recording into it.
      if (!note && (as || (folder && folder !== "Audire"))) {
        note = (await api.post(as ? `/api/audire?as=${encodeURIComponent(as)}` : "/api/audire", {})).id;
        if (folder && folder !== "Audire") {
          try { await api.post(`/api/notes/${encodeURIComponent(note)}/move`, { folder }); } catch { /* it stays in Audire */ }
        }
      }
      started = await api.post("/api/audire/recorder/start", { note, call: form.get("source") === "call" });
    },
  });
  await refreshRecorder();
  if (ok && started) {
    document.dispatchEvent(new CustomEvent("audire-changed"));
    if (location.hash !== href.note(started.note)) location.hash = href.note(started.note);
  }
}

// Only styli-audio stops a recording; it ships beside the app, so missing means the app's own files are incomplete.
function missingDialog() {
  openDialog({
    title: "Styli can't record here",
    description: "Styli's recording program (styli-audio) should be beside the app, and it isn't. Installing Styli again puts it back.",
    submitLabel: "OK",
    onSubmit: async () => {},
  });
}

// ---- while recording ----

export const pauseRecording = (paused) => act(() => api.post("/api/audire/recorder/pause", { paused }));

export async function stopRecording() {
  const r = await act(() => api.post("/api/audire/recorder/stop"));
  if (!r) return;
  document.dispatchEvent(new CustomEvent("audire-changed"));
  showToast(status?.can_transcribe ? "Recording saved. This computer is writing its transcript." : "Recording saved. Set up a speech model on the Audire screen to transcribe it.");
}

// markMoment puts a timestamp link to now at the cursor in the note being recorded.
export function markMoment() {
  const live = status?.live;
  if (!live) return;
  const ed = document.activeElement?.closest?.(".cm-content");
  const pane = ed?.closest?.("[data-note-id]");
  if (!ed || pane?.dataset.noteId !== live.note) {
    showToast("Put the cursor in the note being recorded, then press Mark.", { actionLabel: "Open it", onAction: () => { location.hash = href.note(live.note); } });
    return;
  }
  // The editor takes typed text through the browser's own insert, which keeps its undo and its selection.
  document.execCommand("insertText", false, markLink(live.audio, live.elapsed_ms) + " ");
}

// The floating bar: a red dot and the time on every screen while recording, with the level, Pause, Mark and Stop, and
// under them the last few seconds as live transcription heard them (a guide: the transcript is made at Stop).
export function mountRecordingBar() {
  if (!inWindow) return;
  const time = h("span", { class: "audire-bar-time" }, "0:00");
  const meter = h("span", { class: "audire-bar-level" }, h("span", {}));
  const pause = h("button", { class: "sty-btn sty-btn--ghost", type: "button", onclick: () => pauseRecording(!status?.live?.paused) }, "Pause");
  // Mark keeps the cursor where it is in the note: pressing it must not take the focus.
  const mark = h("button", { class: "sty-btn sty-btn--secondary", type: "button", title: "Put a link to this moment at the cursor", onmousedown: (e) => e.preventDefault(), onclick: markMoment }, "Mark");
  const stop = h("button", { class: "sty-btn sty-btn--primary", type: "button", onclick: stopRecording }, "Stop");
  const open = h("a", { class: "audire-bar-open" }, "Recording");
  const heard = h("span", { class: "audire-bar-live", "aria-live": "off" });
  const bar = h("div", { class: "audire-bar", role: "region", "aria-label": "Recording", hidden: true },
    h("span", { class: "audire-dot", "aria-hidden": "true" }), open, time, meter, pause, mark, stop, heard);
  document.body.append(bar);
  onRecorder((st) => {
    const live = st?.live;
    bar.hidden = !live;
    document.body.classList.toggle("is-recording", !!live);
    if (!live) return;
    open.href = href.note(live.note);
    open.textContent = live.paused ? "Paused" : "Recording";
    bar.classList.toggle("is-paused", live.paused);
    time.textContent = stamp(live.elapsed_ms);
    meter.firstChild.style.width = `${Math.round((live.paused ? 0 : live.level) * 100)}%`;
    pause.textContent = live.paused ? "Resume" : "Pause";
    heard.textContent = lastWords(live.text || "", 90);
    bar.classList.toggle("has-live", !!live.text);
  });
  refreshRecorder();
}

// lastWords is the end of text, at most n characters, cut at a word.
export function lastWords(text, n) {
  text = text.trim();
  if (text.length <= n) return text;
  const end = text.slice(-n);
  if (text[text.length - n - 1] === " ") return "…" + end; // it starts on a word already
  const at = end.indexOf(" ");
  return "…" + (at >= 0 ? end.slice(at + 1) : end);
}

// jobFor is this computer's transcription of a note's recording, if one is waiting or running.
export function jobFor(note, audio) {
  return status?.jobs.find((j) => j.note === note && (!audio || !j.audio || j.audio === audio)) || null;
}

// stateText is where a recording stands, as the list and the strip say it.
export function stateText(rec, live) {
  if (live) return live.paused ? "Paused" : "Recording";
  const job = jobFor(rec.note, rec.audio);
  switch (rec.state) {
    case "transcribing":
      if (job?.error) return "Not transcribed";
      if (job) return job.running ? `Transcribing ${job.progress}%` : "Waiting to transcribe";
      return "Waiting for its transcript";
    case "filling": return "Writing it up";
    case "filled": return "Written up";
    default: return "Transcribed";
  }
}

