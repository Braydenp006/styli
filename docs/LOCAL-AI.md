# On-device Local AI (Hybrid: In-App `llama.cpp` + Local Server)

Allows powerful-enough devices (tablets, phones, laptops) to opt into running AI tasks locally on-device with per-task overrides in **Settings → On-device AI**.

**Status (2026-12-15): shown on iPhone and Android.** llama.cpp b13358 is in both apps: built from source in `android/llama` (its own module, since whisper.cpp brings another ggml), and on iPhone as llama.cpp's released `llama.xcframework` through the local package `native/llama` (pinned by checksum). Both run the same C++, `native/llama/styli_llama.cpp`. Every catalog download names a fixed Hugging Face revision and is kept only if its SHA-256 matches. The desktop and web still hide the screen: the desktop window already reaches a local server through the atrium's own AI settings.

**How the jobs run on the device.** The atrium's AI code runs unchanged: `localai.Transport` answers the reader's `/chat/completions` and `/embeddings` calls in process at the address `localai.Server`, with the model chosen for each task. Convert (reading handwriting) opens the atrium's AI queue on the device (`core/mobile/converthere.go`, folder `ai-here` in the config folder) with only that reader set and an idle wait of about two years, so it reads only the notebooks the person converts, writes and merges the Markdown the same way, and never files, links or names topics. Related notes are found on the device only when the person opens them. Fill out uses the fill-out model. A note locked on the atrium is not read on the device either.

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

## Telling Audire's speakers apart
- **Runner:** sherpa-onnx 1.13.4 with onnxruntime, through `SpeakerEmbedder` (`VoiceEmbedder.kt`, `VoiceEmbedder.swift`): it turns stretches of a recording's raw 16 kHz audio into voice vectors. Android gets sherpa's released AAR at build time (checked by SHA-256, kept in `android/.third-party`); iPhone gets its xcframeworks from `make ios-sherpa`.
- **Model:** 3D-Speaker CAM++ (VoxCeleb, English), about 30 MB, downloaded from Settings, On-device AI, Your voice, and kept only if its SHA-256 matches.
- **Labels:** You when a line matches the voiceprint from Remember my voice, else Speaker 1, Speaker 2… (`core/mobile/voiceprint.go`). Lines shorter than 3 s are heard with the audio around them; slices of 1.5 s mixed voices up in tests.
