GOLDFISH REVIEW, round 1
Reviewer: GPT-6, effort: medium

## Tasks
1. **Partly:** Releases says “0.1.0-rc.69 Verified” and “Feed OK,” but also “stable channel unknown” and “Feed not reachable from this PC.” Opening “Release logs and details” says “Code checks on this commit … Failed.” I cannot tell whether the release someone meant is fine or what stable users have.
2. **Partly:** “PR 493 go-tests-2-3 failed at Go - tests (shard 2 of 3)” identifies a named place. The run lists five failures and “process completed with exit code 1,” but I cannot explain the cause or see a fix. For PR 485, “needs permission to run checks” says what is missing, but not how to grant it.
3. **Partly:** “The run, in order” groups work under “Started first” and “Started after the one before.” The queue says two jobs are running, but the queue does not say which step within each is running or what comes after it. “Preflight,” “Tag,” “Build,” “Sign,” “Publish,” “Feed,” and “Verify” appear for the completed release, but their meanings require guessing.

## Story test
| Screen / state | Where am I | What happened | Where is the problem | Steps | Everything fine | Next action |
|---|---|---|---|---|---|---|
| Overview — landing | P: Unravis and Homestretch appear, but their relationship is unexplained. | P: A main branch failed its last full check; two are re-checking. | P: PR 493, PR 485 and two branch checks are named; their relationship to the release is unclear. | N: No overall sequence. | N: Failures are visible; release membership is not recorded. | P: Click either “Log”; the corrective action is unclear. |
| Runs — click “Runs 672” | P: A list of checks, with 90 loaded out of 672. | P: Rows have mixed results. | P: “Where it failed” names technical steps. | N: No sequence across runs. | N: Failed and running rows remain. | Y: Click a run. |
| Queue — click “Queue 2” | P: A list of running and recently finished jobs. | Y: Two are running; none wait. | P: Recent failures are named technically. | N: Order of jobs is stated, not the steps inside each. | N: Recent jobs failed. | Y: “Open run” or “Retry”; I cannot tell whether retry is appropriate. |
| Releases — click “Releases 24” | P: Versions are grouped by “rc channel” and “stable channel,” terms I cannot explain. | P: rc.69 was verified; stable is unknown. | P: Stable feed is unreachable; the effect is unclear. | N: Not until “Verification and timing” is opened. | N: Stable version is unknown. | Y: “Check again.” |
| Verification and timing — Releases → “Verification and timing” | P: Details for rc.69. | Y: Seven named release steps passed. | P: No failure shown here; code checks appear elsewhere. | P: The steps are listed, but their meanings are not explained. | P: Verification passed; that does not establish overall health. | P: “Release on GitHub” or “Build log on GitHub”; I do not know which helps. |
| Release logs and details — Releases → “Release logs and details” | P: Details for rc.69. | P: It is “Live, verified,” but its code checks failed. | P: “bd077e5 local” is named; I do not know what it identifies. | N: “Could not read this: Not part of the prototype data.” | N: Failed checks contradict any broad reading of “verified.” | Y: “Try again,” though the missing data message gives no reason to expect success. |
| Promote to stable — Releases → “How to promote to stable” | P: Instructions for an action outside this screen. | P: Nothing has been promoted by opening it. | P: The action needs PowerShell and a signing passphrase. | P: A sequence is described in technical words. | N: I cannot determine readiness. | P: “Copy” is clickable; carrying out the copied command needs outside knowledge. |
| Withdraw — Releases → “How to withdraw” | P: Instructions to withdraw rc.69. | P: Nothing has been withdrawn by opening it. | P: A key file and PowerShell are required. | N: Effects are described, not a usable procedure for me. | N: I cannot decide whether withdrawal is needed. | P: “Copy”; I cannot complete the action from the screen. |
| Machines — click “Machines 1” | P: “local” is “This PC.” | Y: It is online, accepting runs, and both slots are busy. | N: No machine problem is identified. | N: Two running jobs are listed without their internal steps. | P: The machine appears available, but both slots are occupied. | P: “Rules and drain”; I cannot explain “drain” before opening it. |
| Rules and drain — Machines → “Rules and drain” | P: Settings for local. | Y: It is ready with two busy slots. | N: No problem identified. | N: No run sequence. | P: The machine is ready, but this does not establish release health. | P: “Drain this machine” or “Deny”; I cannot tell that either is needed. |
| Add a machine — Machines → “Add a machine” | P: Instructions for another PC. | N: No machine has been added. | N: No problem identified. | P: A command and a token requirement are shown. | N: Not answered. | P: “Copy”; running it and obtaining the token need outside knowledge. |
| Holds — click “Holds 0” | P: Temporary blocks on promotion. | Y: “No hold is active.” | N: No active hold; other blockers may exist. | N: No release sequence. | P: No hold does not mean promotion can proceed. | Y: “Start the hold,” but I have no reason shown to do so. |
| Earlier holds — Holds → “Earlier holds” | P: Four past holds. | Y: All four are “Lifted.” | N: No active problem shown. | N: No current steps. | P: Past holds ended; current release health is unanswered. | P: Navigate elsewhere; no action on a past row is shown. |
| Activity — click “Activity 15” | P: A read-only record of changes. | P: People and tools drained, resumed and placed or lifted holds. | P: One entry says a hold was refused; its technical reason is difficult to interpret. | N: Not a release sequence. | N: History alone does not establish current health. | P: Click a filter or navigate elsewhere; there is no corrective action here. |
| Full CI · PR 493 — Overview → “PR 493” | P: One check, apparently belonging to PR 493. | Y: Five jobs failed and seven passed. | P: Five named jobs and steps are listed; causes remain technical. | P: Groups show ordering; individual job steps require selection. | N: Five failed. | Y: “See the log,” but no repair action is clear. |
| Fast gate · PR 358 — Overview → “PR 358” | P: One check for PR 358. | Y: All four jobs passed. | N: No failure in this check. | P: Two groups show order; job names need outside knowledge. | P: This check passed; the whole release remains unknown. | P: Select a job; no release action is offered. |
| PR 490 / unavailable run — Overview → “PR 490” | P: A run page, but its identity is no longer shown. | N: “The run could not be read.” | P: “This run is not part of the prototype data.” | N: None shown. | N: Cannot tell. | Y: Click “Runs” to return; no way to inspect this run. |
| Cancel confirmation — Queue → first “Cancel” | P: A prompt within the running develop row. | N: No cancellation has occurred yet. | N: No reason to cancel is given. | N: No internal steps. | N: Not answered. | Y: “Keep it” or “Yes, cancel it.” |
| Retry confirmation — Queue → first failed row’s “Retry” | P: A prompt within the PR 493 row. | N: No retry has occurred yet. | P: The failed job is named in the row. | N: No internal steps. | N: Failure remains. | Y: “Yes, run it again” or “Keep it”; I cannot tell whether retry would help. |

