// The trash: what was moved there, when it will be deleted for good, and the
// two things you can do with each item: bring it back, or delete it for good.
// Above it, recovery candidates: versions a delete everywhere would otherwise
// have thrown away, kept until someone decides.
import { api, ApiError } from "../api.js";
import { h, setChildren, skeletons, words, nameAt } from "../dom.js";
import { emptyPage } from "../artcards.js";
import { coverText } from "../folders.js";
import { icon } from "../icons.js";
import { href } from "../router.js";
import { relativeTime, relativeFuture, fullDate } from "../time.js";
import { openDialog, textField, UserError } from "../dialogs.js";
import { folderPath } from "../names.js";
import { showToast } from "../toast.js";
import { recoveryWhy } from "../attention.js";

let app = { refreshFolders() {}, folders: () => [] };
let items = [];
let candidates = [];
let retentionDays = null; // null: unknown; 0: kept until deleted by hand
let loadSeq = 0;
let loaded = false;

const status = h("p", { class: "list-status", role: "status", "aria-live": "polite" });
const list = h("div", { class: "fv-list trash-list", role: "grid", "aria-label": "Trash", "aria-multiselectable": "true" });
const selectBtn = h("button", { class: "sty-btn sty-btn--secondary", type: "button", "aria-pressed": "false", onclick: () => setSelecting(!selecting) }, "Select");
const emptyBtn = h("button", { class: "sty-btn sty-btn--danger", type: "button", onclick: () => emptyDialog() }, "Empty trash");
const intro = h("p", { class: "view-sub" });
const recovery = h("section", { class: "recovery-section", hidden: true, "aria-labelledby": "recovery-title" });
const coverBox = h("div", { class: "fv-covers" });
const covers = new Map(); // id -> cover text
const bulk = h("div", { class: "fv-actions", hidden: true, role: "toolbar", "aria-label": "Selected items" });
let picked = new Set(); // ids of the selected rows
let anchor = null;
let selecting = false; // the Select button: a click ticks and unticks, with a tick box on each item
let sortBy = "deleted"; // "deleted" | "name"
export const element = h("section", { class: "trash-view" },
  h("header", { class: "fv-head" }, h("div", { class: "fv-titles" }, h("h1", { class: "view-title" }, "Trash"), intro), h("div", { class: "fv-tools" }, selectBtn, emptyBtn)),
  recovery, bulk, status, coverBox, list);

// callbacks: refreshFolders() reloads the sidebar; folders() returns the names.
export function init(callbacks) {
  app = callbacks;
}

// Tell the sidebar (which shows a count) that the trash changed.
const changed = () => document.dispatchEvent(new CustomEvent("trash-changed"));

export async function show() {
  document.title = "Trash — Styli";
  await load();
}

async function load() {
  const seq = ++loadSeq;
  if (!loaded) {
    setChildren(intro, words("Items stay here for 30 days, then they are deleted for good."));
    setChildren(coverBox, skeletons(6, (i) => h("div", { class: "sty-cover" }, h("div", { class: "sty-cover-page" }),
      h("span", { class: "sty-cover-name" }, nameAt(i)), h("span", { class: "sty-cover-meta" }, words("Deleted 3 days ago")))));
    setChildren(list, rowHead(), skeletons(6, (i) => h("div", { class: "fv-row tr-row" },
      h("span", { class: "fv-name" }, icon("newnote", 20), h("span", { class: "fv-title" }, nameAt(i)), h("span", { class: "fv-count" }, words("Deleted for good in 27 days"))),
      h("span", { class: "fv-where" }, words("Top level")), h("span", { class: "fv-when" }, words("3 days ago")),
      h("span", { class: "tr-actions" }, h("span", { class: "sty-btn sty-btn--secondary" }, "Restore"), h("span", { class: "sty-btn sty-btn--danger" }, "Delete forever")))));
  }
  try {
    const [trash, settings, rec] = await Promise.all([
      api.get("/api/trash"),
      api.get("/api/settings").catch(() => null), // the wording below copes without it
      api.get("/api/recovery"),
    ]);
    if (seq !== loadSeq) return;
    items = trash.trash.sort((a, b) => new Date(b.deleted_at) - new Date(a.deleted_at));
    candidates = rec.candidates;
    retentionDays = settings ? settings.trash_retention_days : null;
    loaded = true;
    draw();
  } catch (err) {
    if (seq !== loadSeq) return;
    status.textContent = "";
    element.classList.remove("is-empty");
    emptyBtn.hidden = true;
    list.removeAttribute("role"); // a message, not rows: not a grid while it shows
    list.removeAttribute("aria-multiselectable");
    setChildren(list, errorBanner(err, load));
  }
}

