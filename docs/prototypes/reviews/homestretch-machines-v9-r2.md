GOLDFISH REVIEW, round 2
Reviewer: GPT-6, effort: high

## Tasks
1. Partly: On Machines, “local is not accepting new jobs. Release 0.1.0-rc.70 is running here. It resumes by itself when the release ends.” In the hand-paused state: “You paused this PC by hand. Start accepting to let it take jobs again.” I do not know what a release is or when it will end.
2. Partly: In the release state, “Accept jobs during release” opens a confirmation explaining that a waiting job starts when a slot is free, both checks and the release may run slower, and the release is not stopped. In the hand-paused state, “Start accepting” changes the status to “Accepting runs.” Both slots are busy, so “now” does not mean a waiting job starts immediately.
3. Partly: In the accepting state, “Stop accepting” opens “Stop accepting new jobs?” It says running jobs finish and waiting jobs stay in line. Confirming shows “Not accepting” and “Start accepting”; clicking that changes it back. During a release, the corresponding action is “Wait for the release,” which says the PC waits until the release ends. I cannot tell from that label alone that it stops accepting jobs.

## Story test
Y = yes; P = partly; N = no. I reached the four machine states using the demo box. I did not complete every control and state in the prototype; the rows below cover what I reached.

| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Overview, first landing | P: Homestretch, Unravis, Overview; their relationship is unexplained | P: “Main branches pass their last full check”; local is not accepting | P: “Needs you” names local, but says it resumes itself | N: no ordered steps | P: “Passed” is prominent, while three jobs wait | Y: “See machine” |
| Machines — A release is running | P: “local,” “This PC” | Y: the PC is not accepting while release 0.1.0-rc.70 runs | P: local; no indication when the release ends | P: two running jobs and three waiting; no release steps | P: online, but not accepting and disk unknown | Y: “Accept jobs during release” |
| Machines — Accept jobs during the release? | Y: confirmation on Machines | Y: waiting jobs can start as slots become free; both activities may slow | P: both slots are busy | P: running jobs finish before waiting work can start; release sequence absent | P: consequences stated, but “checks” and “release” need a guess | Y: “Accept jobs during release” or “Keep waiting” |
| Machines — Accepting during a release | P: local is accepting by my choice | Y: “Accepting jobs during the release, by your choice” | Y: “2 of 2 slots busy” | P: waiting jobs need a free slot; order is not shown here | P: accepting, but waiting continues | P: “Wait for the release,” if I guess what it does |
| Machines — Paused by hand | Y: local, this PC | Y: “You paused this PC by hand” | P: waiting rows also say “The queue is paused” | P: current jobs run; waiting jobs do not start | N: not accepting, but whether I must act depends on my intention | Y: “Start accepting” |
| Machines — Accepting | Y: local, this PC | Y: “Accepting runs”; both slots busy | P: three jobs wait for a free slot | P: two running and three waiting, without a sequence | P: accepting does not mean waiting work has started | Y: “Stop accepting” |
| Machines — Stop accepting new jobs? | Y: confirmation on Machines | Y: running jobs finish; waiting jobs stay in line | P: “same as pausing the queue on this PC” introduces another name | P: current jobs finish; waiting jobs remain | P: I can see the effect, but not how long the wait will be | Y: “Stop accepting” or “Keep accepting” |
| Machines — Rules and drain | P: a local settings panel | P: local is “Ready” or “Paused”; projects may be allowed | P: “Drain or resume” and project permissions are mixed in one panel | P: drain finishes running jobs then stops, after confirmation | P: status is visible, but “Ready” differs from “Accepting runs” | Y: “Drain this machine” |
| Machines — Drain local? | Y: confirmation in local settings | Y: two jobs finish, then the machine stops | P: bringing it back requires `unravis-ci serve`, with no place to enter it | P: finish two jobs, stop, then start it again using a command | N: I cannot perform the restart from this screen | Y: “Keep it running” |
| Runs | P: a list of checks for Unravis | P: shows failed, running, passed and stopped results | P: failed rows name a job and step, using unfamiliar terms | P: list shows outcomes and durations, not the steps within each run | P: counts show mixed results | Y: select “Failed” or a run |
| Run detail — failed, running or stopped link opened | P: “Runs” and an error, but the selected run is not named | N: “The run could not be read. This run is not part of the prototype data.” | N: no failure location | N: no steps | N: cannot tell | Y: “Runs” returns to the list |
| Queue | P: running and waiting jobs | P: two running, three waiting | Y: waiting rows give a reason | P: “running first, then in the order they will start”; no steps inside jobs | P: waiting reasons are visible; failures appear farther down | Y: “Open run,” “Move to top,” or “Cancel” |
| Releases | P: versions reached channels; “rc” and “stable” are unexplained | P: rc.69 verified; stable version unknown | Y: “Feed not reachable from this PC” | N: current release’s steps are hidden under other headings | N: stable users’ version is unknown | Y: “Check again” |
| Promote to stable, opened from Releases | P: instructions to promote | P: no action has run | P: it may build a newer commit than the shown release | P: checks, signing, publishing and verification are described | P: verification can fail and withdraw the version | N: the only route is a command in PowerShell, which I do not know how to use |
| Holds | P: temporary blocks on “promotion from release candidate to stable” | Y: “No hold is active” | P: other conditions can still block “Promote,” but are not named | N: no promotion steps | P: no hold, but promotion may still be blocked | Y: “Start the hold” |
| Activity | P: a read-only record for this PC | P: lists actions by Abhinav, command line and Claude | P: one row says a hold was refused and gives a reason | N: individual actions, not an ordered process | P: history contains a refusal, but current effect is unclear | Y: select a filter such as “Command line” |

