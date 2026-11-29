GOLDFISH REVIEW, round 1
Reviewer: GPT-6, effort: high

## Tasks

1. **Yes:** On Machines, after choosing “Accepting, both slots busy,” I saw “Both slots busy, so new jobs wait for a free slot. This is normal.” In the release-running state, I saw “New jobs start after it ends. Nothing to do.”
2. **Partly:** In the offline state, “Start the agent” says it “Starts it in the background with the settings it last ran with.” Clicking it changed the machine to “Online” and showed “The agent is starting. It shows here within about a minute.” The screen did not explain what an agent is or clearly reconcile the supposedly stopped jobs with the two running jobs shown immediately afterward.
3. **Partly:** “Change slots” opens “Jobs at once on local,” a number field, “Use 3 (recommended),” and “Save.” “Why this number” gives a calculation based on cores and past checks. Clicking the recommendation and saving changed the display to “3 slots, as recommended.” I cannot understand the calculation confidently without outside knowledge, and the explanation contradicts the visible waiting jobs.

## Story test

Y = answerable; P = partly answerable or requires a guess; N = not answerable.

| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Overview, first landing | P: Overview for Unravis; “Homestretch” and the project relationship are unexplained | P: Main branches passed; a release is running and jobs wait | P: “Needs you” points to the machine, while saying nothing needs doing | N: No ordered account of the release or checks | P: Main checks passed, but stable is unknown and jobs wait | Y: “See machine” |
| Machines → release running | P: The PC called “local” | Y: Two slots are busy and new jobs wait until the release ends | P: The release is named, but it is absent from the two listed running slots | N: Two running jobs are listed, with no release steps | P: “Nothing to do,” but “Paused” appears elsewhere | Y: “Change slots” or “Rules and drain”; neither is required by the message |
| Machines → accepting, both slots busy | Y: “local,” online | Y: Two jobs occupy both slots; others wait | Y: “Waiting for this machine” | N: Jobs are listed, but their internal steps are not | Y: “This is normal” | P: “Stop accepting” is visible, but would not help the waiting jobs |
| Machines → accepting, a slot is free | Y: “local,” accepting runs | P: “1 running” and “Next free: slot 2 of 2” | P: Waiting rows say they need a free slot, though one is shown as free | N: Two entries say “Running” despite “1 running” | N: Contradictory counts prevent me from telling | P: “Change slots” is visible; its relevance is unclear |
| Machines → paused by hand | Y: “local,” online and not accepting | Y: New jobs wait because the PC was paused | Y: “You paused this PC by hand” | P: Two jobs are running; waiting jobs start as slots free up | P: The cause is explained, but I cannot tell why it was paused | Y: “Start accepting” |
| Machines → offline | Y: “local,” offline | Y: Nothing new can start | Y: “local is offline” | P: Two previous entries are “Not recorded here”; their outcomes are unknown | N: The agent is not running | Y: “Start the agent” |
| Machines → after “Start the agent” | Y: “local,” now shown online | P: It says the agent is starting, while already showing two running jobs | P: It is unclear whether the old jobs resumed or are different jobs | N: No restart sequence or job recovery is shown | P: “This is normal,” but the starting message remains | P: Wait; no visible action confirms that startup completed |
| Machines → “Why this number” | Y: Slot setting for local | P: Three slots are recommended from a calculation | P: “No job is waiting now” conflicts with three waiting rows | P: Calculation is shown, but “logical cores,” “widest check,” and jobs within checks need outside knowledge | N: Memory is not used in the recommendation | Y: “Use 3 (recommended),” then “Save” |
| Machines → “Rules and drain” | P: Settings for local | P: Shows project permission and a drain action | P: “Paused” is shown during the release, without a clear connection to the main status | P: Drain’s confirmation explains what happens to current jobs | N: I cannot judge the permission rule without understanding labels and projects | Y: “Drain this machine,” though its consequences require careful reading |
| Machines → “Machine statistics” | P: Statistics for local | P: Four runs in the last hour, none failed | P: “Slowest 1 in 20” is difficult to connect to the current wait | N: No ordered steps | P: Recent results look successful; current waiting is separate | P: No action in the statistics |
| Machines → “Add a machine” | P: Instructions for adding another PC | N: Nothing has been added | P: A command and a GitHub token are required | P: Start an agent, then it appears; obtaining the token is unexplained | N: No confirmation that prerequisites exist | P: “Copy” copies a command; where to put it requires outside knowledge |
| Runs → All / Failed / Running / Passed / Stopped | P: Lists of checks, filtered by result | Y: Counts and matching rows change by filter | P: Failed rows identify jobs, but their terms are unfamiliar | N: Rows do not show a complete sequence | P: Each filter reports a result; “Runs 701” versus “All 30” is unexplained | Y: Open a run |
| Run opened from PR 501, PR 500, or the first Runs row | P: A run page | N: “The run could not be read. This run is not part of the prototype data.” | Y: The run detail itself | N: No steps | N: Result cannot be inspected here | Y: “Runs” returns to the list; the selected run remains unavailable |
| Queue | P: Jobs waiting or recently finished | P: Three wait for the offline machine; the header still says “2 running” | P: Each waiting row names local as offline | P: “running first, then in the order they will start,” but no running rows appeared in this offline state | N: Offline prevents new starts | Y: “See machine” |
| Releases | P: Versions on “rc” and “stable” channels | Y: rc.69 is verified; stable is unknown because its feed cannot be reached | Y: “stable channel” | N: Release steps are hidden in folded sections | N: Stable users’ version is unknown | Y: “Check again” |
| Releases → “How to promote to stable” | P: Instructions for a release action | P: Nothing has been promoted | P: The command requires PowerShell and a signing passphrase | P: Checks, signing, publishing, then verification are described | N: Stable feed remains unreachable | P: “Copy”; carrying out the command needs outside knowledge |
| Releases → “How to withdraw” | P: Instructions for withdrawing rc.69 | P: Nothing has been withdrawn | P: The command requires a key file and passphrase | P: Effects are described, but obtaining and using the key is not | N: I cannot tell whether withdrawal is needed | P: “Copy”; carrying out the command needs outside knowledge |
| Holds | P: Temporary blocks on promotion | Y: “No hold is active” | P: Other conditions can still block promotion, but are not identified here | N: No promotion sequence | P: No hold is active; that does not establish whether promotion is possible | Y: Choose project and duration, enter a reason, then “Start the hold” |
| Activity | P: Read-only record of changes | Y: Lists past machine and hold actions | P: A refused hold has a long technical reason | N: Individual events are listed, not a full workflow | N: History alone does not establish the current state | P: Filters are clickable; no action is offered for an event |

