# Triage: SQL check picker, goldfish round 1 (r4a)

Source: `blackbox-status-r4a-goldfish.md` (fresh Sonnet, medium; 13 majors, 29 findings). Most majors sit on screens that already existed and were triaged in R1 to R3d; only findings about the new picker were acted on. Rule: one in, one out.

## Fixed

| # | Finding | Fix |
|---|---|---|
| 1 | Tie message (Also ticked / Also unticked) only in a hidden status line, easy to miss | Visible `tie-note` under the touched row (aria-hidden); the screen-reader status line stays |
| 2 | Choosing a starting point gives no sign of what changed | One line under the "based on" text: "Everything: 14 extra checks now ticked below." |
| 3 | SQL rows too wordy | Row shows the first sentence; the rest moves into the "What is recorded" fold |
| 4 | "Counters", "checks", "load" undefined | One-line gloss under the starting point |
| 5 | Footer "Change" unclear | "Change connection" |
| 6 | "Reset to X" unclear | "Start over from X" |
| 7 | Setup form does not say what starts | Setup note: starts with Standard, change under What to record |

## Rejected (one line each)

- Findings on screens that already existed (Connections drawer, Check connection, Fix script, Saved connections): triaged in R1 to R3d; unchanged by this work.
- "n of 13 counters" hidden: already shown on the parent row.
- Another-server View-only: by design, recorder settings only apply to the server it runs on.
- Named presets: deferred (BBCK-9).
- Hover tooltips: none used; all help is visible text or a keyboard-reachable fold.

## Round 2

Originally skipped. Run later at the coordinator's instruction on the flow-continuity build, with clumsy-user and newbie reviewers: see `blackbox-status-triage-r4bc.md`.
