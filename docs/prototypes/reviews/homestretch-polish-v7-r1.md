GOLDFISH REVIEW, round 1
Reviewer: GPT-6, effort: medium

## Tasks
1. Partly: “0.1.0-rc.69 Verified,” “On GitHub Yes,” and “On the update feed Yes” describe one release. But “stable channel unknown” and “Feed not reachable from this PC” mean I cannot tell what stable users have. The overview also says “A main branch is failing”; I cannot tell whether that makes the completed release unsafe.
2. Partly: “PR 493 go-tests-2-3 failed at Go - tests (shard 2 of 3)” leads through “Log” to five failed jobs and “Step 5.” The error says “TestRunHostWithSelectedTargetsRecordsCleanly” and “exit code 1,” but I cannot explain the cause or see an action that fixes it. PR 485 “needs permission,” but its overview action is also just “Log.”
3. Partly: The running check says “2 of 12 jobs running” and marks two jobs “Running · Step 4.” It also says “7 more jobs will start when these finish; names show once they start,” so I cannot tell what comes next. The release detail lists seven passed steps, but their names need outside knowledge.

## Story test

Y/P/N means yes, partly, or no. I reached the pages through their navigation labels, the failed run through PR 493’s “Log,” the release detail through “View release,” the run filters through their status buttons, and the running detail through “Full CI · Push to master.”

| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Overview, first screen | P: Homestretch / Unravis; their relationship is unexplained | A main branch is failing while two checks run | P: PR 493 and PR 485 are named; branch failure cause is not | N: no sequence | N: “Failed,” “stable unknown” | Click PR 493 “Log” |
| Runs, All | P: a list of checks; “run” and “workflow” are unexplained | 90 of 672 runs are loaded | P: “Where it failed” names technical steps | N: list does not show a sequence | N: 18 failed | Click “Full CI · PR 493” |
| Runs, Failed | P: filtered runs | 18 are labelled failed | P: technical names in “Where it failed” | N | N | Open a failed run |
| Runs, Running | P: filtered runs | Two are running | P: no failure yet is established by this list | N | P: still running | Open “Full CI · Push to master” |
| Runs, Passed | P: filtered runs | 20 are labelled passed | P: no problem identified in the filter | N | P: only these checks passed | Open a passed run |
| Runs, Stopped | P: filtered runs | 50 are labelled stopped | P: reasons include “a newer head … arrived” | N | N: significance is unclear | Open a stopped run |
| Full CI · PR 493, from “Log” | P: one check, with jobs and a log | Five jobs failed and seven passed | P: job and step names are precise but the cause is opaque | P: three groups; individual step order is hidden | N: five failed | Click “See the log” or “Next failed job” |
| Full CI · master, running | P: one check on master | Two jobs are running; none have failed yet | P: no failure yet | P: current jobs shown; seven future names hidden | P: unfinished | Click a running job |
| Releases | P: versions in two channels | rc.69 was verified; stable is unknown | P: stable feed cannot be reached from this PC | N: collapsed initially | N: stable users’ version is unknown | Click “Check again” |
| Releases, “View release” | P: details for 0.1.0-rc.69 | Seven release steps passed | P: stable remains unknown elsewhere on the page | P: Preflight through Verify, but meanings are unexplained | P: this release is verified; overall state is unresolved | Click “Release on GitHub” or “Build log on GitHub” |
| Queue | P: jobs running or waiting on machines | Two run; none wait | P: recently finished rows name failed jobs | P: “Now and next” shows running jobs, but not their internal steps | N: recent failures remain | Click “Open run” |
| Machines | P: PCs and their slots | local is online and both slots are busy | P: no machine fault shown | N: jobs are listed without their steps | P: online does not establish that checks passed | Click “Rules and drain” |
| Holds | P: temporary blocks on promotion | No hold is active | P: other conditions can still block promotion, but are not identified here | N | P: no hold does not mean promotion is possible | Click “How holds work” or “Start the hold” |
| Activity | P: a record of actions on this PC | Fifteen actions are listed, including a refused hold | P: the refused row gives a technical reason | N | P: it is a history, not a present health verdict | Click an activity filter |

