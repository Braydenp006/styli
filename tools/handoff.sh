#!/usr/bin/env bash
# handoff.sh — hand a scoped coding task to Gemini 4 Hydrogen via the Antigravity CLI.
#
# The brief is a Markdown file written by Claude:
#
#   # Task: <one line>
#   Scope: <files/packages>
#   Do not touch: <...>
#   Acceptance: `<one runnable shell command>`
#   Report: files changed, tests run, uncertainties. Do not commit.
#
# The script creates (or reuses) a handoff branch, runs `agy` headless with a
# report schema, runs the acceptance command itself, and prints a compact
# report. It never commits, merges or pushes — Claude reviews the diff first.
#
# Exit codes: 0 ok, 1 acceptance failed, 2 worker failed or not "done",
# 3 setup/brief problem, 4 the worker touched a path in handoff-forbidden.txt.

set -euo pipefail

usage() {
  cat <<'EOF'
Usage: tools/handoff.sh <task-file> [options]

Options:
  --worker <agy|copilot> which CLI does the work (default: agy)
  --model <id>          worker model (default: gemini-4-hydrogen-high for agy; copilot's own default)
  --branch <name>       branch to create or reuse (default: handoff/<task-slug>)
  --accept <cmd>        override the Acceptance: line in the brief
  --conversation <id>   resume an agy conversation (revision; dirty tree allowed)
  --timeout <seconds>   worker turn limit (default: 420)
  --accept-timeout <s>  acceptance command limit (default: 600)
  --sandbox             run agy with terminal restrictions
  --dry-run             print the resolved plan and exit
  --dirty-ok            allow an existing dirty tree
  -h, --help            show this help
EOF
}

TASK_FILE=""
WORKER="agy"
MODEL=""
ACCEPT_TIMEOUT=600
BRANCH=""
ACCEPT=""
CONVERSATION=""
TIMEOUT=420
SANDBOX=0
DRY_RUN=0
DIRTY_OK=0

while [[ $# -gt 0 ]]; do
  case "$1" in
    --worker)       WORKER="${2:?--worker needs a value}"; shift 2 ;;
    --accept-timeout) ACCEPT_TIMEOUT="${2:?--accept-timeout needs a value}"; shift 2 ;;
    --model)        MODEL="${2:?--model needs a value}"; shift 2 ;;
    --branch)       BRANCH="${2:?--branch needs a value}"; shift 2 ;;
    --accept)       ACCEPT="${2:?--accept needs a value}"; shift 2 ;;
    --conversation) CONVERSATION="${2:?--conversation needs a value}"; shift 2 ;;
    --timeout)      TIMEOUT="${2:?--timeout needs a value}"; shift 2 ;;
    --sandbox)      SANDBOX=1; shift ;;
    --dry-run)      DRY_RUN=1; shift ;;
    --dirty-ok)     DIRTY_OK=1; shift ;;
    -h|--help)      usage; exit 0 ;;
    -*)             echo "error: unknown option: $1" >&2; usage >&2; exit 3 ;;
    *)              TASK_FILE="$1"; shift ;;
  esac
done

[[ -n "$TASK_FILE" ]] || { usage >&2; exit 3; }
[[ -f "$TASK_FILE" ]] || { echo "error: task file not found: $TASK_FILE" >&2; exit 3; }
case "$WORKER" in
  agy)     : "${MODEL:=gemini-4-hydrogen-high}" ;;
  copilot) : ;;
  *)       echo "error: --worker must be agy or copilot" >&2; exit 3 ;;
esac
command -v "$WORKER" >/dev/null || { echo "error: $WORKER is not on PATH" >&2; exit 3; }
command -v jq  >/dev/null || { echo "error: jq is required" >&2; exit 3; }
[[ "$TIMEOUT" =~ ^[0-9]+$ && "$ACCEPT_TIMEOUT" =~ ^[0-9]+$ ]] || { echo "error: timeouts must be whole numbers of seconds" >&2; exit 3; }

TASK_FILE="$(cd "$(dirname "$TASK_FILE")" && pwd)/$(basename "$TASK_FILE")"
REPO_ROOT="$(git rev-parse --show-toplevel 2>/dev/null)" || { echo "error: not inside a git repository" >&2; exit 3; }
cd "$REPO_ROOT"

# .handoff/ holds briefs, reports and the usage log; it must never be tracked.
# Create it first so git check-ignore can see it is a directory.
mkdir -p .handoff
if ! git check-ignore -q .handoff/; then
  echo "error: .handoff/ is not ignored by git; add it to .gitignore first" >&2
  exit 3
