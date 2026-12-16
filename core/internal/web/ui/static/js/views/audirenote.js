// A note's recordings, above its text: three views (My notes, Filled out, Transcript), a player with speeds, the
// transcript with its speakers' names, Fill out my notes, and Transcribe again on the computer that recorded.
// Every timestamp link in the note plays from its moment here (docs/audire-and-nexus-paths-plan.md, Part 4).
import { api, ApiError } from "../api.js";
import { h, setChildren } from "../dom.js";
import { renderHtml } from "../rendermd.js";
import { showToast } from "../toast.js";
import { openDialog } from "../dialogs.js";
import { stamp, timeLink, stateText, onRecorder, recorder, refreshRecorder } from "../audire.js";
import { cardsChanged, openCount } from "../cardlogic.js";

const SECTION_MARK = "<!-- styli:audire made=";
const ACTION_HEAD = /^#{1,6}\s+(?:action items?|to-?dos?|next steps?|follow[- ]?ups?)\b/i;

// filledText is the filled-out part of a note's text (from its marker on), or "" if it has none.
export function filledText(text) {
  const i = (text || "").indexOf(SECTION_MARK);
  return i < 0 ? "" : text.slice(i);
}

// actionItems pulls to-do items from a filled-out Audire section: any Markdown
// task item (- [ ] ...) anywhere in the section, plus plain bullets under an
// "Action items" / "Next steps" / "To-dos" / "Follow-ups" heading. Trailing
// timestamp links are stripped so each to-do reads cleanly.
export function actionItems(filled) {
  const out = [];
  const seen = new Set();
  let inActions = false;
  for (const raw of (filled || "").split(/\r?\n/)) {
    const line = raw.trim();
    if (!line || line.startsWith("<!--")) continue;
    if (/^#{1,6}\s+/.test(line)) {
      inActions = ACTION_HEAD.test(line);
      continue;
    }
    let item = "";
    const task = /^[-*+]\s+\[ \]\s+(.+)$/.exec(line);
    if (task) item = task[1];
    else if (inActions) {
      const bullet = /^[-*+]\s+(.+)$/.exec(line);
      if (bullet && !/^\[[xX]\]\s+/.test(bullet[1])) item = bullet[1];
    }
    if (!item) continue;
    // Strip trailing Audire timestamp links like "[04:12](file.opus#t=252)".
    item = item.replace(/(?:\s*\[\d{1,2}:\d{2}(?::\d{2})?\]\([^)]*#t=\d+[^)]*\))+\s*$/g, "").trim();
    if (item && !seen.has(item.toLowerCase())) {
      seen.add(item.toLowerCase());
      out.push(item);
    }
  }
  return out;
}

// speakerKey is how a speaker is named in the note's speakers line: "You" is "you", "Speaker 3" is "3" (and "Person 3",
// as transcripts said before 2026-12-15) (audire.Key).
export function speakerKey(speaker) {
  if (/^you$/i.test(speaker)) return "you";
  const m = /^(?:Speaker|Person) (\d+)$/.exec(speaker);
  return m ? m[1] : speaker;
}

// speakerLabel is how an unnamed speaker is shown: "Speaker N" for a numbered one, else as the transcript says.
export function speakerLabel(speaker) {
  const k = speakerKey(speaker);
  return /^\d+$/.test(k) ? `Speaker ${k}` : speaker;
}

const nameOf = (names, speaker) => (speaker && names?.[speakerKey(speaker)]) || (speaker && speakerLabel(speaker));

// host: { id, draft() the note's text now, showSheet(bool) shows or hides the note's own text, dirty() unsaved
// edits?, reloadNote() reopens the note from the server (only called when nothing is unsaved) }
export function createAudireStrip(host) {
  let st = null; // the last /api/notes/{id}/audire answer
  let view = "notes";
  let pick = 0; // which recording plays
  let timer = null;
  let gone = false;
  let lastSeen = ""; // what the strip last saw of the recordings and the section, to notice a change

  const audio = h("audio", { controls: true, preload: "metadata", class: "audire-audio" });
  const speeds = [1, 1.5, 2].map((r) => h("button", { type: "button", "aria-pressed": String(r === 1), onclick: () => setSpeed(r) }, `${r}x`));
  const which = h("select", { class: "audire-which", "aria-label": "Recording", hidden: true, onchange: () => { pick = Number(which.value); drawPlayer(); drawBody(); } });
  const stateEl = h("span", { class: "audire-state", role: "status", "aria-live": "polite" });
  const fillBtn = h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => fill(false) }, "Fill out my notes");
  const againBtn = h("button", { class: "sty-btn sty-btn--ghost", type: "button", hidden: true, onclick: transcribeAgain }, "Transcribe again");
  const viewBtns = {
    notes: h("button", { type: "button", onclick: () => setView("notes") }, "My notes"),
    filled: h("button", { type: "button", onclick: () => setView("filled") }, "Filled out"),
    transcript: h("button", { type: "button", onclick: () => setView("transcript") }, "Transcript"),
  };
  const body = h("div", { class: "audire-body", hidden: true });
  const element = h("section", { class: "audire-strip", "aria-label": "Recordings", hidden: true },
    h("div", { class: "audire-strip-head" },
      h("div", { class: "seg", role: "group", "aria-label": "Show" }, Object.values(viewBtns)),
      which, stateEl, h("span", { class: "grow" }), fillBtn, againBtn),
    h("div", { class: "audire-player" }, audio, h("div", { class: "seg seg--small", role: "group", "aria-label": "Speed" }, speeds)),
    body);

  const rec = () => st?.recordings[pick] || null;

  function setSpeed(r) {
    audio.playbackRate = r;
    for (const b of speeds) b.setAttribute("aria-pressed", String(b.textContent === `${r}x`));
  }

  function setView(v) {
    view = v;
    host.showSheet(v === "notes");
    drawBody();
  }

  async function load() {
    clearTimeout(timer);
    let next;
    try {
      next = await api.get(`/api/notes/${encodeURIComponent(host.id)}/audire`);
    } catch {
      if (!gone) timer = setTimeout(load, 10000); // offline or busy: the note itself shows any real problem
      return;
    }
    if (gone) return;
    // Only the section and the speakers' names are in the note's text; a recording or a transcript is a file beside it.
    const seen = JSON.stringify([next.recordings.map((r) => [r.audio, r.names]), next.section?.written || ""]);
    const changed = lastSeen && seen !== lastSeen;
    lastSeen = seen;
    st = next;
    // The section or the speakers' names were written into the note: show the new text, unless edits are unsaved
    // (then saving finds the change, and the note asks which to keep, as for any change from elsewhere).
    if (changed && !host.dirty()) host.reloadNote();
    if (pick >= st.recordings.length) pick = 0;
    draw();
    const waiting = st.filling || st.recordings.some((r) => r.state === "transcribing" || r.state === "filling");
    if (waiting) timer = setTimeout(load, 3000);
  }

  function draw() {
    const recs = st?.recordings || [];
    element.hidden = !recs.length;
    if (!recs.length) { host.showSheet(true); return; }
    which.hidden = recs.length < 2;
    if (!which.hidden) setChildren(which, ...recs.map((r, i) => h("option", { value: String(i), selected: i === pick }, `Recording ${i + 1}, ${stamp(r.length_ms)}`)));
    const r = rec();
    stateEl.textContent = stateText(r, null);
    const transcribed = recs.some((x) => x.transcript_file >= 0);
    fillBtn.hidden = !transcribed;
    fillBtn.disabled = !!st.filling;
    againBtn.hidden = !recorder() || r.audio_file < 0;
    viewBtns.filled.hidden = !st.section;
    viewBtns.transcript.hidden = !transcribed;
    if ((view === "filled" && !st.section) || (view === "transcript" && !transcribed)) view = "notes";
    for (const [k, b] of Object.entries(viewBtns)) b.setAttribute("aria-pressed", String(k === view));
    drawPlayer();
    drawBody();
  }

  function drawPlayer() {
    const r = rec();
    const src = r && r.audio_file >= 0 ? `/api/notes/${encodeURIComponent(host.id)}/files/${r.audio_file}` : "";
    if (audio.getAttribute("src") !== src) {
      if (src) audio.setAttribute("src", src); else audio.removeAttribute("src");
      setSpeed(audio.playbackRate || 1);
    }
    audio.hidden = !src;
  }

  function drawBody() {
    host.showSheet(view === "notes");
    body.hidden = view === "notes";
    for (const [k, b] of Object.entries(viewBtns)) b.setAttribute("aria-pressed", String(k === view));
    if (view === "transcript") drawTranscript();
    else if (view === "filled") drawFilled();
  }

  // ---- the transcript ----

  function drawTranscript() {
    const r = rec();
    if (!r) return;
    if (!r.cues.length) {
      setChildren(body, h("p", { class: "hint" }, r.transcript_file >= 0 ? "Nothing was said that could be written down." : "This recording has no transcript yet."));
      return;
    }
    const speakers = [...new Set(r.cues.map((c) => c.speaker).filter(Boolean))];
    const names = speakers.length ? h("div", { class: "audire-speakers" },
      h("span", { class: "hint" }, "Who spoke:"),
      ...speakers.map((sp) => h("label", { class: "audire-speaker" },
        h("span", {}, speakerLabel(sp)),
        h("input", { class: "sty-input", type: "text", value: r.names[speakerKey(sp)] || "", placeholder: speakerLabel(sp), maxlength: "60", "aria-label": `Name for ${speakerLabel(sp)}`,
          onchange: (e) => rename(r, sp, e.target.value) })))) : null;
    const lines = h("ol", { class: "audire-lines" }, ...r.cues.map((c) => h("li", {},
      h("button", { type: "button", class: "audire-line", onclick: () => play(r.audio, c.start_ms / 1000) },
        h("span", { class: "audire-line-time" }, stamp(c.start_ms)),
        c.speaker ? h("span", { class: "audire-line-who" }, nameOf(r.names, c.speaker)) : null,
        h("span", { class: "audire-line-text" }, c.text)))));
    setChildren(body, names, lines);
  }

  async function rename(r, speaker, value) {
    const names = { ...r.names };
    const key = speakerKey(speaker);
    if (value.trim()) names[key] = value.trim(); else delete names[key];
    try {
      const res = await api.put(`/api/notes/${encodeURIComponent(host.id)}/audire/speakers`, { audio: r.audio, names });
      r.names = res.names || names;
      drawTranscript();
      if (!host.dirty()) host.reloadNote(); // the names are kept in the note's text
    } catch (err) {
      showToast(err instanceof ApiError ? err.message : "Couldn't rename them.");
    }
  }

  // ---- the filled-out notes ----

  async function drawFilled() {
    const text = filledText(host.draft());
    if (!text) { setChildren(body, h("p", { class: "hint" }, "Not filled out yet.")); return; }
    const prose = h("div", { class: "prose audire-filled" });
    const todos = actionItems(text);
    const todoBtn = todos.length ? h("button", {
      class: "sty-btn sty-btn--secondary", type: "button",
      onclick: async () => {
        todoBtn.disabled = true;
        try {
          const r = await api.post(`/api/notes/${encodeURIComponent(host.id)}/cards`, {
            card: { kind: "todo", text: "Action items", items: todos.map((t) => ({ text: t, done: false })) },
          });
          if (r?.cards) cardsChanged(host.id, openCount(r.cards), body);
          showToast(`Added ${todos.length} ${todos.length === 1 ? "to-do" : "to-dos"} to this note.`);
        } catch (err) {
          showToast(err instanceof ApiError ? err.message : "Couldn't add those to-dos.");
          todoBtn.disabled = false;
        }
      },
    }, "Add these as to-dos") : null;
    setChildren(body,
      st?.section?.changed ? h("p", { class: "hint" }, "Your notes or the transcript changed since these were filled out. Fill out again to bring them up to date.") : null,
      todoBtn ? h("div", { class: "audire-filled-actions" }, todoBtn) : null,
      prose);
    try {
      const { html } = await api.post("/api/render", { text });
      if (view === "filled") renderHtml(prose, html);
    } catch (err) {
      setChildren(prose, h("p", {}, err instanceof ApiError ? err.message : "Couldn't show them."));
    }
  }

  async function fill(force) {
    if (!force && st?.section?.edited) {
      const ok = await openDialog({
        title: "Fill out again?",
        description: "You've edited the filled-out notes. Filling out again replaces them; your edited version is kept in the note's history.",
        submitLabel: "Fill out again",
        onSubmit: async () => {},
      });
      if (!ok) return;
      force = true;
    }
    fillBtn.disabled = true;
    stateEl.textContent = "Filling out";
    const req = api.post(`/api/notes/${encodeURIComponent(host.id)}/audire/fill`, { force });
    setTimeout(load, 500); // the list shows it filling meanwhile
    try {
      await req;
      showToast("Your notes are filled out.");
    } catch (err) {
      if (err instanceof ApiError && err.code === "edited" && !force && st) { // edited since the strip last looked: ask
        st.section = { ...st.section, edited: true };
        return fill(false);
      }
      showToast(err instanceof ApiError ? err.message : "Couldn't fill them out.");
    }
    load();
  }

  async function transcribeAgain() {
    const r = rec();
    if (!r) return;
    try {
      await api.post(`/api/notes/${encodeURIComponent(host.id)}/audire/transcribe?audio=${encodeURIComponent(r.audio)}`);
      showToast("Transcribing it again. The old transcript is kept in history.");
      await refreshRecorder();
      load();
    } catch (err) {
      showToast(err instanceof ApiError ? err.message : "Couldn't transcribe it again.");
    }
  }

  // ---- playing ----

  // play plays the recording called audio from seconds in.
  function play(name, seconds) {
    const i = st?.recordings.findIndex((r) => r.audio === name) ?? -1;
    if (i < 0) { showToast("That recording isn't in this note."); return; }
    if (st.recordings[i].audio_file < 0) { showToast("That recording's audio was removed. Its transcript is still here."); return; }
    if (i !== pick) { pick = i; which.value = String(i); drawPlayer(); }
    const go = () => { audio.currentTime = seconds; audio.play().catch(() => {}); };
    if (audio.readyState >= 1) go(); else audio.addEventListener("loadedmetadata", go, { once: true });
  }

  // A click on a timestamp link anywhere in the note plays it here instead of opening the file.
  function onClick(e) {
    const a = e.target.closest?.("a[href]");
    const t = a && timeLink(a.getAttribute("href"));
    if (!t || !st?.recordings.length) return;
    e.preventDefault();
    play(t.audio, t.seconds);
  }

  // The recorder's jobs change the state line (Transcribing 40%) between loads.
  // When this computer finishes a recording of this note (attached, or transcribed), the note's state is read again.
  let jobsHere = "";
  const off = onRecorder((rs) => {
    if (st?.recordings.length) stateEl.textContent = stateText(rec(), null);
    const now = JSON.stringify((rs?.jobs || []).filter((j) => j.note === host.id).map((j) => [j.audio, j.error || ""]));
    if (now !== jobsHere) { jobsHere = now; if (st) load(); }
  });
  const onChanged = () => load();
  document.addEventListener("audire-changed", onChanged);

  body.addEventListener("click", onClick); // the filled-out notes' links

  return {
    element,
    load,
    onClick,
    play,
    destroy() {
      gone = true;
      clearTimeout(timer);
      off();
      document.removeEventListener("audire-changed", onChanged);
      audio.pause();
    },
  };
}