## Scan test

Takeaway in one sentence: Unravis has passed its main checks, two things are running, and three are waiting while a release runs.

Scan or read: **read**

Visual or wall of text: The large pass heading and status marks scan, but understanding the waiting condition requires reading a full sentence. The heaviest visible block is the “Needs you” explanation beginning “Both slots busy, new jobs wait.”

Rough words on first screen: **170**

## Findings

1. [major] [disconnected] Machines → “Accepting, a slot is free”: “1 running,” “Next free: slot 2 of 2,” and two rows marked “Running”
   Expected: The running rows and waiting explanation to agree with the free-slot count.
   What I saw / thought: Both listed slots have running jobs, while three waiting rows say they are “Waiting for a free slot on local (1 of 2 slots busy).”
   Why it lost me: I cannot tell whether a slot is actually free or why the waiting jobs have not started.

2. [major] [wrong-signal] Machines → “Why this number”: “No job is waiting now.”
   Expected: The explanation to agree with “Waiting for this machine.”
   What I saw / thought: Three jobs are visibly waiting below it.
   Why it lost me: The contradictory evidence makes me doubt the recommendation.

3. [major] [disconnected] Machines → release-running state: “Release 0.1.0-rc.70 is running here” and the two “Running” slot rows
   Expected: To find the named release among the work occupying the machine.
   What I saw / thought: The slots list “push develop” and “pr 501 into master”; neither is identified as the release.
   Why it lost me: I cannot connect the stated reason for waiting to the work I can see.