function sorted() {
  return [...items].sort(sortBy === "name"
    ? (a, b) => titleOf(a).localeCompare(titleOf(b), undefined, { sensitivity: "base" })
    : (a, b) => new Date(b.deleted_at) - new Date(a.deleted_at));
}

function draw() {
  drawRecovery();
  setChildren(intro, retentionText());
  emptyBtn.hidden = items.length === 0;
  status.textContent = "";
  picked = new Set([...picked].filter((id) => items.some((t) => t.id === id)));
  const notes = sorted().filter((t) => t.note_path).slice(0, 40);
  coverBox.hidden = notes.length === 0;
  setChildren(coverBox, notes.map(coverCard));
  loadCovers(notes);
  const wasEmpty = element.classList.contains("is-empty");
  element.classList.toggle("is-empty", items.length + candidates.length === 0); // the drawn page has the whole screen
  if (items.length === 0) {
    list.removeAttribute("role"); // a message, not rows: not a grid while it shows
    list.removeAttribute("aria-multiselectable");
    if (candidates.length) setChildren(list, h("p", { class: "list-empty" }, "Nothing else is in the trash."));
    else if (!wasEmpty) setChildren(list, emptyPage("trash")); // drawn once, not at every reload
    drawBulk();
    return;
  }
  list.setAttribute("role", "grid"); // rows again: a grid holds only those
  list.setAttribute("aria-multiselectable", "true");
  setChildren(list,
    rowHead(),
    sorted().map((t, i) => item(t, i)));
  drawBulk();
}

function rowHead() {
  const col = (key, label) => h("button", { class: "fv-colhead", type: "button", "aria-pressed": String(sortBy === key), onclick: () => { sortBy = key; if (loaded) draw(); } }, label);
  return h("div", { class: "fv-row tr-row fv-row--head", role: "row" },
    h("span", { role: "columnheader" }, col("name", "Name")), h("span", { role: "columnheader", class: "fv-where" }, "Was in"),
    h("span", { role: "columnheader", class: "fv-when" }, col("deleted", "Deleted")), h("span", { role: "columnheader" }));
}

function tick(t, title) {
  return h("input", { class: "tr-check", type: "checkbox", tabindex: "-1", "data-id": t.id, "aria-label": `Select ${title}`, checked: picked.has(t.id) });
}

function coverCard(t) {
  const title = titleOf(t);
  const page = h("div", { class: "sty-cover-page", "data-cover": t.id, "aria-hidden": "true" }, covers.get(t.id) ?? "");
  const el = h("div", { class: "sty-cover" + (picked.has(t.id) ? " is-selected" : ""), "data-cover-card": t.id, title: `${title}: click to select, double-click to restore` }, tick(t, title), page,
    h("span", { class: "sty-cover-name" }, title),
    h("span", { class: "sty-cover-meta" }, "Deleted " + relativeTime(t.deleted_at)));
  el.addEventListener("click", (e) => choose(t, e));
  el.addEventListener("dblclick", () => restore(t, title));
  return el;
}