## Scan test
Takeaway in one sentence: Unravis has passed its latest main-branch checks, but local is not taking new jobs and some work is running or waiting.

Scan or read: read

Visual or wall of text: The large passed heading scans, but understanding the warning and tables requires reading. The heaviest visible block is the Pull requests table, with repeated statuses, names and times. On the narrow screen, the demo box covers part of that table.

Rough words on first screen: 135

## Findings
1. [major] [disconnected] “Needs you” on Overview, above “It resumes by itself when the release ends.”
   Expected: A section called “Needs you” would tell me something I must do.
   What I saw / thought: The message says the PC resumes by itself.
   Why it lost me: I cannot tell whether I need to intervene or whether waiting is the intended action.

2. [major] [jargon] “Release 0.1.0-rc.70 is running here” on Machines.
   Expected: A reason I can understand and an indication of how long it lasts.
   What I saw / thought: A release is running, but I do not know what that means, why it prevents new work, or when it ends.
   Why it lost me: I cannot judge whether to wait or accept jobs during it.

3. [major] [disconnected] “Start accepting” and “2 of 2 slots busy” on the hand-paused Machines state.
   Expected: Starting acceptance would make a waiting job start now.
   What I saw / thought: The status changes to “Accepting runs,” but all slots remain busy.
   Why it lost me: I have to connect the slot count to the waiting jobs myself to understand that accepting does not immediately start them.

4. [major] [wrong-signal] “Wait for the release” in the accepting-during-release Machines state.
   Expected: A control that tells me whether it stops new jobs.
   What I saw / thought: Clicking it changed the PC to “Not accepting” and said it waits for the release to end.
   Why it lost me: The label sounds like an instruction to me, not a change to the machine’s acceptance state.

5. [major] [disconnected] “The queue is paused. Nothing new starts. Queue controls” under each waiting job in the hand-paused Machines state.
   Expected: The waiting reason would match “You paused this PC by hand.”
   What I saw / thought: The PC is paused, but the waiting rows call the queue paused and offer different controls.
   Why it lost me: I cannot tell whether there are two pauses to undo or one. The stop confirmation calls them the same, but that explanation is not beside these rows.

6. [major] [outside-knowledge] “Drain this machine” → “Drain local?” in Rules and drain.
   Expected: A temporary stop with an understandable way back.
   What I saw / thought: “To bring it back after that, start it again with unravis-ci serve.”
   Why it lost me: I do not know where to type that command or what it does. I could choose this while trying to pause temporarily and then be unable to undo it.

7. [minor] [dead-end] “Drain it” in the drain confirmation.
   Expected: A visible change to the machine’s state.
   What I saw / thought: “Prototype: nothing was changed.”
   Why it lost me: I cannot see the resulting drained state or practise bringing it back.

8. [major] [dead-end] Failed, running and stopped run links on Runs.
   Expected: The selected run’s result and steps.
   What I saw / thought: Each opened “The run could not be read. This run is not part of the prototype data.”
   Why it lost me: I cannot inspect the failure, progress or stopped run. The error does not repeat which run I selected.

9. [major] [disconnected] “Main branches pass their last full check” and “Fast gate” in the develop row on Overview.
   Expected: The row would show the full check described by the heading.
   What I saw / thought: The develop row says “Fast gate”; master says “Full CI.”
   Why it lost me: I cannot tell whether “Fast gate” is the full check or whether another result is missing.

