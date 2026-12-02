GOLDFISH REVIEW, round 1
Reviewer: GPT-6, effort: medium

## Tasks

1. **Partly**: In the release-running state, “Both slots busy, new jobs wait” and “Nothing to do” answer the question. In “Running, full,” the page says “3 jobs are waiting for this PC” but does not say whether that is normal or whether I need to act.
2. **Partly**: “local is offline … Start the agent to wake it” gives me a visible **Start the agent** button. Clicking it says “The agent is starting. It shows here within about a minute.” I cannot tell what an agent is, what happens to the three waiting jobs, or what to do if it does not appear.
3. **Partly**: **Slots…** opens “Jobs at once on local,” with minus, plus, **Use 3** and **Save**. It recommends 3, but “32 logical cores,” “widest check (ci.yml)” and “10 jobs side by side” do not explain the choice to me in plain words.
4. **Partly**: **Pause…** offers “Stop new jobs and hold the running build,” saying it stops after its current step and “Resume continues it.” In the held state, **Resume machine and build** is visible. But “2 on hold” conflicts with two rows labelled “Running,” and I cannot tell which build or builds will stop.
5. **Partly**: “Who may build what” shows `abhinavjp/unravis` as “Allowed,” and **Rules…** opens “Choose which projects this PC may build” with **Deny**. “any machine (the default),” “right labels,” and “Fit and permission are separate” leave me unsure whether Allowed is enough for the project to run.

## Story test

Y = answer visible; P = partial or requires a guess; N = no answer visible. States below were reached from Machines using the demo selector unless another route is named.

| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Overview, first landing | P: project and page names are visible; purpose is unclear | P: “Main branches pass their last full check” | P: “7 disagree” is lower down; meaning unclear | N: no sequence shown | P: “Nothing needs you,” but stable is unknown | Y: click Machines |
| Machines: release running | P: `local`, “This PC” | P: two jobs and a release are running | P: three wait; reason needs interpretation | P: jobs and start times, no steps | Y: “Nothing to do” | Y: **See the Queue** |
| Machines: running, both slots busy | P: `local` | Y: both slots busy, three waiting | P: waiting is shown without an assessment | N: no steps | N: must guess whether waiting is fine | Y: **See the Queue** |
| Machines: ready, a slot is free | P: `local` | Y: one running, one free | P: header still says three waiting; no explanation | N | N: waiting and free slot are hard to reconcile | Y: **Slots…** |
| Machines: pausing | P: `local` | P: “2 finishing a step”; text says singular “build” | P: no individual step named | P: current step, then hold | P: no time or progress shown | Y: **Resume** |
| Machines: paused, build on hold | P: `local` | P: “2 on hold,” but both rows say “Running” | P: which build is held is unclear | P: held after current step | N: conflicting labels | Y: **Resume machine and build** |
| Machines: paused by you | P: `local` | Y: new work stops; running jobs carry on | P: three waiting | P: running jobs finish, but their steps are absent | P: no indication when they finish | Y: **Resume** |
| Machines: offline | P: `local` | Y: agent is not running | P: `local`, last seen four minutes ago; no cause | N | N: offline, cause unknown | Y: **Start the agent** |
| Machines: after Start the agent | P: `local` | Y: “The agent is starting” | P: still labelled Offline | P: expected here within about a minute | N: no result yet | P: wait; no visible recovery action if it fails |
| Pause local, via **Pause…** | Y: dialog names `local` | P: no action yet | P: release warning appears, but effect on release is unclear | P: options describe outcomes | P: no selected outcome is explained as safer | Y: choose an option and **Pause** |
| Jobs at once on local, via **Slots…** | Y | P: currently 2, recommended 3 | P: technical explanation | P: calculation shown, not the work sequence | P: recommendation excludes measured per-run memory | Y: **Use 3**, then **Save** |
| Rules for local, via **Rules…** | Y | Y: project is Allowed | P: whether it fits is separate and unexplained | N | P: Allowed does not establish that it can run | Y: **Deny** |
| Project menu, via **Passed Unravis** | P: Projects | P: one project shown | P: disabled “All projects” says it shows with two or more while itself showing | N | P: “Passed” is unexplained in this menu | P: select Unravis |
| Runs, via navigation | P: list of checks | P: mixed waiting, running, passed, failed and stopped | P: failures are in rows | P: individual runs must be opened | N: mixed results; no overall assessment | Y: open a run |
| Queue, via navigation | Y: running and waiting jobs | Y: two running, three waiting | P: waiting explanation is repeated in each row | P: “running first, then in the order they will start” | P: no overall assessment | Y: **Open run** or **See machine** |
| Releases, via navigation | P: versions and channels | P: rc verified; stable unknown | Y: “Feed not reachable from this PC” | P: detail sections are closed | N: stable version unknown | Y: **Check again** |
| Holds, via navigation | P: temporary blocks on promotion | Y: “No hold is active” | P: other conditions may still block Promote | N | P: no hold, but promotion may still be blocked | Y: **Start the hold** |
| Activity, via navigation | P: read-only record | P: changes by people and tools | P: one row says “Refused” | P: time-ordered entries, but no complete process | N: historic refusal is not explained in context | P: filter by **This screen**, **Command line**, or **Claude** |

