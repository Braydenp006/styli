// The Audire tab: every recording, newest first, with where each stands, and the honey Record button on the
// computer that can record. Below the list, Audire's settings: when recordings are written up, where, and (on the
// desktop app) the speech model and the programs that record and transcribe.
import { api, ApiError } from "../api.js";
import { h, setChildren, skeletons, words, nameAt } from "../dom.js";
import { emptyPage } from "../artcards.js";
import { icon, folderIcon } from "../icons.js";
import { folderColor } from "../folders.js";
import { href } from "../router.js";
import { relativeTime, fullDate } from "../time.js";
import { showToast } from "../toast.js";
import { openDialog, textField } from "../dialogs.js";
import { trashNoteDialog } from "../noteactions.js";
import { stamp, stateText, startRecording, onRecorder, refreshRecorder, recorder, canRecordHere } from "../audire.js";

let loadSeq = 0;
let recs = [];
let settings = null;
let folders = []; // the folders inside Audire ("Audire/Meetings"), from the server and from where recordings are
let inFolder = ""; // the folder shown, or "" for the root Audire folder
let audireOpen = false; // only the root Audire folder shows by default; subfolders open accordion-style
const unfolded = new Set(); // folders inside Audire whose own folders show

const status = h("p", { class: "list-status", role: "status", "aria-live": "polite" });
const liveRow = h("div", { class: "audire-live", hidden: true });
const list = h("div", { class: "fv-list audire-list", role: "list", "aria-label": "Recordings" });
const folderBox = h("nav", { class: "audire-tree", "aria-label": "Audire folders" });
const recordBtn = h("button", { class: "sty-btn sty-btn--primary audire-record", type: "button", onclick: () => startRecording("", inFolder) }, icon("mic"), "Record");
const newFolderBtn = h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => newFolder() }, "New folder");
const elsewhere = h("p", { class: "hint", hidden: true }, "Record from the Styli app on your computer, tablet or phone. Recordings made anywhere show here once they sync.");
const settingsBox = h("section", { class: "audire-settings", "aria-label": "Audire settings" });
export const element = h("div", { class: "audire-page" },
  h("header", { class: "fv-head" },
    h("div", { class: "fv-titles" }, h("h1", { class: "view-title" }, "Audire")),
    h("div", { class: "fv-tools" }, newFolderBtn, recordBtn)),
  elsewhere, liveRow, status, folderBox, list, settingsBox);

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
  if (!settings) {
    folderBox.hidden = true;
    settingsBox.hidden = true;
    setChildren(list, skeletons(5, rowSkeleton));
  }
  try {
    const r = await api.get("/api/audire");
    if (seq !== loadSeq) return;
    status.textContent = "";
    recs = r.recordings || [];
    settings = r.settings;
    const dirs = new Set(r.folders || []);
    for (const x of recs) { // and every folder a recording sits in, at any depth
      const parts = dirOf(x.path).split("/");
      if (parts[0] === "Audire") for (let k = 2; k <= parts.length; k++) dirs.add(parts.slice(0, k).join("/"));
    }
    folders = [...dirs].sort((a, b) => a.toLowerCase().localeCompare(b.toLowerCase()));
    if (inFolder && !folders.includes(inFolder)) inFolder = "";
    drawList();
    drawSettings();
    // While anything is being transcribed or written up, the list is read again now and then.
    if (element.isConnected && recs.some((x) => x.state === "transcribing" || x.state === "filling")) timer = setTimeout(load, 4000);
  } catch (err) {
    if (seq !== loadSeq) return;
    status.textContent = "";
    element.classList.remove("is-empty");
    list.removeAttribute("role"); // a message, not rows: not a list while it shows
    setChildren(list, h("div", { class: "banner banner--danger", role: "alert" },
      h("span", { class: "grow" }, err instanceof ApiError ? err.message : "Something went wrong."),
      h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: load }, "Try again")));
  }
}

