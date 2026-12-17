#!/usr/bin/env bash
# Offline installer regression. All install targets and fake dependencies are
# confined to a fresh temporary directory.
set -euo pipefail

SCRIPTS="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
WORK="$(mktemp -d "${TMPDIR:-/tmp}/ai-ded-pr-installer-test.XXXXXXXX")"
trap 'rm -rf -- "$WORK"' EXIT

export HOME="$WORK/test home"
export SIDE_EFFECT_LOG="$WORK/dependency-calls"
mkdir -p "$HOME/.local/bin" "$HOME/.cache/ai-pr-review/state" "$HOME/.cache/ai-pr-review/models" "$WORK/stubs"
printf 'keep state\n' > "$HOME/.cache/ai-pr-review/state/review"
printf 'keep model\n' > "$HOME/.cache/ai-pr-review/models/model"
printf 'keep logs\n' > "$WORK/ai-pr-review-unrelated.log"
export PATH="$WORK/stubs:$PATH"

fail() { printf 'FAIL: %s\n' "$*" >&2; exit 1; }
expect_failure() { if "$@" > "$WORK/failure" 2>&1; then fail "unexpected success: $*"; fi; }
run_install() { bash "$SCRIPTS/install.sh" "$@"; }
run_uninstall() { bash "$SCRIPTS/uninstall.sh" "$@"; }
assert_preserved() {
  grep -qx 'keep state' "$HOME/.cache/ai-pr-review/state/review"
  grep -qx 'keep model' "$HOME/.cache/ai-pr-review/models/model"
  grep -qx 'keep logs' "$WORK/ai-pr-review-unrelated.log"
}

# Fail the final assertion if installer calls any package, model, or sudo tool.
for dependency in brew curl wget llama-server sudo; do
  cat > "$WORK/stubs/$dependency" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "${0##*/}" >> "$SIDE_EFFECT_LOG"
exit 1
STUB
  chmod +x "$WORK/stubs/$dependency"
done

FIRST="$WORK/first binary"
SECOND="$WORK/second binary"
printf '#!/bin/sh\nprintf "first\\n"\n' > "$FIRST"
printf '#!/bin/sh\nprintf "second\\n"\n' > "$SECOND"
chmod +x "$FIRST" "$SECOND"
export SECOND

cat > "$WORK/stubs/go" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
[ "$1" = build ]
[ "${GOTOOLCHAIN:-}" = local ]
while [ "$#" -gt 0 ]; do
  if [ "$1" = -o ]; then cp -- "$SECOND" "$2"; exit; fi
  shift
done
exit 1
STUB
chmod +x "$WORK/stubs/go"

BIN="$HOME/.local/bin"
TARGET="$BIN/ai-ded-pr"
RECORD="$BIN/.ai-ded-pr.sha256"
LOCK="$BIN/.ai-ded-pr-install.lock"
run_install --help >/dev/null
run_uninstall --help >/dev/null
run_uninstall >/dev/null

run_install --binary "$FIRST" >/dev/null
[[ -f "$TARGET" && ! -L "$TARGET" && -x "$TARGET" && -f "$RECORD" ]] || fail 'not a standalone binary'
[ "$("$TARGET")" = first ] || fail 'wrong executable'

# Existing owned install can be upgraded, and removal preserves review data.
run_install >/dev/null
[ "$("$TARGET")" = second ] || fail 'source build did not replace the first version'
run_uninstall >/dev/null
[[ ! -e "$TARGET" && ! -e "$RECORD" ]] || fail 'install did not uninstall cleanly'
run_uninstall >/dev/null
assert_preserved

# Neither legacy links nor unrelated files in ~/.local/bin may be touched.
ln -- "$FIRST" "$TARGET"
expect_failure run_install --binary "$SECOND"
expect_failure run_uninstall
[ "$("$TARGET")" = first ] || fail 'unrelated executable was changed'
rm -- "$TARGET"

ln -s -- "$FIRST" "$TARGET"
expect_failure run_install --binary "$SECOND"
expect_failure run_uninstall
[ "$(readlink "$TARGET")" = "$FIRST" ] || fail 'symlink was changed'
rm -- "$TARGET"

ln -s -- "$WORK/nonexistent" "$TARGET"
expect_failure run_install --binary "$SECOND"
expect_failure run_uninstall
[ -L "$TARGET" ] || fail 'dangling symlink was removed'
rm -- "$TARGET"

run_install --binary "$FIRST" >/dev/null
printf 'changed outside installer\n' >> "$TARGET"
expect_failure run_install --binary "$SECOND"
expect_failure run_uninstall
grep -qx 'changed outside installer' "$TARGET"
rm -- "$TARGET"
expect_failure run_install --binary "$SECOND"
expect_failure run_uninstall
[ -f "$RECORD" ] || fail 'untracked ownership record was removed'
rm -- "$RECORD"

mkdir -- "$LOCK"
expect_failure run_install --binary "$SECOND"
expect_failure run_uninstall
rmdir -- "$LOCK"

mkdir -- "$WORK/other bin"
mv -- "$BIN" "$WORK/original bin"
ln -s -- "$WORK/other bin" "$BIN"
expect_failure run_install --binary "$FIRST"
expect_failure run_uninstall
[ ! -e "$WORK/other bin/ai-ded-pr" ] || fail 'symlinked bin directory received an install'
assert_preserved
[ ! -e "$SIDE_EFFECT_LOG" ] || fail 'installer invoked a package, model, or sudo tool'
printf 'Installer lifecycle, collisions, and data preservation passed.\n'
