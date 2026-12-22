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
| BL-AUD-076 | 1 IIS charts | integrated, browser-verified, not live-verified | external2/blackbox-ui, external2/blackbox-browser-fixes | bb-charts-iislog spec passes; screenshots checked (Site 12 shows why it cannot be read, What to record opens on the IIS row) | status attestation; wording done in BL-1218 |
| BL-AUD-077 | 1 IIS charts | integrated, browser-verified, not live-verified | as 076 | bb-charts-httpqueue spec passes; review fix: the machine card no longer says 0 for lines with no reading | status attestation |
| BL-AUD-078 | 2 Recorder setup | integrated, browser-verified, not live-verified | external2/blackbox-ui | blackbox-check 96%; specs pass | status attestation; badge words done in BL-1217 |
| BL-AUD-080 | 2 Recorder setup | integrated, browser-verified, not live-verified | external2/blackbox-ui | recorder-connect 90%; specs pass | status attestation |
| BL-AUD-081 | 2 Recorder setup | integrated, browser-verified, not live-verified | external2/blackbox-ui | scheduled-cadence 89%; specs pass | status attestation |
| FID-24 | 4 Data safety | integrated, browser-verified, not live-verified | external2/fid-24, external2/blackbox-ui | security review done (SQL identifier escaping, NFKC refusals); the approved status prototype carries the same refusal | status attestation; Windows run |
| BL-AUD-083 | 3 Servers | integrated, browser-verified, not live-verified | external2/bl-aud-083 | Go and web tests; servers specs pass on the runner; servers-copy-progress 89% | nachi: wizard wording; Windows copy run |
| BL-AUD-084 | 3 Servers | integrated, browser-verified, not live-verified; the 20 strings not built recorded with their owners (second PR) | external2/bl-aud-084, external2/bl-aud-084-drift | servers-wizard 82% (minPct 80); docs/prototypes/drift/servers-wizard-copy-progress.md | Owner-Cite cmsg_01DwkXosespyiK2P96Piv7XHASL5noKHKrfkpQJxG8RH96 (R3); left: a live check on a Salt master |
| BL-830 | 3 Servers | integrated, not live-verified | external2/bl-830 | transport faked in tests | Windows run |
| SWP-1129-3 | 4 Data safety | integrated, not live-verified | external2/swp-1129-3 | security review done; listener check before PRELOGIN/TLS/LOGIN7 | Windows repro (see PR body) |
| BL-700 | 4 Data safety | integrated, not live-verified | external2/bl-700-standalone | no names or paths copied (pseudonym test) | Windows run |
| BL-AUD-061 | 5 Compat and parity | integrated; offer screen built as drawn with the hold on (second PR), not live-verified | external2/bl-aud-061, external2/bl-aud-061-offer | MCP contract 29; server key is an HMAC; hold on in the app; Add a source offers Accept and open and Not now; unreadable versions named in the prototype words; source list line and same-driver notice; Go tests in internal/store, web tests, tools/e2e/specs/mongo-version-offer.spec.ts | Owner-Cite cmsg_01DwkXosespyiK2P96Piv7XHASL5noKHKrfkpQJxG8RH96 (R3); 3.4 reading is BL-1239 |
| BL-1057 | 5 Compat and parity | built, browser test written, not live-verified (second PR) | external2/bl-1057-tooltips | the approved prototype docs/prototypes/operation-table-twin with the owner's one change (ID is what unravis audit compare prints); the six column tooltips in OperationTable.svelte; tools/e2e/specs/operation-table-twin.spec.ts | Owner-Cite cmsg_01DwkXosespyiK2P96Piv7XHASL5noKHKrfkpQJxG8RH96 (R3) |
| REACH-8 | Reserve 1 | integrated, browser-verified on the demo | external2/reach-8 | journeys 14 passed, 11 skipped for live parts | run on the installed rc (run-e2e.ps1 -Journeys) |
| BBMX-2 | Reserve 3 | integrated, browser-verified, not live-verified | external2/bbmx-2, external2/bbmx-2-blackbox, external2/bbmx-2-wizard | allow list 228 to 16, data-* hooks only (a script strips the added attributes and compares with the parent: identical), 7 new specs; the 15 wizard entries left are in code the app never reaches, and "Add all computers" keeps its original entry | none |
| BL-1216 | Follow-up (R1) | integrated, browser-verified, not live-verified | external2/bl-1216 | sqlDenied replaces line and paragraph separators and isolate marks inside the isolate with U+FFFD; web test fails without the fix (22 of 23 before, 23 after); e2e step in blackbox-status-sql-grant-login | status attestation |
| BL-1217 | Follow-up (R1) | integrated, browser-verified, not live-verified | external2/bl-1217 | check badge says Works, Login refused or Cannot reach; web and e2e tests updated | status attestation |
| BL-1218 | Follow-up (R1) | integrated, browser-verified, not live-verified | external2/bl-1218 | "1 site has logging turned off" in the app and the IIS charts prototype | status attestation |
| BL-1219 | Follow-up (R1) | backlog item, not built here | none | guard for recorders older than rc.81; needs `internal/blackbox/catalogue.go`, which this workstream may not edit | after this PR merges |
| BL-1239 | Follow-up (R3) | backlog item added | external2/bl-aud-084-drift | design a way to read MongoDB 3.4 that keeps the driver's security fix, then a cost for the owner | Owner-Cite cmsg_01DwkXosespyiK2P96Piv7XHASL5noKHKrfkpQJxG8RH96 (R3) |
| BL-AUD-086 | Reserve 2 | built, kept out (reverted in 66d69d61b) | external2/bl-aud-086 | the owner asked why PR #1030 dropped the two Check this PC buttons (R3); answered 22 Dec with a recommendation to bring both back and add them to the status-screen prototype | owner: approve the recommendation |

