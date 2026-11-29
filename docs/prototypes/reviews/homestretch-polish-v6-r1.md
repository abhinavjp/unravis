GOLDFISH REVIEW, round 1
Reviewer: claude-sonnet-5-5, effort: medium

Method note: the built-in browser refused the file:/// URL. I used Playwright with Chromium, driven by script, and visited every page and state. I did not read the page source. Screenshots viewed: 8 (Overview 1440, Overview 390, Overview expanded, failed run page, running run page bottom, Overview dark with Appearance open, Holds after "Start the hold", the dark Appearance panel is counted in this).

## Tasks
1. No: "A main branch is failing" is the big red banner. Under it: "develop failed 27 min ago, re-checking; master failed 18 h ago, re-checking". The branch table shows both branches only as "Running", with an empty "Failing for" column. So I cannot say "fine". Also unclear: "rc.69 verified, stable unknown, read just now". Releases page: stable channel says "unknown / Feed not reachable from this PC / So which version stable users have is unknown here." Opening rc.69's details shows "Code checks on this commit (separate from the release smoke test): Failed · bd077e5 local". Missing: results of the two re-checks, the stable feed answer, and a plain "ready / not ready" verdict. "Holds 0" shows no block, but nothing says what a release needs. "How to promote to stable" says it builds "the newest master commit that has green checks", and I cannot see whether one exists.
2. Partly: "Needs you" says "PR 493 go-tests-2-3 failed at Go - tests (shard 2 of 3)", "Local failed · GitHub passed", and "PR 485 dependabot needs permission to run checks." Each has a "Log" link. Where: the PR 493 run page names the job go-tests (2/3), step 5, and shows "--- FAIL: TestRunHostWithSelectedTargetsRecordsCleanly (5.72s)". What to do: nothing on screen says. For PR 485 the log only repeats "app/dependabot is not in the allow-list of authors who may run code on this PC". For the failing main branches the banner links "develop" and "re-checking" go to different runs and never say what to do.
3. Partly: Queue page, "2 running · 0 waiting". Running: "push develop … slot 1 of 2, started 27 min ago. Waited 19 min 34 s · running 26 min 32 s" and "push master … slot 2 of 2, started 5 min ago. Waited 20 min 59 s · running 4 min 32 s". Nothing is waiting, so the premise "work is queued" is not true on screen. The numbers contradict the Machines page ("Wait for a slot: 0 s median") and the Runs footer ("waited 0 s median for a machine").

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Overview (landing) | P ("Homestretch", "Unravis", tab "Overview"; I did not know what Homestretch is for) | Y: "A main branch is failing" | P: branch names are links, but the table says "Running" not failed | N: no steps on this screen | N: red banner; but the table is not red | P: "Log" links on 2 rows; nothing says "do this" |
| Overview, sections opened | P | P | P | N | N | P |
| Runs | Y ("Find a check by branch, pull request or result.") | P: filter chips All 90 / Failed 18 / Running 2 / Passed 20 / Stopped 50 | P: "Where it failed" column | N | N | P: "Open it for the log" |
| Run page, failed (PR 493) | Y ("Runs / Full CI · PR 493") | Y: "Failed: go-tests-2-3 failed at step 5 …" | P: 5 failed jobs; "Named in the banner" vs "Failed first" | Y: "The run, in order" 1, 2, 3 | N | P: "See the log", "Go to error e", "Next failed job f" |
| Run page, failed (PR 485) | Y | Y: "_trust failed at step 1 _trust" | P: names "_trust" with no explanation | N | N | N |
| Run page, running (develop 7f9778a) | Y | Y: "2 of 12 jobs running, none failed yet, 26 min 30 s so far" | Y: none | P: columns 1 to 4, "3 more jobs will start" | P: "none failed yet" | N: nothing to do, and no word on whether it will finish |
| Run page, master (bd077e5) | P: titled "Release 0.1.0-rc.69" although the link said "master" | Y: 6 failed | P: 6 failed jobs | P | N | P |
| Run page, stopped (PR 490) | N | N: "The run could not be read. This run is not part of the prototype data." | N | N | N | N (dead end) |
| Queue | Y | P: "2 running · 0 waiting" | Y: none | P | P | P: "Cancel", "Retry", "Pause the queue" |
| Releases | Y | P: rc.69 Verified; stable unknown | P | P: Preflight, Tag, Build, Sign, Publish, Feed, Verify | N: stable unknown; commit checks Failed | P: "Check again" (nothing visible changes), "How to promote to stable" (PowerShell) |
| Release details, rc.69 | P | N: "Could not read this: Not part of the prototype data." | N | Y | N | P: "Try again" |
| Machines | Y | Y: local Online, Accepting runs, 2 running | N: none | Y | P: contradicts Activity | P: "Rules and drain" |
| Holds | Y | Y: "No hold is active." | N | N | Y | P: "Start the hold" form |
| Holds, after "Start the hold" | P | N: "Hold started. Promote is stopped…" together with "No hold is active." | N | N | N: contradictory | N |
| Activity | Y | P: only "drained machine local" rows | N | N | N | N: read-only, no next action |

