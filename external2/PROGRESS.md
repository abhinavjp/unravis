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
`blackbox-status` covers 076, 077, 078, 080, 081 and FID-24. Its attestation was already stale on develop. The gate has about 11,000 states. There is no browser in the build container, so it runs on GitHub-hosted runners from vehicle branches that are never merged: `external2/fidelity-ci` (Linux), `external2/fidelity-ci-dev` (develop as it is, on Linux, as a control) and `external2/fidelity-ci-win` (Windows). Reports, summaries and the pictures are committed to `external2/evidence` under `runs/<run id>/`.

What the runs showed:
- Linux, at this branch (runs 50127282493 and 50148213367): 749 of 10,927 states fail, none missing. 705 differ by 1 or 2 8x8 blocks over the per-screen limits, and 44 are the list row, where the "Recording" pill wraps in a 433 px drawer with Linux fonts.
- Linux, develop's own attested tree (control run 50169990771): 746 fail in the same groups, and 734 failing states are the same states as ours. Our other 15 were missing in develop's run. So the Linux failures come from the runner's fonts, not from this branch. The per-screen limits were measured on Windows, and develop's attestation was made on Windows.
- Windows, at this branch (run 50171217638): 11,299 states, 86 fail, 206 missing; every Linux failure is gone. 82 fails are the recorder "What to record" form at 3 changed blocks, the clipped text under its sticky footer. That form has a measured limit of 5, but BL-AUD-076 added IIS request logs to its Recommended list, which changed the form's screen id from `...-catalogue-ser-...` to `...-catalogue-iis-...`, so the limit no longer applied. `picture-baselines.mjs` now names the form by its new id with the same limit (an existing entry renamed, not raised and not added; nachi to confirm). The other 4 are timing on the Redis form (a highlight ring not yet drawn, a list still loading), and the missing states are paths a busy runner did not replay.
- The web build rewrites the committed `web/dist` and `cmd/*/ui`, which made every earlier run report "built from a dirty tree". The Windows vehicle now builds the web files from the commit's sources, builds the demo app (which embeds `web/dist` at build time), then puts the committed generated files back, so the working tree is the commit and the run can be reused and attested. The app on screen is the fresh build of the commit's sources.

Line endings: the Windows runner checks git out with CRLF, so `attest.mjs` hashed the prototype file on disk as `21f2243e` while `check-fidelity-attest.mjs` hashes the git blob, `05b6136c` (review run 50298762384, not used). The Windows vehicle now runs `git config --global core.autocrlf false` before each checkout. A vehicle commit forces a full capture, and a recapture reuses the stored crawl of the prototype, so after one run left a control unreached (a 4 s fill timeout) the full capture was repeated on a new vehicle branch at the same commit, `external2/fidelity-ci-win3` (00cd375cd = integration 367e6baf4 plus the vehicle files).

Result (18 Dec 2026): full capture 50341730355, then recaptures 50382964985 and 50397932658 of the states a busy lane did not reach (each was the Redis help tour opening after the gate's 1.5 s wait at dark 1440). Final report: 10,927 states, all PASS, 0 missing, 0 uncovered, 0 caps, 0 tooling errors, built from a clean tree. Review run 50410058976 on the runner: 52 sheets accepted as matches (373 verdicts), 10,554 structural verdicts under the review scope nachi approved on 5 Dec 2026, `--check-verdicts` exit 0, `attest.mjs` exit 0. The attestation has prototype `05b6136c` and built tree `8af7bf24`, the hashes of this branch. The review pictures were opened and compared with the prototype on 18 Dec 2026 (run 50218679081); this run has the same 224 pictures, 49 of them differing by at most 2 of 255 colour levels. Sheets 35 and 36 (LIM-3) and 46 ("Last read" 16:16 in the prototype against 16:14 in the app after a fix) were not accepted as matches; they carry structural verdicts. Evidence: `external2/evidence`, `runs/50397932658/` and `runs/50410058976/`.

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
Approved: the IIS request log row in the status prototype (BL-AUD-076) and the SQL login grant in the No access guide (FID-24), both as built; this message is the `Owner-Cite` in the PR description. Approved as follow-ups, opened in `docs/BACKLOG.md`: BL-1212 (FID-24 login name display), BL-1213 (check badge words Works, Login refused, Cannot reach), BL-1214 ("1 site has logging turned off"), BL-1215 (guard for recorders older than rc.81). Each of the first three changes `blackbox-status` built files, so each needs a new capture and review of that gate. Not approved yet (asked again): the Servers wizard wording, sheet 46 and the picture-baselines rename.
