GOLDFISH REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: medium

## Tasks
1. Partly: The banner says "Not safe to ship", so I would say no, it is not fine. But the banner's reason is "develop: Go - compare failures with the baseline · master: Go - tests (shard 2 of 3)", while the Main branches table shows both branches as "Running" with an empty "Failing for" column. I could not tell whether the red is current or old. Releases says "rc.69 verified, stable unknown". Opening rc.69 (Releases > All releases > "Release logs and details") shows "rc channel · Live, verified" next to "Checks on this release's commit: Failed · bd077e5 local". That is a verified release whose checks failed, and nothing explains it. Stable: "Feed not reachable from this PC / So which version stable users have is unknown here."
2. Partly: Overview "Needs you" gives "PR 493 go-tests-2-3 failed at Go - tests (shard 2 of 3)". Log leads to the PR 493 run page, where "Steps and log" shows "--- FAIL: TestRunHostWithSelectedTargetsRecordsCleanly" at line 58. That answers what and where. What to do: nothing on screen says. The second item, "PR 485 dependabot needs permission to run checks.", has a Log link that opens "The run could not be read. This run is not part of the prototype data." No action is offered for either item.
3. Partly: On a run page, "The run, in order" gives numbered groups ("1 Ran first / 2 Then / 3 Then / 4 Waiting") and each job card shows Running or Passed. On the running develop run, "go-tests (3/3) Running · Step 4 · 0 s seen" and "desktop-sidecar (windows-2022) Running · Step 5" are running. What comes next is only "3 jobs not started"; the jobs are not named. Overview and the Runs list give no steps at all, only counts.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Overview (first screen) | Y: "Homestretch", "Unravis", tab "Overview" | P: "Not safe to ship", but both branches say "Running" | P: names develop and master steps, but those branches are running now | N: no steps, only counts | N: "Not safe to ship", yet "Failing for" is empty | P: only "Log" links, one of them a dead end |
| Run: Full CI · PR 493 (failed) | Y: breadcrumb "Runs / Full CI · PR 493" | Y: "Failed: go-tests-2-3 failed at step 5 Go - tests (shard 2 of 3)." | P: banner names go-tests-2-3, but the "First failure in this run" tag sits on linux-gates | Y: 12 job cards in 3 numbered groups | N: "5 failed, 7 passed" | P: "See the log" and "Go to error" exist; no fix action |
| Run: Full CI · develop (running) | Y | Y: "Running: 2 of 12 jobs running, none failed yet, 26 min 30 s so far." | N/A | P: the 3 upcoming jobs are not named | P: "none failed yet", but the banner on Overview says failed | P: nothing to do and no "wait" signal |
| Run: Full CI · develop 09a60de (old failed) | Y | Y | Y | Y | N | P |
| Run: Fast gate · develop (passed) | Y | Y: "3 jobs passed, 1 min 48 s." | N/A | Y | Y | N: no next step |
| Run: master 20261127-205641 (from the banner "master" link) | N | N: "The run could not be read. This run is not part of the prototype data." | N | N | N | N: dead end |
| Run step with log, build/Step 1 "Every gate passed" | P | P: "Failed", yet the step name says "Every gate passed" | P | P | N | N: "The log could not be read. This step's log was not captured." |
| Runs list | Y | P: 90 rows | P: "Where it failed" column | N | N | P: "Open it for the log", but 85 of 90 rows open a dead page |
| Queue | Y | Y: "2 running · 0 waiting" | N/A | P | Y | P: "Cancel" opens "Stop this running job?" |
| Releases | Y | P: rc "Verified", stable "unknown" | P: "Feed not reachable from this PC" | P: Preflight, Tag, Build, Sign, Publish, Feed, Verify | P: see the Task 1 contradiction | P: "Check again" shows "Checking again…" and then nothing; "How to promote" gives a PowerShell command |
| Machines | Y | Y: "local Online, 2 of 2 slots busy" | N/A | N/A | Y | P |
| Holds | Y | P: after "Start the hold" it says "Hold started. Promote is stopped until the time shown below." | P: below it still says "No hold is active. Promotion is allowed." | N/A | N: contradictory | N |
| Activity | Y | Y: "Abhinav drained machine local" | N/A | N/A | Y | N: read-only |