const dirOf = (p) => (p.includes("/") ? p.slice(0, p.lastIndexOf("/")) : "");
const folderName = (f) => f.slice(f.lastIndexOf("/") + 1);
// A recording shows in its folder inside Audire; anything else (the Audire folder itself, or a note elsewhere) shows
// with every recording.
const folderOf = (r) => { // the deepest folder it is in
  const d = dirOf(r.path);
  return folders.filter((f) => d === f || d.startsWith(f + "/")).sort((a, b) => b.length - a.length)[0] || "";
};
// The folders directly inside parent ("Audire" for the top), by name.
const childrenOf = (parent) => folders.filter((f) => f.startsWith(parent + "/") && !f.slice(parent.length + 1).includes("/"))
  .sort((a, b) => folderName(a).toLowerCase().localeCompare(folderName(b).toLowerCase()));

function drawList() {
  const none = !recs.length && !folders.length;
  const was = element.classList.contains("is-empty");
  element.classList.toggle("is-empty", none);
  if (none) { // the apps' drawn page, inked once and not at every reload
    if (was) return;
    folderBox.hidden = true;
    list.removeAttribute("role");
    return setChildren(list, emptyPage("audire", canRecordHere() ? { onRecord: () => startRecording() } : {}));
  }
  const hasSubs = folders.length > 0;
  folderBox.hidden = !hasSubs; // with no folders there is nothing to choose
  if (!folderBox.hidden) {
    const rootCount = recs.filter((r) => folderOf(r) === "").length;
    let subWrap = null;
    const rootRow = h("div", {
      class: "ftree-row" + (inFolder === "" ? " is-active" : ""),
      role: "treeitem",
      "aria-expanded": hasSubs ? String(audireOpen) : false,
      "aria-selected": String(inFolder === ""),
      style: "--depth:0",
      onclick: () => { inFolder = ""; drawList(); },
    },
    hasSubs
      ? h("button", {
          class: "ftree-toggle", type: "button",
          "aria-label": audireOpen ? "Hide Audire folders" : "Show Audire folders",
          onclick: (e) => {
            e.stopPropagation();
            audireOpen = !audireOpen;
            rootRow.setAttribute("aria-expanded", String(audireOpen));
            e.currentTarget.setAttribute("aria-label", audireOpen ? "Hide Audire folders" : "Show Audire folders");
            if (subWrap) {
              subWrap.classList.toggle("is-open", audireOpen);
              if (audireOpen) subWrap.removeAttribute("inert"); else subWrap.setAttribute("inert", "");
            }
          },
        }, icon("chevron", 14))
      : h("span", { class: "ftree-toggle ftree-toggle--none" }),
    folderIcon("var(--honey)", 20, 15),
    h("span", { class: "ftree-label" }, "Audire"),
    h("span", { class: "audire-tree-count" }, String(rootCount)));

    const items = [h("li", { role: "none" }, rootRow)];
    if (hasSubs) {
      // Each folder, with its own folders under it when unfolded, a step in per level.
      const branch = (parent, depth) => h("ul", { role: "group", class: "ftree-sub" }, ...childrenOf(parent).map((f) => {
        const n = recs.filter((r) => folderOf(r) === f).length;
        const kids = childrenOf(f).length > 0;
        const open = unfolded.has(f);
        return h("li", { role: "none" }, h("div", {
          class: "ftree-row" + (inFolder === f ? " is-active" : ""),
          role: "treeitem", tabindex: "0", "aria-selected": String(inFolder === f),
          "aria-expanded": kids ? String(open) : undefined,
          style: `--depth:${depth}`,
          onclick: () => { inFolder = f; drawList(); },
          onkeydown: (e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); inFolder = f; drawList(); } },
        },
        kids
          ? h("button", { class: "ftree-toggle", type: "button", "aria-label": open ? `Hide the folders in ${folderName(f)}` : `Show the folders in ${folderName(f)}`,
              onclick: (e) => { e.stopPropagation(); if (open) unfolded.delete(f); else unfolded.add(f); drawList(); } }, icon("chevron", 14))
          : h("span", { class: "ftree-toggle ftree-toggle--none" }),
        folderIcon(folderColor(f), 20, 15),
        h("span", { class: "ftree-label" }, folderName(f)),
        h("span", { class: "audire-tree-count" }, String(n))),
        kids && open ? branch(f, depth + 1) : null);
      }));
      const subUl = branch("Audire", 1);
      subWrap = h("div", { class: "sty-accordion" + (audireOpen ? " is-open" : "") }, h("div", { class: "sty-accordion-inner" }, subUl));
      if (!audireOpen) subWrap.setAttribute("inert", "");
      items.push(h("li", { role: "none" }, subWrap));
    }
    setChildren(folderBox, h("ul", { class: "ftree", role: "tree", "aria-label": "Audire folders" }, ...items));
  }
  const shown = recs.filter((r) => folderOf(r) === inFolder);
  if (!shown.length) {
    list.removeAttribute("role"); // a message, not rows: not a list while it shows
    setChildren(list, h("p", { class: "list-empty" }, inFolder ? "No recordings in this folder yet. Use Move on a recording to put it here."
      : recs.length ? "Every recording is in a folder." : "No recordings yet."));
    return;
  }
  list.setAttribute("role", "list"); // rows again: a list holds only those
  setChildren(list, ...shown.map(row));
}

