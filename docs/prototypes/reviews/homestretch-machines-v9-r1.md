GOLDFISH REVIEW, round 1
Reviewer: GPT-6, effort: high

## Tasks

1. Partly: Machines says “local is not accepting new jobs. Release 0.1.0-rc.70 is running here. It resumes by itself when the release ends.” That tells me I can wait, but not what a release is or when it will end. In the hand-paused state, it says “Paused by hand with a pause file. Start accepting to remove it”; I cannot explain a pause file.
2. Partly: “Accept jobs now” opens “Accept jobs during the release?” It says checks will share the PC’s CPU, disk and network, the release will continue, and the choice lasts until the release ends or I stop accepting. Both slots are already busy, so I cannot tell when a waiting job will actually start.
3. Partly: In the accepting state, “Stop accepting” opens “Stop accepting new jobs?” It says running jobs finish and queued jobs wait until I start accepting again. The paused state offers “Start accepting.” The screen also says the choice covers “every machine on this PC,” which I cannot reconcile with “local” and “This PC.”

## Story test

Y = answered by the screen; P = partial or requires a guess; N = not answered. These cover the states I reached; I did not finish clicking every control or visiting every run and release state.

| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Overview, first landing | P: Homestretch, Unravis, Overview; their relationship is unexplained | P: Main branches passed, but local is waiting | P: “Needs you” points to local | N: No overall sequence | P: “Passed” and “Needs you” compete | Y: “See machine” |
| Machines: release running, via “See machine” | P: local is “This PC” | Y: It is not accepting new jobs during a release | Y: local; three jobs are waiting | P: Two jobs are running; their internal steps are absent | P: Online, but not accepting; disk unknown | Y: “Accept jobs now” |
| Machines: “Accept jobs during the release?”, via “Accept jobs now” | Y: Confirmation on Machines | P: A choice is pending | P: Shared resources are named, but their effect is not | N: No job sequence | P: Two slots are busy | Y: “Accept jobs now” or “Keep waiting” |
| Machines: paused by hand, via demo selector | P: local on Machines | P: A pause file prevents new jobs | P: local or the queue; relationship is unclear | P: Two running, three waiting | N: “Disk: unknown” and queue pause are unexplained | Y: “Start accepting” |
| Machines: accepting, via demo selector | P: local on Machines | P: It says “Accepting runs” while waiting entries say “local (paused)” | N: Conflicting status | P: Two running, three waiting | N: Conflicting status | Y: “Stop accepting” |
| Machines: “Stop accepting new jobs?”, via “Stop accepting” | Y: Confirmation on Machines | P: A choice is pending | P: Scope says every machine on this PC | P: Running jobs finish; queued jobs wait | P: Current work continues | Y: “Stop accepting” or “Keep accepting” |
| Machines: accepting during release, via demo selector | P: local on Machines | P: It says accepting by my choice; waiting entries say paused | N: Conflicting status | P: Two running; three waiting | N: Cannot reconcile the statuses | Y: “Wait for the release” |
| local settings, via “Rules and drain” | P: Settings for local | P: “Ready” and two busy slots are shown | P: No clear problem identified | N: No sequence | P: Ready, but the waiting list says paused in accepting states | Y: “Drain this machine” or “Deny” |
| Runs, via navigation | P: A list of checks for Unravis | P: Some passed, failed, stopped or are waiting | Y: “Where it failed” names a location | P: List gives outcomes, not the sequence within each run | N: Mixed results; meaning of overall “Passed” is unclear | Y: Open a run |
| Run unavailable, via a run link | P: Runs | N: “The run could not be read. This run is not part of the prototype data.” | P: The selected run cannot be read | N | N | N: No recovery action in the message |
| Queue, via navigation | P: Jobs for Unravis | Y: Two are running and three waiting | Y: Waiting rows point to local | P: “running first, then in the order they will start” | P: Work is waiting, but two jobs are running | Y: “See machine,” “Move to top,” or “Cancel” |
| Releases, via navigation | P: Versions in two channels | P: rc is verified; stable cannot be reached | Y: “stable channel” says “Feed not reachable from this PC” | N: Promotion and verification sequence is not visible initially | N: Stable users’ version is unknown | Y: “Check again” |
| Holds, via navigation | P: Temporary blocks on promotion | Y: “No hold is active” | P: Other conditions may still block promotion, but are unnamed | N | P: No hold, but promotion could still be blocked | Y: “Start the hold” |
| Activity, via navigation | P: A read-only record for this PC | P: Several drains and holds occurred | P: A refused hold has a reason, but its terms are technical | P: Times provide an approximate order | N: History alone does not establish current state | P: Filters are clickable; no action to resolve a problem is shown |

## Scan test

Takeaway in one sentence: Something passed, but local is not accepting jobs and there are running and waiting items.

Scan or read: read

Visual or wall of text: The large pass banner and section headings scan, but the rows require reading unfamiliar names and small labels. The heaviest block is the Pull requests table, especially its repeated status, identifier, author and branch text.

Rough words on first screen: 160

## Findings

1. [major] [wrong-signal] “Needs you” on Overview
   Expected: Something needs an action from me.
   What I saw / thought: The same line says “It resumes by itself when the release ends.”
   Why it lost me: I cannot tell whether waiting is sufficient or whether I am neglecting a required action.

2. [major] [disconnected] “Accepting runs” and “local (paused)” in “Waiting for this machine,” Machines accepting states
   Expected: One explanation of whether local can take work.
   What I saw / thought: The machine says it is accepting while each waiting item says local takes nothing new.
   Why it lost me: I cannot tell whether my request to accept work succeeded or why the jobs wait.

