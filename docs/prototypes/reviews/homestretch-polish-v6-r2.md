GOLDFISH REVIEW, round 2
Reviewer: claude-sonnet-5-5, effort: medium

Method note: I looked only at the rendered page. Every tab, button, drawer, dialog and expander was clicked. I saw one data state only (main branch failing, 2 jobs running, 0 waiting). No state switcher exists. Typing a page address directly gave "No such page. Back to the overview."; only clicking in worked. 7 screenshots used.

## Tasks
1. Partly: The red banner says "A main branch is failing" with "develop: re-checking; master: re-checking", so I lean to "no", but nothing says "do not ship" or "safe to ship". "rc.69 verified, stable unknown, read just now" muddies it. Releases page: rc channel "0.1.0-rc.69 Verified", but its details say "Code checks on this commit (separate from the release smoke test): Failed · bd077e5". The promote help says it "builds the newest master commit that has green checks. That may be a newer commit than 0.1.0-rc.69". I could not tell what "ship a new version" means here (promote? build?), or whether the failure blocks it. Holds page: "No hold is active. ... Other conditions can still block Promote." (which ones are not named).
2. Partly: Overview "Needs you": "PR 493 go-tests-2-3 failed at Go - tests (shard 2 of 3)" and "Local failed · GitHub passed". Clicking Log leads to a run page with the red line "--- FAIL: TestRunHostWithSelectedTargetsRecordsCleanly (5.72s)" and "First error on line 58". So what and where: yes. What to do: no. No step says what to do. "Retry" exists on the Queue page, but the Runs page buttons say "Not available yet" on hover. PR 485 says "dependabot needs permission to run checks." with only "Log"; the log says "app/dependabot is not in the allow-list of authors who may run code on this PC". No way to grant permission is shown. The failure banner on the PR 493 run page names one job while "5 failed" are listed.
3. Yes: Queue page: "2 running · 0 waiting". "push develop ... Running on local, slot 1 of 2, started 27 min ago. Waited 19 min 34 s · running 26 min 31 s". "push master ... slot 2 of 2 ... running 4 min 31 s". Nothing is waiting, so I never saw what a waiting job looks like. "Waited" next to "running" is easy to read as two durations of the same thing.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Overview (first screen) | P: product name, project "Unravis", tab "Overview"; "Homestretch" never explained | P: "A main branch is failing", but both branches say "re-checking" | P: "Needs you" lists PR 493 and PR 485; headline names neither branch | N: no steps on this screen | N: red headline, yet rows say "Running" and "failed 27 min ago" | P: "Log" links; no instruction for the main-branch failure |
| Overview, sections opened (Pull requests, Releases, Local checks, Machines, Queue) | P | P: counts only; "18 agree, 9 disagree" | N: "See 9 disagreements" opens a list of 5 | N | N | P: "See 9 disagreements" |
| Runs list | Y: "Runs", filter chips, table | P: rows say Failed/Passed/Stopped | Y: "Where it failed" column | N | N | P: "Open it for the log" |
| Run page, failed (PR 493) | Y: breadcrumb "Runs / Full CI · PR 493" | Y: "Failed: go-tests-2-3 failed at step 5..." | Y: "What failed" cards and a red log line | Y: "The run, in order" (1, 2, 3 groups) | N: "5 failed ... 7 passed" | P: "See the log"; no fix or retry action on this page |
| Run page, running (develop) | Y | P: "2 of 12 jobs running, none failed yet, 26 min 31 s so far" | N/A | Y: groups 1 to 4 and "3 more jobs will start when these finish" | P: "none failed yet" | N: nothing to do but wait; no estimate |
| Run page, PR 485 (trust failure) | Y | Y: "_trust failed at step 1 _trust" | Y | P: one step, named "_trust" | N | N: no way to allow the author |
| Run page, stopped run (click a Stopped row) | N | N: "The run could not be read. This run is not part of the prototype data." | N | N | N | N |
| Queue | Y: "Queue", "Now and next", "Recently finished" | Y: "2 running · 0 waiting" | Y: "Failed" rows with job and step | P | P | P: Cancel / Retry / Open run; no wording says which to use |
| Releases | P: "rc channel" and "stable channel" cards | P: "Verified" vs "unknown" | N: stable feed "not reachable from this PC" | P: promote steps are in a popup | N: "Verified" next to "Failed · bd077e5" | P: "Check again" (no visible result), "How to promote to stable" (text with a PowerShell command) |
| Machines | Y | Y: "Online", "Accepting runs", "2 running" | N/A | N | P: "Disk: ok" | P: "Rules and drain" opens a side panel |
| Machines side panel ("local") | P | N/A | N/A | N | N/A | P: "Drain this machine", "Deny" |
| Holds | Y | Y: "No hold is active." | N/A | N/A | Y | Y: form "Start a hold" |
| Activity | Y | P: a list of "drained machine local" | N/A | N | N: newest row says drained, Machines says "Accepting runs" | N |
| Appearance panel | Y | N/A | N/A | N/A | N/A | N: 20+ options |
| Project menu ("Unravis" button) | P | N/A | N/A | N/A | N/A | N: "All projects" does nothing when clicked |

