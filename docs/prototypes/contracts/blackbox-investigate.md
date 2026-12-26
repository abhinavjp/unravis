# Contract: blackbox-investigate

**APPROVED, layout A ("beside the charts").** The owner answered the one question of the approval round (decision `cause-layout`, selected `beside`) on 26 December 2026.
Owner-Cite: cmsg_01VVUHoHEyyvssnDwyqE3iAcPhULQ5B2RcCzD7xPEugeBP

Prototype file: docs/prototypes/blackbox-investigate/index.html (build layout A only; layouts B and C are not built)
Approved by nachi: 26 December 2026, the message above. Questions: docs/prototypes/blackbox-investigate/approval-round.html
Spec: docs/prototypes/blackbox-investigate/SPEC.md (v3). Registry: `blackbox-investigate` in docs/prototypes/registry.json.

Container: the existing Charts pop-up and the existing Server details pop-up. No new container.
The files section, the event columns and the doorway from Charts to Server details are built as drawn under the owner's standing authority of 26 December 2026 for minor, reversible additions. Only the layout is a question.
Layout regions: layout A. In Charts, the left column holds the tabs Counters, Busiest programs and Find the cause; with Find the cause open it is 380 px wide and the charts are beside it. Under 900 px it is one column, and Find the cause comes before the charts.

| Component | Widget type | Notes |
|---|---|---|
| Find the cause | third tab beside Counters and Busiest programs | the approved layout |
| Slow time | From and To text boxes, Check this time button, drag on a chart | always hold real times; the zone is named under them; keeps what was typed after a mistake and shows no answer until it is fixed |
| Where to start | one line under the title | the findings in the engine's earliest shared minute, always first; the rest behind "Show N more" under their own line |
| Finding | card: plain name, one number with its first time, Next, Chart, Details | "Places to look, not proof." always visible; comparison times behind "?"; website findings have "Where are the logs?" |
| Over 60 minutes | one line | pick only the slow part |
| Charts drawn | processor, disk, web, plus the charts of the findings to start with | fixed order; marks on the finding's own chart, with how many of how many |
| SQL not checked | line above the findings | off, with "What to record" beside it; or locked, with who to ask |
| Cannot tell, Ruled out | folds, closed, one row per check | missing data is always Cannot tell; Redis and MongoDB are never Ruled out |
| Files and folders | one fold under Current setup, closed; could not be read and not found are folds inside it | place, size, time; Unravis never opens the files; opened from Charts it has "Back to Charts" |
| Windows events | table with Source, Count, When and Meaning; small cards on a phone | an old recording says the source was not kept |

Key states: the 23 in `docs/prototypes/blackbox-investigate/SPEC.md`, reached with `steps.mjs`. "Layout B card on top" and "Layout C own view" are not built ("built only if chosen").

Primary buttons: Check this time, Try again, Go to the last reading, Use the last 24 hours
Needs first: the engine changes listed in SPEC.md, "Needs engine change, in progress"
Never shown: SQL statement text. Fingerprints and numbers only.
Reuse allowed: the parts listed in SPEC.md.
Deviations approved by the owner: none.

Fidelity (PIPELINE.md step 13): not run yet. There is no gate module under `tools/prototypes/gates/blackbox-investigate/`, no fidelity report, no `verdicts.json` and no attestation for this screen. Until a clean run is attested, the build is not to be shown to the owner as matching, and `tools/ci/check-fidelity-attest.mjs` reports the attestation as missing.

Built by: `web/src/components/BlackboxCause.svelte`, `web/src/lib/blackboxCause.ts`, `web/src/lib/blackboxCauseRun.svelte.ts`, `web/src/lib/copy/blackboxCauseCopy.ts`, hosted by `web/src/components/BlackboxCharts.svelte`; the doorway opens `web/src/components/ServerDetails.svelte`. Route: `POST /api/blackbox/{id}/suspects` (`internal/server/blackbox_suspects.go`), the same answer as `unravis blackbox suspects` and the MCP tool `blackbox_get_suspects`.
Tests: `web/tests/bl1178.find.the.cause.test.cjs`, `tools/e2e/specs/bl1178-find-the-cause.spec.ts`.
