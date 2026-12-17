#!/usr/bin/env bash
set -euo pipefail

fail() { printf 'ai-ded-pr: %s\n' "$*" >&2; exit 1; }

case "${1:-}" in
  "") [ "$#" -eq 0 ] || fail 'Unexpected empty argument.' ;;
  --help|-h)
    [ "$#" -eq 1 ] || fail 'Unexpected argument.'
    printf '%s\n' 'Usage: scripts/uninstall.sh' 'Remove only the matching installer-owned binary. Keep all review data and models.'
    exit 0 ;;
  *) fail "Unknown option: $1 (see --help)." ;;
esac

[[ "${HOME:-}" = /* && "$HOME" != / && -d "$HOME" ]] || fail 'HOME must be an existing absolute directory.'
BIN_DIR="$HOME/.local/bin"
TARGET="$BIN_DIR/ai-ded-pr"
RECORD="$BIN_DIR/.ai-ded-pr.sha256"
LOCK="$BIN_DIR/.ai-ded-pr-install.lock"
[[ ! -L "$HOME/.local" && ! -L "$BIN_DIR" ]] || fail "Refusing symlinked install directory: $BIN_DIR"
if [ ! -d "$BIN_DIR" ]; then
  printf 'No installer-owned ai-ded-pr binary found.\n'
  exit 0
fi
mkdir -- "$LOCK" 2>/dev/null || fail "Another install or uninstall may be active: $LOCK"
trap 'rmdir -- "$LOCK" || :' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

if [[ ! -e "$TARGET" && ! -L "$TARGET" && ! -e "$RECORD" && ! -L "$RECORD" ]]; then
  printf 'No installer-owned ai-ded-pr binary found.\n'
  exit 0
fi
[[ -f "$TARGET" && ! -L "$TARGET" && -f "$RECORD" && ! -L "$RECORD" ]] ||
  fail "Refusing to remove an untracked file, symlink or ownership record in $BIN_DIR."

IFS= read -r recorded < "$RECORD" || fail "Unreadable ownership record: $RECORD"
if command -v shasum >/dev/null 2>&1; then
  line=$(shasum -a 256 < "$TARGET") || fail 'Could not verify the installed binary digest.'
else
  line=$(sha256sum < "$TARGET") || fail 'Could not verify the installed binary digest.'
fi
[[ "$recorded" =~ ^[0-9a-f]{64}$ && "${line%% *}" = "$recorded" ]] ||
  fail "Installed binary differs from its ownership record: $TARGET"

rm -- "$TARGET" "$RECORD"
printf 'Removed %s. Review data, models, and logs were kept.\n' "$TARGET"