4. [major] [wrong-signal] Overview → “Needs you” above “Nothing to do.”
   Expected: An item under “Needs you” to require my attention or action.
   What I saw / thought: The same item says “Nothing to do.”
   Why it lost me: I have to decide whether the heading or the explanation is the more trustworthy signal.

5. [major] [disconnected] Machines → offline, “Not recorded here” rows, followed by “Start the agent”
   Expected: To learn what happened to the jobs that had occupied the machine.
   What I saw / thought: They are “Not recorded here” while offline, then two running rows appear immediately after I start the agent.
   Why it lost me: I cannot tell whether those jobs survived, restarted, failed, or are merely stale entries.

6. [major] [hidden-state] Machines → after “Start the agent”: “Online” and “The agent is starting. It shows here within about a minute.”
   Expected: One clear indication of whether startup has completed.
   What I saw / thought: The PC is already online with two running jobs while the message says the agent is starting.
   Why it lost me: I cannot tell when to trust the displayed running state.

7. [major] [jargon] Machines → “Why this number”: “32 logical cores,” “widest check (ci.yml),” and “10 jobs at once”
   Expected: To understand why three simultaneous jobs suit this computer.
   What I saw / thought: The calculation divides cores by jobs inside a check, while the setting itself is described as jobs at once.
   Why it lost me: I cannot tell whether both uses of “jobs” mean the same thing, or what a core or `ci.yml` is.

8. [major] [disconnected] Machines → “Why this number”: “63.7 GB memory. Not used in this number: memory per run is not measured yet.”
   Expected: A recommendation to tell me whether the computer can safely handle the suggested amount of work.
   What I saw / thought: Memory is explicitly excluded from the recommendation.
   Why it lost me: I do not know whether choosing three could overload the PC or how to decide on a lower number.

9. [major] [dead-end] Overview → “PR 501” and “PR 500”; Runs → first “Full CI · Push to develop”
   Expected: Details and steps for the selected run.
   What I saw / thought: Each opened “The run could not be read. This run is not part of the prototype data.”
   Why it lost me: I cannot inspect those results or find their steps. This also prevented me from completing the story test for those run details.

10. [major] [outside-knowledge] Releases → “How to promote to stable”: `pwsh tools/release/Release.ps1 -Channel stable`
    Expected: A concrete way to perform the action from the screen.
    What I saw / thought: I am told to run a command in PowerShell and enter a signing passphrase.
    Why it lost me: I do not know how to open PowerShell, where to run the command, or where the passphrase comes from.

11. [major] [outside-knowledge] Releases → “How to withdraw”: `-KeyFile <your key file>`
    Expected: To know what I must supply before withdrawing the version.
    What I saw / thought: The command contains a placeholder for a key file and mentions a passphrase.
    Why it lost me: Neither the key’s location nor how to substitute it is explained.

12. [major] [disconnected] Queue → “2 running · 3 waiting” in the offline state
    Expected: The summary and “Now and next” rows to agree.
    What I saw / thought: The summary says two are running, but the visible current rows are all waiting because local is offline.
    Why it lost me: I cannot tell where the two running jobs are or whether the count is stale.

13. [major] [no-next-step] Releases → “stable channel,” “Feed not reachable from this PC”
    Expected: To know what to do if checking again does not reach the feed.
    What I saw / thought: “Check again” is available, but the screen gives no cause or recovery instruction.
    Why it lost me: I cannot establish which stable version users have or resolve the missing information.

14. [major] [outside-knowledge] Machines → “Add a machine”: `unravis-ci serve --repo abhinavjp/unravis`
    Expected: Steps I can follow to add the second PC.
    What I saw / thought: I am given a command and told the agent needs a “GitHub token with write access to the repository.”
    Why it lost me: The screen does not say where to enter the command or how to obtain the token.

