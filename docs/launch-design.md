# Launch design: a trustworthy reading guide

**Decision:** Keep a local Go executable and Bubble Tea UI. Make the file list authoritative and the model advisory. A reading guide should be useful with no account, no networked model, and no approval to write upstream. It should make the reviewer faster at finding evidence, not faster at declaring a change safe.

## Architecture in this checkout

| Component | Responsibility and boundary |
|---|---|
| Local Git / GitHub REST adapters | Select the intended comparison, validate file coverage, reject inconsistent revision or missing records, distinguish missing textual evidence. Local working-tree mode is explicit. |
| Diff parser | Parse regular and quoted filenames and large diff lines. Keep original patches available for reading. |
| Deterministic planner | Establish a stable ordered manifest. Dependency hints are derived from textual signals, not interpreted as a full semantic graph. |
| Optional local inference | llama.cpp receives compact local excerpts and produces advisory fields. Only known paths are accepted. Invalid results can fall back to built-in notes. No write-back to a host. |
| Terminal and state | Render the baseline independently of inference. Apply annotations by path within the active snapshot only; keep selection and marks stable. Persist by snapshot with atomic replacement. |

The public-facing entry point for the first review is a bundled three-file demonstration, not a multi-gigabyte model download. A source install plus a standalone binary installer is a smaller operational commitment than a signed desktop application or a hosted service. Avoid shipping another review bot: GitHub already offers [file review tracking](https://docs.github.com/en/pull-requests/how-tos/review-pull-requests/reviewing-proposed-changes-in-a-pull-request), and [Copilot](https://docs.github.com/en/copilot/tutorials/explore-pull-requests) already explains changes. The distinguishing workflow here is private, dependency-aware navigation with direct access to the diff.

## Acceptance gates

These are testable release decisions, not marketing claims.

1. **Complete input or visible refusal.** GitHub 101 files and exactly 3,000 must load completely. Reject count mismatch, duplicate/invalid paths, API failure, PR revision drift or more than [the API's 3,000 files](https://docs.github.com/en/rest/pulls/pulls#list-pull-requests-files). Label unavailable/partial patches. A valid empty local comparison must stay empty even when uncommitted changes exist.
2. **Correct review identity.** Changed base or patch invalidates stale marks. Marks and notes from a previous source or late model result must not cross into the active snapshot. Explicit skips do not count as reviewed. Concurrent writers remain a known limitation.
3. **Useful without inference.** Fresh install must open the bundled example without external services, repositories or model weights. With an installed model, startup and inference must not block browsing. Test missing, failed and late annotation paths; verify stale or malformed outputs cannot remove files.
4. **Before public binaries.** Exercise clean supported machines, choose initial OS/architecture explicitly, test upgrade and uninstall, verify hosted CI on the exact revision. Build artifacts with pinned toolchains, checksums and provenance; complete Apple signing/notarization for promised distribution channels. Publish only verified artifacts. Never bundle model weights or enable model downloads until a specific revision, digest, license and recovery behavior are verified.
5. **Before usefulness or speed claims.** Run five moderated reviews on matched unfamiliar PRs, counterbalancing tool order. Measure time to the first correct dependency and whether seeded review issues are missed. Separately measure cold/warm time to usable first diff, peak memory and time to grounded notes. Ship no claim of speedup from synthetic CLI timings.

## Follow-up work in order

- Add evidence anchors linking each model claim to a real changed hunk. Separate observations from suggested checks. Build a versioned example set that scores coverage, incorrect claims and silent fallbacks.
- Replace truncation of serialized model input with bounded batches of complete records and context budgets. At present later files may receive less context or built-in notes. Preserve the bound on retry work, expose coverage per file, compare structured-output modes using [llama.cpp server support](https://github.com/ggml-org/llama.cpp/blob/master/tools/server/README.md). A larger model alone does not address missing evidence.
- Test live model startup, cancellation, process ownership, model/cache cleanup and offline recovery under concurrent use. Avoid fixed-port collisions and use private owned logs. Finish the distribution gates above. A safe model-free preview need not wait for optional AI quality claims.
- Defer hosted accounts, automatic review comments, merge recommendations and additional providers until the local review workflow shows measurable value.
