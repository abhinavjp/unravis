# Triage: in-app scheduled-cadence prototype, goldfish round 1

The saved reply condenses the Story test table and the finding bodies (Expected / What I saw / Why it lost me folded into one line each). The full text is in the session transcript.

| # | Verdict | Action |
|---|---|---|
| 1, 16 | Fixed | The status pop-up on "A real gap" now says "Partly ready", "The recorder is recording again, but there is a gap in the recording." and "Open the charts, then What happened, to see when and why.", the same word as the charts header. The wording is a sample (the real readiness text was not found). |
| 2 | Rejected | The status pop-up reports readiness and gaps only; held-back notes are not part of it in the real app. They are on What happened, which is where this prototype is about. |
| 3, 4, 5, 9, 10, 11 | Fixed in part | These controls are inert on purpose (they are other parts of the real app). The yellow bar now says "Only the path Blackbox, Open status, Open charts, What happened is live." Not made live: outside this screen. |
| 6, 8 | Rejected | The "Held back" wording was reviewed in two earlier rounds and every row carries a verdict and a "?" that says the recorder skipped one reading. The owner judges the wording here. |
| 7, 14, 15 | Rejected | Real chart and status text from the app, not changed by this feature. |
| 12 | Rejected | The visible line already says "Normal gaps, by design" and names the parts; the expanded text adds only the intervals. Same decision as earlier rounds. |
| 13 | Rejected | Notes of an unreadable format are a defensive case; saying so is enough. |

Round 2: not run. Fixes changed two lines and one status block; no blocker remains that is in scope (finding 1 fixed, finding 3 is an inert real-app control). Gate run 6 below.