## Fidelity attestation
`blackbox-status` covers 076, 077, 078, 080, 081 and FID-24. Its attestation was already stale on develop. The gate has about 11,000 states. There is no browser in the build container, so it runs on GitHub-hosted runners from vehicle branches that are never merged: `external2/fidelity-ci` (Linux), `external2/fidelity-ci-dev` (develop as it is, on Linux, as a control) and `external2/fidelity-ci-win` (Windows). Reports, summaries and the pictures are committed to `external2/evidence` under `runs/<run id>/`.

What the runs showed:
- Linux, at this branch (runs 50127282493 and 50148213367): 749 of 10,927 states fail, none missing. 705 differ by 1 or 2 8x8 blocks over the per-screen limits, and 44 are the list row, where the "Recording" pill wraps in a 433 px drawer with Linux fonts.
- Linux, develop's own attested tree (control run 50169990771): 746 fail in the same groups, and 734 failing states are the same states as ours. Our other 15 were missing in develop's run. So the Linux failures come from the runner's fonts, not from this branch. The per-screen limits were measured on Windows, and develop's attestation was made on Windows.
- Windows, at this branch (run 50171217638): 11,299 states, 86 fail, 206 missing; every Linux failure is gone. 82 fails are the recorder "What to record" form at 3 changed blocks, the clipped text under its sticky footer. That form has a measured limit of 5, but BL-AUD-076 added IIS request logs to its Recommended list, which changed the form's screen id from `...-catalogue-ser-...` to `...-catalogue-iis-...`, so the limit no longer applied. `picture-baselines.mjs` now names the form by its new id with the same limit (an existing entry renamed, not raised and not added; nachi to confirm). The other 4 are timing on the Redis form (a highlight ring not yet drawn, a list still loading), and the missing states are paths a busy runner did not replay.
- The web build rewrites the committed `web/dist` and `cmd/*/ui`, which made every earlier run report "built from a dirty tree". The Windows vehicle now builds the web files from the commit's sources, builds the demo app (which embeds `web/dist` at build time), then puts the committed generated files back, so the working tree is the commit and the run can be reused and attested. The app on screen is the fresh build of the commit's sources.

Line endings: the Windows runner checks git out with CRLF, so `attest.mjs` hashed the prototype file on disk as `21f2243e` while `check-fidelity-attest.mjs` hashes the git blob, `05b6136c` (review run 50298762384, not used). The Windows vehicle now runs `git config --global core.autocrlf false` before each checkout. A vehicle commit forces a full capture, and a recapture reuses the stored crawl of the prototype, so after one run left a control unreached (a 4 s fill timeout) the full capture was repeated on a new vehicle branch at the same commit, `external2/fidelity-ci-win3` (00cd375cd = integration 367e6baf4 plus the vehicle files).

