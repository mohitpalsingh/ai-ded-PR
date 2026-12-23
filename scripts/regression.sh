#!/usr/bin/env bash
# Regression suite for ai-ded-pr. Verifies:
#   1. unit tests (rationale formatting, tolerance to model JSON quirks,
#      persisted-summary override, state keying, download resume) with -race
#   2. heuristic dump: every file gets a canonical 4-bullet rationale
#   3. AI dump: all files remain navigable, with canonical 4-bullet rationales
#   4. TUI: model enrichment is visible, help is reachable, summaries persist
#   5. SIGINT in an owned terminal child: graceful shutdown, model ports freed
#   5b. persisted summaries reused with --no-ai (never recalculated)
#   6. ask subcommand
#   7. large PR fixture: 1,200-line single-file rewrite + 121 files renders,
#      keeps the diff pane on screen and scrolls to the last diff line
#   8. clean shutdown (no stray processes, ports free)
#
# Usage: scripts/regression.sh [--offline] [repo-path]
# The default uses generated fixtures. No user repository is modified.
# --offline skips model subprocesses and prohibits Go dependency downloads.
set -uo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
REAL_HOME="$HOME"
OFFLINE=0
if [ "${1:-}" = "--offline" ]; then
  OFFLINE=1
  shift
fi
if [ "$#" -gt 1 ] || [[ "${1:-}" = -* ]]; then
  echo "usage: scripts/regression.sh [--offline] [repo-path]" >&2
  exit 2
fi
INPUT_REPO="${1:-}"
# Preserve relative caller paths before the suite changes HOME.
if [ -n "$INPUT_REPO" ]; then
  INPUT_REPO="$(cd -- "$INPUT_REPO" && pwd -P)" || exit 2
fi
DEFAULT_MODEL="$REAL_HOME/.cache/ai-pr-review/models/gemma-3-4b-it-Q4_K_M.gguf"
TEST_MODEL="${AI_DED_PR_TEST_MODEL:-}"

ports_clear() {
  local p
  for p in 18973 18974 18993 18994; do
    if lsof -nP -iTCP:"$p" -sTCP:LISTEN >/dev/null 2>&1; then
      echo "model port $p is busy; no process was signaled" >&2
      return 1
    fi
  done
}
if [ "$OFFLINE" -eq 0 ]; then
  command -v lsof >/dev/null || { echo "lsof is required for model port checks" >&2; exit 2; }
  ports_clear || exit 2
  if [ ! -f "$DEFAULT_MODEL" ] && [ ! -f "$TEST_MODEL" ]; then
    echo "No model available. Use --offline or set AI_DED_PR_TEST_MODEL." >&2
    exit 2
  fi
fi

pass=0
fail=0
ok()  { echo "  PASS: $1"; pass=$((pass + 1)); }
bad() { echo "  FAIL: $1"; fail=$((fail + 1)); }

check() { # check <description> <expected> <actual>
  if [ "$2" = "$3" ]; then ok "$1 ($3)"; else bad "$1 (expected $2, got $3)"; fi
}
has() { # has <file> <pattern> -> at least one match
  [ "$(grep -c -- "$2" "$1")" -ge 1 ]
}

strip_ansi() { sed $'s/\033\\[[0-9;?]*[a-zA-Z]//g' "$1"; }

# One private directory owns the fixture trees, binary, captures, and state.
# The default model cache is read through a symlink; no installer is invoked.
RUN_DIR="$(mktemp -d "${TMPDIR:-/tmp}/ai-ded-pr-regression.XXXXXXXX")" || exit 1
trap 'rm -rf -- "$RUN_DIR"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
trap 'exit 129' HUP
TEST_HOME="$RUN_DIR/home"
TARGET_REPO="${INPUT_REPO:-$RUN_DIR/small-fixture}"
BIN="$RUN_DIR/ai-ded-pr-regression"
GOCACHE_REAL="$(GOTOOLCHAIN=local go env GOCACHE 2>/dev/null || true)"
GOMODCACHE_REAL="$(GOTOOLCHAIN=local go env GOMODCACHE 2>/dev/null || true)"
mkdir -p "$TEST_HOME/.cache/ai-pr-review" "$RUN_DIR/tmp" "$RUN_DIR/git-template" || exit 1
ln -s "$REAL_HOME/.cache/ai-pr-review/models" "$TEST_HOME/.cache/ai-pr-review/models" || exit 1
if [[ "$TEST_MODEL" == *.litertlm ]]; then
  export AI_DED_PR_PYTHON="${AI_DED_PR_PYTHON:-$REAL_HOME/.cache/ai-pr-review/litert-venv/bin/python}"