## Scan test
Takeaway in one sentence: Something failed, two things are re-checking, and two pull requests need attention.

Scan or read: read

Visual or wall of text: The large failure headline scans; the tables require reading small labels and technical strings. The heaviest visible block is the “Main branches” table and its failure lines, followed by the “Pull requests” table.

Rough words on first screen: 170

## Findings
1. [blocker] [disconnected] “Verified” on Releases and “Code checks on this commit … Failed” under “Release logs and details.”
   Expected: A clear answer about whether this version is safe to regard as finished.
   What I saw / thought: The same version is “Verified,” while its code checks failed; stable is also unknown.
   Why it lost me: I cannot tell what “verified” covers without opening another section, or whether the failed checks affect users.

2. [blocker] [no-next-step] “PR 485 dependabot needs permission to run checks” in Overview.
   Expected: A visible action to give the required permission or reach the place that does.
   What I saw / thought: The available action is “Log”; the table says the author is not in an “allow-list.”
   Why it lost me: I know something needs permission but cannot complete that task from the instruction.

3. [blocker] [no-next-step] “go-tests-2-3 failed at Go - tests (shard 2 of 3)” and “process completed with exit code 1” for PR 493.
   Expected: What failed in understandable terms and a concrete action.
   What I saw / thought: Named jobs, numbered steps and a test identifier, with “See the log.”
   Why it lost me: I cannot identify the cause or repair from those words.

