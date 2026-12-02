# Homestretch v6 prototype: changes

Supersedes v5 (everything in v5 stays; v6 adds the items below). Everything lives in `src/` (a copy of `cmd/unravis-releases/ui/`) and is ported file-for-file into the real app after approval. Data is a real captured snapshot (`capture/`).

## Why

nachi relayed an external review of the Overview and Queue (`Homestretch-Overview-and-Queue-UX-Review.md`). Each finding was checked against the real UI and the captured data (`queue.json`, `snapshot.json`, `machines.json`, `holds.json`), not the review's backend guesses. Full table: `docs/prototypes/reviews/homestretch-polish-v6-review-mapping.md`.

Rules kept from the review: no invented ETA, stage or progress; no UI-only release rules; "ready" is never shown when evidence is missing; holds are scoped honestly; visual identity unchanged; no new KPI tiles or graphs.

## Changes by screen

| Screen | Problem | Fix |
|---|---|---|
| Overview verdict | "Not safe to ship" had no candidate or target. | Titles say what is known: "A main branch is failing / is being checked / Main branches pass their last full check". Passing adds "A release also needs its own check and no hold." No eligibility rule invented. |
| Overview feed line | rc verified and stable unknown were hidden in a fold. | One line under the verdict: rc state, stable version or "stable unknown", and when it was read. Tooltips explain "verified" (the release smoke test, not code checks) and why stable is unknown. |
| Overview branches | A running re-check hid the earlier failure. | "Failing for" reads "failed <age>" while a re-check runs. The verdict names the failed branch and links the re-check. |
| Overview local checks | Advisory against gate unclear. | "N agree, N disagree"; the body says GitHub decides merges until N in a row agree. |
| Overview and Holds | "Promotion is allowed" overclaimed. | "No hold is active. Holds stop Promote only; checks keep running. Other conditions can still block Promote." |
| Overview layout | Narrow content column. | Content cap 1100 to 1240 px. |
| Queue | A running job showed a "Queued" age. | Running: "Waited X · running Y". Finished: "Waited X · ran Y". |
| Queue | Recent outcomes hidden. | "Recently finished" open, 10 newest, "Show N older" for the rest. |
| Queue | Pause scope unclear. | Title: stops every project on this PC from starting new jobs; running jobs finish. |
| Queue | Passed check read as a finished release. | Help: "A passed check is not a finished release. Releases are on the Releases page." |
| All "later" buttons | Looked live. | Tooltip "Not available yet. <why>". |
| Pushes bars | Unclear. | Tooltip names order, colours and window; holds do not change them. |

## Not in v6 (backlog HS-01 to HS-08 in `docs/BACKLOG.md`)

Release readiness for a candidate and target (HS-01), same-commit local against GitHub comparison (HS-02), stage and progress (HS-03; the queue record has no stage field), Activity deep links (HS-04), count scopes (HS-05), impact and next step per "Needs you" item (HS-06), stable-feed mismatch and recovery (HS-07), delay hints, since-last-visit, notifications and evidence bundle (HS-08). The Dependabot refusal is CI-owned (BL-765, BL-771).

## Checks (run on this build)

- `node build.mjs`: OK (758,888 bytes).
- `precheck.mjs`: first screen 120 of 120 words, 0 FAIL, no console errors, no overflow at 390 and 1440. 1 WARN: contrast skipped (axe-core not installed).
- Animation proof (`no-preference` and `reduce`): every running indicator animates on run page, Overview, Queue, Machines and Runs; under reduce all use the pulse; 0 running icons without the spin class.
- Mobile and dark: 10 routes, light and dark, 390 and 1440, no horizontal scroll, no page errors.
- Screenshots: `screenshots/` (Overview, Queue, Holds at 1440; Overview and Queue at 390; dark Overview).

## UX-CHECKLIST (author pass)

Pass: next action visible; one focal point; state shown by icon shape and words; failing branch and age visible without opening; "can we ship" answerable from the top (verdict plus feed line); detail collapsed by default except recent queue outcomes; same pattern for same thing; first screen 120 words; light and dark readable; real data.

Open / not fully met:
- Contrast not machine-checked (axe-core missing); eyeballed only.
- "Needs you" rows still end in "Log" only (HS-06).
- Jargon (slot, shard, allow-list, drain, rc, stable, feed) remains; copy pass deferred (KNOWN-CONFUSIONS).
- Goldfish reviews: two rounds (`reviews/homestretch-polish-v6-r1.md`, `-r2.md`, triage files). Round 1 fixed: empty "Failing for" while re-checking, "verified" against a failed code check.
- Impeccable and AI Slop pass: one focal point (verdict), no gradient text, no side-stripe borders, no nested cards, plain-words copy, no new tiles or graphs. No findings left open.
