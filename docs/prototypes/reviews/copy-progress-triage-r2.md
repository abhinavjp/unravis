# Triage, goldfish round 2 (copy-progress)

| # | Finding | Decision |
|---|---|---|
| 1 | Stop copying does not change the screen | Fix: Stop switches to a "Copying stopped" state (title, bar, Continue copying) |
| 2 | "Simulated" wording | Fix the toasts to "Preview:"; keep the label above the retry reason (it is simulated, owner asked for the label) but call it "Preview example" |
| 3 | Retryable counter shows 1 problem, shows 2 | Fix: count both ("2 files not copied") |
| 4 | 52 vs 51 checked contradiction | Fix: drop the 51 line from the "?" |
| 5 | Leave it out: no consequence, warning stays | Fix: one line "Left out files are not added to the timeline."; after leaving out the header turns neutral "Done, 1 file left out" |
| 6 | No wait or act guidance | Fix: one line under the status in Quiet and Stuck states |
| 7 | Full bar with a problem | Reject: the amber status and "1 file not copied" sit directly under it; 100% is true of what could be copied |
| 8 | Titles do not follow state | Fix: "Copy finished" for finished-with-problem and retry; "Copying stopped" for limit and stop |
| 9 | "Waiting" twice | Fix: Quiet-state Blackbox chip "Quiet" |
| 10 | Quiet state has no instruction | Covered by 6 |
| 11 | Hidden Retryable control | Reject: it is a variant toggle of Finished-with-problem, labelled in the strip |
| 12 | Numbers frozen without Play | Reject: preview-only; Play exists |
| 13 | Two entrances to the file list | Reject: Show files per row and the full list are both in the app today |
| 14 | "What you got" repeats server name | Reject: kept so the line stands alone when copied or read aloud |
| 15 | Phone footer covers content | Reject: the preview strip is scaffolding, not the product |
| 16 | "Your files are safe" answers no worry | Fix: shorter "Slow link. Nothing restarts if you wait." |
| 17 | Salt and "piece" jargon in "?" | Fix: plain words |
| 18 | No case name after adding | Fix: "Added to UK server investigation" |
| 19 | "Show files" never says Hide | Fix |
| 20 | Paths not labelled | Fix: "On the server:" prefix |
| 21 | Warning behind a "?" | Covered by 4 |
| 22 | No light/dark switch | Reject: follows the system setting |

Round 3: none (rule). Fixes are text and small state changes, about a tenth of the screen.