4. [major] [disconnected] “Needs you” → PR 493 “Log” and the five failures on “Full CI · PR 493.”
   Expected: The highlighted failure to explain the whole problem.
   What I saw / thought: The run has five failed jobs, including one marked “Failed first,” while the overview highlights another.
   Why it lost me: I do not know which failure caused the others or which one deserves attention first.

5. [major] [outside-knowledge] “Local failed · GitHub passed” on Overview.
   Expected: A plain explanation of the disagreement and its consequence.
   What I saw / thought: Two places report different results for PR 493.
   Why it lost me: I cannot tell which result governs the release or which one to trust.

6. [major] [no-next-step] “How to promote to stable” on Releases.
   Expected: A way to complete the action I came here to perform.
   What I saw / thought: “Today you run it in PowerShell on this PC,” followed by a command and a signing passphrase requirement.
   Why it lost me: I do not know where PowerShell is, how to run the command, or where to get the passphrase. This requires **outside knowledge**.

7. [major] [wrong-signal] “It builds the newest master commit that has green checks. That may be a newer commit than 0.1.0-rc.69; it only takes the version number from the rc” in “Promote to stable.”
   Expected: Promoting the displayed candidate would promote that same thing.
   What I saw / thought: The version number can be retained while different content is built.
   Why it lost me: I could believe I was promoting the verified candidate when the instruction says the content may differ.

8. [major] [dead-end] “Release logs and details” → “Could not read this: Not part of the prototype data.”
   Expected: Details or a useful explanation of what I can inspect instead.
   What I saw / thought: Tabs and “Try again,” but no content.
   Why it lost me: I cannot investigate the failed code checks there.

9. [major] [dead-end] Overview → “PR 490” → “The run could not be read. This run is not part of the prototype data.”
   Expected: The stopped run’s details.
   What I saw / thought: An error and a route back to Runs.
   Why it lost me: The visible row invites inspection but cannot answer what happened beyond its summary.

10. [major] [disconnected] “2 running · 0 waiting” and “Now and next” in Queue.
    Expected: The current step and what follows for each running job.
    What I saw / thought: The two jobs and their occupied slots, but not their current internal steps or next steps.
    Why it lost me: “Now and next” describes queue order, while my question is about progress within the work.

11. [major] [jargon] “1 Started first,” “2 Started after the one before,” and job cards in “The run, in order.”
    Expected: An unambiguous sequence of steps.
    What I saw / thought: Several jobs share a numbered group, and one job has “Step 5.”
    Why it lost me: I must guess whether cards within a group run together and how a job differs from a step.

12. [major] [no-next-step] “Feed not reachable from this PC” on the stable channel.
    Expected: An explanation of what I can do if “Check again” cannot reach it.
    What I saw / thought: Stable users’ version is unknown and “Check again” briefly says “Checking again…”
    Why it lost me: I cannot resolve the missing answer or tell whom to contact.

13. [major] [wrong-signal] “Pause the queue” on Queue.
    Expected: An immediate visible explanation or change near the button.
    What I saw / thought: After clicking, I could not tell from the page text that anything happened.
    Why it lost me: I cannot tell whether the queue is paused or whether the click worked.

14. [major] [jargon] “Drain this machine” in Machines → “Rules and drain.”
    Expected: A plain action whose effect I can predict before choosing it.
    What I saw / thought: “Use Drain to take a machine out of service without losing a job.”
    Why it lost me: I still cannot tell when it becomes unavailable or how it relates to the two running jobs.