// A row before the recordings are read: row's own shape.
const rowSkeleton = (i) => h("div", { class: "audire-swipe" }, h("div", { class: "fv-row audire-row" },
  h("span", { class: "fv-name" }, h("span", { class: "fv-title" }, nameAt(i)), h("span", { class: "sty-chip" }, words("Written up"))),
  h("span", { class: "fv-meta" }, words("12:34")), h("span", { class: "fv-meta" }, words("3 days ago")),
  ["Rename", "Move", "Delete"].map((name) => h("span", { class: `sty-btn sty-btn--ghost audire-${name.toLowerCase()}` }, name))));

function row(r) {
  const job = recorder()?.jobs.find((j) => j.note === r.note && j.error);
  const inner = h("div", { class: "fv-row audire-row" },
    h("a", { class: "fv-name", href: href.note(r.note) },
      h("span", { class: "fv-title" }, r.title),
      h("span", { class: "sty-chip audire-chip", "data-state": r.state }, stateText(r, null)),
      job ? h("span", { class: "hint" }, job.error) : null),
    h("span", { class: "fv-meta" }, r.length_ms ? stamp(r.length_ms) : ""),
    h("span", { class: "fv-meta", title: r.made ? fullDate(new Date(r.made)) : "" }, r.made ? relativeTime(new Date(r.made)) : ""),
    h("button", { class: "sty-btn sty-btn--ghost audire-rename", type: "button", "aria-label": `Rename ${r.title}`, onclick: () => rename(r) }, "Rename"),
    h("button", { class: "sty-btn sty-btn--ghost", type: "button", "aria-label": `Move ${r.title}`, onclick: () => move(r) }, "Move"),
    h("button", { class: "sty-btn sty-btn--ghost audire-delete", type: "button", "aria-label": `Delete ${r.title}`, onclick: () => remove(r) }, "Delete"));
  const wrap = h("div", { class: "audire-swipe", role: "listitem" }, h("div", { class: "audire-swipe-under", "aria-hidden": "true" }, "Delete"), inner);
  swipeToDelete(wrap, inner, () => remove(r));
  return wrap;
}

