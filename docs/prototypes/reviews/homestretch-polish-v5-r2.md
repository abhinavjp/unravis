GOLDFISH REVIEW, round 2
Reviewer: claude-sonnet-5-5, effort: medium

Method note: the built-in browser refused the file URL, so I drove Chromium through Python Playwright and read rendered innerText plus 6 screenshots. I clicked every link, button, summary, chip and menu I found. I also visited every tab, three run pages and a made-up run id.

## Tasks
1. Partly: The big banner says "Not safe to ship", so the answer is no. The Releases row on the same screen says "rc.69 verified, stable unknown" in a calm style. I only found the contradiction by digging. The "master" link in the banner opens a run titled "Release 0.1.0-rc.69" showing "Failed: go-tests-2-3 failed at step 5… 6 failed". The release detail says "Checks on this release's commit: Failed · bd077e5 local". Yet the same release is marked "Verified" and "Live, verified". Nothing on screen says which of these wins. Stable is "unknown / Feed not reachable from this PC", so "done" cannot be confirmed for stable users.
2. Partly: Under "Needs you", "PR 493 go-tests-2-3 failed at Go - tests (shard 2 of 3)" plus a "Log" link tells me where. "Log" lands on a red line, "--- FAIL: TestRunHostWithSelectedTargetsRecordsCleanly". But the run page lists 5 failed jobs with two competing labels ("The cause named above" on go-tests, "Failed first" on linux-gates). Nothing tells me what to do. The only action text is "Local failed · GitHub passed". PR 485 says "dependabot needs permission to run checks." with no way to grant permission. I would have to guess.
3. Partly: On a run page, "The run, in order" shows numbered columns "1 Started first / 2 Started after the one before / 3 Started after the one before". It shows each job with a status and bar, and "Running · Step 4 · 0 s" on the live develop run. "4 Not started yet — 3 more jobs will start when these finish; names show once they start" tells me what is next, but not its names. The Overview has no step list at all, only "Running". Within a job, the steps appear only after expanding "Steps and log", and several give "The log could not be read. This step's log was not captured."

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Overview (first screen) | Y: "Homestretch / Unravis / Overview" | Y: "Not safe to ship" | P: PR 493 and PR 485 named. The banner says develop and master "last check failed" with no time, no job and no commit | N: only "Running" per branch, no steps | Y: no. But the green-looking "rc.69 verified" sits below it | P: "Log" links, but no "do this" |
| Run page, failed (PR 493) | Y: breadcrumb "Runs / Full CI · PR 493" | Y: "Failed: go-tests-2-3 failed at step 5…" | P: five red cards with five causes; two labels fight over which is first | Y: "The run, in order" | N: "5 failed / 7 passed" | N: "See the log" only; nothing about fixing |
| Run page, running (develop) | Y | Y: "2 of 12 jobs running, none failed yet, 26 min 32 s so far" | N/A | Y: "Running · Step 4" | P: "none failed yet" | N: no action, and the open log says "The log could not be read. This step's log was not captured." |
| Run page, passed (PR 492) | Y | Y: "Passed: all 4 jobs, 8 min 25 s." | N/A | Y | Y | N: nothing next |
| Run page, release run on master ("Release 0.1.0-rc.69") | Y | N: shows "Failed … 6 failed", opposite of Releases | Y: six cards | Y | N: contradicts "Verified" | N |
| Run page, dependabot (PR 485) | Y | Y: "app/dependabot is not in the allow-list of authors who may run code on this PC" | Y | Y: one step "_trust" | N | N: no way to allow it |
| Runs list | Y | P: 90 rows, many "Stopped" | P | N | N | P: filters and search work |
| Queue | Y | Y: "2 running · 0 waiting" | N/A | P | Y | P: "Pause the queue" and "Cancel" give "Prototype: nothing was changed." |
| Releases | Y | P: "rc.69 verified, stable unknown" | P | Y: Preflight to Verify | N | P: "How to promote to stable" shows a PowerShell command to run elsewhere |
| Machines | Y | P | N/A | N/A | P: contradicts Activity | P |
| Holds | Y | Y: "No hold is active. Promotion is allowed." | N/A | N/A | Y | Y: form |
| Activity | Y | P: a list of drains | N/A | N/A | N | N |

## Scan test
Takeaway in one sentence: Not safe to ship, two pull requests need attention, and two branch checks are running.
Scan or read: scan. The big red banner, two red rows and a Running/Running table carry the message.
Visual or wall of text: mostly visual. The heaviest block is the Main branches table plus the five collapsed lines below it. The Pushes bars (develop 16 bars, master 2) have no visible legend. The legend is only in a hover title.
Rough words on first screen: about 130 (128 counted).