15. [major] [outside-knowledge] “Add a machine” → `unravis-ci serve --repo abhinavjp/unravis`.
    Expected: Steps I can perform on the second PC.
    What I saw / thought: A command and a requirement for a “GitHub token with write access to the repository.”
    Why it lost me: Running the command and obtaining that token require **outside knowledge**.

16. [major] [disconnected] “No hold is active” and “Other conditions can still block Promote” on Holds.
    Expected: A way to see those other conditions.
    What I saw / thought: The screen names their existence without identifying them.
    Why it lost me: I cannot establish whether promotion is possible.

17. [minor] [wrong-signal] “Releases” and “Queue” headings in the lower Overview.
    Expected: The headings to navigate to the pages named in the top bar.
    What I saw / thought: Clicking them expanded information on the Overview instead.
    Why it lost me: Identical labels produce different destinations or actions.

18. [minor] [jargon] The coloured bars under “Checks” in Overview.
    Expected: A way to understand what each bar represents.
    What I saw / thought: Small coloured bars with no visible legend in the first screen.
    Why it lost me: I cannot tell what a bar counts, its order, or what its colour means.

19. [minor] [too-much-text] “Fit and permission are separate…” under “Who may build what” on Machines.
    Expected: A short explanation of the choice beside the rule.
    What I saw / thought: A paragraph introducing labels, permission and forks before the table.
    Why it lost me: I must decode several new concepts before deciding what “Change” does. A short help item could hold the explanation.

20. [minor] [too-much-text] “Queue order and commands” on Queue.
    Expected: The order and available actions in plain words.
    What I saw / thought: Several paragraphs followed by commands and placeholders such as `<id|pr>`.
    Why it lost me: The instructions mix queue rules with command syntax. A collapsed command reference would be easier to skip.

21. [minor] [too-much-text] “Promote to stable” instructions on Releases.
    Expected: The essential decision and action to be easy to find.
    What I saw / thought: Multiple long sentences about locks, commits, signing, publishing and verification before the command.
    Why it lost me: I must retain several unfamiliar conditions at once. Short steps and collapsed detail would reduce the load.

22. [major] [other] Coverage of interactive states.
    Expected: To inspect every control and state requested.
    What I saw / thought: I inspected the main pages, representative run results, disclosures and confirmation prompts, but did not complete every filter, row action, appearance option, release tab, or confirmation outcome.
    Why it lost me: Findings cannot be treated as a complete inventory of every reachable state.

## Balance
too wordy; if too wordy, the three worst places: “Queue order and commands,” the “Promote to stable” instructions, and “Who may build what.”

## Words I could not explain
Homestretch: product name in the top bar.

Unravis: project selector in the top bar.

branch, main branch, develop, master: Overview headline and “Main branches.”

PR, pull request: “Needs you” and “Pull requests.”

Full CI, Fast gate, workflow: Runs and run details.

check, full check, local check: Overview and Releases.

re-checking: Overview headline and branch rows.

shard: PR 493 failure.

baseline: develop failure line.

commit and short identifiers such as `09a60de`: Runs and Overview.

head: stopped rows in Runs.

push: Queue and Runs.

job, step, run: Queue and run details; their boundaries are unclear.

slot: Queue and Machines.

local: branch rows, Queue and Machines.

GitHub: Overview, Runs and Releases.

allow-list: PR 485 row.

release candidate, rc, stable, channel, promote: Releases and Holds.

Verified, smoke test, feed, Feed OK: Releases and release details.

Preflight, Tag, Build, Sign, Publish, Verify: “Verification and timing.”

withdraw, signed control file, key file, signing passphrase: “How to withdraw.”

release lock: promotion and withdrawal instructions.

PowerShell: promotion and withdrawal instructions.

drain, fit, labels, forks: Machines.

token, repository, write access: “Add a machine.”

hold, lift: Holds and Activity.

Command line, Claude: Activity filters.

exit code 1, race detector, gates, lint, package: failed run details.

## Outside knowledge used
None is sufficient to answer the tasks from the screen alone. Understanding branches, pull requests, commits, CI, GitHub, command lines, tokens, signing, and release channels would require knowledge the screen does not provide.