// On a touch screen a recording swipes from right to left to delete: past a third of its width the delete question
// opens; short of it the row springs back.
function swipeToDelete(wrap, inner, onDelete) {
  let x0 = null, y0 = 0, dx = 0, sideways = false;
  inner.addEventListener("pointerdown", (e) => {
    if (e.pointerType !== "touch") return;
    x0 = e.clientX; y0 = e.clientY; dx = 0; sideways = false;
  });
  inner.addEventListener("pointermove", (e) => {
    if (x0 === null) return;
    const mx = e.clientX - x0, my = e.clientY - y0;
    if (!sideways) {
      if (Math.abs(my) > 10 && Math.abs(my) > Math.abs(mx)) { x0 = null; return; }
      if (mx > -10) return;
      sideways = true;
      inner.setPointerCapture(e.pointerId);
    }
    dx = Math.min(0, mx);
    inner.style.transition = "none";
    inner.style.transform = `translateX(${dx}px)`;
    wrap.classList.toggle("audire-swipe--armed", -dx > wrap.clientWidth / 3);
  });
  const end = () => {
    if (x0 === null) return;
    x0 = null;
    const go = sideways && -dx > wrap.clientWidth / 3;
    inner.style.transition = "";
    inner.style.transform = "";
    wrap.classList.remove("audire-swipe--armed");
    if (go) onDelete();
  };
  inner.addEventListener("pointerup", end);
  inner.addEventListener("pointercancel", end);
  inner.addEventListener("click", (e) => { if (sideways) { e.preventDefault(); e.stopPropagation(); sideways = false; } }, true);
}

// Delete moves the recording's note, with its audio and transcript, to the trash (this device or everywhere, as for
// any note).
async function remove(r) {
  const res = await trashNoteDialog({ id: r.note });
  if (!res) return;
  document.dispatchEvent(new CustomEvent("audire-changed"));
  load();
}

async function newFolder() {
  let made = "";
  const ok = await openDialog({
    title: inFolder ? `New folder in ${folderName(inFolder)}` : "New folder",
    description: "A folder inside Audire to keep recordings in. Move a recording into it to fill it.",
    fields: [textField({ label: "Name", name: "name", required: true })],
    submitLabel: "Make folder",
    onSubmit: async (form) => { made = (await api.post("/api/audire/folders", { name: String(form.get("name") || "").trim(), parent: inFolder || "Audire" })).path; },
  });
  if (ok && made) {
    if (inFolder) unfolded.add(inFolder); else audireOpen = true;
    if (!folders.includes(made)) folders = [...folders, made].sort((a, b) => a.toLowerCase().localeCompare(b.toLowerCase()));
    drawList();
  }
}

// Move puts the recording's note, with its audio and transcript, in one of Audire's folders.
async function move(r) {
  const here = folderOf(r);
  const choices = [["Audire", "Audire (no folder)"], ...folders.map((f) => [f, f.split("/").slice(1).join(" / ")])].filter(([f]) => f !== (here || "Audire"));
  if (!choices.length) { showToast("Make a folder first with New folder."); return; }
  const pick = h("select", { class: "sty-input", name: "folder", "aria-label": "Folder" }, ...choices.map(([v, l]) => h("option", { value: v }, l)));
  const ok = await openDialog({
    title: `Move ${r.title}`,
    description: "Its audio and transcript go with it.",
    fields: [h("label", { class: "sty-field" }, "Folder", pick)],
    submitLabel: "Move",
    onSubmit: () => api.post(`/api/notes/${encodeURIComponent(r.note)}/move`, { folder: pick.value }),
  });
  if (ok) {
    const dest = pick.value;
    const fromFolder = here || "Audire";
    const toLabel = dest === "Audire" ? "Audire" : folderName(dest);
    document.dispatchEvent(new CustomEvent("audire-changed"));
    load();
    showToast(`“${r.title}” moved to ${toLabel}.`, {
      actionLabel: "Undo",
      onAction: async () => {
        try {
          await api.post(`/api/notes/${encodeURIComponent(r.note)}/move`, { folder: fromFolder });
          document.dispatchEvent(new CustomEvent("audire-changed"));
          load();
        } catch (err) {
          showToast(err instanceof ApiError ? err.message : "Couldn't undo move.");
        }
      },
    });
  }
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
    h("div", {}, h("label", { class: "sty-toggle" }, tap, h("span", {}), "Write recordings up only when I tap"),
      h("p", { class: "sty-help" }, "Otherwise each is written up by itself once its transcript is there. One you chose a kind for always is.")),
  ];
  if (settings.device) parts.push(whereBox());
  if (canRecordHere()) parts.push(speechBox);
  settingsBox.hidden = false;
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
  return h("fieldset", { class: "choices" }, h("legend", {}, "Write recordings up on"),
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
