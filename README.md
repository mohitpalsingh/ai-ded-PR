# ai-ded-pr

**Follow a pull request one file at a time.** Start with the implementation, jump to its tests and return to the same spot in the diff. Mark what you reviewed and pick up where you left off.

[What's new in 1.3.0](CHANGELOG.md) · [Try the demo](#try-a-review-in-your-terminal) · [Use Gemma 4 locally](#optional-gemma-4-on-apple-silicon)

![Terminal review of an example PR](docs/screenshots/review.png)

## Try a review in your terminal

You need Git and [Go 1.27.2 or later](go.mod) for a source install. The demo runs offline without a GitHub account or model.

```sh
git clone --branch v1.3.0 https://github.com/mohitpalsingh/ai-ded-PR.git
cd ai-ded-PR
./scripts/install.sh
~/.local/bin/ai-ded-pr --demo
```

The demo bundles a three-file change to a checkout retry policy. Open the implementation, then the test. The new test checks that attempt 3 is denied. Does it also check that attempt 2 is allowed? That judgment stays with you. Press **m** to mark the file reviewed, **s** to skip, **n** to advance and **q** to exit. For a noninteractive preview use `--demo --dump`.

The installer builds a standalone executable. Go may fetch build dependencies. Add `~/.local/bin` to your PATH for the commands below. This is a source release tested on Apple silicon. The app reads changes and saves progress locally. It never posts comments or approves a PR.

## Review your own changes

```sh
ai-ded-pr                                      # HEAD~1...HEAD in the current checkout
ai-ded-pr --worktree                           # staged + unstaged tracked changes vs HEAD
ai-ded-pr --worktree --base main               # tracked working tree vs main
ai-ded-pr branch-diff feature/checkout main     # merge-base of main and feature to feature
ai-ded-pr --github https://github.com/owner/repo/pull/123
ai-ded-pr ask "where are retries handled?"
ai-ded-pr --no-ai --dump                        # print built-in guide without inference
```

**Local:** Git is required. An empty commit comparison stays empty. Invalid refs or missing merge bases report an error rather than switching to unrelated working tree changes. `--worktree` excludes untracked files. A subdirectory selects the whole checkout.

**GitHub:** Reads the PR and its changed-file pages; for private repos supply a read-only `GITHUB_TOKEN` or `GH_TOKEN`. The complete manifest must match GitHub's count and revision. The REST endpoint exposes at most 3,000 files. For larger PRs, use a local clone and compare the relevant refs. Missing or partial textual patches are labeled; inspect a local checkout instead of marking them reviewed. This mode contacts GitHub. The model never receives a request to post anything.

**Optional AI.** The built-in guide works on its own. For local model notes, choose Gemma 4 below or supply a trusted GGUF file with `--model /path/to/model.gguf` and `llama-server` on PATH. The GGUF server listens on loopback. Use `--no-ai` to skip inference.

### Optional Gemma 4 on Apple silicon

On macOS 27+ with [uv](https://docs.astral.sh/uv/), run from this checkout.

```sh
./scripts/setup-litert.sh
make build
model="$HOME/.cache/ai-pr-review/models/gemma-4-E2B-it_coreai_4k_32k.litertlm"
./build/ai-ded-pr --model "$model"
```

Setup installs pinned nightly packages into a private Python 3.13 environment and downloads a 3.2 GB Apache-2.0 [Gemma 4 E2B instruction model](https://huggingface.co/litert-community/gemma-4-E2B-it-litert-lm). It checks the model SHA-256. Both live under `~/.cache/ai-pr-review/`. Set `AI_DED_PR_PYTHON` to select another trusted interpreter with the same packages.

A `.litertlm` path selects the [Core AI backend](https://developers.googleblog.com/run-gemma-4-faster-on-desktop-with-new-litert-accelerators/). The app requests an 8192-token context and talks to one local Python process over pipes. Each request starts a new conversation. This path skips llama-server and optional GGUF embeddings. First load can take longer while Core AI compiles and caches the model. The built-in guide stays available. Use **r** to refresh previously saved notes. GGUF remains the default.

Use `ai-ded-pr --model "$model" --ai-dump --dump` to check model coverage on a local change. Compare every suggestion with the diff. During testing Gemma misread `<=` as `==`. The guide now takes simple return-boundary changes directly from the patch.

See [local evaluation](docs/litert-eval.md) for timings and quality checks.

## How the review works

1. Git or GitHub supplies the changed-file manifest and textual patches. The built-in planner determines a stable reading order using changed paths, symbol mentions and test pairing. These are hints, not a compiler-generated call graph.
2. The terminal opens that guide without waiting for model startup or inference. Notes show **Intent**, **Dependencies**, **Verify** and **Risk**, with their source. A local model may enrich known files from bounded diff excerpts; it cannot remove files, reorder the active review or change your marks. Some notes remain built-in. A model note is a suggestion, not proof that a change is correct.
3. Progress and reusable summaries are saved under `~/.cache/ai-pr-review/state/`. A snapshot is identified by repository, refs, revisions and actual loaded patches. A changed working-tree patch won't inherit stale marks. Older head-only state files are left untouched and not reused. Reviewed and skipped files are tracked separately.

| Keys | Action |
|---|---|
| n / p | Next / previous file |
| j / k, PgUp / PgDn | Scroll the diff |
| 1–9, b | Follow a changed dependency, then return |
| m / s / u | Mark reviewed / skip / clear mark |
| / | Find potentially relevant files |
| r | Refresh optional local notes, keeping your place |
| g / ? / q | Choose a source / help / quit |

Large reviews window the file list and wrap diff lines without reflowing code. The renderer visibly caps a single-file diff above 20,000 lines and a single displayed line above 8 KiB. These are display limits, not silent changes to the stored patch. A missing or partial patch is not a clean file. Progress is local to this machine; concurrent sessions on one snapshot do not currently merge independent marks.

## Uninstall

```sh
./scripts/uninstall.sh
```

Removes only the verified binary installed by this installer and its ownership record. It refuses to overwrite or remove an unrelated or modified executable. Models, notes, state and logs are preserved. The old checkout-linked installer may have left a symlink; inspect it manually rather than treating it as owned.

## Development and release status

```sh
go build ./...
go vet ./...
go test -race ./...
bash scripts/installer_test.sh
```

Tests cover file coverage across GitHub pages, revision drift, explicit local Git comparison, quoted filenames, long lines, imperfect model responses, state and navigation. HTTP fixtures run on loopback; no GitHub token or model is needed. The model-assisted path needs separate clean-machine testing before publishing a signed release. See [launch design and validation gates](docs/launch-design.md) for scope, architecture, tradeoffs and release criteria. MIT licensed.
