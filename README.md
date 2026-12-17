# ai-ded-pr

**Review a pull request one file at a time, with a reason to open each file.** This Go terminal app orders changed files, shows the actual diff and keeps track of what you reviewed. Optional local AI adds reading notes. It does not approve changes, post comments, or send code to a hosted model.

![Terminal review of an example PR](docs/screenshots/review.png)

## First review: no account, model, or repository needed

From this checkout, with the [Go toolchain](go.mod) installed:

```sh
./scripts/install.sh
~/.local/bin/ai-ded-pr --demo
```

The demo bundles a three-file change to a checkout retry policy. Open the implementation, then the test. The new test checks that attempt 3 is denied. Does it also check that attempt 2 is allowed? That judgment stays with you. Press **m** to mark the file reviewed, **s** to skip, **n** to advance and **q** to exit. For a noninteractive preview use `--demo --dump`.

The installer builds a standalone executable. Go may fetch build dependencies. Installation does **not** require Homebrew, install packages, or fetch model weights. If you already have a trusted binary for your machine, `./scripts/install.sh --binary /path/to/ai-ded-pr` copies it without requiring Go. Add `~/.local/bin` to PATH if needed. This checkout has been exercised on Apple Silicon macOS; it is not a promise of prebuilt or notarized downloads on other systems.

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

**Optional AI:** Install a trusted compatible `llama-server` on your PATH and supply a local GGUF, e.g. `ai-ded-pr --model /path/to/gemma.gguf`. Existing default Gemma model installations are recognized. The model runs on loopback. Without a model, the same diff, navigation, marking and built-in notes work. Use `--no-ai` to explicitly disable inference. This preview intentionally has no automatic model downloads. Hardware needs for inference depend on your model; Apple Silicon with Gemma 3 4B is the original target.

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
