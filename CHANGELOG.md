# Changelog

## [1.3.0] · 2026-12-23

Follow the diff across files and get a second read from Gemma 4 on your Mac. The review opens while the model loads. Your place, marks and reading order stay under your control.

### Added

- **On-device review notes on Apple silicon.** Pass a Core AI `.litertlm` file to `--model` for the terminal UI, `ask` and `--ai-dump`. A private LiteRT-LM worker starts a fresh conversation for each request.
- **Visible model coverage.** `--ai-dump --dump` reports how many files received model notes. A count of zero means the built-in guide supplied the review.
- **Repeatable evaluation.** The [evaluation guide](docs/litert-eval.md) covers the fixtures, timing method and incorrect model claims.

### Changed

- Search by exact path or filename without waiting for inference in the review UI. A filename shared by several directories returns every match.
- Review prompts ask for boundary behavior and concrete risks. Search distinguishes implementation questions from test questions.

### Fixed

- For a single return comparison that changes only whether equality is allowed, the guide quotes the two expressions directly from the diff.
- File search discards invented and duplicate paths. If no valid suggestions remain, it searches the loaded paths and patches.
- Interrupting the terminal review with SIGINT now exits cleanly through the UI event loop.

### Upgrade

Run `./scripts/install.sh` from the new checkout. The installer preserves local models and review state.

The [optional Gemma setup](README.md#optional-gemma-4-on-apple-silicon) requires Apple silicon, macOS 27+, uv and a separate 3.2 GB model download. It uses pinned nightly runtimes. First launch can take several minutes. Check generated notes against the diff, especially comparisons and boundary conditions.

## [1.2.0] · 2026-12-18

- Added a bundled offline review, explicit worktree comparisons and a standalone installer.
- Added GitHub pagination, revision checks and labels for incomplete patches.
- Tied saved progress to the exact loaded change and separated skipped files from reviewed files.

[1.3.0]: https://github.com/mohitpalsingh/ai-ded-PR/compare/v1.2.0...v1.3.0
[1.2.0]: https://github.com/mohitpalsingh/ai-ded-PR/compare/v1.1.7...v1.2.0