Result (20 Dec 2026, after BBMX-2, BL-1216 to BL-1218 and the develop merges): the screen was captured from integration `7c5bc0039` (vehicle `external2/fidelity-ci-win10`, `bb914a337`). Full capture 50650299567: 10,939 states, all PASS, 0 missing, 0 uncovered, 0 caps, 0 tooling errors, built from a clean tree, on the first pass. The review ran in the same job (the vehicle now keeps the run on its runner and waits for the review, because the Actions cache dropped each 6 GB run within minutes, so the separate review runs 50646078529 and 50646458544 could not load clean run 50637842014): 53 sheets accepted as matches (402 verdicts), 10,537 structural under the review scope nachi approved on 5 Dec 2026, `--check-verdicts` and `attest.mjs` exit 0. The attestation has prototype `05b6136c` and built tree `6933ee11`. Before the review, the sheets were compared with the reviewed run 50511647211: the same entries, 81 pictures differ, none by more than 24 of 255 colour levels; the changed sheets were opened again and match. Replaced: the 19 Dec attestation (runs 50485198707, 50511647211, review 50519002898, built `64347238`). Runs on the way, not used: 50555019660 and its recaptures 50582059233 and 50586160702 (3 Redis states failed every time on a prototype picture stored without its 2 second highlight, and a recapture reuses stored prototype pictures), 50594108397 (2 prototype fields left unfilled at the 4 s limit with 8 workers; now 6). Evidence: `external2/evidence`, `runs/50650299567/`.

Earlier result (19 Dec, built `64347238`, now replaced): full capture 50485198707, recapture 50511647211, review 50519002898.

`blackbox-doctor-journey` keeps develop's attestation (af3a0cbb), because BL-AUD-086 is not in this PR.

## Whole-diff review (17 Dec)
Two fresh reviewers read the integration diff and the Blackbox stack. Fixed: the AI docs no longer say a Mongo source stays closed (the hold is off), `sources mongo-versions accept` is listed as a command that changes something, the Mongo server key is an HMAC with a per-install secret (it was a plain hash that could be reversed), SQL login names keep a leading space or a trailing tab, newline or no-break space and are refused rather than trimmed (FID-24), the refused name sits in a bidi isolate, the Servers time chip no longer says "Estimating time" beside "Copy may be stuck", and the What's New notes were made honest. One finding (Windows SQL fetch tests) was checked and is wrong: the fake listener already sets a passing check.

## Second whole-diff review (17 Dec, afternoon)
A fresh reviewer read the whole diff against develop: no high findings. Fixed: the 077 machine card claimed "All three lines stayed at 0" with one line read, a Windows line-end clipboard check, the picker folding while you type, and three BL-AUD-061 messages. Left as is: sqlfetchcert names the wrong reason for an IPv6 address it refuses (it still refuses).

## Third whole-diff review (18 Dec, after the develop merge)
A fresh reviewer read the whole diff at f0054dcfe: no high findings; rule checks clean. Fixed, each with a test that fails without the fix, outside the screen files: SWP-1129-3 `::1` was accepted as a target but could never pass the IPv4-only listener check, so it is now refused before connecting with a sentence that says to use `.` or `localhost` (`external2/swp-1129-3-ipv6`); BL-AUD-061 a seed list whose last host has no port failed `url.Parse` and was never remembered (`external2/bl-aud-061-seedlist`). Left for nachi, because the fix changes attested screen files: FID-24 strips only U+2066 to U+2069 from the isolated login name; BL-AUD-076 writes the collector `web.iislog`, which a recorder older than rc.81 refuses (`catalogue.go` is not ours to edit). Cosmetic, left: a misplaced doc comment in `web/src/lib/servers.ts`.

## Review of the two fixes (18 Dec, afternoon)
A fresh reviewer read the two fix commits. Fixed, each with a test that fails without the fix: `ThisPCServer` had stopped counting `::1` as this PC, so a health check of `::1` with trust on (its own driver, no listener check) was refused; a saved login on `::1` showed the general "settings are invalid" message; `0:0:0:0:0:0:0:1`, `::0001` and `[::1]` still reached the old listener error (`baf62883d`). `hostsOf` now splits the address the way the Go driver does, so an unescaped `?` or `#` in a password, which the driver accepts, no longer puts the user name into the host list (`77b016e10`).

## Develop merge (18 Dec)
Develop gained 11 commits, including BL-1205 (Redis credentials), which changed Blackbox status screen files and re-attested them on develop. Merged at `4bcac2b58`; one conflict in `tools/ci/tool-tests.txt`, both lines kept. The built screen hash is now `8af7bf24`, so the screen is captured again from that tree.

## Develop flake seen in prepush
`internal/setup.TestMachineInstallWritesTheRecordTheReaderTrusts` ("a replaced shared folder is trusted") failed once in prepush. Our diff does not touch `internal/setup` or `internal/datadir`. On clean develop `d4aac7f5c` it fails 34 of 1,500 runs, so it is a develop flake, not fixed here.

