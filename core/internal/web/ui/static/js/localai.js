// Per-device On-device AI settings card for the desktop app (docs/LOCAL-AI.md).
// Shown only in the desktop window (where /api/local-ai is mounted). Lets each
// task (Handwriting reading, Audire fill-out, Node linking) override the atrium
// with either a local OpenAI-compatible server (Ollama, llama.cpp, LM Studio)
// or a downloaded / custom GGUF model.
import { api, ApiError } from "./api.js";
import { h, setChildren } from "./dom.js";
import { openDialog, UserError } from "./dialogs.js";
import { showToast } from "./toast.js";

const TASKS = [
  { id: "vision", title: "Handwriting reading", help: "Convert handwritten pages and diagrams locally." },
  { id: "fillout", title: "Audire note fill-out", help: "Fill out meeting notes locally. Transcribing already runs on-device." },
  { id: "embedding", title: "Node linking", help: "Find related notes locally on this computer." },
];

const fmtBytes = (b) => {
  if (!b || b <= 0) return "0 MB";
  const gb = b / (1024 * 1024 * 1024);
  return gb >= 1 ? `${gb.toFixed(1)} GB` : `${Math.max(1, Math.round(b / (1024 * 1024)))} MB`;
};
const said = (err) => (err instanceof ApiError ? err.message : "Something went wrong.");

export function localAICard() {
  const body = h("div", { "aria-live": "polite" });
  const card = h("section", { class: "dash-card settings-card", hidden: true, "aria-labelledby": "local-ai-title" },
    h("h2", { id: "local-ai-title" }, "On-device AI"), body);
  let timer = null;

  async function refresh() {
    try {
      const snap = await api.get("/api/local-ai");
      card.hidden = false;
      draw(snap);
      clearTimeout(timer);
      if (snap.download && !snap.download.error && card.isConnected) {
        timer = setTimeout(refresh, 1000);
      }
    } catch {
      card.hidden = true; // not in desktop window
    }
  }

  async function saveTask(task, patch) {
    try {
      const snap = await api.put("/api/local-ai/task", { task, ...patch });
      draw(snap);
      showToast("On-device AI setting saved.");
    } catch (err) {
      showToast(said(err));
    }
  }

  function confirmDownload(m) {
    openDialog({
      title: `Download ${m.name}?`,
      description: `Download size: ${fmtBytes(m.total_bytes)} (stored privately in Styli). Estimated memory while running: ~${(m.est_ram_mb / 1024).toFixed(1)} GB RAM. You can delete this model at any time.`,
      submitLabel: `Download (${fmtBytes(m.total_bytes)})`,
      onSubmit: async () => {
        try {
          await api.post("/api/local-ai/download", { model_id: m.id });
        } catch (err) {
          throw new UserError(said(err));
        }
        refresh();
      },
    });
  }

  function confirmDelete(m) {
    openDialog({
      title: `Delete ${m.name}?`,
      description: `This removes the model file (${fmtBytes(m.disk_bytes || m.total_bytes)}) from this computer. You can download it again later.`,
      submitLabel: "Delete model",
      danger: true,
      onSubmit: async () => {
        try {
          const snap = await api.post("/api/local-ai/delete", { model_id: m.id });
          draw(snap);
          showToast("Model deleted.");
        } catch (err) {
          throw new UserError(said(err));
        }
      },
    });
  }

  function draw(snap) {
    const tasks = snap.tasks || {};
    const models = snap.models || [];
    const dl = snap.download || null;
    const parts = [
      h("p", { class: "hint" }, "Override the atrium per task on this computer — either with a local OpenAI-compatible server (Ollama, llama.cpp, LM Studio) or a local GGUF model. Recommended models will be fine-tuned in Phase 7."),
    ];
    for (const meta of TASKS) {
      const tc = tasks[meta.id] || { enabled: false, backend: "server" };
      const toggle = h("input", {
        type: "checkbox", checked: !!tc.enabled,
        onchange: () => saveTask(meta.id, { ...tc, enabled: toggle.checked }),
      });
      const srvUrl = h("input", { class: "sty-input", type: "text", value: tc.server_url || "", placeholder: "http://127.0.0.1:11434/v1" });
      const srvModel = h("input", { class: "sty-input", type: "text", value: tc.server_model || "", placeholder: "Model name (e.g. qwen3-vl:8b)" });
      const taskModels = models.filter((m) => m.task === meta.id);

      parts.push(h("div", { class: "stack", style: "padding: var(--space-3) 0; border-top: 1px solid var(--border)" },
        h("label", { class: "sty-check" }, toggle, h("strong", {}, meta.title)),
        h("p", { class: "hint" }, meta.help),
        h("div", { class: "banner-actions" },
          srvUrl, srvModel,
          h("button", {
            class: "sty-btn sty-btn--secondary", type: "button",
            onclick: () => saveTask(meta.id, { ...tc, enabled: true, backend: "server", server_url: srvUrl.value.trim(), server_model: srvModel.value.trim() }),
          }, "Use local server")),
        ...taskModels.map((m) => {
          const isDl = dl && dl.model_id === m.id && !dl.error;
          return h("div", { class: "device-row" },
            h("div", { class: "grow" },
              h("strong", {}, m.name),
              m.recommended ? h("span", { class: "hint", style: "margin-left: 8px; color: var(--honey-text)" }, "Recommended") : null,
              h("div", { class: "hint" }, `${m.description} (${fmtBytes(m.total_bytes)})`)),
            isDl
              ? h("span", { class: "hint" }, `Downloading ${fmtBytes(dl.downloaded)} / ${fmtBytes(dl.total)}…`)
              : m.downloaded
                ? h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => confirmDelete(m) }, "Delete model")
                : h("button", { class: "sty-btn sty-btn--secondary", type: "button", onclick: () => confirmDownload(m) }, `Download (${fmtBytes(m.total_bytes)})`));
        })));
    }
    setChildren(body, ...parts);
  }

  refresh();
  return card;
}