fi
export HOME="$TEST_HOME" TMPDIR="$RUN_DIR/tmp"
[ -n "$GOCACHE_REAL" ] && export GOCACHE="$GOCACHE_REAL"
[ -n "$GOMODCACHE_REAL" ] && export GOMODCACHE="$GOMODCACHE_REAL"
if [ "$OFFLINE" -eq 1 ]; then
  export GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local
fi
# Ignore ambient Git overrides that could redirect a fixture's Git operations.
unset GIT_DIR GIT_WORK_TREE GIT_COMMON_DIR GIT_INDEX_FILE GIT_OBJECT_DIRECTORY
unset GIT_ALTERNATE_OBJECT_DIRECTORIES GIT_CONFIG_COUNT GIT_CONFIG_PARAMETERS GIT_NAMESPACE
export GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null GIT_TEMPLATE_DIR="$RUN_DIR/git-template"
STATE_DIR="$HOME/.cache/ai-pr-review/state"

# A dedicated PTY gives the app a real terminal and gives the suite an exact
# child PID. Nothing identifies processes by a name pattern or signals a
# process that this function did not start.
run_tui() { # run_tui <capture> <mode> <args...>
  local capture="$1" mode="$2"
  shift 2
  python3 - "$capture" "$mode" "$@" <<'PYTHON'
import errno
import fcntl
import os
import pty
import select
import signal
import struct
import sys
import termios
import time

capture, mode, *argv = sys.argv[1:]
pid, fd = pty.fork()
if pid == 0:
    try:
        fcntl.ioctl(0, termios.TIOCSWINSZ, struct.pack("HHHH", 48, 140, 0, 0))
        os.execv(argv[0], argv)
    except OSError:
        os._exit(127)

def cancelled(signum, _frame):
    raise SystemExit(128 + signum)

for sig in (signal.SIGINT, signal.SIGTERM, signal.SIGHUP):
    signal.signal(sig, cancelled)

reaped = False
quit_sent = False
help_sent = False
tail = b""
deadline = time.monotonic() + (300 if mode == "help" else 150 if mode == "signal" else 15)
try:
    with open(capture, "wb") as log:
        while time.monotonic() < deadline:
            ready, _, _ = select.select([fd], [], [], 0.2)
            if ready:
                try:
                    chunk = os.read(fd, 65536)
                except OSError as exc:
                    if exc.errno != errno.EIO:
                        raise
                    chunk = b""
                if chunk:
                    log.write(chunk)
                    tail = (tail + chunk)[-131072:]
            done, status = os.waitpid(pid, os.WNOHANG)
            if done:
                reaped = True
                if quit_sent and os.WIFEXITED(status) and os.WEXITSTATUS(status) == 0:
                    sys.exit(0)
                sys.exit("TUI exited unexpectedly")
            if quit_sent:
                continue
            if (mode == "offline-signal" and b"progress:" in tail) or (mode == "signal" and (b"model ready" in tail or b"Local model notes:" in tail)):
                os.kill(pid, signal.SIGINT)
            elif mode == "help":
                if not help_sent and b"Local model notes:" in tail:
                    os.write(fd, b"?")
                    help_sent = True
                if not help_sent or b"jump to a changed dependency" not in tail:
                    continue
                os.write(fd, b"q")
            elif mode == "plain" and b"progress:" in tail:
                os.write(fd, b"q")
            else:
                continue
            quit_sent = True
            deadline = time.monotonic() + 12
    sys.exit(f"TUI {mode} timed out; see capture")
finally:
    os.close(fd)
    if not reaped:
        # Until waitpid reaps this specific child, its PID cannot be reused.
        # Prefer normal app shutdown, which also reaps the model servers it owns.
        try:
            os.kill(pid, signal.SIGTERM)
        except ProcessLookupError:
            pass
        for _ in range(20):
            if os.waitpid(pid, os.WNOHANG)[0]:
                break
            time.sleep(0.1)
        else:
            try:
                os.kill(pid, signal.SIGKILL)
            except ProcessLookupError:
                pass
            os.waitpid(pid, 0)
PYTHON
}