// A few at a time, once per note; a note with no readable text just stays blank.
let covering = 0;
function loadCovers(notes) {
  const todo = notes.filter((t) => !covers.has(t.id));
  const pump = () => {
    while (covering < 4 && todo.length) {
      const t = todo.shift();
      covering++;
      api.get(`/api/trash/${encodeURIComponent(t.id)}/text`).then((r) => {
        const text = coverText(r.text || "");
        covers.set(t.id, text);
        for (const el of coverBox.querySelectorAll(`[data-cover="${CSS.escape(t.id)}"]`)) el.textContent = text;
      }).catch(() => covers.set(t.id, "")).finally(() => { covering--; pump(); });
    }
  };
  pump();
}

function setSelecting(on) {
  selecting = on;
  if (!on) picked.clear();
  draw();
}

function drawBulk() {
  selectBtn.hidden = items.length === 0;
  selectBtn.textContent = selecting ? "Done" : "Select";
  selectBtn.setAttribute("aria-pressed", String(selecting));
  element.classList.toggle("is-selecting", selecting);
  bulk.hidden = !selecting && picked.size === 0;
  if (bulk.hidden) return;
  const all = picked.size === items.length;
  setChildren(bulk, h("span", { class: "sel-count" }, picked.size ? `${picked.size} selected` : "Pick items to restore or delete"),
    h("button", { class: "sty-btn sty-btn--tertiary", type: "button", onclick: () => { picked = all ? new Set() : new Set(items.map((t) => t.id)); anchor = null; draw(); } }, all ? "Select none" : "Select all"),
    h("button", { class: "sty-btn sty-btn--secondary", type: "button", disabled: !picked.size, onclick: restoreSelected }, "Restore"),
    h("button", { class: "sty-btn sty-btn--danger", type: "button", disabled: !picked.size, onclick: deleteSelected }, "Delete forever"),
    selecting ? null : h("button", { class: "sty-btn sty-btn--tertiary", type: "button", onclick: () => { picked.clear(); draw(); } }, "Clear"));
}

function choose(t, e) {
  const order = sorted().map((x) => x.id);
  if (e.shiftKey && anchor && order.includes(anchor)) {
    const [i, j] = [order.indexOf(anchor), order.indexOf(t.id)].sort((a, b) => a - b);
    picked = new Set(order.slice(i, j + 1));
  } else if (selecting || e.ctrlKey || e.metaKey) {
    if (!picked.delete(t.id)) picked.add(t.id);
    anchor = t.id;
  } else {
    picked = new Set([t.id]);
    anchor = t.id;
  }
  for (const r of list.querySelectorAll(".tr-row[data-id]")) r.setAttribute("aria-selected", String(picked.has(r.dataset.id)));
  for (const c of coverBox.children) c.classList.toggle("is-selected", picked.has(c.dataset.coverCard));
  for (const b of element.querySelectorAll(".tr-check")) b.checked = picked.has(b.dataset.id);
  drawBulk();
}

async function undoRestore(list) {
  let failed = 0;
  for (const t of list) {
    try {
      await api.post(`/api/notes/${encodeURIComponent(t.id)}/${t.local_only ? "clear" : "trash"}`);
    } catch { failed++; }
  }
  app.refreshFolders();
  changed();
  load();
  if (failed) showToast("It has changed since, so it was left as it is.");
}

async function restoreSelected() {
  const chosen = items.filter((t) => picked.has(t.id));
  const ok = [];
  let failed = 0;
  for (const t of chosen) {
    try { await api.post(`/api/trash/${encodeURIComponent(t.id)}/restore`, {}); ok.push(t); } catch { failed++; }
  }
  picked.clear();
  const msg = failed
    ? `Restored ${chosen.length - failed} of ${chosen.length}. ${failed} couldn't go back (something with the same name is there), so restore those one at a time.`
    : `Restored ${chosen.length} ${chosen.length === 1 ? "item" : "items"}.`;
  showToast(msg, ok.length && !failed ? { actionLabel: "Undo", onAction: () => undoRestore(ok) } : {});
  app.refreshFolders();
  changed();
  load();
}

