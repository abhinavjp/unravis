# Board: first-time-user review of the real build (TSK-07.7)

Reviewer: a fresh Sonnet agent with no product knowledge, shown only the Playwright screenshots in `board-evidence/` (fixture data, real build). Date: 10 Dec 2026. Round 1 of at most 2. Raw report summarised below, then triage.

## Confusions the reviewer reported (summary)
- Cannot tell what "desk", "conductor", "Chip", "Left edge", "Bar", "n = 7", "Revision", "Cannot tell", "Recorded, unproven" mean.
- "Answer" opens a differently styled decision page with no visible way back; Evidence and Health pages show no way back to the board.
- Stuck banner wording is awkward ("Repair the failed check has a failed check").
- Hub load 20% and 30% next to "Hub: 0 running".
- Check list labels overlap in the work-item panel ("goalUnknown").
- "Proven 0 of 0" and "Speed 240 s ... n = 7" are shown where nothing exists; footer says snapshot from 10 Dec 12:00 UTC while the top bar says Live.
- The Ask Claude preview shows raw prompt-template text (FACTORY_UNTRUSTED_DATA, judge-key, an all-a revision).

## Triage
| Finding | Class | Action |
| --- | --- | --- |
| Overlapping check labels in the work panel | build defect | fixed in the journey-fix pass or tracked as F-07.7-1 |
| "0 of 0" or numbers shown where data is unknown | build defect (unknown is never a number) | fixed in the journey-fix pass or tracked as F-07.7-2 |
| Footer says snapshot while the top bar says Live | build defect (wording left from the prototype) | tracked as F-07.7-3 |
| Raw template text in the Ask preview | fixture artefact plus real prompt; the preview deliberately shows the exact text sent (owner rule: exact request) | no change; wording of a one-line explanation is a prototype question |
| Back navigation on Evidence, Health and the decision page; jargon words (desk, conductor, Chip, Bar); stuck banner wording; hub load vs running | prototype-level design | not changed in the build (the build must match the approved prototype). Parked for a prototype round with nachi: F-07.7-4 |
| Several screenshots look identical (j2, j3, empty vs healthy) | fixture and spec weakness | spec to assert a distinct state per journey: F-07.7-5 |

Second round: after the fixes above are merged, re-run this review once on fresh screenshots.

## Round 2 (11 Dec 2026, fresh Sonnet reviewer, screenshots regenerated after the renderer rebuild)
Still reported, with triage:
| Finding | Class | Action |
| --- | --- | --- |
| Status words ("Unknown", "Failed") print over the check labels in the work panel (j3-reason, j4-preview) | build defect, still present | F-07.7-1 stays open: layout fix in the pane check list needed (pane CSS comes from the prototype, so confirm the prototype shows the same before changing) |
| Header says "Live, read ..." while the data line says "snapshot ..." | wording left from the prototype (DEV-1 covers the header only) | F-07.7-3 stays open: change the data-source line wording, owner-accepted wording rule applies |
| "Stuck" badge persists on the approval and recorded pages; "Approval recorded" beside "build revision is unknown" | fixture states (the journey fixture is stuck on purpose and has no build record) | no change; the real data path is judged on the live board |
| "0 of 0" under Proven | fixture state with one item; unknown is not shown as a number elsewhere | F-07.7-2 reduced: re-check on live data |
| Request title "Investigate the failed check" vs body "# Prepare a specification" | fixture task template | no change |
| No back link on Evidence, Health, decision and review-document pages; jargon (conductor, Chip, Bar, n =, SHA-256) | prototype-level | F-07.7-4 stays parked for a prototype round with nachi |
Two rounds are used; further rounds only after F-07.7-1 and F-07.7-3 are fixed.