fi

# Never hand real notes to an outside model. `samples/` is included because
# this repo's .gitignore warns that it can hold real handwritten test PDFs.
if [[ "${HANDOFF_ALLOW_NOTES:-0}" != "1" ]]; then
  for v in vault .vault samples; do
    if [[ -e "$REPO_ROOT/$v" ]]; then
      echo "error: $v/ exists in this repo. Never send real notes to an outside model." >&2
      echo "       Move real notes out, or set HANDOFF_ALLOW_NOTES=1 for sample data only." >&2
      exit 3
    fi
  done
fi

# Paths the worker must never touch (CLAUDE.md keeps them for Opus).
FORBIDDEN_FILE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/handoff-forbidden.txt"
[[ -f "$FORBIDDEN_FILE" ]] || { echo "error: $FORBIDDEN_FILE is missing" >&2; exit 3; }
mapfile -t FORBIDDEN < <(grep -vE '^[[:space:]]*(#|$)' "$FORBIDDEN_FILE")
is_forbidden() { local f="$1" p; for p in "${FORBIDDEN[@]}"; do [[ "$f" == "$p"* ]] && return 0; done; return 1; }

# snap prints a tree hash of every file in the working tree (tracked, new, not ignored),
# without touching the real index. Comparing two snaps shows exactly what changed,
# even when the tree already held uncommitted work.
snap() { local idx; idx="$(mktemp)"; rm -f "$idx"; GIT_INDEX_FILE="$idx" git add -A -- . >/dev/null 2>&1; GIT_INDEX_FILE="$idx" git write-tree; rm -f "$idx"; }

# Refuse a brief whose Scope line already names a forbidden path.
SCOPE_LINE="$(grep -m1 '^Scope:' "$TASK_FILE" | sed -E 's/^Scope:[[:space:]]*//; s/`//g' || true)"
for tok in $(printf '%s' "$SCOPE_LINE" | tr ',;' '  '); do
  if is_forbidden "${tok#./}"; then
    echo "error: scope names $tok, which is in handoff-forbidden.txt (sync, merge, delete, pairing, keys, login). Do that work in Opus." >&2
    exit 3
  fi
done

CURRENT_BRANCH="$(git branch --show-current)"

if [[ -z "$BRANCH" ]]; then
  TITLE="$(grep -m1 '^# Task:' "$TASK_FILE" | sed -E 's/^# Task:[[:space:]]*//' || true)"
  SLUG="$(printf '%s' "$TITLE" | tr '[:upper:]' '[:lower:]' | sed -E 's/[^a-z0-9]+/-/g; s/^-+//; s/-+$//' | cut -c1-40)"
  [[ -n "$SLUG" ]] || SLUG="task-$(date -u +%Y%m%d-%H%M%S)"
  BRANCH="handoff/$SLUG"
fi

git check-ref-format --branch "$BRANCH" >/dev/null 2>&1 || { echo "error: invalid branch name: $BRANCH" >&2; exit 3; }

BRANCH_EXISTS=0
if git show-ref --verify --quiet "refs/heads/$BRANCH"; then
  BRANCH_EXISTS=1
fi

if [[ "$BRANCH_EXISTS" -eq 1 ]]; then
  if [[ "$CURRENT_BRANCH" != "$BRANCH" ]]; then
    echo "error: branch $BRANCH already exists; switch to it for a revision or pick another --branch" >&2
    exit 3
  fi
  DIRTY_OK=1   # a revision runs on top of the previous uncommitted changes
fi

if [[ -n "$CONVERSATION" && "$BRANCH_EXISTS" -eq 0 ]]; then
  echo "error: --conversation requires the existing handoff branch" >&2
  exit 3
fi

if [[ -z "$ACCEPT" ]]; then
  ACCEPT="$(grep -m1 '^Acceptance:' "$TASK_FILE" | sed -E 's/^Acceptance:[[:space:]]*//' || true)"
  ACCEPT="$(printf '%s' "$ACCEPT" | sed 's/`//g')"
fi
[[ -n "$ACCEPT" ]] || { echo "error: no acceptance command; add 'Acceptance: \`<command>\`' or pass --accept" >&2; exit 3; }

BASE_SHA="$(git rev-parse HEAD)"
BKEY="${BRANCH//\//_}"   # one base file per branch

if [[ "$DRY_RUN" -eq 1 ]]; then
  cat <<EOF