## Owner decisions (19 Dec 2026, cmsg_01DwkXosespyiK2P96Piv7XHXkoPxg4s97AT1yEUaWWLcD)
Approved: the IIS request log row in the status prototype (BL-AUD-076) and the SQL login grant in the No access guide (FID-24), both as built; this message is the `Owner-Cite` in the PR description. Approved as follow-ups, opened in `docs/BACKLOG.md`: BL-1216 (FID-24 login name display), BL-1217 (check badge words Works, Login refused, Cannot reach), BL-1218 ("1 site has logging turned off"), BL-1219 (guard for recorders older than rc.81). Each of the first three changes `blackbox-status` built files, so each needs a new capture and review of that gate. Not approved yet (asked again): the Servers wizard wording, sheet 46 and the picture-baselines rename.

## Owner decisions, second round (19 Dec 2026, cmsg_01DwkXosespyiK2P96Piv7XH8Mq77NZyRkKrRcZkNLW44y)
All five keep what is built. Servers (BL-AUD-083): the app's words for the quiet moment and the stuck moment, and one button name, "Resume the copy"; the copy-progress prototype's words are approved differences. Status sheet 46: the app keeps the server's real "Last read" time after a SQL fix (16:14) where the prototype shows the time of the fix (16:16); approved difference, and the sheet is reviewed with that note. `picture-baselines.mjs`: the What to record form keeps its tolerance of 5 under its new id.

## Develop merge (19 Dec)
Develop gained 21 commits, including the BL-1208 SQL hotfix, which changed status screen files and added a this-PC table that the page and the server must agree on. That table lists `[::1]` as not this PC, so SWP-1129-3 no longer counts a bracketed `[::1]` as the IPv6 loopback (`fc46b9e8d`). The status screen is captured again from the merged tree (see the Fidelity attestation result).

## Develop merge (19 Dec, afternoon)
Develop gained 75 more commits (`f7f7a6788`), including BL-1211 history. No status built file changed. Both sides had added one MCP tool at contract 27; develop's `blackbox_get_history` keeps 27 and `audit_get_mongo_versions` (BL-AUD-061) moved to contract 28, with 60 tools (and to 29 at the next merge). Generated files and goldens were rebuilt with the repo's update flags, not merged by hand. Merged at `6003070f1`.

## Night of 19 to 20 Dec
- Develop merged five more times (`08f88b2cb`, `5a61a2be5`, `5f5cc7e79`, `bebf36b0b`, `2924b855b`, then `c74b13599`); develop's rc.98 move notes sit before each `Test:` path so the completeness check still finds the tests. Develop took contract 28 for BL-1211, so `audit_get_mongo_versions` is now contract 29; goldens rebuilt with the update flags.
- BBMX-2 finished: 143 more controls carry `data-*` hooks and are pressed by the new specs `bbmx2-blackbox-{charts,connect,tools,lanes}`, `bbmx2-wizard`, `bbmx2-wizard-cards` and `bbmx2-connections-drawer`. The allow list went from 158 to 16 entries.
- BL-1216, BL-1217 and BL-1218 built and merged (see the table).
- RESCASE-05 (`case-resource.spec.ts`) also failed on develop (run 50556675648): the response body was read after the page had moved on. The spec now starts reading the body inside the response handler (`external2/rescase-05-flake`).
- Browser runs: full e2e on the vehicle (run 50555022429) 1,622 tests, 4 failed: BBMX-2z (rewritten), RESCASE-05 (fixed above) and two picture flakes, STORY-05 and UIFIX-13a, that passed on rerun 50556677176. Full e2e on the RESCASE branch (run 50559082542): only the two new BL-1216 steps failed, because the test card showed the generic line; fixed by giving it the rights reason. Targeted rerun 50562568253 (BL-1216, RESCASE-05, BBMX-2z): 4 tests, 0 failed.
- `release-scope` failed on develop from `3316f0ef1`: `docs/requirements/rc-scope.json` had no `rc.97` entry after the `v0.1.0-rc.96` tag, so every rule was hard. The release owner declared rc.97 on develop (`2924b855b`), where the check passes again; merged here.
- The local CI jobs `web-crlf` and `ci-tools` fail because the local runner overlays develop's `tools/ci` on a pull request whose commits are by `claude` (`internal/localci`, owned elsewhere): `impact-map.json` ends up in three versions and `git rm --cached` refuses, and the restored allow list fails `test-button-coverage`. Reported, not changed here.

