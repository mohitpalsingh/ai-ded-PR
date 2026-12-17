# ai-ded-pr 1.2.0 release candidate

Start with `ai-ded-pr --demo`: the bundled three-file walkthrough needs no account, Git repository, or model. For an actual change, review the exact local comparison or load a GitHub PR. Optional on-device AI adds notes without holding up navigation.

- GitHub reviews paginate and distinguish incomplete patches from reviewable ones. Local comparisons no longer silently switch to a different diff.
- Review progress belongs to the exact change. Reviewed and skipped files stay distinct, and canceled searches or source changes cannot move the reader later.
- The standalone installer does not fetch models or install packages. Uninstall preserves review data and removes only an owned binary.

The Actions build runs the offline regression suite and produces a checksummed, **unsigned** Apple Silicon macOS artifact for testing. It is not a notarized download. Before promoting it to a public binary release, verify hosted CI on the final commit and the signed, notarized build on a clean supported Mac. The model-assisted path has a separate verification gate.
