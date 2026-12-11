# Design gate: Blackbox "Check this PC" journey (v2)

File: docs/prototypes/blackbox-doctor-journey/index.html (Desktop copy: Unravis-Blackbox-Check-This-PC-journey.html). Research: docs/prototypes/research/blackbox-doctor-journey.md. Checklist: docs/prototypes/blackbox-doctor-journey/TESTING-CHECKLIST.md.

## Auto gate (tools/prototypes/precheck.mjs), final run
FAIL 0. first-screen words 79 (budget 120, guide closed by default), labels pass, sentences pass, overflow 1440 pass, console errors none, 14/14 clicks change state, no collisions. Warnings: empty-gap bands (rejected: a full-width shell backdrop), contrast skipped (axe not installed). Earlier run failed word budget and sentence length because the guide was open; fixed by closing it by default and shortening two sentences. 390px overflow passes too; phone layout is out of scope (desktop only) and was only checked for no overflow. Widths 1440, 1280, 1024 checked by screenshot (e-first-*, e-two-*): no horizontal scroll.

## Impeccable and slop pass (read-through)
Real tokens and fonts only, no gradient or glow, no emoji, one accent, flat 2 px radius, no confetti on success, no stat tiles invented. Rejected as slop: celebration screens, progress theatre (replaced the determinate bar with an indeterminate one).

## Round 1 (3 fresh Sonnet reviewers; replies saved unchanged r1-*.md)
| Finding | Persona | Result |
|---|---|---|
| Step 1 of Two problems had no command or help, no "When it worked" | all | Fixed: path to the port in Configuration Manager, "Not sure? Ask whoever runs SQL Server", "When it worked" |
| Copy ticked the step done | all | Fixed: neutral "Copied", tick reserved for the recheck |
| Run this for me failing looked like success | designer, clumsy | Fixed: "Windows ran it, but the change was refused. Nothing changed." plus Try again |
| "Fixed. Nothing wrong found" beside skipped checks | all | Fixed: "No problems found in what could be checked" / "Fixed. Everything that could be checked is fine", full-check block surfaced |
| Verdict bar scrolls away | designer | Fixed: sticky headline (verified, shot g-sticky.png) |
| No proof a recheck ran | designer, first-time | Fixed: "Checked just now" and "check N". Clock stays 14:32 by design (simulated real seconds): rejected further change |
| Fake determinate progress, 12 dead rows | designer | Fixed: indeterminate bar and one sentence |
| Rate limit lost the steps | clumsy | Fixed: steps shown under the error |
| Dead-end "Open the Blackbox screen" | clumsy | Fixed: opens the recorder card |
| Port box showed junk | clumsy | Fixed: input rewritten to digits; round 2 range 1-65535 |
| Run for me finishes after close | clumsy | Fixed: timer kept, toast "The command ran. Open the check to confirm." |
| Scenario switch with doctor open | clumsy | Fixed (harness) |
| Timeout shown in red | designer | Fixed: amber |
| "1 steps" | all | Fixed |
| How to open an admin window | first-time | Fixed: one line under Do this next |
| "Fine / Could not check" jargon, three phrases for one problem, banner wording | first-time | Rejected for this pass: wording comes from the real app and registry; listed for the build |
| Clipboard-blocked box shows the command twice | designer | Rejected: minor, intended select-by-hand fallback |
| Esc twice closes dialog then drawer | clumsy | Rejected: expected layered behaviour |
| Remote note clipped by dialog height | designer | Rejected: scrolls; minor |

## New requirement from nachi (SQL authentication and other options)
Read BlackboxSqlCollect.svelte, BlackboxStatusSqlSetup.svelte, blackboxConnectionCopy.ts, blackboxWholeCopy.ts, blackboxSql.ts, internal/server/blackbox_sqlsetup.go, internal/sqlconn, internal/sqlaccess/stored.go, BL-1089/BL-1090. Added the whole-connection form with the real labels and the two real sign-in choices, plus saved connections, Encrypt, Trust server certificate, Remember password, Database, Connection name. The "current logged-in Windows identity" choice does not exist for the recorder (service; backend refuses): recorded as decision D4, not added, nothing removed. Mongo and Redis forms are unchanged and not modelled.

## Round 2 (3 new fresh Sonnet reviewers; replies saved r2-*.md). No Blocker.
| Finding | Result |
|---|---|
| Port above 65535 accepted | Fixed (1-65535) |
| Success state lost "Done" after another Check again | Fixed (everBad flag) |
| Port box label unclear | Fixed: placeholder "number from step 1" |
| Windows prompt gave no hint | Fixed: "Windows is waiting for your answer. Choose Yes..." |
| "window named below" wording | Fixed: "the PowerShell window you opened" |
| Form buttons only at the bottom | Fixed: in the footer |
| Windows Authentication with empty server says refused | Rejected: real code ignores the server for Windows (this PC) |
| Form not preselecting saved connection / failure not shown | Deferred for the build: minor, form is a stand-in for the real component |
| Skipped checks box vs "Fixed" headline | Partly fixed (qualified headline); owner decision D2 |
| Done/Check again duplicate "Check again" in footer | Rejected: headline button is sticky now |

Stopped at two rounds. Nothing here is live-verified; all states are simulated.

# v2.1 (nachi feedback: consent-based actions, seamless SQL path)
Changes: skipped admin checks now have one consent button (simulated Windows prompt, results return in place, copy command only on decline or when approval is unavailable); every fix step the app can really do (start, folder via start, install, install-sql, enable-sql) shows the exact command, a consent line and "Ask Windows, then run it", Copy stays; SQL steps are one list that ticks itself via a quiet re-check every 10 s (simulated, in place, no screens, pauses while typing or hidden, stops on close); the grant is copy-only with a plain reason and a note for the SQL administrator. Real-code findings (internal/blackbox/thispc.go, cmd/unravis-blackbox/grant.go, internal/server/blackbox_doctor.go): the app can run Start, Install, SQL setup elevated through the approval helper; the grant is only ever printed; the doctor route runs un-elevated, so the elevated full check and a "re-check only these checks" mode are NEEDS-NEW-BACKEND; probe limiter is 30 per window.
Precheck (final): FAIL 0.
Round 3 (3 new fresh Sonnet reviewers on changed screens; replies r3-*.md). No Blocker. All three found the same Major: "Mark it done" on the grant gave a false tick and a dead end.
| Finding | Result |
|---|---|
| Grant marked done shows "The check saw it", list dead end | Fixed: acknowledgement is not a tick and does not count as done; step reopens with "SQL Server still refuses the recorder"; Undo link |
| "Mark it done" buried | Fixed: visible button "I ran it. Go on to the next step" |
| Grant jargon, no consequence stated | Fixed: plain line for whoever looks after SQL Server, "Until it is done, SQL is not recorded; everything else is" |
| Esc at the Windows prompt did not say declined | Fixed |
| Stale timer after scenario switch | Rejected: harness only |
Stopped after one round plus these fixes (verified with a scripted run: out-of-order run now ends with the reopened grant step).
