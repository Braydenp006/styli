// The desktop app's first run: join an atrium (find it, set up this computer,
// then the words and the emoji, as on the tablet) or make this computer the
// atrium. Only the window's setup
// handler serves /api/setup; once setup is finished the app starts behind it,
// and this page reloads into the app.
import { api, ApiError } from "../api.js";
import { h, setChildren } from "../dom.js";
import { frame } from "./signin.js";
import { STORAGE_CHOICES, joinStorage } from "../settingsform.js";
import { completeLast, wordsLine } from "../pairingtext.js";

const POLL_MS = 500;
let nextId = 0;
const uid = () => `setup-${++nextId}`;

export async function showSetup(root) {
  let suggested = "";
  let folder = { vault: "", empty: true }; // the notes folder, for "My atrium is gone"
  let where = null; // the app was opened without a notes folder: that is asked first
  try {
    const got = await api.get("/api/setup");
    where = got.folder ?? null;
    suggested = got.name || "";
    folder = { vault: got.vault || "", empty: got.vault_empty !== false, change: got.change_folder === true };
  } catch { /* the name field starts empty */ }
  const show = (...children) => { frame(root, ...children); document.title = "Set up · Styli"; };
  const btn = (label, kind, onclick, type = "button") => h("button", { class: `sty-btn sty-btn--${kind}`, type, onclick }, label);
  const field = (label, input, help) => h("label", { class: "sty-field", for: input.id }, h("span", {}, label), input,
    help ? h("span", { class: "sty-help" }, help) : null);
  const errorLine = () => h("p", { class: "field-error", role: "alert", hidden: true });
  const showError = (el, err) => { el.textContent = err instanceof ApiError ? err.message : "Something went wrong."; el.hidden = false; };

  // What the person typed survives a failed try.
  const form = { addr: "", typed: false, words: "", name: suggested, storage: "default", room: "" };

  if (where) folderForm(); else choose();

  // The app opens again on the folder, so this page only waits for its window to go.
  const opening = () => show(h("h1", { class: "signin-title" }, "Opening Styli…"));

  function folderForm() {
    const error = errorLine();
    const buttons = [];
    const use = (pick) => async () => {
      error.hidden = true;
      for (const b of buttons) b.disabled = true;
      try {
        if ((await api.post("/api/setup/folder", { pick })).opening) return opening();
      } catch (err) { showError(error, err); }
      for (const b of buttons) b.disabled = false;
      buttons[pick ? 1 : 0].focus();
    };
    buttons.push(btn("Use this folder", "primary", use(false)), btn("Choose a folder…", "secondary", use(true)));
    show(
      h("h1", { class: "signin-title" }, "Where should your notes live?"),
      where.missing
        ? h("p", { role: "status" }, "Your notes folder isn't there: ", h("code", {}, where.missing), ". If it's on a drive, connect it and open Styli again.")
        : h("p", {}, "Styli keeps your notes as files in one folder on this computer."),
      h("h2", {}, "Start a new folder"),
      h("p", {}, h("code", {}, where.suggested)),
      h("div", { class: "banner-actions" }, buttons[0]),
      h("h2", {}, "Use one of your own"),
      h("p", {}, "Notes already in it show up in Styli. Pick one that iCloud, OneDrive or Dropbox doesn't sync."),
      h("div", { class: "banner-actions" }, buttons[1]),
      error);
    document.title = "Welcome · Styli";
  }

  function choose() {
    const error = errorLine();
    show(
      h("h1", { class: "signin-title" }, "Set up Styli on this computer"),
      h("h2", {}, "Join your atrium"),
      h("p", {}, "You already have an atrium. This computer keeps its own copy of your notes and syncs with it."),
      h("div", { class: "banner-actions" }, btn("Join my atrium", "primary", () => joinForm())),
      h("h2", {}, "Make this computer the atrium"),
      h("p", {}, "This computer holds the full copy of your notes, and your other devices sync with it. Choose a computer that stays on, and include its notes folder in your backups."),
      h("div", { class: "banner-actions" }, btn("Make this the atrium", "secondary", () => atriumForm())),
      h("h2", {}, "My atrium is gone"),
      h("p", {}, "Your old atrium can't be started again. This computer takes its place, and your devices send back the notes they hold."),
      h("div", { class: "banner-actions" }, btn("Replace my atrium", "secondary", () => recoverForm())),
      folder.change ? h("p", { class: "hint" }, "Notes folder: ", h("code", {}, folder.vault), " ",
        h("button", { class: "link-button", type: "button", onclick: () => api.post("/api/setup/change-folder", {}).then(opening, (err) => showError(error, err)) }, "Change folder")) : null,
      error);
  }

  // recoverForm makes this computer the atrium that replaces a lost one, from
  // whatever its notes folder holds (see docs/ATRIUM-HANDOVER.md, Recovery).
  function recoverForm() {
    const name = h("input", { class: "sty-input", id: uid(), type: "text", value: form.name, maxlength: "100", autocomplete: "off", required: true });
    const error = errorLine();
    const submit = btn("Replace my atrium", "primary", null, "submit");
    show(
      h("h1", { class: "signin-title" }, "Replace your atrium"),
      h("p", {}, folder.empty
        ? "This computer's notes folder is empty, so the new atrium starts from nothing and your devices send back every note they hold."
        : "The new atrium starts from the notes in this computer's notes folder. If you restored a backup of your old atrium there, start from it. Your devices then send back anything it lacks."),
      folder.vault ? h("p", { class: "hint" }, "Notes folder: ", h("code", {}, folder.vault)) : null,
      h("p", { class: "hint" }, "Stop the old atrium for good first: don't start it again. Then confirm the new one once on one of your devices with the words it shows (on the tablet: Settings, Sync, Confirm a new atrium). Your other devices offer to follow it."),
      h("form", { class: "signin-form", novalidate: true, onsubmit: async (e) => {
        e.preventDefault();
        error.hidden = true;
        submit.disabled = true;
        try {
          form.name = name.value;
          await api.post("/api/setup/recover", { name: name.value });
          starting("Starting your new atrium…");
        } catch (err) {
          submit.disabled = false;
          showError(error, err);
          name.focus();
        }
      } },
      field("Name this computer", name, "Your devices show this name."),
      error,
      h("div", { class: "banner-actions" }, btn("Back", "ghost", choose), submit)));
    name.focus();
  }

  function atriumForm() {
    const name = h("input", { class: "sty-input", id: uid(), type: "text", value: form.name, maxlength: "100", autocomplete: "off", required: true });
    const error = errorLine();
    const submit = btn("Make this the atrium", "primary", null, "submit");
    show(
      h("h1", { class: "signin-title" }, "Make this computer the atrium"),
      h("form", { class: "signin-form", novalidate: true, onsubmit: async (e) => {
        e.preventDefault();
        error.hidden = true;
        submit.disabled = true;
        try {
          form.name = name.value;
          await api.post("/api/setup/atrium", { name: name.value });
          starting("Starting your atrium…");
        } catch (err) {
          submit.disabled = false;
          showError(error, err);
          name.focus();
        }
      } },
      field("Name this computer", name, "Your devices show this name."),
      error,
      h("div", { class: "banner-actions" }, btn("Back", "ghost", choose), submit)));
    name.focus();
  }

  // Joining takes three steps: find the atrium, set up this computer (what it
  // keeps and the room for opened notes, chosen before the first sync because
  // changing them later only affects new notes), then the magic words and the
  // emoji. The words come last, so they are asked for only once the rest is set.
  const stepTitle = (n, title) => [h("p", { class: "hint" }, `Step ${n} of 3`), h("h1", { class: "signin-title" }, title)];

  function joinForm(message) {
    const addrId = uid();
    const addr = h("input", { class: "sty-input", id: addrId, type: "text", value: form.typed ? form.addr : "", autocomplete: "off",
      placeholder: "leonard.home or 192.168.2.10", "aria-describedby": `${addrId}-help` });
    const found = h("div", { "aria-live": "polite" }, h("p", { class: "hint" }, "Looking for your atrium on this network…"));
    let foundAddr = form.typed ? "" : form.addr;
    const name = h("input", { class: "sty-input", id: uid(), type: "text", value: form.name, maxlength: "100", autocomplete: "off", required: true });
    const error = errorLine();
    show(
      ...stepTitle(1, "Find your atrium"),
      h("p", {}, "This computer keeps its own copy of your notes and syncs with your atrium."),
      message ? h("p", { class: "field-error", role: "alert" }, message) : null,
      h("form", { class: "signin-form", novalidate: true, onsubmit: (e) => {
        e.preventDefault();
        error.hidden = true;
        const typed = addr.value.trim();
        Object.assign(form, { addr: typed || foundAddr, typed: typed !== "", name: name.value });
        if (!form.addr) {
          showError(error, new ApiError(400, "bad_addr", "Give the atrium's address, or choose one found on this network."));
          addr.focus();
          return;
        }
        if (!name.value.trim()) {
          showError(error, new ApiError(400, "bad_name", "Give this computer a name, up to 100 characters."));
          name.focus();
          return;
        }
        setupForm();
      } },
      h("h2", {}, "Your atrium"),
      found,
      field("Or type its address", addr, "Its name or address on your network or VPN. The sync port, 7879, is added if you leave it out."),
      field("Name this computer", name, "The atrium shows this name in its device list."),
      error,
      h("div", { class: "banner-actions" }, btn("Back", "ghost", choose), btn("Next", "primary", null, "submit"))));
    addr.focus();
    look();

    async function look() {
      let list = [];
      try { list = (await api.get("/api/setup/atriums")).atriums; } catch { /* typing the address still works */ }
      if (!found.isConnected) return;
      if (!list.length) {
        setChildren(found, h("p", { class: "hint" }, "No atrium found on this network. Type its address below."));
        return;
      }
      if (!foundAddr || !list.some((a) => a.addrs[0] === foundAddr)) foundAddr = list[0].addrs[0];
      const g = uid();
      setChildren(found, h("fieldset", { class: "setting" }, h("legend", {}, list.length === 1 ? "Found on this network" : "Found on this network: choose yours"),
        list.map((a) => {
          const rid = uid();
          const input = h("input", { type: "radio", name: g, id: rid, checked: a.addrs[0] === foundAddr,
            onchange: () => { foundAddr = a.addrs[0]; addr.value = ""; } });
          return h("div", { class: "setting" }, h("label", { for: rid }, input, " ", a.name, " ", h("span", { class: "hint" }, a.addrs[0])));
        })));
    }
  }

  function setupForm(message) {
    const group = uid();
    const roomId = uid();
    const room = h("input", { class: "sty-input narrow", id: roomId, type: "text", inputmode: "decimal", value: form.room, autocomplete: "off" });
    const roomPart = h("div", {},
      h("h2", {}, "Room for opened notes"),
      h("p", { class: "sty-help" }, "Notes you open that are not kept here stay for later. When they take more than this, the ones opened longest ago are removed from this computer; the atrium keeps them."),
      field("Limit in GB", room, "Leave it empty for no limit."));
    const storage = h("fieldset", { class: "setting" }, h("legend", {}, "What this computer keeps of notes from other devices"),
      STORAGE_CHOICES.map(([id, label, , help]) => {
        const rid = uid();
        const input = h("input", { type: "radio", name: group, id: rid, value: id, checked: form.storage === id,
          onchange: () => { roomPart.hidden = id === "full"; } });
        return h("div", { class: "setting" }, h("label", { for: rid }, input, " ", label.replace("this device", "this computer")), h("p", { class: "sty-help" }, help.replaceAll("this device", "this computer")));
      }));
    roomPart.hidden = form.storage === "full"; // Full sync keeps every note: nothing to make room for
    const error = errorLine();
    const keep = () => Object.assign(form, { storage: storage.querySelector("input:checked")?.value ?? "default", room: room.value });
    show(
      ...stepTitle(2, "Set up this computer"),
      h("p", {}, "Choose these now: a change later only applies to notes that arrive after it. Both are in Settings, Storage too."),
      message ? h("p", { class: "field-error", role: "alert" }, message) : null,
      h("form", { class: "signin-form", novalidate: true, onsubmit: (e) => {
        e.preventDefault();
        error.hidden = true;
        keep();
        if (!joinStorage(form.storage, form.room)) {
          showError(error, new ApiError(400, "bad_cache_limit", "Enter a number of GB, or leave it empty for no limit."));
          room.focus();
          return;
        }
        wordsForm();
      } },
      storage,
      roomPart,
      error,
      h("div", { class: "banner-actions" }, btn("Back", "ghost", () => { keep(); joinForm(); }), btn("Next", "primary", null, "submit"))));
    storage.querySelector("input:checked")?.focus();
  }

  function wordsForm(message) {
    const words = h("input", { class: "sty-input", id: uid(), type: "text", value: form.words, autocomplete: "off", spellcheck: "false", required: true,
      oninput: () => readWords() });
    // Under the words: the words the one being typed could become, and how a
    // beginning reads or what is wrong. Asked of the app as they are typed.
    const wordsHint = h("div", { class: "words-hint", "aria-live": "polite" });
    let readSeq = 0;
    async function readWords() {
      const seq = ++readSeq;
      const typed = words.value;
      let reading = null;
      if (typed.trim()) {
        try { reading = await api.post("/api/setup/words", { words: typed }); } catch { /* checked again on Pair */ }
      }
      if (seq !== readSeq || !wordsHint.isConnected) return;
      const line = wordsLine(reading, typed);
      setChildren(wordsHint,
        reading?.suggest?.length ? h("div", { class: "chip-row", role: "group", "aria-label": "Finish the word" },
          reading.suggest.map((w) => h("button", { class: "sty-btn sty-btn--ghost words-chip", type: "button",
            onclick: () => { words.value = completeLast(words.value, w); words.focus(); readWords(); } }, w))) : null,
        line.text ? h("p", { class: line.kind === "problem" ? "field-error" : "hint" }, line.text) : null);
    }
    const error = errorLine();
    const submit = btn("Pair", "primary", null, "submit");
    show(
      ...stepTitle(3, "Magic words"),
      h("p", {}, "On the atrium, choose File, Pair new device (it is also in Settings, Devices). It shows four magic words."),
      message ? h("p", { class: "field-error", role: "alert" }, message) : null,
      h("form", { class: "signin-form", novalidate: true, onsubmit: async (e) => {
        e.preventDefault();
        error.hidden = true;
        form.words = words.value;
        const kept = joinStorage(form.storage, form.room);
        if (!kept) return setupForm("Enter a number of GB, or leave it empty for no limit.");
        submit.disabled = true;
        try {
          await api.post("/api/setup/join", { addr: form.addr, typed: form.typed, words: form.words, name: form.name, ...kept });
          follow();
        } catch (err) {
          submit.disabled = false;
          // A problem with an earlier step goes back to that step.
          if (err.code === "bad_name" || err.code === "bad_addr") return joinForm(err.message);
          if (err.code === "bad_storage" || err.code === "bad_cache_limit") return setupForm(err.message);
          showError(error, err);
          words.focus();
        }
      } },
      // A div, not a label: the word buttons can't sit inside a label.
      h("div", { class: "sty-field" }, h("label", { for: words.id }, "Magic words"), words, wordsHint,
        h("span", { class: "sty-help" }, "The four words on the atrium's screen. The first three letters are enough when they fit only one word. A typo doesn't use them up.")),
      error,
      h("div", { class: "banner-actions" }, btn("Back", "ghost", () => { form.words = words.value; setupForm(); }), submit)));
    words.focus();
    if (form.words) readWords();
  }

  // follow shows the pairing as it goes: connecting, the emoji, then done or why not.
  async function follow() {
    let answered = false;
    let shownState = "";
    for (;;) {
      let st;
      try {
        st = (await api.get("/api/setup")).join;
      } catch (err) {
        // The app took over before this page saw "done": setup is over.
        if (err instanceof ApiError && err.status === 404) return location.reload();
        st = null;
      }
      if (st && st.state !== shownState) {
        shownState = st.state;
        if (st.state === "connecting") {
          show(h("h1", { class: "signin-title" }, "Join your atrium"), h("p", { role: "status" }, "Connecting to the atrium and checking the words…"),
            h("div", { class: "banner-actions" }, btn("Cancel", "ghost", cancel)));
        } else if (st.state === "emoji") {
          emoji(st.emoji);
        } else if (st.state === "done") {
          return starting("Paired. Opening your notes…");
        } else if (st.state === "failed") {
          return failed(st);
        }
      }
      await new Promise((r) => setTimeout(r, POLL_MS));
    }

    function emoji(row) {
      const answer = async (match) => {
        answered = true;
        try { await api.post("/api/setup/join/answer", { match }); } catch { /* the next look shows what happened */ }
        if (match) {
          show(h("h1", { class: "signin-title" }, "Join your atrium"),
            h("p", { role: "status" }, "Waiting for the atrium. Choose They match there too."),
            h("div", { class: "banner-actions" }, btn("Cancel", "ghost", cancel)));
        }
      };
      if (answered) return;
      show(
        h("h1", { class: "signin-title" }, "Check the symbols"),
        h("p", {}, "The words matched. Check that the atrium shows these six symbols, in this order:"),
        h("ol", { class: "pair-emoji", "aria-label": row.map((e) => e.name).join(", ") },
          row.map((e) => h("li", {}, h("span", { class: "pair-emoji-char", "aria-hidden": "true" }, e.char), h("span", { class: "pair-emoji-name" }, e.name)))),
        h("div", { class: "banner-actions" }, btn("They match", "primary", () => answer(true)), btn("They don't match", "danger", () => answer(false))));
    }
  }

  async function cancel() {
    try { await api.post("/api/setup/join/cancel"); } catch { /* the next look shows what happened */ }
  }

  function failed(st) {
    if (st.code === "wrong_words") form.words = "";
    // An atrium that could not be reached sends the person back to finding it; anything else to the words.
    const again = st.code === "unreachable" ? () => joinForm() : () => wordsForm();
    const actions = [btn("Try again", "primary", again), btn("Back", "ghost", choose)];
    if (st.code === "revoked_key") {
      actions.unshift(btn("Make a new key and try again", "primary", async () => {
        try { await api.post("/api/setup/new-key"); wordsForm(); } catch (err) { wordsForm(err.message); }
      }));
      actions[1] = btn("Back", "ghost", choose);
      actions.length = 2;
    }
    show(h("h1", { class: "signin-title" }, "Not paired"), h("p", { class: "field-error", role: "alert" }, st.message),
      h("div", { class: "banner-actions" }, ...actions));
  }

  // starting waits for the app to take over from setup, then reloads into it.
  async function starting(text) {
    show(h("h1", { class: "signin-title" }, "Setting up"), h("p", { role: "status" }, text));
    for (;;) {
      await new Promise((r) => setTimeout(r, POLL_MS));
      try {
        await api.get("/api/setup");
      } catch (err) {
        if (err instanceof ApiError && err.status === 404) return location.reload();
      }
    }
  }
}