## Scan test
Takeaway in one sentence: A red box says a main branch is failing, two PRs need me, both branches show "Running", and stable is unknown.
Scan or read: scan on the first screen, read on every other screen.
Visual or wall of text: First screen scans well (banner, red icons, a few headings). It turns into a wall of text once the sections are opened, and on the run page and Machines page. Heaviest block on the first screen: the banner's two lines, "develop failed 27 min ago, re-checking; master failed 18 h ago, re-checking" plus "rc.69 verified, stable unknown, read just now".
Rough words on first screen: 130 (nav and header included; about 700 with all sections opened)

## Findings
1. [major] [wrong-signal] Banner "A main branch is failing" against the "Main branches" table
   Expected: a failed branch shown as failed, with "Failing for" filled.
   What I saw / thought: both rows say "Running", the "Failing for" column is empty, and the "Pushes" bars have no legend.
   Why it lost me: I could not tell which branch is failing now, how long, or whether it is already fixed.
2. [blocker] [no-next-step] "Needs you" rows, "Log" links, and the PR 485 run page
   Expected: a single thing to do per row.
   What I saw / thought: only "Log". The PR 485 page says "_trust failed at step 1 _trust" and "not in the allow-list of authors who may run code on this PC". No word on who can add them or where.
   Why it lost me: "Needs you" implies an action, but I have none. I could not finish Task 2's "what do you do".
3. [major] [disconnected] Releases: rc.69 "Verified" against its own details
   Expected: a clear good or bad state.
   What I saw / thought: "Verified", but "Code checks on this commit (separate from the release smoke test): Failed · bd077e5 local". The master link in the banner opens a page titled "Release 0.1.0-rc.69".
   Why it lost me: "verified" and "failed" sit side by side. The banner line "rc.69 verified" reads as good news.
4. [major] [hidden-state] Holds, after "Start the hold"
   Expected: an active hold listed, with "Holds" in the top bar going from 0 to 1.
   What I saw / thought: a green "Hold started. Promote is stopped until the time shown below." above a green "No hold is active.", "Holds 0", and nothing listed.
   Why it lost me: I cannot tell whether I blocked a release.
5. [major] [disconnected] Waiting times across screens
   Expected: one answer to "how long did it wait".
   What I saw / thought: Queue "Waited 19 min 34 s" and "Waited 20 min 59 s" for running jobs. Machines "Wait for a slot 0 s median". Runs footer "waited 0 s median for a machine". Queue says "Queued 46 min ago" while the Overview says "Started 27 min ago". The Runs column "Time" is unlabelled (run time?).
   Why it lost me: the three screens disagree, and "0 waiting" sits next to a 20-minute wait.
6. [major] [dead-end] Release details ("Release logs and details" panel, tabs Steps / Tests / CI checks / Files / Changes / All logs) and the stopped run (PR 490 / "Stopped")
   Expected: logs or details.
   What I saw / thought: "Could not read this: Not part of the prototype data." and "The run could not be read. This run is not part of the prototype data." with "Try again".
   Why it lost me: the only detail I asked for is a dead end, and "Try again" cannot fix it.
7. [major] [disconnected] PR 493 run page, "What failed" cards
   Expected: one cause.
   What I saw / thought: 5 failed cards. go-tests (2/3) says "Named in the banner" and linux-gates says "Failed first". Banner says "go-tests-2-3", the card says "go-tests (2/3)", and the failure time is "12 min 49 s" in the card against "18 min 6 s" in the job.
   Why it lost me: which failure is the real one, and which is a knock-on?
8. [major] [wrong-signal] Activity against Machines
   Expected: the latest event matches the state.
   What I saw / thought: the newest row, "59 min ago Abhinav drained machine local" (4 drains in a row, last "resumed" a day ago), but Machines says "Online · Accepting runs". The "Why" column is empty. The chips say "Claude 11" and "Command line 4" but only 2 and 4 rows show, because 9 are hidden under "Test and demo entries (9) … Show". "Abhinav Claude" is confusing.
   Why it lost me: I do not know whether the machine is drained or accepting.
9. [major] [jargon] Words in the task paths (see list below)
   Expected: plain words.
   What I saw / thought: "slot 1 of 2", "shard 2 of 3", "go-tests-2-3", "linux-gates", "_trust", "allow-list", "drain", "promote", "rc", "stable", "feed", "baseline".
   Why it lost me: I could not explain half of the screen without outside knowledge.