function deleteSelected() {
  const chosen = items.filter((t) => picked.has(t.id));
  return openDialog({
    title: `Delete ${chosen.length === 1 ? "this item" : `these ${chosen.length} items`} for good?`,
    description: "This can't be undone. The notes, their attached files and their saved versions are deleted from your vault.",
    submitLabel: "Delete for good",
    danger: true,
    onSubmit: async () => {
      for (const t of chosen) {
        try { await api.post(`/api/trash/${encodeURIComponent(t.id)}/delete-forever`); } catch (err) {
          if (!(err instanceof ApiError && err.code === "not_found")) throw err;
        }
      }
      picked.clear();
      changed();
      load();
    },
  });
}

function retentionText() {
  if (retentionDays === 0) return "Items stay here until you delete them for good.";
  if (retentionDays) return `Items stay here for ${retentionDays} ${retentionDays === 1 ? "day" : "days"}, then they are deleted for good.`;
  return "Items stay here until they are deleted for good.";
}

function titleOf(t) {
  const path = t.note_path || t.files[0] || "";
  return path.slice(path.lastIndexOf("/") + 1).replace(/\.[^.]+$/, "") || "Untitled";
}

function item(t, i) {
  const title = titleOf(t);
  const due = retentionDays ? new Date(new Date(t.deleted_at).getTime() + retentionDays * 86400000) : null;
  const dueText = due ? (relativeFuture(due) ? `Deleted for good ${relativeFuture(due)}` : "Due to be deleted soon") : null;
  const attached = t.note_path ? t.files.length : Math.max(0, t.files.length - 1);
  const row = h("div", { class: "fv-row tr-row", role: "row", tabindex: i === 0 ? "0" : "-1", "data-id": t.id, "aria-selected": String(picked.has(t.id)) },
    h("span", { role: "gridcell", class: "fv-name" }, tick(t, title), icon("newnote", 20), h("span", { class: "fv-title" }, title),
      attached ? h("span", { class: "sty-chip" }, `${attached} attached ${attached === 1 ? "file" : "files"}`) : null,
      t.note_path ? null : h("span", { class: "sty-chip" }, "File only"),
      t.local_only ? h("span", { class: "sty-chip" }, "Still on the atrium") : null,
      dueText ? h("span", { class: "fv-count" }, dueText) : null),
    h("span", { role: "gridcell", class: "fv-where" }, t.folder && t.folder !== "." ? t.folder : "Top level"),
    h("span", { role: "gridcell", class: "fv-when" }, h("time", { datetime: t.deleted_at, title: fullDate(t.deleted_at) }, relativeTime(t.deleted_at))),
    h("span", { role: "gridcell", class: "tr-actions" },
      h("button", { class: "sty-btn sty-btn--secondary", type: "button", "aria-label": `Restore ${title}`, onclick: (e) => { e.stopPropagation(); restore(t, title); } }, "Restore"),
      h("button", { class: "sty-btn sty-btn--danger", type: "button", "aria-label": `Delete ${title} for good`, onclick: (e) => { e.stopPropagation(); deleteDialog(t, title); } }, "Delete forever")));
  row.addEventListener("click", (e) => { if (!e.target.closest("button")) choose(t, e); });
  row.addEventListener("focus", () => { for (const r of list.querySelectorAll(".tr-row[tabindex]")) r.tabIndex = r === row ? 0 : -1; });
  return row;
}