## Findings
1. [blocker] [disconnected] Banner "Not safe to ship" vs Releases row "rc.69 verified" vs release run "Release 0.1.0-rc.69 … Failed" (reached from the banner's "master" link)
   Expected: one answer on whether the release is fine.
   What I saw / thought: Releases says "Verified" and "Live, verified". The release's run page says "6 failed". The release detail says "Checks on this release's commit: Failed · bd077e5".
   Why it lost me: Task 1 cannot be answered from the screen. I would ship or not by guessing.
2. [major] [wrong-signal] Overview, "Failing for" column in "Main branches"
   Expected: how long each branch has been failing.
   What I saw / thought: it is blank for both rows. Both rows say "Running" while the banner says "last check failed" with no time or job.
   Why it lost me: the column that should say how bad it is says nothing, and the "re-checking" state hides what failed.
3. [major] [disconnected] Overview, "Local checks: 18 agree, 9 disagree" then "See 9 disagreements"
   Expected: 9 rows.
   What I saw / thought: it opens Runs filtered to "5 of 90 loaded". The expanded section also shows "Only on GitHub 23 / Only on this PC 3", which add to neither number.
   Why it lost me: three numbers (9, 5, 26) that do not connect.
4. [major] [disconnected] Run page, failed (PR 493), "What failed" cards
   Expected: one starting point.
   What I saw / thought: go-tests carries "The cause named above" (there is nothing above it but the banner). linux-gates carries "Failed first". The build card is titled "Step 1 · Every gate passed" yet is Failed.
   Why it lost me: I cannot tell which of five reds to open. The build job name reads like good news.
5. [major] [no-next-step] Overview, "PR 485 dependabot needs permission to run checks." and its "Log"
   Expected: what to do and where.
   What I saw / thought: the Log shows only "app/dependabot is not in the allow-list of authors who may run code on this PC". There is no button or place to add it.
   Why it lost me: it is a "Needs you" item that I cannot act on.
6. [major] [dead-end] Run page, "Steps and log" at the bottom of the step list, link "Checkout log"
   Expected: the log of the step I am on.
   What I saw / thought: it leaves the failed step for a different view, "Getting the code / No steps recorded. The log could not be read. This step's log was not captured." Only "Next failed job" got me back.
   Why it lost me: the label says nothing about leaving the failure, and the page changed without warning.
7. [major] [dead-end] Run page, running develop, step 4 "go build cache restore"
   Expected: output of what is running.
   What I saw / thought: "The log could not be read. This step's log was not captured." Same message when I clicked job tile "web".
   Why it lost me: logs are the whole point and several are absent with no reason or next move.
8. [major] [disconnected] Machines "Online · Accepting runs" vs Activity "59 min ago Abhinav drained machine local"
   Expected: drained machine means not accepting.
   What I saw / thought: the newest Activity line is a drain with no later resume, yet the Machines card says it is accepting runs and 2 jobs run.
   Why it lost me: I cannot tell the machine's true state.
9. [major] [hidden-state] Queue, "Pause the queue", "Cancel", Releases "Check again"
   Expected: the screen to change or confirm.
   What I saw / thought: a toast "Prototype: nothing was changed." appears for a moment. "Check again" shows "Checking again…" and then never reports a result. The "stable channel unknown" state stays.
   Why it lost me: I could not tell whether I paused anything or whether stable was re-checked.
10. [major] [dead-end] Releases, "Release logs and details", tabs Steps/Tests/CI checks/Files/Changes/All logs
    Expected: content.
    What I saw / thought: "Could not read this: Not part of the prototype data." with a "Try again" button.
    Why it lost me: dead end and a leaked prototype message.
11. [major] [outside-knowledge] Releases, "How to promote to stable" and "How to withdraw"
    Expected: a button to do it.
    What I saw / thought: "Later A button here that runs it is not planned yet. Today you run it in PowerShell on this PC." Then `pwsh tools/release/Release.ps1 -Channel stable`. It also says "release lock", "signing passphrase", "feed", "control file".
    Why it lost me: I cannot act without knowing PowerShell and release tooling. "Later A button" reads as a typo.
12. [minor] [too-much-text] Same popover and the Queue "Queue order and commands" panel
    Expected: a short step list.
    What I saw / thought: five or six sentences each, several over 20 words. For example, "It builds the newest master commit that has green checks. That may be a newer commit than 0.1.0-rc.69; it only takes the version number from the rc."
    Why it lost me: a long paragraph where numbered steps or a collapsed "?" would do.
13. [minor] [disconnected] Overview "Needs you" PR 493 sub-line "Local failed · GitHub passed"
    Expected: to know whether to worry.
    What I saw / thought: the verdict is red but GitHub passed. The only explanation, "GitHub decides merges until 20 pull requests in a row agree", is inside the collapsed "Local checks".
    Why it lost me: the key fact for deciding is buried two clicks away.
14. [minor] [wrong-signal] Run page, step panel, and PR 493 job tile "go-tests (2/3)"
    Expected: matching times.
    What I saw / thought: "Failed after 12 min 49 s" in the card, "18 min 6 s" on the tile and in the step list. "go-race" shows "Failed after 6 min 10 s" and "30 min 33 s".
    Why it lost me: I do not know which time to trust, or what "after" means.
15. [minor] [jargon] Run page, step "Go build cache - where and which week", "Go build cache - save (master and develop pushes, once a week)", "go-tests-matrix.shard-3-2"
    Expected: plain step names.
    What I saw / thought: raw step and job names from a developer tool appear in plain-sentence banners, such as "go-tests-2-3 failed at step 5 Go - tests (shard 2 of 3)".
    Why it lost me: "shard", "baseline" and "race detector" mean nothing to me.
16. [minor] [wrong-signal] Run page, after clicking job tile "go-race"
    Expected: its steps to open.
    What I saw / thought: the page jumped to the top with no change. Clicking "web" opened web's steps far below at scroll 1165, with no marker.
    Why it lost me: a click with no visible effect, and a jump I did not see happen.
17. [minor] [hidden-state] Run page: the filter chips All / Failed / Running / Not started / Passed
    Expected: obvious feedback.
    What I saw / thought: they are not buttons to the screen reader (I could not find them by role). The active chip is dark. I could not tell what hiding the rest does.
    Why it lost me: I cannot say whether the list is filtered.
18. [minor] [hidden-state] Runs, Failed chip then search "493"
    Expected: a visible search box and "filtered" notice.
    What I saw / thought: the "/" key opened search. After I typed, the count said "3 of 90 loaded" and the filter Stopped stayed on, so I saw only stopped runs.
    Why it lost me: stacked filters are silent. The "/" is a bare slash glyph in the filter row.
19. [minor] [other] Releases, "Verification and timing" first step "Preflight 12:38 AM"
    Expected: a duration like the other six steps.
    What I saw / thought: a clock time. The note says "Bar width is time spent in each step. The darkest part is the slowest step."
    Why it lost me: one step in a row of durations shows a clock time.
20. [minor] [disconnected] Queue "Recently finished", PR 493 "5 min ago"
    Expected: finished 5 min ago.
    What I saw / thought: Runs says it started 38 min ago and took 32 min 49 s, so 5 min matches. But the same page's first row says "Queued 26 min ago" and the "Queued" value shifted from 25 to 26 as I clicked.
    Why it lost me: relative times drifting while I read.
21. [minor] [too-much-text] Run page "Steps and log" log header: "Errors 2 / Whole log / First error on line 58 / Go to line 58 / 4 passed steps hidden / Show passed steps / Click a line number to copy its link"
    Expected: one control per idea.
    What I saw / thought: "First error on line 58" plus a "Go to line 58" button plus the "Go to error" button plus an "e" key hint all do the same thing. "Errors 2" and the red lines are repeated. "4 passed steps hidden" repeats "Show passed steps".
    Why it lost me: repeats of what the layout already shows; icons or one button would do.
22. [minor] [jargon] Overview, nav "Holds 0"; Overview section "Local checks"; "Slots"; "Drain"; "Deny"; "Feed OK"
    Expected: a plain word.
    What I saw / thought: "Holds" has the subtitle "See or set temporary blocks on promotion from release candidate to stable." "Drain this machine" has "take a machine out of service without losing a job".
    Why it lost me: I would have to read a paragraph to learn each term.
23. [minor] [wrong-signal] Overview, "Pushes" bar chart
    Expected: a legend.
    What I saw / thought: orange/green/grey/blue bars with no key; "Recent pushes, oldest first. Green passed, orange failed, grey stopped, blue running." exists only as a hover title. Bar heights have no stated meaning (they are minutes).
    Why it lost me: the only chart cannot be read without a hover.
24. [minor] [other] Mobile 390 nav
    Expected: a labelled help control.
    What I saw / thought: the help control is a bare "?" that sits in the tab grid like a page tab. "Appearance" becomes an unlabelled palette icon.
    Why it lost me: it looks like a seventh tab.

## Balance
too wordy; the three worst places: (1) the "How to promote to stable" and "How to withdraw" popovers and the "Queue order and commands" panel; (2) the log header on the run page, with its duplicate "Go to error", "First error on line 58" and "Go to line"; (3) the Releases "All releases" table of 24 near-identical rows, 6 of which read "Not recorded here".

## Words I could not explain
shard (2 of 3): run page job names and banners
baseline / compared with the baseline: "Go - compare failures with the baseline"
race detector: go-race step name
Local failed · GitHub passed: PR 493 line
GitHub disagrees: Runs rows
Drain: Machines, Activity
Slots / slot 1 of 2: Machines, Queue
Holds: nav, Holds page
Feed / Feed OK / feed not reachable: Releases
rc / stable: Releases
Preflight, Tag, Sign, Publish, Verify: Releases timing
_trust: dependabot run step
allow-list of authors: PR 485
Latest per PR or branch: Runs toggle
covered by run on 09a60de: Runs, Stopped rows
Wrap, Checkout log: log panel
Skipped: step 6 (Go build cache save)
promote/09a60de: branch name for PR 493
Failed first / The cause named above: What failed cards

## Outside knowledge used
That red "Failed" on a PR with "GitHub passed" probably does not block merging. I knew a "push" means code arriving on a branch. I knew that "re-checking now" means another automated run has started. I understood "stable" versus "rc" as release channels and "promote" as moving a version between them. I knew PowerShell commands run in a terminal.