I did not complete every available interaction or visit every individual run and release state. I cannot report what happened for controls and states I did not reach.

## Scan test
Takeaway in one sentence: Something in Unravis is failing, two things are running, and stable is unknown.

Scan or read: read

Visual or wall of text: The failure banner and counts scan, but the reason and implications require reading; the densest block is “Needs you,” especially the PR 493 line and its smaller “Local failed · GitHub passed” line.

Rough words on first screen: 125

## Findings
1. [blocker] [no-next-step] “PR 485 dependabot needs permission to run checks” and its “Log” link on Overview  
   Expected: An action that lets me address the permission.  
   What I saw / thought: I was told someone needs permission, but the visible action was “Log.”  
   Why it lost me: I cannot tell who can grant permission or where to do it.

2. [blocker] [no-next-step] “What failed” and “See the log” on Full CI · PR 493  
   Expected: What caused the failure and what I can do about it.  
   What I saw / thought: Five failed jobs, “process completed with exit code 1,” and a test identifier.  
   Why it lost me: The screen locates failed checks but does not give me a concrete corrective action.

3. [major] [disconnected] “A main branch is failing” beside “rc.69 verified, stable unknown” on Overview  
   Expected: To know whether the branch failure affects the release.  
   What I saw / thought: A failure and a verified release share a banner without an explained relationship.  
   Why it lost me: I cannot answer whether the release is fine without guessing.

4. [major] [no-next-step] “stable channel unknown” on Releases  
   Expected: To establish which version stable users have.  
   What I saw / thought: “Feed not reachable from this PC” and “Check again.”  
   Why it lost me: The screen offers a retry but no visible way to resolve an unreachable feed if it stays unreachable.

5. [major] [dead-end] “How to promote to stable” and “How to withdraw” on Releases  
   Expected: Instructions when I select either label.  
   What I saw / thought: The controls are unavailable; their hover text says the operations run in PowerShell today.  
   Why it lost me: I cannot use these apparent help actions, and PowerShell is unexplained.

6. [major] [hidden-state] “7 more jobs will start when these finish; names show once they start” on the running Full CI · master check  
   Expected: To see what comes next.  
   What I saw / thought: Seven future jobs have no names.  
   Why it lost me: I cannot tell the remaining steps or what completion will involve.

7. [major] [jargon] “process completed with exit code 1” and “TestRunHostWithSelectedTargetsRecordsCleanly” in PR 493’s log  
   Expected: A plain explanation of what went wrong.  
   What I saw / thought: A number and a long identifier.  
   Why it lost me: Neither tells me the cause or remedy.

8. [major] [disconnected] “Local failed · GitHub passed” on Overview  
   Expected: To know which result determines whether PR 493 is safe.  
   What I saw / thought: Two opposing results with no explanation of their relationship.  
   Why it lost me: I cannot resolve the disagreement from this line.

9. [major] [wrong-signal] “Running” beside “failed 18 h ago” in the master row on Overview  
   Expected: One understandable current result.  
   What I saw / thought: Running and failed appear on the same row.  
   Why it lost me: I have to infer that they refer to different checks or times.

10. [major] [wrong-signal] Coloured bars under “Checks” in the Main branches table on Overview  
    Expected: To know what the bars count, their order, and what each colour means.  
    What I saw / thought: Small bars of different heights and colours without a visible key.  
    Why it lost me: I cannot translate the shape into a result or identify a specific problem.

11. [major] [outside-knowledge] “Verified,” “rc channel,” and “stable channel” on Releases  
    Expected: To know who receives the version and what verification covers.  
    What I saw / thought: rc.69 is verified, while stable is unknown.  
    Why it lost me: I need outside knowledge to interpret the channels and cannot tell whether “Verified” means everything is fine.

12. [major] [jargon] “Preflight,” “Tag,” “Build,” “Sign,” “Publish,” “Feed,” and “Verify” in release detail  
    Expected: To understand each step and its result.  
    What I saw / thought: Seven passed labels with durations.  
    Why it lost me: The order is visible, but the work and consequences are not.