handoff plan
  repo:         $REPO_ROOT
  task:         $TASK_FILE
  branch:       $BRANCH (exists: $BRANCH_EXISTS, current: ${CURRENT_BRANCH:-detached})
  base:         $BASE_SHA
  worker:       $WORKER (${MODEL:-default model})
  timeout:      ${TIMEOUT}s (acceptance ${ACCEPT_TIMEOUT}s)
  sandbox:      $SANDBOX
  conversation: ${CONVERSATION:-<new>}
  acceptance:   $ACCEPT
EOF
  exit 0
fi

if [[ "$DIRTY_OK" -ne 1 && -n "$(git status --porcelain)" ]]; then
  echo "note: the working tree has uncommitted work; the report shows only what the worker changes on top of it." >&2
fi

if [[ "$BRANCH_EXISTS" -eq 0 ]]; then
  git switch -c "$BRANCH" >/dev/null
  printf '%s\n' "$(snap)" > ".handoff/base-$BKEY"
else
  [[ -f ".handoff/base-$BKEY" ]] || printf '%s\n' "$(snap)" > ".handoff/base-$BKEY"
fi

BASE_TREE="$(cat ".handoff/base-$BKEY")"   # the working tree as it was before the first run on this branch
HEAD_BEFORE="$(git rev-parse HEAD)"
SCHEMA="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/handoff-report.schema.json"
[[ -f "$SCHEMA" ]] || { echo "error: schema not found: $SCHEMA" >&2; exit 3; }

# The worker may edit files but must not commit or push: the hooks below make
# git refuse both, whatever the worker tries. (The user makes every commit.)
HOOKS_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/handoff-hooks"
WORKER_ENV=(env GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=core.hooksPath "GIT_CONFIG_VALUE_0=$HOOKS_DIR")

if [[ "$WORKER" == "agy" ]]; then
  ARGS=(
    agy
    -p "$(cat "$TASK_FILE")"
    --model "$MODEL"
    --mode accept-edits
    --dangerously-skip-permissions
    --output-format json
    --json-schema "$SCHEMA"
    --print-timeout "${TIMEOUT}s"
  )
  [[ -n "$CONVERSATION" ]] && ARGS+=(--conversation "$CONVERSATION")
  [[ "$SANDBOX" -eq 1 ]] && ARGS+=(--sandbox)
else
  # shortcut: copilot's flags come from its docs and were not run here (not installed yet); try --dry-run, then one tiny task, when access arrives.
  # It prints plain text, so there is no token usage and no structured report: the diff and the acceptance command are the truth.
  ARGS=(
    copilot
    -p "$(cat "$TASK_FILE")"
    --allow-all-tools --no-ask-user --silent
    --deny-tool='shell(git commit)' --deny-tool='shell(git push)'
  )
  [[ -n "$MODEL" ]] && ARGS+=(--model "$MODEL")
  [[ -n "$CONVERSATION" ]] && ARGS+=(--resume="$CONVERSATION")
fi

set +e
if [[ "$WORKER" == "agy" ]]; then
  timeout "$((TIMEOUT + 60))" "${WORKER_ENV[@]}" "${ARGS[@]}" > .handoff/last-run.json 2> .handoff/last-run.stderr
else
  timeout "$((TIMEOUT + 60))" "${WORKER_ENV[@]}" "${ARGS[@]}" > .handoff/last-run.txt 2> .handoff/last-run.stderr
fi
AGY_EXIT=$?
set -e

json_get() {
  jq -r "$1 // empty" .handoff/last-run.json 2>/dev/null || true
}

if [[ "$WORKER" == "copilot" ]]; then
  # No JSON from copilot: wrap its text so the rest of the script is the same.
  jq -n --rawfile t .handoff/last-run.txt --arg ok "$([[ $AGY_EXIT -eq 0 ]] && echo SUCCESS || echo ERROR)" \
    '{status: $ok, response: ($t | {status: "done", summary: .[0:1200]} | tojson)}' > .handoff/last-run.json 2>/dev/null || : > .handoff/last-run.json
fi
AGY_STATUS="$(json_get '.status')"
DURATION="$(json_get '.duration_seconds')"
IN_TOKENS="$(json_get '.usage.input_tokens')"
OUT_TOKENS="$(json_get '.usage.output_tokens')"
THINK_TOKENS="$(json_get '.usage.thinking_tokens')"
TOTAL_TOKENS="$(json_get '.usage.total_tokens')"
CONV_ID="$(json_get '.conversation_id')"
RESPONSE="$(json_get '.response')"
[[ -n "$RESPONSE" ]] || RESPONSE="$(json_get '.structured')"
[[ -n "$RESPONSE" ]] || RESPONSE="$(json_get '.result')"

