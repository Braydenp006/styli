// The desktop app's first run: join an atrium (the words, then the emoji, as
// on the tablet) or make this computer the atrium. Only the window's setup
// handler serves /api/setup; once setup is finished the app starts behind it,
// and this page reloads into the app.
import { api, ApiError } from "../api.js";
import { h, setChildren } from "../dom.js";
import { frame } from "./signin.js";
import { STORAGE_CHOICES } from "../settingsform.js";
import { completeLast, wordsLine } from "../pairingtext.js";

const POLL_MS = 500;
let nextId = 0;
const uid = () => `setup-${++nextId}`;

export async function showSetup(root) {
  let suggested = "";
  try { suggested = (await api.get("/api/setup")).name || ""; } catch { /* the name field starts empty */ }
  const show = (...children) => { frame(root, ...children); document.title = "Set up · Styli"; };
  const btn = (label, kind, onclick, type = "button") => h("button", { class: `sty-btn sty-btn--${kind}`, type, onclick }, label);
  const field = (label, input, help) => h("label", { class: "sty-field", for: input.id }, h("span", {}, label), input,
    help ? h("span", { class: "sty-help" }, help) : null);
  const errorLine = () => h("p", { class: "field-error", role: "alert", hidden: true });
  const showError = (el, err) => { el.textContent = err instanceof ApiError ? err.message : "Something went wrong."; el.hidden = false; };

  // What the person typed survives a failed try.
  const form = { addr: "", typed: false, words: "", name: suggested, storage: "default" };

  choose();

  function choose() {
    show(
      h("h1", { class: "signin-title" }, "Set up Styli on this computer"),
      h("h2", {}, "Join your atrium"),
      h("p", {}, "You already have an atrium. This computer keeps its own copy of your notes and syncs with it."),
      h("div", { class: "banner-actions" }, btn("Join my atrium", "primary", () => joinForm())),
      h("h2", {}, "Make this computer the atrium"),
      h("p", {}, "This computer holds the full copy of your notes, and your other devices sync with it. Choose a computer that stays on, and include its notes folder in your backups."),
      h("div", { class: "banner-actions" }, btn("Make this the atrium", "secondary", () => atriumForm())));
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

  function joinForm(message) {
    const addrId = uid();
    const addr = h("input", { class: "sty-input", id: addrId, type: "text", value: form.typed ? form.addr : "", autocomplete: "off",
      placeholder: "leonard.home or 192.168.2.10", "aria-describedby": `${addrId}-help` });
    const found = h("div", { "aria-live": "polite" }, h("p", { class: "hint" }, "Looking for your atrium on this network…"));
    let foundAddr = form.typed ? "" : form.addr;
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
    const name = h("input", { class: "sty-input", id: uid(), type: "text", value: form.name, maxlength: "100", autocomplete: "off", required: true });
    const group = uid();
    const storage = h("fieldset", { class: "setting" }, h("legend", {}, "What this computer keeps"),
      STORAGE_CHOICES.map(([id, label, , help]) => {
        const rid = uid();
        const input = h("input", { type: "radio", name: group, id: rid, value: id, checked: form.storage === id });
        return h("div", { class: "setting" }, h("label", { for: rid }, input, " ", label.replace("this device", "this computer")), h("p", { class: "sty-help" }, help.replaceAll("this device", "this computer")));
      }));
    const error = errorLine();
    const submit = btn("Pair", "primary", null, "submit");
    show(
      h("h1", { class: "signin-title" }, "Join your atrium"),
      h("p", {}, "On the atrium, choose File, Pair new device (it is also in Settings, Devices). It shows four magic words."),
      message ? h("p", { class: "field-error", role: "alert" }, message) : null,
      h("form", { class: "signin-form", novalidate: true, onsubmit: async (e) => {
        e.preventDefault();
        error.hidden = true;
        const typed = addr.value.trim();
        Object.assign(form, { addr: typed || foundAddr, typed: typed !== "", words: words.value, name: name.value,
          storage: storage.querySelector("input:checked")?.value ?? "default" });
        if (!form.addr) {
          showError(error, new ApiError(400, "bad_addr", "Give the atrium's address, or choose one found on this network."));
          addr.focus();
          return;
        }
        submit.disabled = true;
        try {
          await api.post("/api/setup/join", form);
          follow();
        } catch (err) {
          submit.disabled = false;
          showError(error, err);
          (err.code === "bad_words" ? words : err.code === "bad_name" ? name : addr).focus();
        }
      } },
      h("h2", {}, "Your atrium"),
      found,
      field("Or type its address", addr, "Its name or address on your network or VPN. The sync port, 7879, is added if you leave it out."),
      // A div, not a label: the word buttons can't sit inside a label.
      h("div", { class: "sty-field" }, h("label", { for: words.id }, "Magic words"), words, wordsHint,
        h("span", { class: "sty-help" }, "The four words on the atrium's screen. The first three letters are enough when they fit only one word. A typo doesn't use them up.")),
      field("Name this computer", name, "The atrium shows this name in its device list."),
      storage,
      error,
      h("div", { class: "banner-actions" }, btn("Back", "ghost", choose), submit)));
    (form.words ? words : addr).focus();
    if (form.words) readWords();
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
    const actions = [btn("Try again", "primary", () => joinForm()), btn("Back", "ghost", choose)];
    if (st.code === "revoked_key") {
      actions.unshift(btn("Make a new key and try again", "primary", async () => {
        try { await api.post("/api/setup/new-key"); joinForm(); } catch (err) { joinForm(err.message); }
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
