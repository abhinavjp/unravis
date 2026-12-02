Cost: fresh Sonnet goldfish agent, 51 tool uses, ~169k tokens, ~11 min. File reviewed: homestretch-branch-runs-prototype.html (Runs screen with branch filter).

GOLDFISH REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: No clear verdict. The develop row shows a red "Failed / 7 h ago / Failing for 36 h 35 min", but beside it a blue "Re-checking / 1 min ago / Open latest run". The red banner says "A main branch failed its last full check ... develop: re-checking". So I can tell it is NOT confirmed fine and a new check is running. The develop Runs page says "The last full check failed 7 h ago. A new full check is running now." The running run says "2 of 12 jobs running, none failed yet". Nothing says "not known yet, check back at X", and nothing says whether this re-check is a retry of the failure or new work.
2. Partly: The master row says "Failed / 2 days ago / Failing for 39 h 11 min", with "go-race > 3 Go - race detector (compared with the baselines)" under it. "Open latest run" shows "go-race failed at step 3 ... process completed with exit code 1". "See the log" gives "The log could not be read. This prototype holds only a few real runs and logs." So I get which job and step but not why. There is no "what to do" text anywhere. The only action is to read a log that does not open. In the same place, the Releases summary says "rc.75 verified", which contradicts red master until I open a collapsed note.
3. Partly: Click the "develop" link in the banner or the table (or the develop row) and you land on "Runs on develop" (96 runs) with chips "All runs / develop / master". Click a row to look at one. To go back to everything, click the chip "All runs", the top tab "Runs", or the breadcrumb "Runs". It works. But most rows I opened (Fast gate rows, stopped rows, any PR link) land on "The run could not be read". On the run page, "Runs" in the breadcrumb goes to the unfiltered list, not back to develop only.

## Story test
(table of 11 screens; condensed here, see findings)
- Overview first screen: P where/what; "a main branch" while two are named; job-name sub-lines unclear; Checks bars no legend; develop red banner vs Re-checking unclear.
- Overview "Needs you": PR 563 "Local failed / GitHub passed" conflicts; "Log" link is a dead end.
- Runs on develop: Y where, Y what happened ("Running ... A new full check is running now."), P where it failed column, Y next action.
- Runs (all): "200 of 200 loaded (906 in all)" against tab "Runs 906".
- Run page failed: Y breadcrumb, Y failed banner and cards; "See the log" leads to the unreadable log.
- Run page "Steps and log": banner says package step 16, panel opens desktop-sidecar step 4; "Go to error (e)" shows nothing.
- Run page running: Y; no link to the earlier failed run.
- Run page Release 0.1.0-rc.75 (master): title says Release, Overview said Full CI; "See the log" fails.
- "The run could not be read": not clear what it is; only "See develop runs / See master runs".
- Queue: Y. Releases: P ("Feed not reachable from this PC").

## Scan test
Takeaway in one sentence: A red alert about a main branch, a table of two branches with red "Failed" and a blue "Re-checking", and a list of pull requests with one red and four green.
Scan or read: scan for the red banner and the icons. Read for what to do, why, and which branch is OK.
Visual or wall of text: mostly visual with a short text list. Heaviest text is the banner sentence "develop: re-checking; master failed 2 days ago (Go - race detector (compared with the baselines))" and the long job names.
Rough words on first screen: about 230 visible (293 on the whole page)

