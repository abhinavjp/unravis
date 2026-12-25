# Blackbox Open status: owner decisions on the gate report

Source: nachi, 5 Dec 2026 22:00 UTC, message `cmsg_0154i2a1DFEjyop1DCimMhQM8FzYR3D5dqB7ZuoSQxZmw2`, answering the wizard for build 0.1.0-rc.79+dev.ba8dba0c, gate run 29.
His closing line: "This build stays blocked until every line above is an APPROVE." The attestation is not committed and PR 693 is not merged until every line below is approved or fixed.

| Id | His answer | What happens | State |
|---|---|---|---|
| SCOPE | APPROVE: 7,025 states compared structurally only | `reviewScopeApproved = true` | approved |
| DEV-1 | APPROVE: keep the fold, update the prototype | `approved: true`; the prototype gets the fold (FID-8) | approved, prototype update open |
| DEV-7 | APPROVE | `approved: true` | approved |
| LIM-3 | APPROVE and add a backlog item: access-denied hint on the start step | `approved: true`; FID-6 | approved, FID-6 open |
| DEV-2 | REJECT: change the app to match the prototype | FID-9 | open |
| DEV-5 | REJECT: change the app | FID-9 | open |
| DEV-6 | REJECT: change the app | FID-9 | open |
| DEV-8 | REJECT: change the app | FID-10 (needs the query-text security review first) | open |
| DEV-12 | CUSTOM: OFF (not selected) must look different from not recording because of a problem; see how other cards do it | FID-11, prototype first | open |
| DEV-3, 4, 9, 10, 11, 13, 14, 15, 16, 17 | CUSTOM: research which side is right, Opus decides and judges | FID-12: decision memo, then fix | open |
| LIM-1 | REJECT: build it before release | FID-13 | open |
| LIM-4 | REJECT: add test support first | FID-14 | open |
| LIM-2, 5, 6, 7 | CUSTOM: Opus designs a deterministic plus AI way that is fast, accurate, cheap, no rework | FID-15 | open |

Order of work: rejected items and DEV-12 first, then the Opus judgments, then the LIM work.

## 6 Dec 2026 08:16 UTC: nachi's own approval (cmsg_0154i2a1DFEjyop1DCimMhQM5WrjxopvgLhaxZjACeVEY9)
"approved: DEV-18, DEV-13, LIM-2, Q1-Q6, the DEV-12 prototype, the multi-drive prototype. Build the multi-drive Disk space now. It extends the existing volume read, so it is not a new collector."
- DEV-18 approved. Opus-decided DEV-13 and LIM-2 stand. Rulings Q1 to Q6 stand.
- DEV-12 prototype approved: FID-11 is built. Multi-drive Disk space prototype approved: FID-22 is built, as an extension of the existing volume read (not a new collector).
- Both prototype copies are merged into the main prototype first, then built as UI + CLI + MCP + Code Mode.
- No rc is cut or enabled. The attestation is regenerated from the final gate run on the new build and the prototype. PR 693 is merged only when that gate is clean.

## 7 Dec 2026: final gate run on the merged tree
Full run 8 (10056 states, two phases) on the merged tree (develop with PRs 723 and 730-733 merged in): PASS 10056, FAIL 0, MISSING 0, UNREPRODUCIBLE 0, uncovered 0, caps 0, tooling errors 0, picture 7884 checked / 0 fail / 2172 skipped (those are covered by approved deviations). Structural result and the approved deviations accepted (scope: cmsg_0154i2a1DFEjyop1DCimMhQMQqjf64ept8P6or6MrgwK7d). Attestation regenerated. Strikes D-2026-12-04-1 and D-2026-12-06-1 closed. Run 7 died on a Windows local-port shortage (EADDRINUSE); the gate now retries a request up to six times before it counts as a tooling error.

## 7 Dec 2026: e2e specs brought up to the approved status screen
PR 693 merged with the Blackbox e2e specs still describing the old pop-up screen. Only `fast-build` is a required check, so the red e2e jobs did not stop the merge. The release completeness run (`check.mjs --mode release`) found it. Ten spec files were rewritten against the new status screen (no skips, no weakened assertions; the 9 LIVE cells stay skipped unless `BBMX_LIVE=1`, as designed), and every test title keeps its backlog ID. A fresh hub review (non-Codex lane) read the whole diff before merge.
- Cause of the slow fix: the Codex account ran out of credits mid-run; Claude Sonnet helpers finished the browser-bound work.
- Real app bug found by the click matrix (BBMX-1b/1c): the Blackbox drawer kept a transform from its slide-in animation (`animation ... both`), which made it the containing block for `position: fixed` stacked drawers, so the SQL editor opened off-screen once the list was scrolled. Fixed in `web/src/app.css` (`backwards` fill mode on `.connections-drawer`).
- Process check added: `tools/ci/check-fidelity-attest.mjs` now fails a PR that changes a registry screen's built files unless it also changes a file under `tools/e2e/specs/` or the PR body carries `specs-unchanged: <reason>`.

## 17 Dec 2026 08:14 UTC: owner approval of the 15-check status prototype (cmsg_01VVUHoHEyyvssnDwyqE3iAc7ayETLHTU6fxk9m3UN4z9H)
Decision D1-status, "Approve". Covers, in the owner's sheet: the 15th SQL check row ("Full blocking chain", in the app since rc.93); the Redis button for a Redis on another server, which warns instead of locking; the close button on copied-note panels; the Coverage button in the status banner and in the charts head; re-baselining the blackbox-status screen check for PRs 1161 and 1167. Excludes: the Coverage screen itself (approved 8 Dec, #814); the Coverage and chart contents in the file (stand-ins); any other change. D1b-label: "Rename the new one" (the other-server note button is "Copy a Redis security note").
- Promoted into `web/prototype/blackbox-status-charts-PROTOTYPE.html` on top of PR 1161's approved BL-1082 and BL-1083 edits. Diff checked against the scope: kept out are the BL-1085 "Next: check What to record, below." words, Escape on the save warning and the Escape handler on the case form's leave question (in the proposal file, not in the covers list). Kept as part of the unlock: the server field check (empty or with spaces), picking a saved Redis on another computer, the saved password dropped when the server changes, and "Use it for recording" for a Redis added on the New case Sources step on another computer.
- Strike D-2026-12-17-1 is closed in the same change as the re-attestation.

## 25 Dec 2026: the check command in the note for the server admin (BL-AUD-086)
Abhinav, 25 Dec 2026 07:51 UTC (cmsg_01DwkXosespyiK2P96Piv7XHJiFEh9xUoYPyXztNwcjZCi): "Add the check command", answering which way the note for another server's admin should go.
- The app's "Note for the server admin" now ends with three lines before "Thank you.": open PowerShell as administrator on that server, run `unravis-blackbox doctor`, and send what it prints. The prototype note does not have them. The same note is copied on this PC's SQL "Ask a SQL server admin" step.
- Windows run 51831639491 (11,133 states, built from 1b3845519 plus the vehicle files): 29 states failed, every one a state that pressed "Copy a note for the server admin", and in every one the only difference not already approved was those three lines (and, in 16 of them, the pixels of the note box that holds them). Checked offline against that run's report: the two new entries cover all 29 and change no other state.
- Recorded as DEV-29 (the three lines) and DEV-29b (the picture knock-on, only where DEV-29 applies) in `tools/prototypes/gates/blackbox-status/deviations.mjs`. The prototype is not changed.