13. [major] [jargon] “a newer head 09a60de6e4 arrived” in stopped Runs rows  
    Expected: To know why stopping was acceptable and whether I need to act.  
    What I saw / thought: An unfamiliar term followed by an identifier.  
    Why it lost me: I cannot tell what replaced what or whether the work finished.

14. [major] [disconnected] “Runs 672” in navigation versus “All 90” and “90 of 90 loaded (672 in all)” on Runs  
    Expected: A clear explanation of which 90 I am seeing and how to reach the others.  
    What I saw / thought: Three counts with different scopes.  
    Why it lost me: I cannot tell whether missing runs matter to my task.

15. [major] [jargon] “Rules and drain” on Machines  
    Expected: To understand the effect before choosing it.  
    What I saw / thought: “Drain” is paired with rules, and hover text also uses “drain.”  
    Why it lost me: I cannot tell what will stop, when, or whether this affects running work from the label.

16. [major] [disconnected] “No hold is active. Holds stop Promote only; checks keep running. Other conditions can still block Promote” on Holds  
    Expected: To know whether promotion is currently possible.  
    What I saw / thought: No hold exists, but unspecified other conditions may block it.  
    Why it lost me: I cannot identify those conditions or see how to check them here.

17. [minor] [wrong-signal] “Appearance” in the desktop header and palette icon on the mobile first screen  
    Expected: The same recognisable label on both sizes.  
    What I saw / thought: Mobile shows an unlabelled palette icon.  
    Why it lost me: I cannot tell from the icon alone what it opens.

18. [minor] [hidden-state] “Failing for” and “Checks” columns on the mobile Overview  
    Expected: The same information as the desktop branch rows.  
    What I saw / thought: The mobile table shows only “Result,” “Branch,” and “Started.”  
    Why it lost me: The previous failure time and check bars disappear without a visible indication that information was omitted.

19. [minor] [too-much-text] “Fit and permission are separate. A machine needs the right labels to be able to run a job, and the rule below to be allowed. Pull requests from forks never run on your machines.” on Machines  
    Expected: To understand the rule for the displayed machine and project.  
    What I saw / thought: A three-sentence explanation introduces several unfamiliar concepts.  
    Why it lost me: I must decode “fit,” “labels,” “forks,” and “pull requests” before using the table. A short rule and “?” help would be easier to scan.

20. [minor] [too-much-text] “A record of changes people and tools made to this PC’s queue, machines and holds. Read-only. See who paused a machine or put a hold on a project, and when.” on Activity  
    Expected: To recognise what the table contains.  
    What I saw / thought: A long explanation repeats information already expressed by the rows and columns.  
    Why it lost me: I read the introduction before discovering the table. A short “Read-only history” label would suffice.

## Balance
too wordy; if too wordy, the three worst places: the Machines “Fit and permission are separate” explanation, the Activity introduction, and the repeated technical names and metadata in the Runs table.

## Words I could not explain
Homestretch / Unravis: header and Overview  
main branch / develop / master: Overview  
rc.69 / stable / channel: Overview and Releases  
PR / pull request: Overview and Runs  
go-tests-2-3 / shard: Overview and failed run  
Local / GitHub: Overview  
dependabot: Overview  
checks / run / workflow / Full CI / Fast gate: Overview and Runs  
commit / push / head: Runs  
slot / job: Queue and Machines  
go-race / linux-gates / desktop-sidecar / build: failed run  
baseline / exit code / cache: failed run  
Preflight / Tag / Sign / Feed / Verify: release detail  
promote / withdraw: Releases and Holds  
drain / labels / forks: Machines  
hold: Holds  
command line / Claude: Activity  
7f9778a and other short identifiers: Overview and Runs  
coloured bars: Main branches, Overview

## Outside knowledge used
Recognising GitHub as an external service, PR as a pull request, branches and commits as code concepts, CI as automated checking, a release candidate as a pre-stable version, and exit code 1 as a failure signal would all require knowledge the screen does not provide.