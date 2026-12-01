# Styli (Claude Code)

Shared project facts and rules are in `AGENTS.md` (read by Claude, Gemini and Copilot alike). This file holds only what is specific to working with Claude.

@AGENTS.md

## How to work with me

- **Plan before code.** For anything beyond a small fix, say what you'll do and which files change, and wait for my OK. Don't jump ahead to later phases or add features that aren't in the design doc.
- **I'm learning Go and Kotlin.** Explain non-obvious code briefly, in plain words.
- **The design doc is the source of truth.** If something we build needs to differ from it, stop and tell me, and update `docs/DESIGN.md` once I agree.
- **One phase at a time,** following the roadmap in the design doc. We're starting at phase 0a and 0b.
- Keep changes small and finish each one fully, including tests.

## Which model for which task

The build plan table in `docs/DESIGN.md` lists a model for every task. In short:

- **Haiku:** boilerplate, setup, simple screens, tests for simple code, docs.
- **Sonnet:** the default for real logic.
- **Opus:** only where a subtle bug loses data or weakens security: sync protocol, device keys and mutual TLS, pairing, deletes, safe clearing of local copies, web login, atrium handover and rebuild, and the security review.
- **OmniRoute** (free and cheap models) only for tasks marked Yes in the build plan. Never for sync, merge, delete or security code, and never with real notes.

If the current model doesn't match the task, tell me before starting.

Handoff: scoped, mechanical tasks may go to Gemini Hydrogen (or Copilot) through `/handoff` and `tools/handoff.sh`. Hydrogen is treated like Sonnet: never for the Opus list above, which `tools/handoff-forbidden.txt` enforces. The user makes every commit.