## Scan test
Takeaway in one sentence: A red "Not safe to ship" box, two failing PRs, two things running, and a tab bar with counts.
Scan or read: scan on Overview (big red banner, status icons, bars). Run pages are a mix. Runs and Activity are read.
Visual or wall of text: The Overview is visual. The heaviest blocks are the banner sub-line ("develop: Go - compare failures with the baseline · master: Go - tests (shard 2 of 3)") and the "Needs you" lines. The log pane, the Runs table and the Queue "Recently finished" list are walls of text.
Rough words on first screen: about 355 at 1440x900.

## Findings
1. [major] [disconnected] Banner "Not safe to ship" with sub-line "develop: … · master: …" (Overview)
   Expected: the reason to match what the branches below are doing.
   What I saw / thought: both branches show "Running" and "Failing for" is empty. The develop link opens an old failed run (09a60de), while the table row "develop 7f9778a" opens a different, running run. The master link opens "The run could not be read."
   Why it lost me: I cannot tell whether the failure is current, old, or already being retried.
2. [major] [wrong-signal] Releases, rc.69 detail: "rc channel · Live, verified" beside "Checks on this release's commit: Failed · bd077e5 local"
   Expected: one clear answer to "is this release fine".
   What I saw / thought: verified and failed shown together, and the Overview line "rc.69 verified" hides it.
   Why it lost me: Task 1 depends on this and the screen contradicts itself.
3. [major] [dead-end] Overview "Needs you", PR 485 "Log" link, and 85 of the 90 rows on the Runs list
   Expected: a log or run page.
   What I saw / thought: "The run could not be read. This run is not part of the prototype data." Only 5 runs open. The same message is shown for the master link in the banner.
   Why it lost me: the main call to action ("Open it for the log") fails most of the time, and the text blames "the prototype", which tells a user nothing.
4. [major] [no-next-step] Overview "Needs you" items and the run page "Failed:" banner
   Expected: one thing to do (retry, ask someone, open a fix).
   What I saw / thought: only "Log". "dependabot needs permission to run checks" has no way to give permission. The PR 493 run page has no Retry button; "Retry" exists only on the Queue page under "Recently finished".
   Why it lost me: the screen says "Needs you" but never says what I do.
5. [major] [disconnected] Run page PR 493: banner "go-tests-2-3 failed at step 5" vs the "First failure in this run" tag on linux-gates (Step 18)
   Expected: the same first failure.
   What I saw / thought: two different places named as the cause. The banner uses the id "go-tests-2-3" while the cards say "go-tests (2/3)". "5 failed" has no ranking of cause and effect.
   Why it lost me: "where exactly" had two answers.
6. [major] [hidden-state] Holds, "Start the hold" after typing a reason
   Expected: the page now shows an active hold.
   What I saw / thought: "Hold started. Promote is stopped until the time shown below." but the line "No hold is active. Promotion is allowed." is still there, no time is shown, and the nav "Holds 0" does not change.
   Why it lost me: I cannot tell whether I blocked promotion.
7. [major] [no-next-step] Run page, running state: "4 Waiting / 3 jobs not started"
   Expected: names of the jobs still to come.
   What I saw / thought: only a count. Task 3 asks what comes next.
   Why it lost me: I cannot see the plan.
8. [major] [disconnected] Overview "Local checks 18 agree, 9 disagree" > "See 9 disagreements"
   Expected: 9 rows.
   What I saw / thought: 5 rows (Runs filtered "GitHub disagrees"). One of them is a "Passed" run marked "GitHub disagrees" with no explanation of which side said what. Overview PR 493 says "Local failed · GitHub passed", and a "GitHub passed" PR can still be unsafe.
   Why it lost me: I cannot tell who is right, and "GitHub decides merges until 20 pull requests in a row agree." is a rule that needs outside knowledge.