echo "== 0. build & unit tests =="
(cd "$ROOT_DIR" && go build -o "$BIN" ./cmd/review && go vet ./... && go test -race ./...) || { echo "build/test failure"; exit 1; }
ok "go build + vet + test (race)"
V="$("$BIN" --version 2>/dev/null)"
case "$V" in ai-ded-pr*) ok "version flag ($V)";; *) bad "version flag broken ($V)";; esac

echo "== 1. repo =="
if [ -z "$INPUT_REPO" ]; then
  # Self-contained default: a small, realistic 4-file change with two commits.
  "$ROOT_DIR/scripts/make-regression-fixture.sh" "$TARGET_REPO" > "$RUN_DIR/regr-fixture-small.txt" 2>&1 \
    || { cat "$RUN_DIR/regr-fixture-small.txt"; exit 1; }
fi
if ! git -C "$TARGET_REPO" rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  echo "not a git repo: $TARGET_REPO"; exit 1
fi
REPO_ABS="$(cd "$TARGET_REPO" && pwd)"
ok "target repo $REPO_ABS"

FILES="$("$BIN" --repo "$REPO_ABS" --base HEAD~1 --head HEAD --no-ai --dump 2>/dev/null | sed -n 's/.*files=\([0-9]*\).*/\1/p' | head -1)"
[ -n "$FILES" ] && [ "$FILES" -gt 0 ] || { echo "could not determine file count"; exit 1; }
ok "file count detected ($FILES)"

echo "== 2. heuristic dump: canonical 4-bullet for every file =="
"$BIN" --repo "$REPO_ABS" --base HEAD~1 --head HEAD --no-ai --dump > "$RUN_DIR/regr-noai.txt" 2>&1
check "heuristic Intent bullets"    "$FILES" "$(grep -c -- 'rationale: - Intent:' "$RUN_DIR/regr-noai.txt")"
check "heuristic Dependencies"      "$FILES" "$(grep -c -- '^- Dependencies:' "$RUN_DIR/regr-noai.txt")"
check "heuristic Verify"            "$FILES" "$(grep -c -- '^- Verify:' "$RUN_DIR/regr-noai.txt")"
check "heuristic Risk"              "$FILES" "$(grep -c -- '^- Risk:' "$RUN_DIR/regr-noai.txt")"