15. [major] [jargon] Machines → “Rules and drain” → “Drain this machine”
    Expected: To understand the action before choosing it.
    What I saw / thought: “Drain” initially tells me little; the explanation appears after opening the action and includes `unravis-ci serve`.
    Why it lost me: I cannot infer from “drain” that the machine finishes existing jobs, stops taking new ones, and then stops.

16. [major] [disconnected] Machines → “Who may build what”: “Paused” beside “Allowed”
    Expected: To know whether this project can currently run on local.
    What I saw / thought: The machine is “Paused” while the project is “Allowed.”
    Why it lost me: The distinction between permission and current availability takes a separate paragraph to infer.

17. [minor] [too-much-text] Machines → three rows under “Waiting for this machine”
    Expected: To distinguish the waiting jobs quickly.
    What I saw / thought: The same long explanation is repeated for every row.
    Why it lost me: The repeated sentences obscure the job names and wait times. A shared reason and per-row time would be shorter.

18. [minor] [too-much-text] Machines → “Who may build what”: “Fit and permission are separate. A machine needs the right labels…”
    Expected: To understand the table at a glance.
    What I saw / thought: A long paragraph introduces labels, permission, jobs, rules, and forks before the table.
    Why it lost me: I must learn several unfamiliar concepts before reading one row. A collapsed help section could hold the explanation.

19. [minor] [disconnected] Runs navigation “701” versus Runs filter “All 30”
    Expected: The two totals to describe the same set or explain their different scopes.
    What I saw / thought: The navigation says 701 and the filter says 30.
    Why it lost me: I cannot tell whether most runs are missing, filtered, or simply not loaded.

20. [minor] [wrong-signal] Overview → coloured bars under “Checks” beside “develop” and “master”
    Expected: To understand the meaning of the different bar colours and heights.
    What I saw / thought: Small coloured bars have no visible legend.
    Why it lost me: I cannot tell whether they show successes, failures, duration, or something else.

21. [minor] [too-much-text] Activity → refused hold reason beginning `project "abhinavjp/unravis" is not a project id`
    Expected: To understand what went wrong in the activity record.
    What I saw / thought: A long technical validation message occupies the event row.
    Why it lost me: The identifiers and permitted-character rules dominate the event. A short reason with expandable details would be easier to read.

22. [major] [other] Inspection coverage
    Expected: To visit every control and state before completing this review.
    What I saw / thought: I reached the listed pages, machine states, several folds and actions, and the run-detail failures. I did not successfully exercise every control, every row, or both appearance modes.
    Why it lost me: The findings above are observations from the states reached; they are not a complete inventory of every possible interaction.

## Balance

**Too wordy**; the three worst places: repeated waiting explanations on Machines, the “Who may build what” paragraph, and the refused-hold reason in Activity.

## Words I could not explain

- **Homestretch / Unravis:** relationship between the product and project in the header.
- **Branch, develop, master:** Overview and run names.
- **Full check, Fast gate, Full CI, workflow:** Overview and Runs.
- **Pull request, PR, push:** Overview, Machines, Runs, and Queue.
- **Commit and short strings such as `3abbeb2`:** Overview and Runs.
- **Release, rc, stable, channel, promote, withdraw:** Overview, Releases, and Holds.
- **Hold:** Overview and Holds.
- **Slot, run, job, check:** Machines and Queue; their relationships remain unclear.
- **Agent:** Machines offline state and “Add a machine.”
- **Drain:** Machines settings and Activity.
- **Labels, fit, permission, forks:** Machines → “Who may build what.”
- **Logical cores, ci.yml, memory per run:** Machines → “Why this number.”
- **Feed, verification, signing passphrase, key file:** Releases.
- **GitHub agrees?, local checks, repository, token:** Overview, Releases, and Machines.
- **Shard, sidecar, `windows-2022`:** failed jobs in Queue.
- **Claude, command line:** Activity filters.
- **Coloured bars under “Checks”:** Overview; no visible meaning.

## Outside knowledge used

Recognizing PowerShell, commands, GitHub, repositories, tokens, branches, commits, pull requests, release channels, cores, and configuration filenames would help interpret the screen. The screen does not teach enough of those concepts for me to carry out the command-based actions from scratch.