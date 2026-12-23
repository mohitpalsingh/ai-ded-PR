# Gemma 4 review evaluation · 23 December 2026

M4 Pro, 48 GiB, macOS 27.3. Baseline is the built-in planner from `cc97df6`. The installed llama-server could not start. No Gemma 3, llama.cpp speedup, energy savings or hardware utilization claim follows from these measurements.

The opt-in candidate uses Gemma 4 E2B instruction weights, LiteRT-LM API 0.21.0.dev20261217 and Apple Core AI dispatch 2.6.0.dev20261218. It requests 8192 tokens, temperature 0.2 and up to 4096 generated tokens. Exact filename routing and prompt changes are included.

## Initial comparison before the boundary fix

| Measure | Built-in | LiteRT |
|---|---:|---:|
| Two-file plan, median | 2.75 µs | 5.72 s |
| Natural question, median | 0.67 µs | 366 ms |
| Filename, median | 0.71 µs | 1.81 µs |
| Files covered | 18/18 | 18/18 |
| Model-authored notes | 0/18 | 18/18 |
| Target term appears | 0/18 | 18/18 |
| Intent accurately identifies the change, manual | 0/18 | 15/18 |
| Exact single-file result for a natural question | 0/18 | 18/18 |
| Exact filename lookup | 18/18 | 18/18 |

The initial unrestricted Core AI launch took 149 seconds including specialization. The initial comparison’s 8K run took 1.79 seconds to initialize with a populated cache. These are different startup conditions. Plan timings exclude startup, Git, saved state and UI rendering. The baseline was rerun from an archive with the final timing harness. Its first run measured 5 µs per plan.

## Interpretation

- Three passes over three synthetic pairs cover a retry boundary and test, cache TTL and SQL uniqueness, upload limit and concurrency. Six questions and six literal filenames per pass use the same six-path manifest. Repeated runs are not independent samples. The same fixtures informed prompt tuning. No held-out repository or large-PR claim.
- Manual scoring credits the Intent line only when it identifies the changed behavior without contradicting the patch. Gemma misquoted the original retry expression as `attempt == 3` instead of `attempt <= 3`. The keyword check still passed. Risk and verification text can also invent context, such as assuming the worker pool serves uploads. Verify against the diff.
- Before tuning, both search sets scored 12/18. The final filename result comes from deterministic routing. Full-sentence queries are a deliberately difficult case for substring search. Search quality here means exact path selection, not question answering.
- Keep the immediate built-in guide. Use optional notes for orientation and review the patch yourself.

## Release candidate follow-up

A separate three-file Git fixture lowered a timeout from 30 to 5, reduced a connection limit from 100 to 50 and changed `return bytes_used <= quota` to `return bytes_used < quota`. Both configuration files were named `config.py` in separate directories. The model described both numeric changes correctly but quoted the same expression twice for the quota change.

The guide now reads simple single-line return comparisons directly from the patch when only inclusion of equality changes. This rule applies to both built-in and model-assisted notes. The follow-up run displayed all three changes correctly and found both files by basename. More complex expressions still require manual review.

On the release candidate, the six original cases repeated three times produced 18 correct displayed Intent lines. Three came from the new comparison rule. The other 15 came from model output. Both search sets matched 18/18. The model-assisted planner took a median 5.61 seconds per pair, 361 ms per question and 0.96 µs per literal lookup after a 1.85-second warm start. These timings describe one Mac and this small workload.

## Reproduce

From the project root after running `./scripts/setup-litert.sh`, run one backend at a time.

```sh
model="$HOME/.cache/ai-pr-review/models/gemma-4-E2B-it_coreai_4k_32k.litertlm"
for backend in builtin "$model"; do
  REVIEW_EVAL_MODEL="$backend" go test -timeout 35m -count=1 -v -run '^TestLiveReview$' ./internal/core/review
done
```

An approved GGUF path can also be passed as `REVIEW_EVAL_MODEL` with llama-server available. The test prints individual notes and paths for manual scoring. A passing test checks structural invariants and catches complete fallback. It does not certify correctness.
