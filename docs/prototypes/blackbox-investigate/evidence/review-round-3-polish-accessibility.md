# Review round 3: polish and accessibility

Reviewer: polish and accessibility check by the author, with scripts and screenshots. Not an independent reviewer.
Date: 2026-12-26
Findings: 4
Status: all fixed
html-sha256: 13e32f573f7229430c5c7b6137d03ba3ae96433eab87ffc72fc7694a91949760

Run on this version: 23 states at four desktop sizes in both themes (contrast, clipping, scrolling, focus: evidence/viewports.json); screenshots at 1440 and 390 in both themes; no sideways scrolling; focus returns to "Where are the logs?" after Server details. axe-core is not installed.

- [x] Result screens went over the word budget after the fixes (up to 147). Every listed state is at 120 or less again.
- [x] In layout C the buttons of a finding were stacked and made the rows tall.
- [x] On a phone the word after the level symbol fell onto its own line in the events list.
- [x] In layout A the tab names broke over two lines when another tab was open.
