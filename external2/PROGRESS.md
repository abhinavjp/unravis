# External workstream 2: progress board

Executor: `external-2`. Integration branch: `external2/integration` (from `origin/develop`). Draft PR into `develop`: "External workstream 2".
Brief: owner allocation in `docs/backlog/groom/allocation.json` (reservations `h2-*` in `docs/factory/reservations.json`). Due Monday 21 December 2026.

## Environment (read this before trusting any evidence below)
- Built and tested in a **Linux cloud container**, not Windows. Every Windows-only check is "not run" here; Windows items stay open, each with the command nachi can run on a real PC.
- No Playwright browser can be downloaded in this container, so the browser work runs on GitHub-hosted Ubuntu runners instead: the workflow `.github/workflows/external2-fidelity.yml` on the branch `external2/fidelity-ci` (a vehicle that never goes to develop) builds the demo app, runs the specs and the fidelity gate, and commits screenshots, traces and reports to the branch `external2/evidence` under `runs/<run id>/`.
- `gh` reaches GitHub through REST only (GraphQL is refused); `docs/backlog/groom/pick.mjs` was run through a local shim that maps `gh pr list` to the REST pulls list.

## Reservation gate
`node tools/factory/factory.mjs reserve list` on `origin/develop` a0869d6 (16 Dec 2026, after PR #1155 merged) lists all 17 ids as `external-2`: passed.

## Baseline
`bash tools/ci/prepush.sh` on the first commit of this branch (this file only): see the PR body.

## Items (17 Dec 2026, afternoon)
Integrated means merged with `--no-ff` into `external2/integration`. Browser-verified means the Playwright specs passed on a GitHub runner against the demo app at the named run, and the screenshots were opened and checked by eye. Not one item is ticked `[x]`: nothing here is live-verified (no Windows PC, no live recorder data).

Specs at run 50050114836 (revision 7a8158260, the candidate before the review fixes): 210 passed, 0 failed, 2 skipped (BB-17 and BB-17a need a live recorder), KEEP-09 the known expected failure; journeys 14 passed, 11 skipped (each names the live part it needs). Run 50061976918 repeats them at the fixed revision.

| ID | Package | Status | Branch | Evidence | Next step |
|---|---|---|---|---|---|
| BL-AUD-076 | 1 IIS charts | integrated, browser-verified, not live-verified | external2/blackbox-ui, external2/blackbox-browser-fixes | bb-charts-iislog spec passes; screenshots checked (Site 12 shows why it cannot be read, What to record opens on the IIS row) | status attestation; nachi: "1 site has logging is turned off" wording |
| BL-AUD-077 | 1 IIS charts | integrated, browser-verified, not live-verified | as 076 | bb-charts-httpqueue spec passes; review fix: the machine card no longer says 0 for lines with no reading | status attestation |
| BL-AUD-078 | 2 Recorder setup | integrated, browser-verified, not live-verified | external2/blackbox-ui | blackbox-check 96%; specs pass | status attestation; nachi: Works or Passed |
| BL-AUD-080 | 2 Recorder setup | integrated, browser-verified, not live-verified | external2/blackbox-ui | recorder-connect 90%; specs pass | status attestation |
| BL-AUD-081 | 2 Recorder setup | integrated, browser-verified, not live-verified | external2/blackbox-ui | scheduled-cadence 89%; specs pass | status attestation |
| FID-24 | 4 Data safety | integrated, browser-verified, not live-verified | external2/fid-24, external2/blackbox-ui | security review done (SQL identifier escaping, NFKC refusals); the approved status prototype carries the same refusal | status attestation; Windows run |
| BL-AUD-083 | 3 Servers | integrated, browser-verified, not live-verified | external2/bl-aud-083 | Go and web tests; servers specs pass on the runner; servers-copy-progress 89% | nachi: wizard wording; Windows copy run |
| BL-AUD-084 | 3 Servers | integrated, browser-verified, not live-verified | external2/bl-aud-084 | servers-wizard 82% (minPct 80); spec clipboard check now Windows-safe | nachi: accept 82% (20 strings belong to BL-831, BL-734, later) |
| BL-830 | 3 Servers | integrated, not live-verified | external2/bl-830 | transport faked in tests | Windows run |
| SWP-1129-3 | 4 Data safety | integrated, not live-verified | external2/swp-1129-3 | security review done; listener check before PRELOGIN/TLS/LOGIN7 | Windows repro (see PR body) |
| BL-700 | 4 Data safety | integrated, not live-verified | external2/bl-700-standalone | no names or paths copied (pseudonym test) | Windows run |
| BL-AUD-061 | 5 Compat and parity | integrated, not live-verified | external2/bl-aud-061 | MCP contract 27; server key is an HMAC; review fixes: exit code 5 in help, the app's own reason for a failed accept, IPv6 heartbeat match | nachi: MongoDB 3.4 driver option; turn the hold on |
| BL-1057 | 5 Compat and parity | integrated as prototype only, blocked | external2/bl-1057 | prototype docs/prototypes/operation-table-twin waiting for approval | nachi: approve the prototype and tooltip wording |
| REACH-8 | Reserve 1 | integrated, browser-verified on the demo | external2/reach-8 | journeys 14 passed, 11 skipped for live parts | run on the installed rc (run-e2e.ps1 -Journeys) |
| BBMX-2 | Reserve 3 | integrated, partly built | external2/bbmx-2 | allow list 228 to 158, data-* hooks only, no visible change | more batches |
| BL-AUD-086 | Reserve 2 | built, kept out of this PR (reverted in 66d69d61b) | external2/bl-aud-086 | the doctor-journey prototype still has two doors that develop PR #1030 removed, so 253 of 1873 gate states fail at run 50030284139 | nachi: update the doctor-journey prototype or bring the doors back |

## Fidelity attestation
`blackbox-status` covers 076, 077, 078, 080, 081 and FID-24. Its attestation was already stale on develop d08fa3b2e. The gate has about 10,500 states, so it runs at 8 lanes on a hosted runner (run 50061976918, revision 80b948cbf, built tree 42154df1502d). Once a complete report exists, every pair is reviewed and `tools/prototypes/attest.mjs` writes the attestation here. `blackbox-doctor-journey` holds (af3a0cbb) because BL-AUD-086 is out.

Run 50061976918 finished complete: 10,825 states, 6,899 pass, 2,638 fail, 1,288 missing (full report and a grouped summary in `external2/evidence`, `runs/50107668924/blackbox-status-of-50061976918/`). Two groups are this PR's:
- 1,193 recorder setup states: the new IIS request log row (BL-AUD-076) and the Recommended preset that now includes it were not in the prototype. The prototype now has the row, word for word from `catalog.json`. This changes the approved prototype: nachi to confirm.
- The SQL No access line put U+2068/U+2069 round every login (FID-24). Now only a name with something other than printable ASCII is isolated, so a plain name reads as the prototype does; the hostile-name test stays.

The rest look like develop's own drift (for example "Adds 15 extra checks" against the prototype's 14, from a SQL check develop added). To prove it, the same gate runs on develop as it is (branch `external2/fidelity-develop`, never for merge), and the candidate is captured again (`external2/fidelity-ci`).


## Whole-diff review (17 Dec)
Two fresh reviewers read the integration diff and the Blackbox stack. Fixed: the AI docs no longer say a Mongo source stays closed (the hold is off), `sources mongo-versions accept` is listed as a command that changes something, the Mongo server key is an HMAC with a per-install secret (it was a plain hash that could be reversed), SQL login names keep a leading space or a trailing tab, newline or no-break space and are refused rather than trimmed (FID-24), the refused name sits in a bidi isolate, the Servers time chip no longer says "Estimating time" beside "Copy may be stuck", and the What's New notes were made honest. One finding (Windows SQL fetch tests) was checked and is wrong: the fake listener already sets a passing check.

## Second whole-diff review (17 Dec, afternoon)
A fresh reviewer read the whole diff against develop: no high findings. Fixed: the 077 machine card claimed "All three lines stayed at 0" with one line read, a Windows line-end clipboard check, the picker folding while you type, and three BL-AUD-061 messages. Left as is: sqlfetchcert names the wrong reason for an IPv6 address it refuses (it still refuses).