10. [major] [wrong-signal] “Passed” at the top of Overview alongside “stable unknown” and “local is not accepting new jobs.”
    Expected: The prominent result would make clear what passed and what remains uncertain.
    What I saw / thought: The page looks successful while a machine is not accepting and the stable version is unknown.
    Why it lost me: I have to read several separate areas to learn the limits of “Passed.”

11. [major] [no-next-step] “Feed not reachable from this PC” on Releases.
    Expected: A way to resolve or investigate the unreachable feed.
    What I saw / thought: “Check again” is available, but no reason or recovery step is shown.
    Why it lost me: If checking again does not help, I do not know what to do to learn the stable version.

12. [major] [outside-knowledge] “How to promote to stable” → “Today you run it in PowerShell on this PC.”
    Expected: A concrete action I can complete from the instructions.
    What I saw / thought: A command and “Copy,” plus references to commits, signing, a passphrase and a feed.
    Why it lost me: I do not know how to open PowerShell, where to enter the command, or where the passphrase comes from.

13. [major] [jargon] “Fit and permission are separate” under “Who may build what,” Machines.
    Expected: A plain explanation of the project rule.
    What I saw / thought: “right labels,” “allowed,” “Pull requests from forks,” and “machines” appear together.
    Why it lost me: None of those relationships is established for me, so I cannot predict what changing the rule does.

14. [major] [outside-knowledge] “Add a machine” on Machines.
    Expected: Steps for adding another PC.
    What I saw / thought: “Start the check agent on that PC,” a command, and “The agent needs a GitHub token with write access to the repository.”
    Why it lost me: I do not know what the agent or token is, where to get it, or where to run the command.

15. [minor] [disconnected] “Disk: unknown” when not accepting and “Disk: ok” after accepting, Machines.
    Expected: Disk information would describe the disk independently of accepting jobs.
    What I saw / thought: The disk label changed with the acceptance state.
    Why it lost me: I cannot tell whether the disk was checked, changed, or is unrelated to the action.

16. [minor] [too-much-text] “Stop accepting new jobs?” confirmation on Machines.
    Expected: A short account of the consequences.
    What I saw / thought: It says running jobs finish, then repeats that running jobs are not cancelled.
    Why it lost me: I read the same consequence twice. A shorter confirmation would do.

17. [minor] [too-much-text] “Accept jobs during the release?” confirmation on Machines.
    Expected: The consequences of accepting.
    What I saw / thought: Several sentences cover the free slot, slower work, release continuing and duration of the choice.
    Why it lost me: The paragraph is difficult to scan during a decision. Short consequence lines would be easier.

18. [minor] [jargon] Coloured bars in the “Checks” column on Overview.
    Expected: An explanation of what each bar represents.
    What I saw / thought: Small bars of different colours and heights appear without a visible key.
    Why it lost me: I cannot say what passed, failed, or how the bars relate to the adjacent branch.

19. [minor] [disconnected] “Runs 701” in navigation and “All 30” on Runs.
    Expected: The totals would describe the same set or explain the difference.
    What I saw / thought: One number is 701 and the other is 30.
    Why it lost me: I do not know whether 30 is a recent subset, a page, or a filter.

20. [minor] [jargon] “No hold is active. Holds stop Promote only” on Holds.
    Expected: An explanation of what is being stopped.
    What I saw / thought: “Promote,” “release candidate” and “stable” are used without definitions.
    Why it lost me: I cannot predict who or what a hold affects.

## Balance
Too wordy; the three worst places: the release-acceptance confirmation, the stop-accepting confirmation, and the “Fit and permission are separate” paragraph.

## Words I could not explain
- Branch, develop, master: Overview and Runs.
- Full check, checks, Fast gate, Full CI: Overview, Runs and Machines.
- Pull request, PR, fork: Overview, Machines and Runs.
- Commit, head, push: Overview, Runs and Queue.
- Release, rc, release candidate, stable, channel, feed, verification, promote, withdraw: Overview, Machines, Releases and Holds.
- Run, job, slot, queue: Machines and Queue; the relationships are only partly explained.
- Drain, resume, serve: Machines settings.
- Fit, labels, permission, allowed: “Who may build what,” Machines.
- GitHub, repository, token, agent: Machines and Releases.
- Signing, passphrase, PowerShell: Promote to stable.
- Median: Machine statistics.
- Hold: Holds; its effect is described using other unexplained terms.
- Coloured bars: “Checks” column on Overview.

## Outside knowledge used
Recognising that branches, pull requests, commits and checks concern changes to software; that a queue orders work; that a release candidate precedes a stable release; and that `unravis-ci serve` is a command would all require knowledge outside the screen. The walkthrough was incomplete: I did not reach every control, menu, row, release detail, and resulting state, so this is not an exhaustive account of the prototype.