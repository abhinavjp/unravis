# External workstream 2: progress board

Executor: `external-2`. Integration branch: `external2/integration` (from `origin/develop`). Draft PR into `develop`: "External workstream 2".
Brief: owner allocation in `docs/backlog/groom/allocation.json` (reservations `h2-*` in `docs/factory/reservations.json`). Due Monday 21 December 2026.

## Environment (read this before trusting any evidence below)
- Built and tested in a **Linux cloud container**, not Windows. Every Windows-only check is "not run" here; Windows items stay open, each with the command nachi can run on a real PC.
- No Playwright browser can be downloaded in this container (`PLAYWRIGHT_DOWNLOAD_HOST` is blocked, `/opt/pw-browsers` is empty), so Playwright specs are written but **not run** here unless a later line says otherwise.
- `gh` reaches GitHub through REST only (GraphQL is refused); `docs/backlog/groom/pick.mjs` was run through a local shim that maps `gh pr list` to the REST pulls list.

## Reservation gate
`node tools/factory/factory.mjs reserve list` on `origin/develop` a0869d6 (16 Dec 2026, after PR #1155 merged) lists all 17 ids as `external-2`: passed.

## Baseline
`bash tools/ci/prepush.sh` on the first commit of this branch (this file only): see the PR body.

## Items (17 Dec 2026)
Integrated means merged with `--no-ff` into `external2/integration`, where prepush says ready. Not one item is ticked `[x]`: nothing here is live-verified (no Windows, no live data, no browser).

| ID | Package | Status | Branch | Evidence | Next step |
|---|---|---|---|---|---|
| BL-AUD-083 | 3 Servers | integrated, not live-verified | external2/bl-aud-083 | prepush ready; Go and web tests; specs written, not run; servers-copy-progress 89% | nachi: wizard wording decision; Windows copy run |
| BL-AUD-084 | 3 Servers | integrated, not live-verified | external2/bl-aud-084 | prepush ready; servers-wizard 82% (minPct 80) | nachi: accept 82% (20 strings belong to BL-831, BL-734, later) |
| BL-830 | 3 Servers | integrated, not live-verified | external2/bl-830 | prepush ready; transport faked in tests | Windows run |
| SWP-1129-3 | 4 Data safety | integrated, not live-verified | external2/swp-1129-3 | prepush ready; security review done; listener check before PRELOGIN/TLS/LOGIN7 | nachi: Windows repro (see PR body) |
| BL-700 | 4 Data safety | integrated, not live-verified | external2/bl-700-standalone | prepush ready; no names or paths copied (pseudonym test) | Windows run |
| BL-AUD-061 | 5 Compat and parity | integrated, not live-verified | external2/bl-aud-061 | prepush ready; MCP contract 27 (develop took 25 and 26); server key is a keyed hash (HMAC, secret in the sealed file); CLI, MCP, routes; offer screen prototype waiting for approval | nachi: MongoDB 3.4 driver option; turn the hold on |
| BL-1057 | 5 Compat and parity | integrated as prototype only, blocked | external2/bl-1057 | prototype docs/prototypes/operation-table-twin waiting for approval | nachi: approve the prototype and tooltip wording |
| REACH-8 | Reserve 1 | integrated, specs not run | external2/reach-8 | 17 journey specs (tools/e2e/journeys), guard check-real-build-journeys green, type-checked | run on the installed rc (run-e2e.ps1 -Journeys) |
| BL-AUD-076 | 1 IIS charts | ready for review, blocked on attestation | external2/blackbox-ui | completeness ok; prepush fails only on the stale blackbox-status attestation; iislog 62% | re-attest; lane pickers BL-1002 P-08 not built |
| BL-AUD-077 | 1 IIS charts | ready for review, blocked on attestation | external2/blackbox-ui | as 076; iisqueue 75% | re-attest; units check BL-1003 P-03 |
| BL-AUD-078 | 2 Recorder setup | ready for review, blocked on attestation | external2/blackbox-ui | blackbox-check 96% | re-attest |
| BL-AUD-080 | 2 Recorder setup | ready for review, blocked on attestation | external2/blackbox-ui | recorder-connect 90% | re-attest; wording decisions |
| BL-AUD-081 | 2 Recorder setup | ready for review, blocked on attestation | external2/blackbox-ui | scheduled-cadence 89% | re-attest |
| FID-24 | 4 Data safety | ready for review, blocked on attestation | external2/blackbox-ui | security review done (SQL identifier escaping, NFKC refusals) | re-attest; neutral word for a refused name |
| BL-AUD-086 | Reserve 2 | partly built, blocked on attestation | external2/bl-aud-086 | doctor-journey 88% (minPct 88); web tests 5168 pass | nachi: owner-cited deviations for 12 preview strings; re-attest doctor-journey |
| BBMX-2 | Reserve 3 | partly built, blocked on attestation | external2/bbmx-2 | allow list 228 to 158, hooks only, no visible change | more batches; re-attest |

## Whole-diff review (17 Dec)
Two fresh reviewers read the integration diff and the Blackbox stack. Fixed: the AI docs no longer say a Mongo source stays closed (the hold is off), `sources mongo-versions accept` is listed as a command that changes something, the Mongo server key is an HMAC with a per-install secret (it was a plain hash that could be reversed), SQL login names keep a leading space or a trailing tab, newline or no-break space and are refused rather than trimmed (FID-24), the refused name sits in a bidi isolate, the Servers time chip no longer says "Estimating time" beside "Copy may be stuck", and the What's New notes were made honest. One finding (Windows SQL fetch tests) was checked and is wrong: the fake listener already sets a passing check.

## Blackbox screen stack (kept off integration)
Every Blackbox UI change makes `docs/prototypes/fidelity/blackbox-status.attest.json` stale, and renewing it needs the Playwright fidelity gate (a browser). The waiver in `docs/prototypes/waivers.json` was approved for PR 977 only, so it is not used. The screen items sit in one stack: `external2/blackbox-ui` (076, 077, 078, 080, 081, FID-24) then `external2/bl-aud-086` then `external2/bbmx-2`, so one re-attestation covers them all:
`node tools/prototypes/fidelity-gate.mjs --gate blackbox-status --out <dir>` and `--gate blackbox-doctor-journey`, review every pair, then `node tools/prototypes/attest.mjs --slug <slug> --report-dir <dir>`.