## Scan test

Takeaway in one sentence: Something called the main branches passed, one pull request is running, and several others passed.

Scan or read: read

Visual or wall of text: The large pass banner scans, but the tables require reading small labels and identifiers; the **Pull requests** table is the heaviest block. The small coloured bars under **Checks** have no visible explanation.

Rough words on first screen: 150.

## Findings

1. [blocker] [wrong-signal] **“Paused, build on hold” / “2 on hold” and the two “Running” rows**, Machines held state  
   Expected: The individual jobs to show whether they are held.  
   What I saw / thought: Both jobs still say “Running,” and the header still says “2 running.”  
   Why it lost me: I cannot tell whether stopping the running work succeeded or which work **Resume machine and build** will resume.

2. [major] [disconnected] **“1 of 2 slots busy,” “slot 2 of 2 · Free” and “3 waiting”**, Machines ready state  
   Expected: An explanation of why waiting work does not use the free slot.  
   What I saw / thought: There is room and there are jobs waiting at the same time.  
   Why it lost me: I cannot tell whether this is normal, a permission problem or a fault.

3. [major] [no-next-step] **“The agent is starting. It shows here within about a minute”**, Machines offline after **Start the agent**  
   Expected: What the waiting work will do and what I can do if the agent does not appear.  
   What I saw / thought: The page remains “Offline,” and **Start the agent** remains available.  
   Why it lost me: I do not know whether to wait, press it again or take another action.

4. [major] [disconnected] **“Stop new jobs and hold the running build”**, Pause local  
   Expected: A clear account of the two listed running jobs and the separate running release.  
   What I saw / thought: The option refers to one “build”; the machine says two jobs are running and a release is running too.  
   Why it lost me: I must guess which things will pause and whether the release continues.

5. [major] [outside-knowledge] **“Why 3”**, Jobs at once on local  
   Expected: A reason I can use to decide whether 3 is safe for this computer.  
   What I saw / thought: “32 logical cores,” “widest check (ci.yml),” “10 jobs side by side,” and “Memory … is not measured per run.”  
   Why it lost me: I need outside knowledge to connect those numbers to my computer slowing down or to judge the unmeasured memory.

6. [major] [disconnected] **“Allowed” and “Fit and permission are separate”**, Who may build what  
   Expected: A clear answer about whether the listed project can use this computer.  
   What I saw / thought: It is Allowed, but also needs “the right labels.”  
   Why it lost me: The page does not tell me which labels are needed, whether this computer has them, or where to change them.

7. [major] [outside-knowledge] **“Start the check agent on that PC: unravis-ci serve --repo abhinavjp/unravis”**, Add a machine  
   Expected: Steps I can carry out on the second computer.  
   What I saw / thought: A command and a requirement for “a GitHub token with write access to the repository.”  
   Why it lost me: I do not know where to enter the command, obtain the agent or token, or grant access.

8. [major] [wrong-signal] **“Nothing needs you”**, Overview  
   Expected: That statement to account for the other visible status.  
   What I saw / thought: The Releases summary says “stable unknown,” and Releases says the feed is unreachable.  
   Why it lost me: I cannot tell whether an unknown version used by stable users needs attention.

9. [major] [disconnected] **“New jobs start after it ends”**, Machines release-running state  
   Expected: To understand why a release prevents work from starting.  
   What I saw / thought: Runs and Queue add “The release itself does not use a slot,” while both slots are occupied by other jobs.  
   Why it lost me: I cannot tell whether a job starts when a slot becomes free, when the release ends, or only after both happen.

10. [major] [no-next-step] **“Feed not reachable from this PC” / “Check again”**, Releases  
    Expected: What to do if checking again cannot reach it.  
    What I saw / thought: Stable users’ version is unknown and the only visible action is **Check again**.  
    Why it lost me: There is no visible route to diagnose or fix the unreachable feed.

11. [major] [jargon] **“Passed,” “Main branches,” “full check,” “release,” and “hold”**, Overview banner  
    Expected: To understand what passed and what consequence that has.  
    What I saw / thought: A confident pass signal composed of unexplained terms.  
    Why it lost me: I cannot tell whether the product is ready to use or what a hold prevents without outside knowledge.

12. [major] [disconnected] **“Idle” for develop**, Overview Main branches  
    Expected: “Now” to agree with current work on develop.  
    What I saw / thought: Overview says develop is Idle; Machines lists “Running push develop.”  
    Why it lost me: I cannot tell whether these are different things or whether one status is stale.