9. [major] [too-much-text] Appearance panel (button "Appearance" top right)
   Expected: Light/Dark.
   What I saw / thought: 4 styles, 3 status colour sets, 8 font pairs, 3 row densities, "Copy settings", "Reset to default". The top bar already carries nine items.
   Why it lost me: it is a settings page in front of someone whose build just failed. Could be one Light/Dark switch plus a collapsed "more".
10. [minor] [wrong-signal] Run page "build" job: step "Step 1 · Every gate passed" shown as Failed
    Expected: a passed step name or a failing step name.
    What I saw / thought: a failed step called "Every gate passed". Its log says "The log could not be read. This step's log was not captured."
    Why it lost me: the name reads like a success while it is red.
11. [minor] [wrong-signal] Run page progress bars: passed jobs are grey on the running run and green on the failed run
    Expected: the same colour for "Passed".
    What I saw / thought: on "Full CI · develop" the top bar runs blue, grey, green, and the passed jobs' bars are grey.
    Why it lost me: colour meaning changes between pages.
12. [minor] [jargon] Run job cards "Running · Step 4 · 0 s seen"
    Expected: elapsed time.
    What I saw / thought: "0 s seen" on a job that is 13 s old.
    Why it lost me: I do not know what "seen" counts.
13. [minor] [jargon] Run page groups "1 Ran first / 2 Then / 3 Then / 4 Waiting" and "Last"
    Expected: to know whether jobs in one group run together or one after another.
    What I saw / thought: nothing says it.
    Why it lost me: I cannot tell order from parallel.
14. [minor] [wrong-signal] Releases "How to promote to stable" / "How to withdraw" each followed by "Later"
    Expected: a button that does it.
    What I saw / thought: they open a dialog saying "A button here that runs it is not planned yet. Today you run it in PowerShell on this PC." with a command. The word "Later" sits on the button as if it were a status.
    Why it lost me: looks like a snooze or a scheduler. A command in PowerShell needs outside knowledge.
15. [minor] [hidden-state] Releases "Check again"
    Expected: a result.
    What I saw / thought: "Checking again…" appears, then vanishes, and stable stays "unknown" with no message that it failed again.
    Why it lost me: I cannot tell if it worked.
16. [minor] [hidden-state] Queue "Pause the queue"
    Expected: the queue pauses and the screen says so.
    What I saw / thought: only "Prototype: nothing was changed." appears (also on Machines "Deny"). No paused state is shown, so a real user would not know the effect.
    Why it lost me: the real result of the button is never shown.
17. [minor] [disconnected] Overview "Main branches" "Started" column "27 min ago" vs Queue "Queued 46 min ago" vs run page time "Nov 28, 2026, 6:32:57 PM"
    Expected: one time.
    What I saw / thought: three clocks for one job. Runs list "Waited" and "Time" columns, e.g. "20 min 59 s" waited on a run that started 5 min ago.
    Why it lost me: I cannot tell which is the real start.
18. [minor] [jargon] Activity chips "Everyone / This screen 0 / Command line / Claude"
    Expected: to know who "This screen" is.
    What I saw / thought: "Everyone 15" but only 6 rows are visible; "Test and demo entries (9) … Show" is a hidden group, and the "Show" control would not click for me. Rows show "Abhinav" as "Who" with "Claude" as the source.
    Why it lost me: the count and the list do not match, and "Claude" as a source is not explained.
19. [minor] [too-much-text] Run page log pane: "Errors 2 / Whole log", "Wrap", "Go to error e", "Next failed job f", and the footer "This step failed in 6 of the last 10 finished runs of this workflow on this PC."
    Expected: the error and the line.
    What I saw / thought: keyboard letters as buttons, 4 icon-only buttons (Copy, Download, Full screen), "Copy the log" gave "Could not copy.". The "6 of the last 10" footer sits at the very bottom, far from the failure, and is the most useful sentence.
    Why it lost me: tools drown the answer.
