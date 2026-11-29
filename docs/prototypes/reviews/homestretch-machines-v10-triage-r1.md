# Triage, homestretch-machines-v9 (v10 file), round 1

Review: `homestretch-machines-v10-r1.md` (Codex, unchanged). One round, as ruled. Scope: Machines slots, wake, recommended slots. Screens untouched by v10 were approved in v8; findings about them are rejected here and stay with the v8 backlog.

| # | Finding | Decision |
|---|---|---|
| 1 | Slot free but two rows "Running" | Fixed: the pretend "slot free" state now shows 1 running row, 1 free slot, and the count says "1 running". |
| 2 | "No job is waiting now" beside waiting jobs | Fixed: the waiting count now comes from the queue data, not the machines payload. |
| 3 | Release running vs two running rows | Fixed: copy now says the release is not one of the listed jobs and does not use a slot. |
| 4 | "Needs you" above "Nothing to do" | Fixed: a release pause is information, so it no longer adds a "Needs you" row. |
| 5 | Offline but "Not recorded here" rows | Fixed: offline clears every running row; slot cell says "None running: the agent is not running". |
| 6 | "Online" at once after Start the agent | Fixed: the pretend machine stays offline for about 3 seconds, then comes online. Message unchanged. |
| 7 | Cores, checks, jobs jargon in "Why this number" | Fixed: "logical cores (processor threads)", "parts side by side", "one slot runs one waiting job from start to end". |
| 8 | Memory line disconnected | Fixed: says memory per run is not measured, so it is not used, and to pick a lower number if the PC slows. |
| 9 | Run not in prototype data | Rejected: prototype-only (captured data holds a few runs). The real app reads any run. |
| 10 | Release.ps1 command on Releases | Rejected: unchanged v8 Releases page. |
| 11 | Withdraw key file command | Rejected: unchanged v8 Releases page. |
| 12 | Queue "2 running" while offline | Fixed: the running count follows the pretend state (0 offline, 1 slot free). |
| 13 | Feed not reachable | Rejected: unchanged v8. |
| 14 | Add a machine command | Rejected: unchanged v8; not part of this change. |
| 15 | Drain jargon | Rejected: Drain is an existing v8 control; a one-line explanation is open for the build. |
| 16 | "Paused" beside "Allowed" | Rejected: unchanged v8 rules table. |
| 17 | Repeated waiting text on three rows | Rejected: unchanged v8 row layout; the text per row is now shorter. |
| 18 | "Who may build what" paragraph | Rejected: unchanged v8. |
| 19 | Runs 701 vs 30 | Rejected: captured-data artefact, not part of this change. |
| 20 | Check bars on Overview | Rejected: unchanged v8. |
| 21 | Activity hold reason wording | Rejected: unchanged v8 backend message. |
| 22 | Inspection coverage | Rejected: reviewer note about what it could not open; nothing to change. |
