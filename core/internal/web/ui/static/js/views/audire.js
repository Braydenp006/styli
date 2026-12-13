// The Audire tab: every recording, newest first, with where each stands, and the honey Record button on the
// computer that can record. Below the list, Audire's settings: when notes are filled out, where, and (on the
// desktop app) the speech model and the programs that record and transcribe.
import { api, ApiError } from "../api.js";
import { h, setChildren } from "../dom.js";
import { href } from "../router.js";
import { relativeTime, fullDate } from "../time.js";
import { showToast } from "../toast.js";
import { openDialog, textField } from "../dialogs.js";
import { stamp, stateText, startRecording, onRecorder, refreshRecorder, recorder, canRecordHere } from "../audire.js";

let loadSeq = 0;
let recs = [];
let settings = null;

const status = h("p", { class: "list-status", role: "status", "aria-live": "polite" });
const liveRow = h("div", { class: "audire-live", hidden: true });
const list = h("div", { class: "fv-list", role: "list", "aria-label": "Recordings" });
const recordBtn = h("button", { class: "sty-btn sty-btn--primary audire-record", type: "button", onclick: () => startRecording() }, "Record");
const elsewhere = h("p", { class: "hint", hidden: true }, "Record from the Styli app on your computer, tablet or phone. Recordings made anywhere show here once they sync.");
const settingsBox = h("section", { class: "audire-settings", "aria-label": "Audire settings" });
export const element = h("div", { class: "audire-page" },
  h("header", { class: "fv-head" },
    h("div", { class: "fv-titles" }, h("h1", { class: "view-title" }, "Audire")),
    h("div", { class: "fv-tools" }, recordBtn)),
  elsewhere, liveRow, status, list, settingsBox);

let timer = null;
let shown = false;

export async function show() {
  document.title = "Audire — Styli";
  shown = true;
  recordBtn.hidden = !canRecordHere();
  elsewhere.hidden = canRecordHere();
  await Promise.all([load(), refreshRecorder()]);
}

document.addEventListener("audire-changed", () => { if (element.isConnected) load(); });

async function load() {
  const seq = ++loadSeq;
  clearTimeout(timer);
  if (!recs.length) status.textContent = "Loading…";
  try {
    const r = await api.get("/api/audire");
    if (seq !== loadSeq) return;
    status.textContent = "";
    recs = r.recordings || [];
    settings = r.settings;
    drawList();
    drawSettings();
    // While anything is being transcribed or filled out, the list is read again now and then.
    if (element.isConnected && recs.some((x) => x.state === "transcribing" || x.state === "filling")) timer = setTimeout(load, 4000);
  } catch (err) {
    if (seq !== loadSeq) return;
    status.textContent = "";
    setChildren(list, h("div", { class: "banner banner--danger", role: "alert" },
      h("span", { class: "grow" }, err instanceof ApiError ? err.message : "Something went wrong."),
      h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: load }, "Try again")));
  }
}

function drawList() {
  if (!recs.length) {
    setChildren(list, h("p", { class: "list-empty" }, canRecordHere()
      ? "No recordings yet. Press Record before a meeting, a lecture or a call, and jot notes as you would anyway. Afterwards Styli writes down what was said and fills out your notes from it."
      : "No recordings yet."));
    return;
  }
  setChildren(list, ...recs.map(row));
}

function row(r) {
  const job = recorder()?.jobs.find((j) => j.note === r.note && j.error);
  return h("div", { class: "fv-row audire-row", role: "listitem" },
    h("a", { class: "fv-name", href: href.note(r.note) },
      h("span", { class: "fv-title" }, r.title),
      h("span", { class: "sty-chip audire-chip", "data-state": r.state }, stateText(r, null)),
      job ? h("span", { class: "hint" }, job.error) : null),
    h("span", { class: "fv-meta" }, r.length_ms ? stamp(r.length_ms) : ""),
    h("span", { class: "fv-meta", title: r.made ? fullDate(new Date(r.made)) : "" }, r.made ? relativeTime(new Date(r.made)) : ""),
    h("button", { class: "sty-btn sty-btn--ghost audire-rename", type: "button", "aria-label": `Rename ${r.title}`, onclick: () => rename(r) }, "Rename"));
}

// Rename names the recording's note: its file in the Audire folder, here and on every device once it syncs. The audio
// keeps its file name, so the note's links to moments in it still work.
async function rename(r) {
  const ok = await openDialog({
    title: "Rename recording",
    description: "This renames its note too. The audio and the transcript stay as they are.",
    fields: [textField({ label: "Name", name: "name", value: r.title, required: true })],
    submitLabel: "Rename",
    onSubmit: (form) => api.post(`/api/notes/${encodeURIComponent(r.note)}/rename`, { name: String(form.get("name") || "").trim() }),
  });
  if (ok) {
    document.dispatchEvent(new CustomEvent("audire-changed"));
    load();
  }
}

// The recording going now, and this computer's transcriptions that failed, above the list.
onRecorder((st) => {
  if (!shown) return;
  const live = st?.live;
  const failed = (st?.jobs || []).filter((j) => j.error);
  liveRow.hidden = !live && !failed.length;
  setChildren(liveRow,
    live ? h("a", { class: "audire-live-now", href: href.note(live.note) },
      h("span", { class: "audire-dot", "aria-hidden": "true" }), live.paused ? "Paused" : "Recording", " ", stamp(live.elapsed_ms), ". Open the note") : null,
    failed.length ? h("p", { class: "banner banner--danger" },
      h("span", { class: "grow" }, failed.length === 1 ? "A recording wasn't transcribed. It's kept, and nothing is lost." : `${failed.length} recordings weren't transcribed. They're kept, and nothing is lost.`),
      h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: async () => { await api.post("/api/audire/recorder/retry"); refreshRecorder(); } }, "Try again")) : null);
  if (element.isConnected) {
    if (recs.length) drawList();
    drawSpeech();
  }
});