## Findings
1. [blocker] [dead-end] Overview, "Needs you" row, link "Log": opens "The run could not be read. This prototype holds only a few real runs and logs. The real app opens every one." The one action under "Needs you" goes nowhere.
2. [blocker] [dead-end] "See the log" on every failed card (develop and master run pages): "The log could not be read." Task 2 stops at "process completed with exit code 1".
3. [blocker] [dead-end] PR links (PR 563, 565, 566), Fast gate rows and stopped rows on the Runs pages: "The run could not be read ..." with only "See develop runs / See master runs". Not clear which links are real.
4. [major] [no-next-step] Overview banner "A main branch failed its last full check" and the master row: nothing says who fixes it, whether to wait, or what the person does.
5. [major] [wrong-signal] develop row: red "Failed" beside blue "Re-checking". "Open latest run" opens the new running run (commit db254b8), not the failed one (commit d41da41) the red row describes.
6. [major] [disconnected] Run page for develop: banner says "package ... step 16", "What failed" card marks package "Named in the banner" and desktop-sidecar "Failed first", "Steps and log" opens on "desktop-sidecar (windows-2025) - Step 4". Three answers to "where is the problem".
7. [major] [hidden-state] Runs checkbox "Latest per PR or branch": on develop it cuts 96 to "All 2 / Failed 0 / Running 2" and the banner changes to "A new check is running now. It has not finished." The failure vanishes and nothing says failed runs are hidden.
8. [major] [jargon] Overview "Checks" column (small coloured bars), no label or legend.
9. [major] [jargon] Row text "package > 16 Screenshots - tests of the tools themselves" and "go-race > 3 Go - race detector (compared with the baselines)": job > step number is encoded.
10. [major] [too-much-text] Overview banner second line is a run-on sentence with nested brackets that repeats the table below.
11. [major] [wrong-signal] Overview, master row "Failed" vs Releases summary "rc.75 verified"; the explanation is inside a collapsed section at the bottom.
12. [major] [disconnected] Runs page counts: top tab "Runs 906" vs "200 of 200 loaded (906 in all)" and filters "All 200"; "Failed 62" is not the real total.
13. [major] [hidden-state] Run-page "See the log" button: the page scrolls about 1,000 px to "Steps and log" with no sign at the top; "Go to error (e)" showed no visible effect.
14. [major] [outside-knowledge] Terms "race detector", "baselines", "exit code 1", "windows-2025", "Pipe security tests": no one-line meaning.
15. [minor] [disconnected] Run-page "The run, in order": group heading "2 Started after the one before" for a group of ten parallel jobs.
16. [minor] [jargon] Run-page card "build - Step 1 - Every gate passed - Failed after <1 s": a step called "Every gate passed" shown as failed.
17. [minor] [other] Run-page filter chips "Running" and "Not started" when empty: "No jobs match." in all three groups, "Steps and log" body goes blank, chips have no counts.
18. [minor] [wrong-signal] Runs-row "..." menu: "Re-run failed job", "Re-run all jobs" look normal; toast "Later, not in the first release. Re-run needs write actions built first." "Copy link to this run" showed "Could not copy."
19. [minor] [wrong-signal] Overview "Needs you" row "PR 563 ... Local failed - GitHub passed": GitHub passed, so unclear whether it matters; "GitHub agrees?" column has no help text.
20. [minor] [other] Machines page "Disk: 65.5515251159668 GB free".
21. [minor] [too-much-text] Overview bottom summaries repeat "2 running, 1 waiting" three times.
22. [minor] [disconnected] Run page title "Release 0.1.0-rc.75" for the master run, while Overview and Runs show "Full CI".
23. [minor] [other] Mobile 390x844: tab row wraps, "Checks" column and "Updated just now" disappear.
24. [minor] [other] Runs page chips "All runs" (underlined link) vs "develop" (pill) vs "master" (underlined link); the filter tag "Branch: develop x" duplicates the active chip.

## Balance
too wordy. Worst places: (1) the banner second line; (2) the long job/step phrases repeated in the banner, "Needs you" and the table; (3) the collapsed summaries at the bottom of Overview and the Runs-page banner lines.

## Words I could not explain
Full CI, Fast gate, full check, Re-checking, Idle, Needs you, GitHub agrees?, Checks (bar chart), local, slot, package / go-race / desktop-sidecar / linux-gates / build / changes / web (job names), the > in "package > 16 ...", compared with the baselines, Named in the banner / Failed first, Started after the one before, Waited, Latest per PR or branch, Verified / stable / rc channel / Feed OK, Hold / Promote, Skipped, exit code 1, BL-301, BL-302, icacls, Pipe security tests, write actions, advisory, Recommended 16.

## Outside knowledge used
Branch = line of work, master is the main one; CI = automatic testing, PR = proposed change; exit code 1 = failure, race detector = testing tool; coloured bars guessed as recent runs; "local" guessed as the PC that runs checks; commit hashes identify a version; "Re-checking" guessed as a new run on a newer commit.