20. [minor] [too-much-text] Overview banner sub-line and "Needs you" rows: "go-tests-2-3 failed at Go - tests (shard 2 of 3)", "Go - compare failures with the baseline"
    Expected: short words.
    What I saw / thought: step names are over-long and use internal ids ("go-tests-2-3", "linux-gates"); the Runs list prints "go-tests-matrix.shard-3-2 › 5 Go - tests (shard 2 of 3)".
    Why it lost me: codes instead of plain words. Could be "Tests, part 2 of 3 failed".
21. [minor] [outside-knowledge] Machines page "Who may build what / Fit and permission are separate. A machine needs the right labels…", "Drain", "slots", "allow-list of authors"
    Expected: plain words.
    What I saw / thought: "Drain local? It finishes the 2 jobs it is running, takes nothing new, then stops. To bring it back after that, start it again with unravis-ci serve." That is a command line.
    Why it lost me: needs terminal knowledge.
22. [minor] [wrong-signal] Overview "Pushes" bars (develop, master rows)
    Expected: a legend.
    What I saw / thought: orange, green, grey, blue bars with no label or hover meaning visible; clicking them does nothing.
    Why it lost me: I cannot tell what a bar is.
23. [minor] [dead-end] Run page job filter "Not started" and "Running" on a finished run
    Expected: disabled or explained.
    What I saw / thought: still selectable; one group shows "No jobs match." while failed jobs show in another group.
    Why it lost me: unclear whether the filter worked.
24. [minor] [disconnected] Run page for PR 493: header "Failed after 12 min 49 s" for the step vs job "18 min 6 s"; Runs list "Time 32 min 49 s"
    Expected: one duration.
    What I saw / thought: three different durations for one failed run, none labelled.
    Why it lost me: I cannot tell which is the real length.
25. [minor] [other] Nav "Runs 672" vs "90 of 90 loaded (672 in all)" and filter counts "Stopped 50"
    Expected: the number on the tab to match the list.
    What I saw / thought: the tab says 672 and the list says 90.
    Why it lost me: unclear what is hidden.

## Balance
too wordy; the three worst places: (1) the Appearance panel (settings overload), (2) the log toolbar and footers on the run page, (3) the explainer dialogs and "Queue order and commands" / "Machine details and commands" sections, which are full of command lines and rules ("Pull requests start before pushes. Scheduled runs follow pushes. Move to top puts a job ahead of everything waiting."). Overview is close to right, apart from the banner reason.

## Words I could not explain
Not safe to ship: Overview banner (what is the test for "safe"?)
Needs you: Overview section (needs me to do what?)
Local failed · GitHub passed: Overview and Runs
GitHub disagrees: Runs rows and filter chip
Local checks / agree / disagree: Overview section
baseline: "Go - compare failures with the baseline"
shard, slot, drain, hold, promote, withdraw: Queue, Machines, Holds, Releases
rc, stable, feed: Releases ("Feed not reachable from this PC")
Verified: Releases (verified by what?)
Latest per PR or branch: Runs checkbox
Fast gate / Full CI: Runs list
Waited: Runs column
0 s seen: run job cards
allow-list of authors: PR 485 reason
promote/09a60de, dependabot/...: PR names
Pushes: Overview column
This screen: Activity chip
Priority Normal: Queue
Replaced / Covered by run on 09a60de: Runs and Queue
Match my PC: Appearance
Okabe-Ito: Appearance

## Outside knowledge used
PR = pull request; branches (develop vs master); what a CI "shard" and a "race detector" are; "exit code 1" means failed; what "rc" means as a release candidate and "stable" as a final release; PowerShell commands and the "unravis-ci" tool; "dependabot" is a bot account; that a Log link should show log lines for a step; that "Drain" means stop taking new work.