## Scan test
Takeaway in one sentence: A red "main branch is failing" banner, two red items under "Needs you", two spinning "Running" rows and some folded sections; I could not tell if it is safe to do anything.
Scan or read: scan (partly). The headline, red icons, "Running" spinners and the collapsed rows work as shapes. After the headline I had to read.
Visual or wall of text: Mostly visual. The heaviest text blocks are the "Needs you" lines (for example "PR 493 go-tests-2-3 failed at Go - tests (shard 2 of 3)" plus "Local failed · GitHub passed") and the two one-line banner sentences. The run pages and the Releases popups are heavy; the promote popup is a six-sentence block.
Rough words on first screen: about 130 (the full page text is 128 words; about 120 of them are visible at 1440x900).

## Findings
1. [blocker] [no-next-step] Overview banner "A main branch is failing", subline "develop: re-checking; master: re-checking"
   Expected: Which branch is failing and what to do; a yes or no on whether anything may be released.
   What I saw / thought: Both branches say "re-checking". The table below shows "Running" next to "failed 27 min ago" and "failed 18 h ago". I do not know which is red now, or for how long.
   Why it lost me: The red headline and the soft words contradict each other, and the headline gives no action.
2. [major] [wrong-signal] Releases page, rc card "0.1.0-rc.69 Verified" vs. the details line "Code checks on this commit ... Failed · bd077e5"
   Expected: A green "Verified" means fine.
   What I saw / thought: Opening "Release logs and details" shows that the code checks on the same commit failed. The text explaining the difference is in brackets.
   Why it lost me: Two opposite signals for one version, and the bad one is hidden under a collapsed section.
3. [major] [no-next-step] Overview "Needs you" row "PR 485 dependabot needs permission to run checks." (and the run page "app/dependabot is not in the allow-list of authors who may run code on this PC")
   Expected: A button or instruction to give permission, or to ignore it.
   What I saw / thought: Only "Log". The log is one line repeating the sentence. Nothing says who or where to allow.
   Why it lost me: The item is in "Needs you" but I cannot do anything with it.
4. [major] [no-next-step] Run page for PR 493, "What failed" cards, and Overview "PR 493 ... Local failed · GitHub passed"
   Expected: Is this a real failure or a flaky one, and what do I press?
   What I saw / thought: The text says GitHub passed, but also that 5 jobs failed. The only action is "See the log". At the bottom: "This step failed in 6 of the last 10 finished runs of this workflow on this PC." I do not know what that implies.
   Why it lost me: The failure is described but not explained, and there is no action.
5. [major] [disconnected] Run page for PR 493: banner "go-tests-2-3 failed at step 5" vs. the card tag "Failed first" on "linux-gates"; the Overview says one failure while the page says "5 failed"
   Expected: One failure, or a clear order.
   What I saw / thought: The banner names the go-tests job ("Named in the banner"), the linux-gates card says "Failed first", and there are three other red cards.
   Why it lost me: I cannot tell which of the five is the real problem; "Named in the banner" is not an explanation.
