#!/usr/bin/env bash
set -euo pipefail

fail() { printf 'ai-ded-pr: %s\n' "$*" >&2; exit 1; }

usage() {
  cat <<'USAGE'
Usage: scripts/install.sh [--binary PATH]

Install ai-ded-pr in ~/.local/bin. Build from this checkout with an existing
Go toolchain (Go may fetch module dependencies), or copy a built executable.
Does not install prerequisites or download AI models.
USAGE
}

source_bin=
case "${1:-}" in
  "") [ "$#" -eq 0 ] || fail 'Unexpected empty argument.' ;;
  --help|-h) [ "$#" -eq 1 ] || fail 'Unexpected argument.'; usage; exit 0 ;;
  --binary)
    [ "$#" -eq 2 ] && [ -f "$2" ] && [ -x "$2" ] || fail '--binary requires an executable file.'
    case "$2" in /*) source_bin="$2" ;; *) source_bin="$PWD/$2" ;; esac ;;
  *) fail "Unknown option: $1 (see --help)." ;;
esac

[[ "${HOME:-}" = /* && "$HOME" != / && -d "$HOME" ]] || fail 'HOME must be an existing absolute directory.'
BIN_DIR="$HOME/.local/bin"
TARGET="$BIN_DIR/ai-ded-pr"
RECORD="$BIN_DIR/.ai-ded-pr.sha256"
LOCK="$BIN_DIR/.ai-ded-pr-install.lock"
[[ ! -L "$HOME/.local" && ! -L "$BIN_DIR" ]] || fail "Refusing symlinked install directory: $BIN_DIR"
mkdir -p -- "$BIN_DIR"
mkdir -- "$LOCK" 2>/dev/null || fail "Another install or uninstall may be active: $LOCK"

stage=
cleanup() {
  if [ -n "$stage" ]; then
    rm -f -- "$stage/binary" "$stage/record" "$stage/previous"
    rmdir -- "$stage" || :
  fi
  rmdir -- "$LOCK" || :
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

# This digest identifies files this installer owns; it does not authenticate
# a user-supplied binary or replace release-asset verification.
sha256() {
  local line
  if command -v shasum >/dev/null 2>&1; then
    line=$(shasum -a 256 < "$1") || return
  else
    line=$(sha256sum < "$1") || return
  fi
  printf '%s\n' "${line%% *}"
}

existing=
if [[ -e "$TARGET" || -L "$TARGET" || -e "$RECORD" || -L "$RECORD" ]]; then
  [[ -f "$TARGET" && ! -L "$TARGET" && -f "$RECORD" && ! -L "$RECORD" ]] ||
    fail "Refusing to replace an untracked file, symlink or ownership record in $BIN_DIR."
  IFS= read -r recorded < "$RECORD" || fail "Unreadable ownership record: $RECORD"
  [[ "$recorded" =~ ^[0-9a-f]{64}$ && "$(sha256 "$TARGET")" = "$recorded" ]] ||
    fail "Installed binary differs from its ownership record: $TARGET"
  existing=1
fi

stage=$(mktemp -d "$BIN_DIR/.ai-ded-pr-stage.XXXXXXXX")
if [ -n "$source_bin" ]; then
  cp -- "$source_bin" "$stage/binary"
else
  command -v go >/dev/null 2>&1 || fail 'Install Go first, or pass --binary PATH.'
  ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
  VERSION=$(cat "$ROOT_DIR/VERSION")
  [ -n "$VERSION" ] || fail 'VERSION is empty.'
  printf 'Building with the installed Go toolchain (Go may fetch module dependencies).\n'
  (cd "$ROOT_DIR" && GOTOOLCHAIN=local go build -mod=readonly -trimpath -ldflags "-X main.version=$VERSION" -o "$stage/binary" ./cmd/review)
fi
chmod 0755 "$stage/binary"
digest=$(sha256 "$stage/binary") || fail 'Could not compute the installed binary digest.'
[[ "$digest" =~ ^[0-9a-f]{64}$ ]] || fail 'Unexpected SHA-256 output.'
(umask 077; printf '%s\n' "$digest" > "$stage/record")

# Stage on the destination filesystem so replacing the executable is atomic.
# Keep a link to an existing owned executable until its new record is in place.
if [ -n "$existing" ]; then
  ln -- "$TARGET" "$stage/previous"
fi
mv -f -- "$stage/binary" "$TARGET"
if ! mv -f -- "$stage/record" "$RECORD"; then
  if [[ -f "$TARGET" && ! -L "$TARGET" && "$(sha256 "$TARGET")" = "$digest" ]]; then
    if [ -n "$existing" ]; then
      mv -f -- "$stage/previous" "$TARGET"
    else
      rm -f -- "$TARGET"
    fi
  fi
  fail "Could not update the ownership record in $BIN_DIR."
fi

printf 'Installed %s. No AI models downloaded.\n' "$TARGET"
case ":${PATH:-}:" in
  *":$BIN_DIR:"*) ;;
  *) printf 'Add %s to PATH to run ai-ded-pr by name.\n' "$BIN_DIR" ;;
esac
printf 'In a Git repository, run: ai-ded-pr --no-ai\n'