// ---- settings ----

const speechBox = h("div", { class: "audire-speech" });

function drawSettings() {
  if (!settings) return;
  const tap = h("input", { type: "checkbox", checked: settings.tap_only, onchange: () => save({ tap_only: tap.checked }) });
  const parts = [
    h("h2", {}, "Settings"),
    h("label", { class: "setting-check" }, tap, h("span", {}, h("strong", {}, "Fill out notes only when I tap"),
      h("span", { class: "hint" }, "Otherwise they're filled out by themselves once the transcript is written."))),
  ];
  if (settings.device) parts.push(whereBox());
  if (canRecordHere()) parts.push(speechBox);
  setChildren(settingsBox, ...parts);
  drawSpeech();
}

function whereBox() {
  const here = settings.here;
  const server = h("input", { class: "sty-input", type: "url", value: settings.reader?.server || "", placeholder: "http://localhost:11434", "aria-label": "Reader address" });
  const model = h("input", { class: "sty-input", type: "text", value: settings.reader?.model || "", placeholder: "Model name", "aria-label": "Model" });
  const radio = (value, title, text) => h("label", { class: "choice" },
    h("input", { type: "radio", name: "audire-where", value, checked: here === (value === "here"), onchange: () => save({ here: value === "here" }) }),
    h("span", {}, h("strong", {}, title), h("span", { class: "hint" }, text)));
  return h("fieldset", { class: "choices" }, h("legend", {}, "Fill out notes on"),
    radio("reader", "The reader", "The AI the atrium uses to read handwriting. It works while this device is away, once the atrium can be reached."),
    radio("here", "This device", "A reader on this computer, such as Ollama, llama.cpp or LM Studio."),
    here ? h("div", { class: "input-row" }, server, model,
      h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => save({ reader: { server: server.value.trim(), model: model.value.trim() } }) }, "Save")) : null);
}

async function save(patch) {
  try {
    const r = await api.put("/api/audire/settings", patch);
    if (r) settings = { ...settings, ...r };
    showToast("Saved.");
  } catch (err) {
    showToast(err instanceof ApiError ? err.message : "Couldn't save that.");
  }
  load();
}

const mb = (n) => `${Math.round(n / 1e6)} MB`;

// The speech model and programs: what this computer writes transcripts with.
function drawSpeech() {
  const st = recorder();
  if (!st || !speechBox.isConnected) return;
  const dl = st.download;
  const models = st.models.map((m) => {
    const loading = dl && !dl.over && dl.key === m.key;
    const act = m.in_use ? h("span", { class: "sty-chip" }, "In use")
      : loading ? h("span", { class: "hint", role: "status" }, `Downloading ${Math.floor((dl.done * 100) / (dl.size || m.size))}%`)
      : h("button", { class: "sty-btn sty-btn--secondary", type: "button", disabled: !!(dl && !dl.over), onclick: () => model({ key: m.key }) }, m.here ? "Use" : `Download (${mb(m.size)})`);
    return h("li", { class: "audire-model" }, h("span", {}, h("strong", {}, m.key[0].toUpperCase() + m.key.slice(1)), h("span", { class: "hint" }, ` ${m.about}`)), act);
  });
  const file = h("input", { class: "sty-input", type: "text", placeholder: "/path/to/ggml-model.bin", "aria-label": "Speech model file" });
  const whisper = h("input", { class: "sty-input", type: "text", value: "", placeholder: st.tools.whisper || "whisper-cli", "aria-label": "whisper-cli" });
  const found = (k, label) => h("li", {}, `${label}: `, st.tools[k] ? h("code", {}, st.tools[k]) : h("strong", {}, "not found"));
  setChildren(speechBox,
    h("h3", {}, "Transcripts on this computer"),
    h("p", { class: "hint" }, "Styli writes transcripts here on this computer with whisper.cpp. Nothing you record leaves your devices. Pick a speech model: it's downloaded once from whisper.cpp's page on Hugging Face and checked before it's used."),
    dl && dl.over && dl.error ? h("p", { class: "banner banner--danger" }, dl.error) : null,
    h("ul", { class: "audire-models" }, models),
    h("div", { class: "input-row" }, file, h("button", { class: "sty-btn sty-btn--ghost", type: "button", onclick: () => file.value.trim() && model({ path: file.value.trim() }) }, "Use this file")),
    h("ul", { class: "audire-tools hint" }, found("audio", "Records with"), found("whisper", "Transcribes with"), found("model", "Speech model")),
    h("details", {}, h("summary", {}, "Use another whisper-cli"),
      h("p", { class: "hint" }, "Styli transcribes with the whisper-cli that comes with it. Give the full path of another one (built for your graphics card, say) to use that instead; leave the box empty to go back."),
      h("div", { class: "input-row" }, whisper,
        h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => programs(whisper.value.trim()) }, "Save"))));
}

async function model(body) {
  try {
    await api.post("/api/audire/recorder/model", body);
    if (body.path) showToast("Speech model set.");
  } catch (err) {
    showToast(err instanceof ApiError ? err.message : "Couldn't set the speech model.");
  }
  refreshRecorder();
}

async function programs(whisper) {
  try {
    await api.put("/api/audire/recorder/programs", { whisper });
    showToast("Saved.");
  } catch (err) {
    showToast(err instanceof ApiError ? err.message : "Couldn't save that.");
  }
  refreshRecorder();
}
