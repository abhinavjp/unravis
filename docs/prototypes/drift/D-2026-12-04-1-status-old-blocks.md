---
id: D-2026-12-04-1
date: 2026-12-04
screen: blackbox-status
cause: sampled-advisory-check
status: closed
check-added: tools/prototypes/fidelity-gate.mjs
---

# Strike D-2026-12-04-1: Open status shows the old blocks around the eight cards

**Found by:** the owner, 4 Dec 20:06 UTC, on the installed build (five screenshots). "Same issue. Again and again. Different from prototype now."

## What differed
The approved prototype (`web/prototype/blackbox-status-PROTOTYPE.html`, approved 4 Dec 13:04 UTC) is a drill-down: a banner and eight cards, each card opening its own detail screen. The built modal was a stacked page: Ready block, Connections with Check-connection rows, "Why you see this", Reached-by and Gaps facts, the eight cards inline, "Use in a case", Step 9, Diagnostics and "Collect SQL data". Card order was also wrong (Time zone before Files) and a built-only "sites" card existed. No detail screens existed.

## Cause (honest)
1. I wrote the stacked layout into the contract as "Deviations in PRs 672-677". The owner never approved those. A deviation list is not an approval.
2. The only check was `tools/prototypes/fidelity.mjs`: it sampled 13 states, compared counts of components, headings and button labels, and only warned. It never opened a hidden or expandable area, never ran Another server, dark and light or most states, and the 43 FAIL and 60 WARN it printed were logged as "BBCK-14" instead of fixed. The Step 9 comparison by a fresh Sonnet was skipped. Nobody opened the screenshots.

## Gate that missed it
Step 9 of `docs/prototypes/PIPELINE.md` (advisory, sampled). Replaced by Step 13, the BUILD-FIDELITY GATE.

## Closing
Closed when the rebuilt screen has a clean committed attestation (`docs/prototypes/fidelity/blackbox-status.attest.json`) from `tools/prototypes/fidelity-gate.mjs` with every pair opened and a verdict of `matches`.

## Closed (7 Dec 2026)
Full gate run 8 on the merged tree was clean: 10056 states, PASS 10056, FAIL 0, MISSING 0, UNREPRODUCIBLE 0, uncovered 0, caps 0. Attestation committed at docs/prototypes/fidelity/blackbox-status.attest.json.