6. [major] [dead-end] Run page for PR 493, card "linux-gates" button "See the log"
   Expected: A log.
   What I saw / thought: "The log could not be read. This step's log was not captured." This is the job tagged "Failed first".
   Why it lost me: The most suspect job has no log and no hint about what to do next.
7. [major] [dead-end] Runs list, clicking a row marked "Stopped" (for example "Fast gate · PR 490 ... the pull request is no longer open")
   Expected: A detail page.
   What I saw / thought: "The run could not be read. This run is not part of the prototype data."
   Why it lost me: Half of the 90 rows are Stopped and look clickable. The message is not for a first-time user.
8. [major] [dead-end] Releases page, "Release logs and details" tabs (Steps, Tests, CI checks, Files, Changes, All logs)
   Expected: Content.
   What I saw / thought: "Could not read this: Not part of the prototype data." plus "Try again". Same message on every tab.
   Why it lost me: The log section of the release is empty and "Try again" cannot help.
9. [major] [hidden-state] Releases page, stable card, button "Check again"
   Expected: A result.
   What I saw / thought: "Checking again…" appears for a moment and then the card is exactly as before ("unknown", "Feed not reachable from this PC"). Nothing says it finished or that nothing changed.
   Why it lost me: I cannot tell whether the click worked.
10. [major] [disconnected] Overview "Local checks 18 agree, 9 disagree" > "See 9 disagreements" > Runs list showing "5 of 90 loaded"; the same block also says "Only on GitHub 23 / Only on this PC 3"
    Expected: 9 items after "See 9 disagreements".
    What I saw / thought: 5 rows. The other numbers (23, 3) match nothing. The note says "GitHub decides merges until 20 pull requests in a row agree" without a count of how many agree in a row.
    Why it lost me: Three different numbers for one idea, and it is unclear whether "disagree" is bad or just advisory.
11. [major] [jargon] Throughout: "slot 1 of 2", "Machines", "drain", "Fast gate", "Full CI", "shard 2 of 3", "baseline", "allow-list", "head", "Push to develop", "promote", "feed"
    Expected: Plain words for a person who has never used a build tool.
    What I saw / thought: I understood none without knowing builds ("a newer head 09a60de6e4 arrived").
    Why it lost me: The names carry meaning I cannot guess; see "Words I could not explain".
12. [major] [disconnected] Queue "Cancel" dialog "Stop this running job?" vs. the buttons "Cancel" / "Yes, cancel it", the Runs page "Stopped", the Queue result "Cancelled", and the label "Replaced"
    Expected: One word for one outcome.
    What I saw / thought: Cancel, Stop, Stopped, Cancelled, Replaced all appear for jobs that did not finish. The Runs filter says "Stopped 50"; the Queue says "Cancelled" for the same rows.
    Why it lost me: I cannot tell whether "Stopped" is an error or a normal outcome.
13. [major] [disconnected] Machines side panel "Drain this machine" dialog: "To bring it back after that, start it again with unravis-ci serve." vs. "Machine details and commands": "unravis-ci machines resume local"
    Expected: One way to bring the machine back.
    What I saw / thought: Two different commands for coming back.
    Why it lost me: Wrong choice might leave the machine out of service; I need to type in a terminal that I do not know.
14. [major] [disconnected] Activity list: newest row "59 min ago Abhinav drained machine local" vs. Machines "Accepting runs"
    Expected: "Resumed" after "drained", or the machine shown as drained.
    What I saw / thought: The list says it was drained 59 minutes ago, and still shows "Online · Accepting runs · 2 running". A "resumed" row exists only for another day (and an unlabelled "Test and demo entries (9)" line is hidden).
    Why it lost me: I cannot tell the current machine state from the log.
