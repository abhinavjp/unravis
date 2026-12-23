# Notes (re-read this, not PIPELINE.md)
- Files: docs/prototypes/open-charts-time-range/{SPEC.md,BASELINE.md,BEFORE-AFTER.md,screens/,evidence/}; .forge/open-charts-time-range/{prototype/,prototype-decisions.md}
- spec-check: node tools/prototypes/spec-check.mjs docs/prototypes/open-charts-time-range --ref origin/master (baseline commit 585884fd0)
- Gates: precheck.mjs, Impeccable critique, slop audit 1440+390, UX-CHECKLIST, goldfish (fresh Sonnet medium; prompt docs/prototypes/GOLDFISH-REVIEW-PROMPT.md) -> reviews/<slug>-r1.md "Cost:"
- Freeze HTML, then viewport-run.mjs (1920x1080,1536x864,1366x768,1280x720 x dark/light) + evidence review files with html-sha256
- Owner approval before spec/build. No commit of prototype files.
- Ledger: P-001 long/partial read states; P-002 warning wording + coverage/gap placement. Warn when From < oldest held reading (not span>7d). States: never recorded / expired / not read yet / loading differ. Real data ~7 days; anything longer is simulated and labelled.