13. [major] [jargon] **“Where it failed” / “GitHub agrees?”**, Overview Pull requests  
    Expected: An explanation of what is compared and what an empty cell means.  
    What I saw / thought: The agreement cells are blank; elsewhere “21 agree, 7 disagree.”  
    Why it lost me: I cannot identify the disagreements or know whether blank means unknown, pending or agreement.

14. [major] [outside-knowledge] **“To add a project, list it in the projects file and restart”**, project dropdown  
    Expected: A way to find the file and perform the restart.  
    What I saw / thought: Neither the file’s location nor what to restart is named.  
    Why it lost me: I cannot add a project from these instructions alone.

15. [major] [jargon] **“No hold is active. Holds stop Promote only”**, Holds  
    Expected: To know what action is blocked and what “stable” means.  
    What I saw / thought: Promote is capitalised but not defined on this screen; other unspecified conditions may block it.  
    Why it lost me: I cannot tell whether starting a hold accomplishes the interruption I want.

16. [minor] [too-much-text] **Repeated waiting explanation**, Runs and Queue  
    Expected: To quickly distinguish the waiting jobs.  
    What I saw / thought: Each row repeats the same multi-sentence explanation about slots and the release.  
    Why it lost me: The repeated text dominates the job names and makes comparison slow. A short shared reason would be easier to scan.

17. [minor] [too-much-text] **“Fit and permission are separate…”**, Who may build what  
    Expected: To understand the table before changing a rule.  
    What I saw / thought: Three concepts—fit, permission and fork restrictions—are packed into an explanation above one row.  
    Why it lost me: I still cannot tell whether the row can run. Short labels and help would take less reading.

18. [minor] [disconnected] **“Who may build what” and Rules for local**, Machines  
    Expected: To know why there are two places for the same permission.  
    What I saw / thought: The page table shows Allowed and Change; **Rules…** repeats Allowed and offers Deny.  
    Why it lost me: I cannot tell how the two controls differ. The section repeats the dialog.

19. [minor] [wrong-signal] **“All projects”**, project dropdown  
    Expected: A selectable view, or an explanation before I try it.  
    What I saw / thought: It appears in the menu while saying “Shows once there are two or more.”  
    Why it lost me: It is already showing, so I cannot tell whether the view exists or is available.

20. [minor] [other] **Large empty space to the right of the machine status and slot list**, Machines at 1440 × 900  
    Expected: Related information to sit together.  
    What I saw / thought: The machine card stretches across the screen while its explanation and jobs occupy a narrow area on the left.  
    Why it lost me: The controls are far from the details they affect.

21. [minor] [other] **Demo selector at bottom left**, Overview at 390 × 844  
    Expected: To read the pull-request list.  
    What I saw / thought: The dark demo box covers the lower list.  
    Why it lost me: It hides content while I scroll. This box is part of the demo, not the product.

22. [minor] [jargon] **Coloured bars under “Checks”**, Overview  
    Expected: To understand what each bar or colour means.  
    What I saw / thought: Tiny bars with no visible legend.  
    Why it lost me: I cannot connect their colours or heights to a result.

23. [major] [other] **Unvisited controls and states**, review coverage  
    Expected: Every button, row, option and dialog to be exercised in every state.  
    What I saw / thought: I opened the main pages and the listed machine states and dialogs, but did not complete every dialog option, row action, failure state or light/dark inspection.  
    Why it lost me: This review cannot establish whether the unvisited actions work or whether their screens have overlaps, gaps or misleading labels.

## Balance

Too wordy; the three worst places: repeated waiting explanations in Runs and Queue, the “Why 3” calculation, and “Fit and permission are separate” above the Machines permission table.

## Words I could not explain

- **Branch / develop / master**: Overview and Runs.
- **Full check / Fast gate / Full CI**: Overview and Runs.
- **Pull request / PR / push / commit / head**: Overview, Runs and Queue.
- **Release / rc / stable / channel / promote / withdraw**: Overview and Releases.
- **Hold**: Overview, Holds and Machines; the two uses do not clearly connect.
- **Slot / job / build / run / check**: Machines; their boundaries are unclear.
- **Agent**: Machines offline and Add a machine.
- **Logical cores / widest check / ci.yml**: Jobs at once on local.
- **Fit / labels / forks / any machine**: Who may build what.
- **GitHub agrees / local checks**: Overview.
- **Feed / verification**: Releases.
- **Drained / command line / Claude**: Activity.
- **Repository / token / write access**: Add a machine.
- **Coloured bars and spinner-like circles**: Overview and status rows.

## Outside knowledge used

- Recognising that a command such as `unravis-ci serve --repo abhinavjp/unravis` is intended for a command-line program.
- Recognising that GitHub, branches, commits, pull requests and repositories are connected developer concepts; the screen does not establish those relationships.
- Recognising that CPU cores and memory constrain simultaneous work; the recommendation does not explain those concepts to a first-time user.