# Models sometimes wrap structured output in a Markdown fence.
RESPONSE_JSON="$(printf '%s' "$RESPONSE" | sed -E 's/^[[:space:]]*```[a-zA-Z]*[[:space:]]*//; s/[[:space:]]*```[[:space:]]*$//')"

WORKER_STATUS=""
SUMMARY=""
TESTS_RUN=""
UNCERTAINTIES=""
if [[ -n "$RESPONSE_JSON" ]] && jq -e 'type == "object"' >/dev/null 2>&1 <<<"$RESPONSE_JSON"; then
  WORKER_STATUS="$(jq -r '.status // empty' <<<"$RESPONSE_JSON")"
  SUMMARY="$(jq -r '.summary // empty' <<<"$RESPONSE_JSON")"
  TESTS_RUN="$(jq -r '.tests_run // empty' <<<"$RESPONSE_JSON")"
  UNCERTAINTIES="$(jq -r '.uncertainties[]? // empty' <<<"$RESPONSE_JSON")"
else
  SUMMARY="$RESPONSE"
fi

HEAD_AFTER="$(git rev-parse HEAD)"
WARNINGS=()
if [[ "$HEAD_AFTER" != "$HEAD_BEFORE" ]]; then
  WARNINGS+=("worker moved HEAD (it committed despite the brief)")
fi
if [[ ! -s .handoff/last-run.json ]]; then
  WARNINGS+=("agy produced no JSON; see .handoff/last-run.stderr")
fi
if [[ "$AGY_EXIT" -ne 0 ]] && grep -qiE 'quota|rate.?limit|429|resource.?exhausted' .handoff/last-run.stderr .handoff/last-run.json 2>/dev/null; then
  WARNINGS+=("Hydrogen looks rate-limited; do the task in Claude or wait for the quota window")
fi

AFTER_TREE="$(snap)"
CHANGED="$(git diff-tree -r --name-status "$BASE_TREE" "$AFTER_TREE" 2>/dev/null || true)"
OUT_OF_BOUNDS=()
while IFS= read -r f; do
  if [[ -n "$f" ]] && is_forbidden "$f"; then OUT_OF_BOUNDS+=("$f"); fi
