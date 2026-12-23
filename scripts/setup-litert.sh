#!/usr/bin/env bash
# Explicit, opt-in Apple silicon setup. No downloads occur during review.
set -euo pipefail
if [[ $(uname -sm) != "Darwin arm64" || $(sw_vers -productVersion | cut -d. -f1) -lt 27 ]]; then
  echo "Requires Apple silicon and macOS 27+" >&2
  exit 1
fi
root="$HOME/.cache/ai-pr-review"
envdir="$root/litert-venv"
name=gemma-4-E2B-it_coreai_4k_32k.litertlm
model="$root/models/$name"
sha=219d577d9d0b4c41a73af8adeb9a1762ddab1326183daaf543f8c39bc71a3772
revision=c6a1202a829ddd234650c1adaebfa7215c935c8b
mkdir -p "$root/models"
if [[ ! -x "$envdir/bin/python" ]]; then
  uv venv --python 3.13 "$envdir"
fi
uv pip install --python "$envdir/bin/python" \
  litert-lm-api-nightly==0.21.0.dev20261217 \
  ai-edge-litert-sdk-apple-coreai-nightly==2.6.0.dev20261218
verify() {
  printf '%s  %s\n' "$sha" "$1" | shasum -a 256 -c -
}
if [[ ! -e "$model" ]]; then
  curl -fLSs --retry 3 -C - -o "$model.part" \
    "https://huggingface.co/litert-community/gemma-4-E2B-it-litert-lm/resolve/$revision/$name"
  if ! verify "$model.part"; then
    mv "$model.part" "$model.failed.$$"
    echo "Checksum failed. Saved the rejected download as $model.failed.$$. Run setup again to start fresh." >&2
    exit 1
  fi
  mv "$model.part" "$model"
else
  verify "$model"
fi
printf 'Run with --model "%s"\n' "$model"
