# Homestretch v5, round 1 triage

| # | Finding | Decision | Reason |
|---|---|---|---|
| 1 | Banner says failed while branches say Running | Fixed | Banner now says "last check failed, re-checking now" with links to the failed and the current run. |
| 2 | rc.69 "verified" beside failed commit checks | Deferred | Both are true facts (release smoke test vs commit checks). Needs a data-model decision, not a wording tweak. |
| 3 | Dead-end run links | Fixed | 5 more real runs captured; the master failed run behind the banner now opens. Remaining dead ends are a prototype-data limit (the real app reads every run). |
| 4 | No next action on Needs-you items | Deferred | A hint on the dependabot row broke the 120-word first-screen budget; the refusal text is CI-owned (BL-771). |
| 5 | Banner vs "First failure" tag disagree | Fixed | Both tags shown: "Failed first" and "The cause named above"; banner job listed first. |
| 6 | Holds shows contradictory state | Rejected | Prototype shim never changes state; the real app does. |
| 7 | Upcoming jobs not named | Fixed | Group "Not started yet" with a count and the note that names show once they start (the data does not list them). |
| 8 | 9 disagreements vs 5 rows | Deferred | Live data filter, not UI; tracked for the CI thread. |
| 9 | Appearance panel too large | Deferred | Separate settings redesign, not part of this request. |
| 10 | Failed step named "Every gate passed" | Rejected | Real step name from the workflow. |
| 11 | Passed bars grey on running run | Fixed | Root cause was a missing colour for the "finished" step state; CSS added and verified. |
| 12 | "0 s seen" | Fixed | Now plain elapsed time. |
| 13 | Group labels unclear | Fixed | "Started first / Started after the one before / Not started yet". |
| 14 | "Later" chip on buttons | Fixed | Chip removed. |
| 15 | Check again shows nothing | Deferred | Real-app behaviour, outside the screens in this request. |
| 16 | Pause shows only "nothing changed" | Rejected | Prototype shim message. |
| 17 | Three clocks for one job | Deferred | Needs a labelling pass across Runs and Queue; backlog. |
| 18 | Activity chip counts vs rows | Deferred | Count includes the hidden test group by design; chip wording to revisit. |
| 19 | Log toolbar crowded | Deferred | Log viewer unchanged in v5. |
| 20 | Internal ids in text | Deferred | Audience is technical; ids link to the log. |
| 21 | Machines page jargon | Deferred | Backlog. |
| 22 | Pushes bars lack a legend | Fixed | Column header tooltip explains the colours. |
| 23 | Filters on finished run | Deferred | Minor; backlog. |
| 24 | Three durations | Deferred | Labelling pass, same as 17. |
| 25 | Tab count 672 vs 90 loaded | Deferred | Real paging behaviour, backlog. |