15. [major] [outside-knowledge] Releases popups "How to promote to stable" / "How to withdraw": "pwsh tools/release/Release.ps1 -Channel stable", "Set-Control.ps1 -Channel rc -KeyFile <your key file> -Block 0.1.0-rc.69", "signing passphrase", "release lock", "control file"
    Expected: A button, or at least plain steps.
    What I saw / thought: "Later A button here that runs it is not planned yet. Today you run it in PowerShell on this PC." I would not know what PowerShell, a signing passphrase or a key file is.
    Why it lost me: The only way to release is a command line; there is no on-screen step list.
16. [minor] [wrong-signal] Header "Failed" red icon next to "Unravis" in the project button; header "2 running · 0 waiting" spinner
    Expected: The icon is just decoration.
    What I saw / thought: The icon is a state badge that repeats the banner, and the menu button looks like a project picker with a single project. Its "All projects" item does nothing when clicked.
    Why it lost me: It looks like a menu with choices but has none.
17. [minor] [jargon] Overview "Main branches" column "Pushes" (a row of small coloured bars)
    Expected: A legend or tooltip.
    What I saw / thought: About 20 small bars, green, orange, grey and blue. No label says what a bar is or what colours mean.
    Why it lost me: Looks like data but I cannot read it.
18. [minor] [hidden-state] Queue "Pause the queue" and Cancel > "Yes, cancel it" and Machines "Deny": the only response is the line "Prototype: nothing was changed." that appears after the click
    Expected: The state changes, or a clear message.
    What I saw / thought: Nothing changes; the message is a single line that is easy to miss, and I cannot tell where on the screen it appears.
    Why it lost me: The buttons look final. "Pause the queue" gives no confirm dialog and no word on what happens to the 2 running jobs.
19. [minor] [disconnected] Queue "Waited 19 min 34 s · running 26 min 31 s" and "Queued 46 min ago", Runs columns "Waited" / "Time" / "Started", Machines "Wait for a slot 0 s median", Runs footer "waited 0 s median"
    Expected: One clear meaning for "waited".
    What I saw / thought: A job waited 19 minutes while the footer says the median wait is 0 s. The Runs footer changes to "waited 5 s", "4 s" depending on the filter.
    Why it lost me: Waiting numbers conflict with "0 waiting".
20. [minor] [disconnected] Queue "Retry" vs. Runs page "Re-run failed job" / "Re-run all jobs" ("Not available yet. Re-run needs write actions built first.")
    Expected: The same action in the same state.
    What I saw / thought: Retry works (it opens "Run this job again?") on the Queue, but the same action is unavailable on the Runs page. The reason text says "write actions", which I do not understand.
    Why it lost me: I do not know which one to trust.
21. [minor] [too-much-text] Appearance panel: 4 styles, 3 colour modes, 8 fonts, 3 row spacings, "Copy settings", "Reset to default"
    Expected: A small panel.
    What I saw / thought: Over 20 choices with terms such as "Okabe-Ito based", "hairlines", "Editorial", "Ink". It is unrelated to my task.
    Why it lost me: Noise; the button sits in the main toolbar.
22. [minor] [too-much-text] Releases "How to promote to stable" popup (six sentences, one over 25 words: "It builds the newest master commit that has green checks. That may be a newer commit than 0.1.0-rc.69; it only takes the version number from the rc.")
    Expected: Short numbered steps.
    What I saw / thought: A wall of sentences, with a hint ("Later A button here ... not planned yet") that reads as part of the title.
    Why it lost me: Could be a short list of steps with a "?".
23. [minor] [wrong-signal] Run page card "build": "Step 1 · Every gate passed" with the red label "Failed"
    Expected: A step named "Every gate passed" to have passed.
    What I saw / thought: It is red and says "Failed after <1 s". It seems to be the last check that fails when earlier ones did.
    Why it lost me: The name says the opposite of the status.
24. [minor] [other] Run page "Failed after <1 s · Failed first" for linux-gates (a job that ran 15 min 4 s); Run page running: "go-tests (3/3) 16 s" in a run "26 min 31 s so far"
    Expected: Times that add up.
    What I saw / thought: Step time vs. job time are mixed under the same wording "Failed after".
    Why it lost me: Numbers that look wrong.
