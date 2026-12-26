# Review round 1: first-time users (two real rounds)

Reviewer: two different first-time users (claude-sonnet-5-6, medium effort, each a fresh agent with no background)
Date: 2026-12-26
Findings: 56
Status: all fixed
html-sha256: 13e32f573f7229430c5c7b6137d03ba3ae96433eab87ffc72fc7694a91949760

Neither reader saw the version with this hash. The first saw 4f9bdf696b56 (28 findings), the second 02ffc060c8ee (28 findings: 12 major, 16 minor, no blocker). The final version was checked by the author only.
Unchanged replies and triage: docs/prototypes/reviews/blackbox-investigate-r1.md and docs/prototypes/reviews/blackbox-investigate-r2.md

Second reader:

- [x] 1. The two to start with always stay first; the others follow under "Also stood out, earliest first:".
- [x] 2. Web requests are now one of 16 checks, so web speed is a finding with its own number, or a ruled-out row. Needs engine change (d).
- [x] 3. "Places to look, not proof." is always visible under the title.
- [x] 4. The zone is named the app's way, once, under From and To: "London time (GMT+0)". It follows the app's time zone setting.
- [x] 5. The boxes always hold real times, the range shown, and "Check this time" uses them.
- [x] 6. The marks now run from the first slow reading to 14:22, and the chart says "Marked: 6 of 18, first and highest." Needs engine change (b).
- [x] 7. At 390 the page scrolls to the marked chart; "Clear marks" there scrolls back to the finding.
- [x] 8. The message names "Start recording" in Blackbox status and has a button that opens it, in Charts and in What happened.
- [x] 9. "Where are the logs?" on the finding opens Server details with the files list open; "Back to Charts" returns.
- [x] 10. The charts of the first findings are drawn in B.
- [x] 11. The same three charts are drawn in C.
- [x] 12. Every row has a meaning, or "Unravis has no meaning for this event. Look up 37 in Event Viewer." Sources have plain names, so the two 129 rows differ.
- [x] 13. "Hide details" and "Clear marks".
- [x] 14. Chart order is fixed; an extra chart is added at the end.
- [x] 15. One time per finding, on its card. The line above the cards has none.
- [x] 16. One row per check: five rows for five.
- [x] 17. The row starts with a dash; the "?" buttons in the rows are gone.
- [x] 18. One short reason per row, chosen by the engine's reason code; the long text is only a tooltip. Needs engine change (f).
- [x] 19. Removed.
- [x] 20. The note now starts with "Prototype only:". The app opens the real settings.
- [x] 21. The title shows the time, which changes; when the whole range is already checked the button gives way to "You can choose a longer time range above."
- [x] 22. A time that still fits is kept; else the page says "14:05 to 14:30 is outside this range, so its answer was cleared."
- [x] 23. Stop keeps the times.
- [x] 24. With a wrong time no answer is shown, and "Swap them" fixes it.
- [x] 25. "Unravis never opens these files." and "On the server, open the newest file."
- [x] 26. The coloured edge and the Start mark are gone.
- [x] 27. Each bar has its start and end time under it, and the shaded block is gone.
- [x] 28. The note now starts with "Prototype only:" and says the view opens as it does today.

First reader (fixes as made then; some were replaced by the second reader's fixes above):

- [x] 1. New example recording: the disks are slow while Windows records the stalls, so they stand out. The real engine can still rule disks out in that case: engine gap 1 in SPEC.md.
- [x] 2. The times stand above the table; press one to see only that minute. The answer has no time per row, so this uses the per-level times that are really there.
- [x] 3. The button opens 10:40 to 11:40 with 11:10 to 11:40 checked, and still says the recorder was stopped.
- [x] 4. What happened now says the Blackbox was stopped.
- [x] 5. Both tabs open a page that says "Not part of this change. This view stays as it is today."
- [x] 6. It lists programs with their average processor use. The processor card opens it.
- [x] 7. Closing Charts shows the status window with its real "Server details" button. The website card says the way. No new link inside Charts, because the app has none.
- [x] 8. One line says where to start; those cards come first, and every card shows its next step.
- [x] 9. A web response time chart is drawn, and "Not checked: web speed" says it is not one of the 15 checks. Engine gap 2.
- [x] 10. B has From, To and Check this time, and dragging works.
- [x] 11. Hidden, the card still says "6 things stand out" and the time. Dragging opens it again.
- [x] 12. Both boxes and the chart show the day when the range covers two days.
- [x] 13. One rule in all layouts: the same length just before, with the real times behind "?". The same time now gives the same count in every layout.
- [x] 14. Over 60 minutes a line says to pick only the slow part. The engine still judges a query on its average over the time (SPEC.md, gap 6).
- [x] 15. "A query began running differently". The term execution plan is only in Details.
- [x] 16. "Database work was held up, waited 37 s". Session numbers are gone.
- [x] 17. The button stands beside "SQL Server: not recorded."
- [x] 18. "SQL Server not checked: ask a server administrator."
- [x] 19. The pills are gone. The query code is plain text in Details.
- [x] 20. Both close the window and show the status window behind it.
- [x] 21. One short reason per row; the long reason is behind "?" and is not repeated.
- [x] 22. A small bar list.
- [x] 23. That box is gone. The cards to start with carry the mark, so there is one set of names.
- [x] 24. A key with the two marks: "one reading" and "same minute".
- [x] 25. Plain names, % and ms on the scale, the Perfmon name in a tooltip. The build keeps today's labels; changing them for all charts is a separate item.
- [x] 26. "Web server error log" and "Open the newest file in this folder." HTTP.sys is in the tooltip.
- [x] 27. Source "Unknown", meaning "Not known: its source could not be read".
- [x] 28. On a phone the question and the answer come before the charts.
