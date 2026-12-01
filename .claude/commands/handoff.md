---
description: Hand a scoped, mechanical coding task to Gemini 4 Hydrogen
argument-hint: [goal or task file]
allowed-tools: Bash(./tools/handoff.sh:*), Bash(tools/handoff.sh:*), Bash(bash tools/handoff.sh:*), Bash(git status:*), Bash(git diff:*), Bash(git log:*), Bash(go test:*), Bash(gofmt:*), Read, Write, Edit
---

Hand execution to a cheaper worker (Gemini 4 Hydrogen through `agy`, or GitHub
Copilot through `--worker copilot`). Claude keeps the plan, the brief and the
review; the worker reads the repo, edits files and runs tests.

**Never hand off** sync, merging, deletes, pairing, device keys, TLS, web login,
or safe clearing of local copies (the Opus list in CLAUDE.md). The wrapper
enforces it with `tools/handoff-forbidden.txt`: a brief whose Scope names one of
those paths is refused, and a run that touches one exits 4. Never edit that file
to get a task through. Never make a commit, merge or push: the user does those.

**Do not delegate an unsettled plan.** If the design or the approach is still
open, stop and plan first. A handoff is for work you can describe as a short
brief with a runnable acceptance check.

Task: $ARGUMENTS

If the task above is a file path, read it before writing the brief.

## 1. Write the brief

Write `.handoff/task.md` with exactly this shape:

```markdown
# Task: <one line>
Scope: <files or packages>
Do not touch: <files, behaviours, or "nothing else">
Acceptance: `<one shell command>`
Report: files changed, tests run, uncertainties. Do not commit.
```

Rules for the brief:

- `Acceptance:` must be one runnable shell command. Chain with `&&`, not prose.
  Example: `go test ./core/... && gofmt -l core/`
- Name the files or packages in scope. If you cannot, the task is too broad.
- Say "Do not commit" and "Do not touch files outside Scope".
- Keep it under ~30 lines. If the brief is longer than the change, do it yourself.
- Never include real notes, vault paths or secrets.

## 2. Run the handoff

```bash
./tools/handoff.sh .handoff/task.md
```

Run it with the Bash tool's `timeout` set to `600000` (10 minutes). The default
worker is `agy` with `gemini-4-hydrogen-high`; use `--model gemini-4-hydrogen-medium` for
chores. Use `--worker copilot` when Hydrogen is rate-limited or for a second
opinion on a chore (`--accept-timeout` raises the acceptance limit, default 600 s). Use `--dry-run` to check the brief without spending quota. If the task
is too big for one turn, split it into two briefs.

The wrapper runs `agy` with `--dangerously-skip-permissions`. Only use it in
this trusted repo, on a handoff branch, with a clean tree. It refuses to run if
`vault/`, `.vault/` or `samples/` exists, unless `HANDOFF_ALLOW_NOTES=1` is set
for sample data only.

## 3. Review before accepting

Do not trust the summary; the diff and the tests are the truth.

- `git diff` the branch and check every changed file against the brief.
- Run the acceptance command yourself, even if the report says PASS.
- Look for out-of-scope edits, debug leftovers, missing error handling and weak
  tests. A test that only asserts what the code already does is not a test.
- Check `git status` for untracked files and `git log` for commits; the worker
  must not commit.
- Stop if anything under `vault/` or a real notes path was touched.

## 4. Accept or revise

If it passes, stop and tell the user the branch name, what changed and the
commands to commit and merge. **Do not commit, merge, push or delete the branch:
the user does that when they choose.** The worker cannot commit either (git
hooks refuse it).

If it fails: one revision round, using the conversation id from the report:

```bash
./tools/handoff.sh .handoff/task-rev.md --branch <branch> --conversation <id>
```

The revision brief must name the failing command and its output, and the exact
fix. Do not loop more than once; if it still fails, take over yourself or
re-scope the task.

Exit codes: 0 ok, 1 acceptance failed, 2 worker failed or said blocked, 3 brief
or setup problem, 4 a forbidden path was touched (undo it, never accept it).
