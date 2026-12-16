# External workstream progress

Integration: `external/integration` -> `develop`. Initial base: `0d66333637e0a2f82563db7263f2d3cf472cfad1`. Date: 2026-12-16. No merge to develop/master, release, tag, force push, GitHub settings change or live-server/database writes authorized.

## Claim and baseline

All 14 allocated IDs are reserved to `external` on current origin/develop; evidence: `external/evidence/reservations.txt` (`node tools/factory/factory.mjs reserve list`). Required repository instructions and PR template read. No prior external branches/PR found.

Clean-develop `bash tools/ci/prepush.sh` exited 1: step 1 rejects a branch with nothing beyond develop; all other steps skipped. This is NOT a tested baseline. Full output: `external/evidence/baseline-develop.log`. Git, Windows Git Bash and authenticated gh are available. Go was absent from PATH; session-local Go 1.27.5 and Node 22.22.0 downloaded, verification/setup pending. C compiler/race support not yet established. No live credentials or customer data used.

## Items

| ID | Status | Branch | Last commit | Evidence | Next step |
| --- | --- | --- | --- | --- | --- |
| BL-630 | not started | external/bl-630 | none | reservations.txt; groom/code trace | SQL crash capture under locked SQL folder; test first |
| BL-710 | not started | external/bl-710 | none | reservations.txt; groom/code trace | helper result/reconciliation; test first |
| SWP-1129-1 | not started; bounded scan already merged | external/swp-1129-1 | none | reservations.txt; existing footprint doc | isolate remaining scan from tick; measure before/after |
| BL-CF-05 | not started | external/bl-cf-05 | none | reservations.txt | host version contract and stale-tab regression |
| SWP-1126-5 | not started | external/swp-1126-5 | none | reservations.txt | remote log ADS/junction boundaries; security review |
| FID-17 | not started | external/fid-17 | none | reservations.txt | filter capability vocabulary; test first |
| BL-806 | not started; catalogue already merged | external/bl-806 | none | reservations.txt; groom/code trace | primary-source re-score; small matrix edit |
| SWP-1125-1 | reserve; not started | external/swp-1125-1 | none | reservations.txt | after all primary items done/blocked |
| SWP-1125-3 | reserve; not started | external/swp-1125-3 | none | reservations.txt | after all primary items done/blocked |
| SWP-1206-2 | reserve; not started | external/swp-1206-2 | none | reservations.txt | measure glance cost before/after |
| BL-712 | reserve; not started | external/bl-712 | none | reservations.txt | reproduce each erase/unlock gap before change |
| BL-750 | reserve; not started | external/bl-750 | none | reservations.txt | Windows login-sweep junction regression |
| SWP-1206-5 | reserve; not started | external/swp-1206-5 | none | reservations.txt | Windows Mongo credential junction regression |
| BL-714 | reserve; not started | external/bl-714 | none | reservations.txt | encrypted zip and process/no-op follow-ups |

## Gates and constraints

Every item requires notes/plan, test-first evidence, prepush, fresh independent review (and separate security review when applicable), integration and impacted-test rerun. Factory gates only with real evidence; dispatcher attestations including packets-verified remain unrecorded. No new baselines or generated UI files. Backlog remains open until live-verified and reachable. New/visibly changed screens wait for nachi approval of a standalone prototype, and remain unreachable or unchanged. Unfinished implementations stay off integration. Evidence and blockers will be updated here and in the draft PR after meaningful steps.
