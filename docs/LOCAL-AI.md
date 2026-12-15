# On-device Local AI (Hybrid: In-App `llama.cpp` + Local Server)

Allows powerful-enough devices (tablets, phones, laptops) to opt into running AI tasks locally on-device with per-task overrides in **Settings → On-device AI**.

**Status (2026-12-15): hidden on every platform.** The core (`core/internal/localai`, `core/mobile/localai.go`) is built and tested, but no app can use it yet: the llama.cpp libraries below are not bundled, and nothing on the desktop reads the choices. Before showing it again: bundle the libraries, wire the desktop's AI queue to it, and check each download against a pinned SHA-256 (the catalog points at Hugging Face's changeable `resolve/main` links).

## Core rules
- **Per-task device overrides** (`local-ai.json` in `configDir`, never synced): Handwriting reading (`vision`), Audire note fill-out (`fillout`), and Node linking (`embedding`). Audire transcription already runs on-device (`whisper.cpp` on Android/Desktop, Apple Speech on iOS).
- **On-click only on mobile:** No background AI queue or nightly linking scan on phones/tablets. Models load on-click, run one job, and unload immediately.
- **Hybrid runner (`core/internal/localai`):**
  - **In-app native (`llama.cpp` / GGUF)** on Android and iOS (zero external apps; loads standard `.gguf` files + optional `mmproj.gguf` for vision).
  - **Local OpenAI-compatible server** (`Ollama`, `llama-server`, `LM Studio`, `Strata`) on desktops/laptops so existing local models are reused without duplicate downloads.
- **RAM-tier recommendations (fine-tuning in Phase 7):**
  - `< 6 GB RAM`: vision warns that device RAM is too low and recommends the atrium (still allows custom GGUF override).
  - `6–10 GB RAM`: compact 4B vision model (`Qwen3-VL 4B Q4_K_M` + mmproj, ~2.9 GB).
  - `12+ GB RAM`: 8B vision model (`Qwen3-VL 8B Q4_K_M` + mmproj, ~5.6 GB).
  - Fill-out: `Qwen2.5 3B Instruct Q4_K_M` (~1.95 GB).
  - Node linking: `Nomic Embed Text v1.5 Q8_0` (~146 MB).
- **Download safety & control:**
  - Exact download size, free storage, and estimated RAM warning dialog before any download.
  - **"Delete model"** button for every downloaded model.
  - **"Choose my own GGUF file…"** override per task (validates the 4-byte `GGUF` header).

## Bundling the native `llama.cpp` runtime (for release builds)
- **Android (`LocalLlamaEngine.kt`):** Build `llama.cpp` (+ `mtmd` for vision) with Android NDK (arm64-v8a, Vulkan/CPU) exposing `nativeComplete` and `nativeEmbed` JNI entrypoints as `libstyli_llama.so` in `android/app/src/main/jniLibs/arm64-v8a/`.
- **iOS / iPadOS (`LocalLlamaEngine.swift`):** Build `llama.cpp` as `llama.xcframework` with Metal enabled and call it from `LocalLlamaEngine.complete` / `LocalLlamaEngine.embed`.