MODEL_ARGS=(--no-ai)
if [ "$OFFLINE" -eq 0 ]; then
  ports_clear || exit 2
  echo "== 3. AI dump =="
  MODEL_ARGS=()
  if [ -n "$TEST_MODEL" ] && [ -f "$TEST_MODEL" ]; then
    MODEL_ARGS=(--model "$TEST_MODEL"); echo "  using selected model: $TEST_MODEL"
  elif [ -z "$TEST_MODEL" ] && [ -f "$DEFAULT_MODEL" ]; then
    echo "  using default model: $DEFAULT_MODEL"
  else
    echo "Model disappeared before regression started" >&2; exit 2
  fi
  "$BIN" --repo "$REPO_ABS" --base HEAD~1 --head HEAD --ai-dump --dump ${MODEL_ARGS[@]+"${MODEL_ARGS[@]}"} > "$RUN_DIR/regr-ai.txt" 2>&1
  check "AI Intent bullets"        "$FILES" "$(grep -c -- 'rationale: - Intent:' "$RUN_DIR/regr-ai.txt")"
  check "AI Dependencies"          "$FILES" "$(grep -c -- '^- Dependencies:' "$RUN_DIR/regr-ai.txt")"
  check "AI Verify"                "$FILES" "$(grep -c -- '^- Verify:' "$RUN_DIR/regr-ai.txt")"
  check "AI Risk"                  "$FILES" "$(grep -c -- '^- Risk:' "$RUN_DIR/regr-ai.txt")"
  check "AI errors"                "0"      "$(grep -c 'ERROR' "$RUN_DIR/regr-ai.txt" || true)"
  has "$RUN_DIR/regr-ai.txt" 'Local model notes: [1-9]' && ok "AI dump includes model notes" || bad "AI dump silently fell back"
  DEPS_FILES="$(grep -c -- 'deps:' "$RUN_DIR/regr-ai.txt" || true)"
  [ "$DEPS_FILES" -ge 1 ] && ok "dependency jump links ($DEPS_FILES files)" || bad "no dependency links in AI plan"

  echo "== 4. TUI with selected model =="
  ports_clear || exit 2
  run_tui "$RUN_DIR/regr-tui.txt" help "$BIN" --repo "$REPO_ABS" --base HEAD~1 --head HEAD ${MODEL_ARGS[@]+"${MODEL_ARGS[@]}"} || bad "TUI model/help smoke did not complete"
  strip_ansi "$RUN_DIR/regr-tui.txt" > "$RUN_DIR/regr-tui.clean.txt"
  AI_AUTHORED="$(sed -n 's/.*Local model notes: \([0-9][0-9]*\)\/.*/\1/p' "$RUN_DIR/regr-tui.clean.txt" | tail -1)"
  [ "${AI_AUTHORED:-0}" -ge 1 ] && ok "model notes rendered ($AI_AUTHORED/$FILES)" || bad "no model notes rendered"
  has "$RUN_DIR/regr-tui.clean.txt" "/ ask" && ok "ask footer (not search)" || bad "ask footer missing"
  has "$RUN_DIR/regr-tui.clean.txt" "ask changed files" && ok "ask help text" || bad "ask help text missing"
  has "$RUN_DIR/regr-tui.clean.txt" "jump to a changed dependency" && ok "dep jump help" || bad "dep jump help missing"
  has "$RUN_DIR/regr-tui.clean.txt" "return after a dependency jump" && ok "dep back help" || bad "dep back help missing"
  check "no loading stalls"     "0" "$(grep -c '(loading...)' "$RUN_DIR/regr-tui.clean.txt" || true)"
  has "$RUN_DIR/regr-tui.clean.txt" "progress: 0/$FILES" && ok "progress line" || bad "progress line missing"

  # Only the small fixture can have written state under this private HOME.
  STATE_FILES=("$STATE_DIR"/*.json)
  STATEFILE="${STATE_FILES[0]}"
  if [ "${#STATE_FILES[@]}" -eq 1 ] && [ -f "$STATEFILE" ]; then
    read -r ENTRIES OKS < <(python3 - "$STATEFILE" <<'PY'
import json, sys
st = json.load(open(sys.argv[1]))
sums = st.get("summaries") or {}
labels = ("- Intent:", "- Dependencies:", "- Verify:", "- Risk:")
bad = sum(1 for s in sums.values() if any(l not in s for l in labels))
print(len(sums), len(sums) - bad)
PY
  )
    check "persisted model summaries"    "${AI_AUTHORED:-0}" "${ENTRIES:-missing}"
    check "persisted canonical summaries" "${AI_AUTHORED:-0}" "${OKS:-missing}"
  else
    bad "expected exactly one state file for the small review"
  fi

  echo "== 4b. SIGINT graceful shutdown of the owned TUI =="
  ports_clear || exit 2
  if run_tui "$RUN_DIR/regr-sigint.txt" signal "$BIN" --repo "$REPO_ABS" --base HEAD~1 --head HEAD ${MODEL_ARGS[@]+"${MODEL_ARGS[@]}"}; then
    ok "owned TUI exited on SIGINT"
  else
    bad "owned TUI did not exit cleanly on SIGINT"
  fi
  ports_clear && ok "no model listeners remain" || exit 1

  echo "== 5. persisted summaries reused with --no-ai (never recalculated) =="
  BEFORE="$(shasum "$STATEFILE" 2>/dev/null | awk '{print $1}')"
  run_tui "$RUN_DIR/regr-noai-tui.txt" plain "$BIN" --repo "$REPO_ABS" --base HEAD~1 --head HEAD --no-ai || bad "no-ai TUI did not exit cleanly"
  strip_ansi "$RUN_DIR/regr-noai-tui.txt" > "$RUN_DIR/regr-noai-tui.clean.txt"
  has "$RUN_DIR/regr-noai-tui.clean.txt" "progress: 0/$FILES" && ok "no-ai auto-loads review screen" || bad "no-ai did not auto-load review screen"
  [ "$(grep -c -- '- Intent:' "$RUN_DIR/regr-noai-tui.clean.txt")" -ge 1 ] && ok "persisted summaries rendered without model" || bad "no persisted summary rendered in --no-ai run"
  AFTER="$(shasum "$STATEFILE" 2>/dev/null | awk '{print $1}')"
  check "state unchanged by --no-ai run" "$BEFORE" "$AFTER"
else
  echo "== 3–5. model-assisted steps skipped (--offline) =="
  if run_tui "$RUN_DIR/regr-noai-tui.txt" plain "$BIN" --repo "$REPO_ABS" --base HEAD~1 --head HEAD --no-ai; then
    ok "offline TUI opened and quit"
  else
    bad "offline TUI could not open and quit"
  fi
fi

if run_tui "$RUN_DIR/offline-signal.txt" offline-signal "$BIN" --demo; then
  ok "demo exits cleanly on SIGINT"
else
  bad "demo did not exit cleanly on SIGINT"
fi

echo "== 6. ask subcommand =="
if [ "$OFFLINE" -eq 0 ]; then ports_clear || exit 2; fi
ASK_QUERY="${AI_DED_PR_TEST_QUERY:-token}"
"$BIN" ask "$ASK_QUERY" --repo "$REPO_ABS" --base HEAD~1 --head HEAD ${MODEL_ARGS[@]+"${MODEL_ARGS[@]}"} > "$RUN_DIR/regr-ask.txt" 2>&1
ASK_RC=$?
check "ask exits 0" "0" "$ASK_RC"
[ "$(grep -c 'Relevant files' "$RUN_DIR/regr-ask.txt")" -ge 1 ] && ok "ask returns relevant files" || bad "ask returned no results"

echo "== 7. large PR fixture (1k+ LOC in one file, 121 files) =="
FIXTURE="$RUN_DIR/large-fixture"
"$ROOT_DIR/scripts/make-large-pr-fixture.sh" "$FIXTURE" > "$RUN_DIR/regr-fixture.txt" 2>&1 \
  || { cat "$RUN_DIR/regr-fixture.txt"; exit 1; }
LARGE_FILES="$("$BIN" --repo "$FIXTURE" --base base --head large-pr --no-ai --dump 2>/dev/null | sed -n 's/.*files=\([0-9]*\).*/\1/p' | head -1)"
check "large PR file count" "121" "$LARGE_FILES"
LARGE_PLAN="$("$BIN" --repo "$FIXTURE" --base base --head large-pr --no-ai --dump 2>/dev/null | grep -c -- 'rationale: - Intent:' || true)"
check "large PR plan covers every file" "121" "$LARGE_PLAN"
# The real regression: the pane must stay on screen with 121 files, and the
# tail of the 2,400-line single-file diff must be reachable.
if (cd "$ROOT_DIR" && go test ./internal/tui -count=1 \
  -run 'TestLargePR|TestLargeDiff|TestCapDiff|TestWindowLines|TestWrapCodeLine|TestFooterFits|TestMarkDoneKeepsScroll' > "$RUN_DIR/regr-large.txt" 2>&1); then
  ok "large PR render + full scroll"
else
  cat "$RUN_DIR/regr-large.txt"
  bad "large PR render + full scroll"
fi

if [ "$OFFLINE" -eq 0 ]; then
  echo "== 8. clean shutdown =="
  ports_clear && ok "model ports free" || bad "model ports still busy; no process was signaled"
fi

echo
echo "======================================"
echo "  regression: $pass passed, $fail failed"
echo "======================================"
[ "$fail" -eq 0 ]
