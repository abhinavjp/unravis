# Servers skip-copied prototype: triage of goldfish round 2

Round 2 had no blocker and 5 majors. Most majors point at demo-only buttons or controls that already exist in the app.

| # | Finding | Decision |
|---|---|---|
| 1 | Continue does nothing | Fixed in part: title says "Demo only. In the app this goes to the next step." Button stays inert on purpose (prototype is not wired). |
| 2 | Back does nothing | Same as 1. |
| 3 | Hint not tied to a button | Fixed: hint starts "Get again:" and the button title equals the hint. |
| 4 | Get again starts at once, new folder unnamed | Rejected: the folder is app-internal and the earlier copy is kept; no confirmation needed because nothing is deleted. |
| 5 | Review dialog repeats the list | Rejected: existing app control, not part of this change. |
| 6 | Timer chips do not move | Rejected: demo-timer artifact; real data updates them. |
| 7 | Same sentence 3 to 4 times | Rejected: repeats are the screen-reader announcement and the overall panel; visible text already trimmed in round 1. |
| 8 | Three wordings for one idea | Fixed: "Already on this PC" everywhere. |
| 9 | "same size and date" unclear | Rejected: wording stays; it is the real rule. |
| 10 | Show-files header says "On the server" | Fixed: "Copied from <folder> on the server". |
| 11 | "copied now 0 MB" under "Copied to your PC" | Fixed: title "Already up to date", no "copied now" part. |
| 12 | Stopped state: partial new folder | Rejected: existing behaviour (resume carries on). |
| 13 | Demo bar looks disabled | Rejected: demo bar, not in the app. |
| 14 | Unexplained names | Rejected: existing app copy. |
| 15 | Repeated subtitle | Rejected: existing app copy. |
| 16 | Review dialog modal | Rejected: native dialog behaviour. |

No round 3 is run (rule: no third round without asking).