done < <(git diff-tree -r --name-only "$BASE_TREE" "$AFTER_TREE" 2>/dev/null)
if [[ ${#OUT_OF_BOUNDS[@]} -gt 0 ]]; then
  WARNINGS+=("FORBIDDEN paths touched (handoff-forbidden.txt): ${OUT_OF_BOUNDS[*]}. Do not accept; undo them by hand before anything else")
fi
CHANGED_COUNT="$(printf '%s\n' "$CHANGED" | sed '/^$/d' | wc -l | tr -d ' ')"
UNTRACKED=""; UNTRACKED_COUNT=0
STAT_LINE="$(git diff-tree -r --shortstat "$BASE_TREE" "$AFTER_TREE" 2>/dev/null || true)"

if [[ "$CHANGED_COUNT" -eq 0 && "$UNTRACKED_COUNT" -eq 0 ]]; then
  WARNINGS+=("no changes in the working tree")
fi
if [[ $((CHANGED_COUNT + UNTRACKED_COUNT)) -gt 25 ]]; then
  WARNINGS+=("large change ($((CHANGED_COUNT + UNTRACKED_COUNT)) files); consider splitting the next brief")
fi

: > .handoff/last-accept.log
ACCEPT_RESULT="SKIPPED (worker failed or not done)"
ACCEPT_EXIT=0
if [[ "$AGY_EXIT" -eq 0 && "$AGY_STATUS" == "SUCCESS" && ( -z "$WORKER_STATUS" || "$WORKER_STATUS" == "done" ) ]]; then
  set +e
  timeout "$ACCEPT_TIMEOUT" bash -o pipefail -c "$ACCEPT" > .handoff/last-accept.log 2>&1
  ACCEPT_EXIT=$?
  set -e
  if [[ "$ACCEPT_EXIT" -eq 0 ]]; then
    ACCEPT_RESULT="PASS"
  else
    ACCEPT_RESULT="FAIL (exit $ACCEPT_EXIT)"
  fi
fi

EXIT_CODE=0
if [[ ${#OUT_OF_BOUNDS[@]} -gt 0 ]]; then
  EXIT_CODE=4
elif [[ "$AGY_EXIT" -ne 0 || "$AGY_STATUS" != "SUCCESS" || ( -n "$WORKER_STATUS" && "$WORKER_STATUS" != "done" ) ]]; then
  EXIT_CODE=2
elif [[ "$ACCEPT_EXIT" -ne 0 ]]; then
  EXIT_CODE=1
fi

if [[ ! -f .handoff/usage.csv ]]; then
  printf 'timestamp,branch,model,agy_status,worker_status,duration_s,input_tokens,output_tokens,thinking_tokens,total_tokens,files_changed,acceptance\n' > .handoff/usage.csv
fi
printf '%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s,%s\n' \
  "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$BRANCH" "${WORKER}:${MODEL:-default}" "${AGY_STATUS:-UNKNOWN}" "${WORKER_STATUS:-}" \
  "${DURATION:-0}" "${IN_TOKENS:-0}" "${OUT_TOKENS:-0}" "${THINK_TOKENS:-0}" "${TOTAL_TOKENS:-0}" \
  "$((CHANGED_COUNT + UNTRACKED_COUNT))" "$ACCEPT_RESULT" >> .handoff/usage.csv

{
  printf 'handoff: agy %s' "${AGY_STATUS:-NO_JSON}"
  if [[ -n "$WORKER_STATUS" ]]; then printf '   worker: %s' "$WORKER_STATUS"; fi
  printf '\n'
  printf 'branch: %s   from: %s\n' "$BRANCH" "${BASE_SHA:0:8}"
  printf 'worker: %s %s   duration: %ss\n' "$WORKER" "${MODEL:-default}" "${DURATION:-?}"
  printf 'tokens: in %s  out %s  think %s  total %s\n' "${IN_TOKENS:-?}" "${OUT_TOKENS:-?}" "${THINK_TOKENS:-?}" "${TOTAL_TOKENS:-?}"
  printf 'files:  %s changed' "$CHANGED_COUNT"
  if [[ -n "$STAT_LINE" ]]; then
    printf '   (%s)' "$(printf '%s' "$STAT_LINE" | sed -E 's/^ +//')"
  fi
  printf '\n'
  printf 'accept: %s — %s\n' "$ACCEPT_RESULT" "$ACCEPT"

  if [[ "$CHANGED_COUNT" -gt 0 ]]; then
    printf 'changed:\n'
    printf '%s\n' "$CHANGED" | sed -n '1,25p' | sed 's/^/  /'
    if [[ "$CHANGED_COUNT" -gt 25 ]]; then printf '  … %s more\n' "$((CHANGED_COUNT - 25))"; fi
  fi
  if [[ "$UNTRACKED_COUNT" -gt 0 ]]; then
    printf 'new files:\n'
    printf '%s\n' "$UNTRACKED" | sed -n '1,25p' | sed 's/^/  /'
    if [[ "$UNTRACKED_COUNT" -gt 25 ]]; then printf '  … %s more\n' "$((UNTRACKED_COUNT - 25))"; fi
  fi

  if [[ -n "$SUMMARY" ]]; then
    printf 'worker summary:\n'
    printf '%s\n' "$SUMMARY" | fold -s -w 100 | sed -n '1,20p' | sed 's/^/  /'
  fi
  if [[ -n "$TESTS_RUN" ]]; then
    printf 'worker tests: %s\n' "$(printf '%s' "$TESTS_RUN" | tr '\n' ' ' | cut -c1-300)"
  fi
  if [[ -n "$UNCERTAINTIES" ]]; then
    printf 'uncertainties:\n'
    while IFS= read -r line; do
      if [[ -n "$line" ]]; then printf '  - %s\n' "$line"; fi
    done <<<"$UNCERTAINTIES"
  fi
  if [[ ${#WARNINGS[@]} -gt 0 ]]; then
    printf 'warnings:\n'
    for w in "${WARNINGS[@]}"; do printf '  - %s\n' "$w"; done
  fi
  if [[ "$ACCEPT_EXIT" -ne 0 ]]; then
    printf 'acceptance output (tail):\n'
    if [[ -s .handoff/last-accept.log ]]; then
      tail -20 .handoff/last-accept.log | sed 's/^/  /'
    else
      printf '  (no output)\n'
    fi
  fi

  printf 'full output: .handoff/last-run.json\n'
  if [[ -n "$CONV_ID" ]]; then printf 'conversation: %s\n' "$CONV_ID"; fi
  true
} | tee .handoff/last-report.md

exit "$EXIT_CODE"
