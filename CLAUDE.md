# Styli (Claude Code)

Shared project facts and rules are in `AGENTS.md` (read by Claude, Gemini, Vibe and Copilot alike). This file holds only what is specific to working with Claude.

@AGENTS.md

## How to work with me

- **Plan before code.** For anything beyond a small fix, say what you'll do and which files change, and wait for my OK. Don't jump ahead to later phases or add features that aren't in the design doc.
- **I'm learning Go and Kotlin.** Explain non-obvious code briefly, in plain words.
- **The design doc is the source of truth.** If something we build needs to differ from it, stop and tell me, and update `docs/DESIGN.md` once I agree.
- **One phase at a time,** following the roadmap in the design doc. We're starting at phase 0a and 0b.
- Keep changes small and finish each one fully, including tests.

## Which model for which task

Work goes through handoff by default (`/handoff`, the harness in `~/Projects/handoff`): Claude plans, writes the briefs, reviews each diff and writes only the glue that is too risky for a worker. The Haiku and Sonnet column of the build plan in `docs/DESIGN.md` predates handoff and no longer applies.

- **Opus** is the one rule left: where a subtle bug loses data or weakens security (sync protocol, device keys and mutual TLS, pairing, deletes, safe clearing of local copies, web login, atrium handover and rebuild, and the security review), Claude does the work on Opus, never a worker. `.handoff.json` enforces it. If the current model is not Opus for such a task, tell me before starting.
- **Workers:** Mistral Vibe with DeepSeek V4.1 Flash (`deepseek-v4-1-flash-1017`, the default in `.handoff.json`) performs best in my tests; keep briefs short and capped. Gemini Hydrogen and Copilot are alternatives.
- **OmniRoute** (free and cheap models) only for tasks marked Yes in the build plan. Never for sync, merge, delete or security code, and never with real notes.

The user makes every commit.