list.addEventListener("keydown", (e) => {
  const row = e.target.closest?.(".tr-row[data-id]");
  if (!row || e.target !== row) return;
  const order = sorted();
  const i = order.findIndex((t) => t.id === row.dataset.id);
  const t = order[i];
  const go = (to) => { e.preventDefault(); const j = Math.max(0, Math.min(order.length - 1, to)); list.querySelector(`[data-id="${CSS.escape(order[j].id)}"]`)?.focus(); if (e.shiftKey) choose(order[j], e); else if (!e.ctrlKey && !e.metaKey) choose(order[j], {}); };
  switch (e.key) {
    case "ArrowDown": return go(i + 1);
    case "ArrowUp": return go(i - 1);
    case "Home": return go(0);
    case "End": return go(order.length - 1);
    case " ": e.preventDefault(); return choose(t, { ctrlKey: true });
    case "Enter": e.preventDefault(); return restore(t, titleOf(t));
    case "Delete": case "Backspace": e.preventDefault(); return picked.size > 1 ? deleteSelected() : deleteDialog(t, titleOf(t));
    case "a": case "A": if (e.ctrlKey || e.metaKey) { e.preventDefault(); picked = new Set(order.map((x) => x.id)); draw(); list.querySelector(`[data-id="${CSS.escape(t.id)}"]`)?.focus(); } return;
  }
});

// ---- recovery candidates ----

function drawRecovery() {
  recovery.hidden = candidates.length === 0;
  setChildren(recovery,
    h("h2", { id: "recovery-title" }, "Recovery candidates"),
    h("p", { class: "view-sub" }, "These versions would have been lost to a delete everywhere. The delete stands; each one stays here until you restore it or delete it for good."),
    h("ul", { class: "trash-list" }, candidates.map(candidateItem)));
}

function candidateItem(c) {
  const title = titleOf(c);
  return h("li", { class: "trash-item" },
    h("div", { class: "trash-item-text" },
      h("span", { class: "note-item-title" }, title),
      h("span", { class: "note-item-meta" }, recoveryWhy(c)),
      h("span", { class: "note-item-meta" },
        h("span", {}, c.folder && c.folder !== "." ? c.folder : "Top level",
          c.deleted_at ? [" · Deleted ", h("time", { datetime: c.deleted_at, title: fullDate(c.deleted_at) }, relativeTime(c.deleted_at))] : "",
          " · Kept ", h("time", { datetime: c.added_at, title: fullDate(c.added_at) }, relativeTime(c.added_at))))),
    h("div", { class: "trash-actions" },
      h("button", { class: "sty-btn sty-btn--secondary", type: "button", "aria-label": `Restore this version of ${title}`, onclick: () => restoreCandidate(c, title) }, "Restore"),
      h("button", { class: "sty-btn sty-btn--danger", type: "button", "aria-label": `Delete this version of ${title} for good`, onclick: () => deleteCandidateDialog(c, title) }, "Delete forever")));
}

async function restoreCandidate(c, title) {
  try {
    await api.post(`/api/recovery/${encodeURIComponent(c.key)}/restore`, {});
  } catch (err) {
    if (err instanceof ApiError && err.code === "exists") return restoreCandidateElsewhere(c, title);
    if (err instanceof ApiError && err.code === "not_found") { showToast("That version is already gone."); return load(); }
    return showToast(err instanceof ApiError ? err.message : "Couldn't restore it.");
  }
  restored(c, title);
}

async function restoreCandidateElsewhere(c, title) {
  const ok = await openDialog({
    title: `Restore “${title}” to another folder`,
    description: `Something with the same name is already in ${c.folder && c.folder !== "." ? "“" + c.folder + "”" : "the top level"}. Choose where to put it instead.`,
    fields: [textField({ label: "Folder", name: "folder", value: "", suggestions: app.folders(), help: "Leave it empty for the top level. Type a new name to make a new folder." })],
    submitLabel: "Restore",
    onSubmit: async (data) => {
      const folder = folderPath(String(data.get("folder")));
      if (folder === null) throw new UserError("Folder names can't start with a dot or contain a colon.");
      await api.post(`/api/recovery/${encodeURIComponent(c.key)}/restore`, { folder });
    },
  });
  if (ok) restored(c, title);
}