10. [minor] [outside-knowledge] Releases, "How to promote to stable" / "How to withdraw"
    Expected: a button.
    What I saw / thought: "A button here that runs it is not planned yet. Today you run it in PowerShell on this PC." with a command and a key-file argument.
    Why it lost me: a goldfish cannot run PowerShell with a signing passphrase.
11. [minor] [hidden-state] Releases, "Check again"
    Expected: a result.
    What I saw / thought: "Checking again…" for about 4 s, then the same "Feed not reachable from this PC", with no time of the check.
    Why it lost me: I cannot tell whether it re-checked.
12. [minor] [hidden-state] Queue, "Pause the queue"
    Expected: a visible paused state.
    What I saw / thought: only "Prototype: nothing was changed.", nothing else changed.
    Why it lost me: the button seems to do nothing.
13. [minor] [wrong-signal] Overview expanded: "local" in each PR row is underlined like a link and goes to Machines. "2 running · 0 waiting" at top right is a link to Runs. "?" in the 390px nav row looks like a tab. The "Releases" section has no summary text where the others have one. In the project menu "All projects" is greyed with no reason other than a long sentence.
    Expected: plain labels where nothing is clickable.
    What I saw / thought: look-alike links and labels.
    Why it lost me: I clicked things that surprised me.
14. [minor] [too-much-text] Overview "Machines" and "Queue" sections repeat the same slots three times, ending "local, slot 1 of 2 · local, slot 2 of 2 · local: 2 of 2 slots busy" (could be one icon row or a "2/2" number).
    Expected: one mention.
    What I saw / thought: duplicates.
    Why it lost me: noise.
15. [minor] [wrong-signal] "Local checks 18 agree, 9 disagree" with a bar of grey segments and "Only on GitHub 23 / Only on this PC 3". "These checks are advisory. GitHub decides merges until 20 pull requests in a row agree." sits far from "Local failed · GitHub passed" on PR 493.
    Expected: a plain reading.
    What I saw / thought: the numbers do not add up (18+9 against 23+3).
    Why it lost me: I could not tell if PR 493 matters.
16. [minor] [too-much-text] Run page labels "1 Started first", "2 Started after the one before", "4 Not started yet — 3 more jobs will start when these finish; names show once they start" (the "4" is a column number, the text says 3).
    Expected: a plain order.
    What I saw / thought: wordy and confusing.
    Why it lost me: I cannot tell which number is a count.
17. [minor] [disconnected] Names differ between screens: Overview "PR 493 promote/09a60de", Queue "pr 493 into master", Runs "Full CI · PR 493". Queue calls non-running ends "Replaced" and "Cancelled", Runs calls them "Stopped". Runs "Stopped 50" of 90 is unexplained.
    Expected: one word.
    What I saw / thought: three words for the same thing.
    Why it lost me: I do not know if "Stopped" is bad.
18. [minor] [too-much-text] Appearance panel (14 style, colour, font and spacing choices, e.g. "A · Dense dev-tool", "Okabe-Ito based. Default") inside the top bar with no hint it is optional.
    Expected: a short menu.
    What I saw / thought: long list.
    Why it lost me: it hides the failures behind a panel in dark mode.
19. [minor] [other] The Overview "Started" column shows "27 min ago" while the run page shows an absolute time "Nov 28, 2026, 6:05:55 PM". "Updated just now" / "read just now" never show a time I can check.
    Expected: one time style.
    What I saw / thought: mixed.
    Why it lost me: minor friction.

## Balance
too wordy past the first screen. Three worst places: (1) the PR 493 run page, where the same failure appears in the banner, "What failed", "The run, in order" and "Steps and log"; (2) Machines and Releases how-to blocks (PowerShell, `unravis-ci` commands, long explanations); (3) Overview opened sections, which repeat slot and queue facts.

## Words I could not explain
Homestretch: top left, the name of the tool
rc / stable / channel / feed: Releases, Overview
Verified: Releases (verified by whom?)
promote / withdraw / hold: Releases, Holds
re-checking: banner (re-checking what?)
Pushes (bar chart): Main branches table
Failing for: Main branches table (empty)
shard / go-tests-2-3 / linux-gates / go-race / desktop-sidecar / _trust: run pages
allow-list: PR 485
slot 1 of 2: Queue, Machines
drain / Accepting runs: Machines, Activity
Local checks / disagree / advisory / Only on GitHub: Overview
baseline: run page
Replaced: Queue
unravis-ci: command boxes
Failed first / Named in the banner: run page cards

## Outside knowledge used
That a "push" means someone sent code to a branch; that develop and master are branches; that PR means pull request; that "rc" means release candidate and "stable" the final channel; that "GitHub" is the code host that also runs checks; that "slot" means one of two jobs a PC can run at once; that "shard" means a test split in parts; that dependabot is a bot that opens update PRs; what "drain" does; that "Failed after <1 s" at the last step is a roll-up job, not a cause.