3. [major] [disconnected] “2 of 2 slots busy” beside “Accept jobs now,” Machines
   Expected: An explanation of whether the waiting jobs can start now.
   What I saw / thought: The action says “now,” but both slots are occupied.
   Why it lost me: I have to guess whether accepting means permitting future work or starting work immediately.

4. [major] [jargon] “Checks will share this PC’s CPU, disk and network with the release,” accept confirmation
   Expected: An understandable consequence of accepting.
   What I saw / thought: I am told which resources are shared, but not what that could mean for the work.
   Why it lost me: I cannot judge the choice from the screen without knowing what checks and releases do.

5. [major] [disconnected] “This covers every machine on this PC,” stop confirmation
   Expected: To know exactly what will stop accepting.
   What I saw / thought: The card calls local “This PC,” then the confirmation refers to multiple machines on that PC.
   Why it lost me: I cannot tell the scope of the action.

6. [major] [jargon] “Paused by hand with a pause file. Start accepting to remove it,” Machines
   Expected: To understand what was changed and what removal does.
   What I saw / thought: A “pause file” is named but not explained.
   Why it lost me: I cannot tell whether removing it has consequences beyond this machine.

7. [major] [disconnected] “The queue is paused. Nothing new starts. Queue controls,” hand-paused Machines state
   Expected: To understand whether the queue and local are the same pause.
   What I saw / thought: The card says local was paused by hand, while waiting rows describe the whole queue as paused.
   Why it lost me: I cannot tell which control I need to use to undo the pause.

8. [major] [jargon] “Rules and drain” and “Drain this machine,” Machines
   Expected: A clear way to pause this machine and understand how it differs from “Stop accepting.”
   What I saw / thought: “Use Drain to take a machine out of service without losing a job.”
   Why it lost me: “Drain” and “out of service” do not tell me whether existing jobs finish, whether new work waits, or how this relates to the other pause.

9. [major] [disconnected] “Passed” banner and “Needs you,” Overview
   Expected: The prominent overall result to tell me whether everything is fine.
   What I saw / thought: A large green pass appears above a machine that is not accepting jobs, while stable is unknown elsewhere.
   Why it lost me: I cannot tell what the pass covers without reading the smaller qualification.

10. [major] [dead-end] “The run could not be read. This run is not part of the prototype data,” Runs
    Expected: A way to continue after opening a run.
    What I saw / thought: The page reports that the selected run cannot be read.
    Why it lost me: The message offers no visible recovery action.

11. [major] [no-next-step] “Feed not reachable from this PC,” Releases
    Expected: To know what to do if “Check again” does not resolve it.
    What I saw / thought: Stable users’ version is unknown and “Check again” is the only immediate action.
    Why it lost me: I do not know what a feed is or how to make it reachable.

12. [major] [outside-knowledge] “Main branches pass their last full check,” Overview
    Expected: To know what passed and what that permits me to do.
    What I saw / thought: “Main branches,” “full check,” “Fast gate,” and “Full CI” appear without definitions.
    Why it lost me: Interpreting the result requires outside knowledge.

13. [minor] [wrong-signal] “GitHub agrees?” column, Overview
    Expected: An answer for each pull request.
    What I saw / thought: The visible cells are blank.
    Why it lost me: Blank could mean unknown, not checked, or not applicable.

14. [minor] [disconnected] “Idle” under “Now” for develop, Overview
    Expected: “Now” to account for current activity on that branch.
    What I saw / thought: Machines and Queue also show “push develop” running.
    Why it lost me: I cannot tell whether these describe different things.

15. [minor] [too-much-text] “Fit and permission are separate…” under “Who may build what,” Machines
    Expected: To understand the rule at a glance.
    What I saw / thought: A paragraph introduces labels, permission, jobs, pull requests and forks at once.
    Why it lost me: Several unfamiliar concepts appear before I can identify the setting. A short rule and “?” help could replace the paragraph.

16. [minor] [too-much-text] “A record of changes people and tools made to this PC’s queue, machines and holds…” Activity
    Expected: To know what the list contains.
    What I saw / thought: A long introductory paragraph repeats information also present in the table.
    Why it lost me: I must read it before reaching the entries. A short description could replace it.

17. [minor] [wrong-signal] Coloured bars in the “Checks” column, Overview
    Expected: To understand what each bar and colour represents.
    What I saw / thought: Small coloured and grey bars appear without a visible key.
    Why it lost me: I cannot tell whether they indicate success, failure, duration or something else.

18. [minor] [other] Demo box at bottom left, Overview at 1440×900
    Expected: To see the table beneath it.
    What I saw / thought: The dark box covers parts of the lower pull-request rows.
    Why it lost me: I must move or scroll around the box to read those entries.

## Balance

Too wordy; the three worst places: the “Fit and permission are separate” paragraph on Machines, the Activity introduction, and repeated machine-wait explanations in Queue.

## Words I could not explain

- Main branches, branch, develop, master: Overview and Runs.
- Full check, Fast gate, Full CI, workflow: Overview and Runs.
- Pull request, PR, push, commit, head, merge: Overview and Runs.
- Release, release candidate, rc, stable, channel, promote, withdraw, verification, feed: Overview, Releases and Holds.
- Hold: Overview and Holds.
- Run, job, check, slot: Machines and Queue; their distinctions are unclear.
- local: Overview and Machines; it is labelled “This PC” but also called a machine.
- Pause file, drain, resume: Machines.
- Fit, labels, permission, forks: “Who may build what,” Machines.
- Shard, sidecar, allow-list: failed rows in Runs.
- Claude, command line: Activity.
- Coloured bars: “Checks,” Overview.

## Outside knowledge used

Recognizing that branches, commits, pull requests, CI, release candidates and feeds are developer concepts would require outside knowledge. The screen does not explain them in plain words.