function deleteCandidateDialog(c, title) {
  return openDialog({
    title: `Delete this version of “${title}” for good?`,
    description: "This can't be undone. This version and its attached files are deleted from your vault. The note itself stays deleted.",
    submitLabel: "Delete for good",
    danger: true,
    onSubmit: async () => {
      try {
        await api.post(`/api/recovery/${encodeURIComponent(c.key)}/delete-forever`);
      } catch (err) {
        if (!(err instanceof ApiError && err.code === "not_found")) throw err; // already gone is fine
      }
      changed();
      load();
    },
  });
}

// ---- actions ----

async function restore(t, title) {
  try {
    await api.post(`/api/trash/${encodeURIComponent(t.id)}/restore`, {});
  } catch (err) {
    if (err instanceof ApiError && err.code === "exists") return restoreElsewhere(t, title);
    if (err instanceof ApiError && err.code === "not_found") { showToast("That item is already gone."); return load(); }
    return showToast(err instanceof ApiError ? err.message : "Couldn't restore it.");
  }
  restored(t, title);
}

// Something with the same name is already where it came from.
async function restoreElsewhere(t, title) {
  const ok = await openDialog({
    title: `Restore “${title}” to another folder`,
    description: `Something with the same name is already in ${t.folder && t.folder !== "." ? "“" + t.folder + "”" : "the top level"}. Choose where to put it instead.`,
    fields: [textField({ label: "Folder", name: "folder", value: "", suggestions: app.folders(), help: "Leave it empty for the top level. Type a new name to make a new folder." })],
    submitLabel: "Restore",
    onSubmit: async (data) => {
      const folder = folderPath(String(data.get("folder")));
      if (folder === null) throw new UserError("Folder names can't start with a dot or contain a colon.");
      await api.post(`/api/trash/${encodeURIComponent(t.id)}/restore`, { folder });
    },
  });
  if (ok) restored(t, title);
}

function restored(t, title) {
  showToast(`Restored “${title}”.`, { actionLabel: "Undo", onAction: () => undoRestore([t]) });
  app.refreshFolders();
  changed();
  load();
}

function deleteDialog(t, title) {
  return openDialog({
    title: `Delete “${title}” for good?`,
    description: "This can't be undone. The note, its attached files and its saved versions are deleted from your vault.",
    submitLabel: "Delete for good",
    danger: true,
    onSubmit: async () => {
      try {
        await api.post(`/api/trash/${encodeURIComponent(t.id)}/delete-forever`);
      } catch (err) {
        if (!(err instanceof ApiError && err.code === "not_found")) throw err; // already gone is fine
      }
      changed();
      load();
    },
  });
}

function emptyDialog() {
  const all = [...items];
  return openDialog({
    title: "Empty the trash?",
    description: `This deletes ${all.length === 1 ? "the 1 item" : `all ${all.length} items`} in the trash for good. It can't be undone.`,
    submitLabel: "Delete everything",
    danger: true,
    onSubmit: async () => {
      let failed = 0;
      let firstError = "";
      for (const t of all) {
        try {
          await api.post(`/api/trash/${encodeURIComponent(t.id)}/delete-forever`);
        } catch (err) {
          if (err instanceof ApiError && err.code === "not_found") continue;
          if (err instanceof ApiError && err.code === "confirm_password") { // no password given: stop, or it asks for each one
            changed();
            await load();
            throw err;
          }
          failed++;
          firstError ||= err instanceof ApiError ? err.message : "Something went wrong.";
        }
      }
      changed();
      await load();
      if (failed) throw new UserError(`${failed} of ${all.length} couldn't be deleted. ${firstError}`);
    },
  });
}

function errorBanner(err, retry) {
  return h("div", { class: "banner banner--danger", role: "alert" },
    h("span", { class: "grow" }, err instanceof ApiError ? err.message : "Something went wrong."),
    h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: retry }, "Try again"));
}
