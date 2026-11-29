# BL-813 implementation plan

1. Pin the core tier and separate the configured host cadence from the optional own-load ladder. Keep the configured cadence in the recorder, status and manifest gap checks.
2. Keep slow reads in one slot per source through successive rounds. Capture completed results, let siblings proceed and mark genuinely pending reads. Count provider errors separately and retry with capped exponential delays.
3. Batch and rate-limit fixed-reason manifest markers. Verify that persisted markers and sample coverage reach the existing series response.
4. Run the scoped tests, existing and new footprint gates, full build, vet, formatting check, backlog ID check, and configured lint.
5. Compare UK-01 own usage, core sample counts, and optional retry markers before clearing BL-813. Prototype reason-specific timeline wording in the separate UI follow-up.
