// Package localai manages opt-in on-device AI models and on-click inference
// (Handwriting reading, Audire fill-out, and Node linking).
//
// Design:
//   - Per-task device override (independent of the atrium's AI settings).
//   - Mobile runs strictly on-click (no background AI queue or nightly pass).
//   - Hybrid runner: in-app native llama.cpp (GGUF) on mobile, or a local
//     OpenAI-compatible server (Ollama, llama.cpp, LM Studio) on desktop.
//   - Recommended models adapt to device RAM; users may override any task with
//     their own GGUF file. Exact model picks and prompts will be fine-tuned in
//     Phase 7.
package localai

import "strings"

// Task identifies one of the three local AI tasks.
const (
	TaskVision    = "vision"    // handwriting reading
	TaskFillOut   = "fillout"   // Audire note fill-out
	TaskEmbedding = "embedding" // node linking
)

// Backend selects how a task runs locally on this device.
const (
	BackendInApp  = "inapp"  // embedded llama.cpp (GGUF)
	BackendServer = "server" // local OpenAI-compatible HTTP server
)

// ModelSpec describes a curated GGUF model offered for download.
type ModelSpec struct {
	ID          string `json:"id"`
	Task        string `json:"task"`
	Name        string `json:"name"`
	Description string `json:"description"`
	FileName    string `json:"file_name"`
	URL         string `json:"url"`
	SizeBytes   int64  `json:"size_bytes"`
	SHA256      string `json:"sha256"` // a download that doesn't match is thrown away
	MmprojFile  string `json:"mmproj_file,omitempty"`
	MmprojURL   string `json:"mmproj_url,omitempty"`
	MmprojBytes int64  `json:"mmproj_bytes,omitempty"`
	MmprojSHA   string `json:"mmproj_sha256,omitempty"`
	MinRAMMB    int64  `json:"min_ram_mb"`
	EstRAMMB    int64  `json:"est_ram_mb"`
}

// TotalBytes is the total download size (model + optional vision projector).
func (m ModelSpec) TotalBytes() int64 { return m.SizeBytes + m.MmprojBytes }

// Catalog holds the curated GGUF models. Exact choices and prompts will be
// fine-tuned in Phase 7 (recorded in docs/DESIGN.md). Each URL names a fixed
// Hugging Face revision, not main, and each file its SHA-256 and exact size
// from that revision (2026-12-15), so a changed or swapped file is refused.
var Catalog = []ModelSpec{
	{
		ID:          "qwen3-vl-4b-q4",
		Task:        TaskVision,
		Name:        "Qwen3-VL 4B (Q4_K_M)",
		Description: "Compact handwriting and diagram reader for 6–10 GB phones and tablets.",
		FileName:    "Qwen3VL-4B-Instruct-Q4_K_M.gguf",
		URL:         "https://huggingface.co/Qwen/Qwen3-VL-4B-Instruct-GGUF/resolve/1cd86afb9a95c410a6038ab3b40d8b578c892266/Qwen3VL-4B-Instruct-Q4_K_M.gguf",
		SizeBytes:   2497281664,
		SHA256:      "66358cb18bb6b3b1b6675aa412c7a88ef01d228f481184d13668e5201c730a0a",
		MmprojFile:  "mmproj-Qwen3VL-4B-Instruct-Q8_0.gguf",
		MmprojURL:   "https://huggingface.co/Qwen/Qwen3-VL-4B-Instruct-GGUF/resolve/1cd86afb9a95c410a6038ab3b40d8b578c892266/mmproj-Qwen3VL-4B-Instruct-Q8_0.gguf",
		MmprojBytes: 453974304,
		MmprojSHA:   "30ba2c7dd3127a4561b6cba9d13d0f711c91bdb38742e2f56d73c8cb596bd06d",
		MinRAMMB:    6144,
		EstRAMMB:    3400,
	},
	{
		ID:          "qwen3-vl-8b-q4",
		Task:        TaskVision,
		Name:        "Qwen3-VL 8B (Q4_K_M)",
		Description: "Higher-accuracy handwriting reader for 12 GB+ tablets and laptops.",
		FileName:    "Qwen3VL-8B-Instruct-Q4_K_M.gguf",
		URL:         "https://huggingface.co/Qwen/Qwen3-VL-8B-Instruct-GGUF/resolve/f982a07559d4a2f6c8744d840bf6fccab30eea96/Qwen3VL-8B-Instruct-Q4_K_M.gguf",
		SizeBytes:   5027784800,
		SHA256:      "67d1659bfe71b89d50b45a4ad1a9e5b997e5bb16ce5da66a6a6167abd569e9e2",
		MmprojFile:  "mmproj-Qwen3VL-8B-Instruct-Q8_0.gguf",
		MmprojURL:   "https://huggingface.co/Qwen/Qwen3-VL-8B-Instruct-GGUF/resolve/f982a07559d4a2f6c8744d840bf6fccab30eea96/mmproj-Qwen3VL-8B-Instruct-Q8_0.gguf",
		MmprojBytes: 752289728,
		MmprojSHA:   "c6ba85508d82f42590e6eb77d5340369ab6fecf107a7561d809523d8aa5f3bfd",
		MinRAMMB:    12288,
		EstRAMMB:    6200,
	},
	{
		ID:          "qwen2.5-3b-q4",
		Task:        TaskFillOut,
		Name:        "Qwen2.5 3B Instruct (Q4_K_M)",
		Description: "Fast on-device text model for filling out Audire meeting notes.",
		FileName:    "qwen2.5-3b-instruct-q4_k_m.gguf",
		URL:         "https://huggingface.co/Qwen/Qwen2.5-3B-Instruct-GGUF/resolve/7dabda4d13d513e3e842b20f0d435c732f172cbe/qwen2.5-3b-instruct-q4_k_m.gguf",
		SizeBytes:   2104932768,
		SHA256:      "626b4a6678b86442240e33df819e00132d3ba7dddfe1cdc4fbb18e0a9615c62d",
		MinRAMMB:    4096,
		EstRAMMB:    2400,
	},
	{
		ID:          "nomic-embed-v1.5-q8",
		Task:        TaskEmbedding,
		Name:        "Nomic Embed Text v1.5 (Q8_0)",
		Description: "Lightweight embedding model for on-click node linking.",
		FileName:    "nomic-embed-text-v1.5.Q8_0.gguf",
		URL:         "https://huggingface.co/nomic-ai/nomic-embed-text-v1.5-GGUF/resolve/0188c9bf409793f810680a5a431e7b899c46104c/nomic-embed-text-v1.5.Q8_0.gguf",
		SizeBytes:   146146432,
		SHA256:      "3e24342164b3d94991ba9692fdc0dd08e3fd7362e0aacc396a9a5c54a544c3b7",
		MinRAMMB:    2048,
		EstRAMMB:    320,
	},
}

