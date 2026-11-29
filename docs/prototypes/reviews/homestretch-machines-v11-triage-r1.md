# Triage: homestretch-machines-v11 round 1

Reviewer answer: `homestretch-machines-v11-r1.md` (unchanged). Fixed or rejected, one line each.

| # | Finding | Decision |
|---|---|---|
| 1 | Held state still says Running and "2 running" | Fixed. Rows show "On hold" or "Finishing step"; header reads "N running · M on hold · K waiting"; chips and the job list agree. |
| 2 | Free slot and "3 waiting" together | Fixed. The waiting line is hidden when the machine has a free slot; a "busy" wait reason cannot show while a matched machine has a free slot. |
| 3 | After "Start the agent" nothing says what happens | Fixed. Button becomes a disabled "Starting…" for 90 s; text says jobs wait in the queue and what to run if it does not appear. |
| 4 | Pause option mentions one build, but two jobs and a release run | Fixed. Option counts the running jobs and says each pauses after its current step; a note says the release carries on and is not held. |
| 5 | "Why 3" needs outside knowledge | Fixed. Three plain lines: one core per job, the biggest check's jobs at once and the division, pick lower if the PC slows down. |
| 6 | "Allowed" vs labels unclear | Fixed. Note now says Allowed means the project may use the PC; a job asking for a missing label waits and the Queue says which. |
| 7 | Add-a-machine steps need outside knowledge | Rejected here. Machine onboarding is its own approved redesign prototype; this page keeps the exact command the agent needs today. |
| 8 | "Nothing needs you" vs "stable unknown" | Rejected. Overview is approved v8 and out of scope for the Machines revision; logged for the Releases pass. |
| 9 | Release pause text unclear about when jobs start | Fixed. "New jobs start when it ends, and only if a slot is free. Nothing to do." |
| 10 | Feed unreachable has only "Check again" | Rejected. Releases page is untouched in v11; logged for the Releases pass. |
| 11 | Overview banner jargon | Rejected. Approved v8 wording, not part of this change. |
| 12 | Overview "Idle" vs a running develop job | Rejected. Overview is approved v8; logged. |
| 13 | "GitHub agrees?" blank cells | Rejected. Approved v8 table, outside this scope; logged. |
| 14 | "List it in the projects file and restart" | Rejected. Describes the real mechanism today; project onboarding is in the redesign prototype. |
| 15 | "Holds stop Promote only" | Rejected. Holds page is unchanged and not in scope. |
| 16 | Repeated waiting text on every row | Fixed. Shortened to one sentence per cause. |
| 17 | Rules note packs three ideas | Fixed. Cut to two short sentences (see 6). |
| 18 | Two places for the same permission | Fixed. Matrix header now says it is one rule per project and that Rules… shows the same rules from the machine's side. |
| 19 | "All projects" shown but "Shows once…" | Fixed. Now "Available once there are two or more projects." |
| 20 | Large empty space beside machine details | Fixed. Card body is two columns at 1000 px and wider (status left, slots and jobs right). |
| 21 | Demo selector covers content at 390 px | Rejected. Prototype-only control, not part of the product; it can be collapsed. |
| 22 | Check bars without a legend | Rejected. Approved v8 Overview element; logged. |
| 23 | Not every control visited | Rejected as a defect. Precheck clicks every control (113 clicked, 0 inert) and the flow script covers each dialog and state change. |