25. [minor] [hidden-state] Runs list "Latest per PR or branch" toggle
    Expected: Counts stay the same.
    What I saw / thought: Clicking it changes the address and every chip count (90 to 29, 18 to 5) with no sign that the list is now filtered, apart from the label itself.
    Why it lost me: The Failed count on Overview (2 failed) and Runs (18) disagree, and the toggle hides the reason.
26. [minor] [no-next-step] Overview rows "Pull requests", "Releases", "Local checks", "Machines", "Queue" (closed sections)
    Expected: To know what is inside.
    What I saw / thought: "Releases" shows no summary at all; the others show a count. Opening "Releases" shows only "rc 0.1.0-rc.69 Verified → stable Unknown".
    Why it lost me: The one place I need for question 1 has no summary and gives only "Unknown".
27. [minor] [wrong-signal] Header "?" (far right) and the mobile menu
    Expected: Help text.
    What I saw / thought: It opens only a keyboard shortcut list ("g then o Overview ...").
    Why it lost me: No real help is reachable. On a phone the "?" sits inside the tab row as a sixth item.
28. [minor] [no-next-step] Holds "Start the hold" with no reason typed
    Expected: A clear error.
    What I saw / thought: Only a hint line "Say why, in a few words. The reason is shown on the Overview while the hold is active." appeared; I could not tell it was an error.
    Why it lost me: The form gives no sign of failure.
29. [minor] [other] Direct web address to any page other than the first
    Expected: The page.
    What I saw / thought: "No such page. Back to the overview."
    Why it lost me: I cannot bookmark or share a run, which the buttons ("Copy link to this run") promise.

## Balance
too wordy; the three worst places: (1) the Releases popups ("How to promote to stable" / "How to withdraw") and the "Queue order and commands" block, which are text and commands; (2) the run page "What failed" cards, which repeat the banner, the step name and the same "process completed with exit code 1" five times; (3) the Overview "Needs you" lines plus the banner subline. The Appearance panel is large but not in my way.

## Words I could not explain
Homestretch: header, product name
Unravis: project name and brand
main branch / develop / master: Overview banner, "Main branches" table (which one is the real product?)
re-checking: banner
rc / rc channel / stable channel / feed / "Feed OK": Releases
promote / withdraw / "control file" / "release lock" / "signing passphrase": Releases popups
Verified vs. "Verification and timing": Releases
Needs you: Overview (needs me to do what?)
Pushes (bar chart): Overview table
Local failed · GitHub passed / "GitHub disagrees" / "Only on GitHub" / "advisory": Overview, Runs
Full CI / Fast gate: run names
shard 2 of 3 / go-tests-2-3 / linux-gates / go-race / desktop-sidecar / powershell-syntax / web / package / changes / build: job names
baseline / "compare failures with the baseline": step names
slot 1 of 2 / "2 of 2 slots busy": Queue, Machines
Normal (priority): Queue
Replaced / "covered by run on 09a60de" / "a newer head ... arrived": Queue, Runs
Drain / drained / Accepting runs / Disk: ok / Labels / "None reported": Machines
allow-list / "Allowed" / "Deny" / "Fit and permission are separate": Machines
Holds / "Hold": nav tab
"Command line" vs. "Claude" (Who / From column): Activity
"Test and demo entries (9)": Activity
"dependabot" / "_trust": Overview and run page
"Waited": Queue, Runs
Okabe-Ito, hairlines: Appearance

## Outside knowledge used
- That "develop" and "master" are code branches and that "master" is the one released.
- That "PR 493" is a pull request, that "shard 2 of 3" means the tests are split in parts, and that "exit code 1" means failure.
- That red job cards with the same text all come from one earlier failure.
- That "rc" means a pre-release and "stable" is the public one; that "promote" means copy the rc to stable.
- That a "feed" is where PCs fetch updates.
- That dependabot is an automatic bot and that "not in the allow-list" is a setting I would change somewhere else.
- That a "slot" is one job at a time on a PC, and what "drain" means.
- That unravis-ci and the pwsh commands are typed into a terminal; I would not know where.
- That "GitHub passed" is the website's own check and the "local" one is this computer's check.