// FindModel returns the catalog spec for id.
func FindModel(id string) (ModelSpec, bool) {
	for _, m := range Catalog {
		if m.ID == id {
			return m, true
		}
	}
	return ModelSpec{}, false
}

// ValidTask reports whether task is one of the three supported local AI tasks.
func ValidTask(task string) bool {
	switch strings.ToLower(strings.TrimSpace(task)) {
	case TaskVision, TaskFillOut, TaskEmbedding:
		return true
	default:
		return false
	}
}

// Recommendation is what Styli recommends for a single task given device RAM.
type Recommendation struct {
	Task        string `json:"task"`
	ModelID     string `json:"model_id,omitempty"` // empty if device RAM is too low
	Warning     string `json:"warning,omitempty"`  // shown when RAM is tight or insufficient
	Recommended bool   `json:"recommended"`
}

// Recommend picks the best model for each task given the device's physical RAM
// in MiB (0 if unknown, which defaults to the mid-tier 8 GB recommendation).
func Recommend(ramMB int64) map[string]Recommendation {
	if ramMB <= 0 {
		ramMB = 8192
	}
	out := map[string]Recommendation{
		TaskFillOut: {
			Task:        TaskFillOut,
			ModelID:     "qwen2.5-3b-q4",
			Recommended: ramMB >= 4096,
		},
		TaskEmbedding: {
			Task:        TaskEmbedding,
			ModelID:     "nomic-embed-v1.5-q8",
			Recommended: true,
		},
	}
	if ramMB < 4096 {
		out[TaskFillOut] = Recommendation{
			Task:        TaskFillOut,
			ModelID:     "qwen2.5-3b-q4",
			Warning:     "This device has under 4 GB of RAM; local note fill-out may be slow or run out of memory.",
			Recommended: false,
		}
	}
	switch {
	case ramMB >= 12288:
		out[TaskVision] = Recommendation{
			Task:        TaskVision,
			ModelID:     "qwen3-vl-8b-q4",
			Recommended: true,
		}
	case ramMB >= 6144:
		out[TaskVision] = Recommendation{
			Task:        TaskVision,
			ModelID:     "qwen3-vl-4b-q4",
			Recommended: true,
		}
	default:
		out[TaskVision] = Recommendation{
			Task:        TaskVision,
			ModelID:     "",
			Warning:     "This device has under 6 GB of RAM — local handwriting vision models are not recommended here. Use your atrium, or pick a custom GGUF file if you want to try anyway.",
			Recommended: false,
		}
	}
	return out
}
