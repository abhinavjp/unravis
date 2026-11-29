# Triage, goldfish round 1 (copy-progress)

Round 2 is needed: 8 majors.

| # | Finding | Decision |
|---|---|---|
| 1 | 100% green plus "1 file skipped" reads as all fine | Fixed: status reads "Done, 1 file not copied" in amber with the row visible |
| 2 | "Continue copying" on a stuck copy is unclear | Fixed: stuck button reads "Try again from where it stopped"; the help says files already done are kept |
| 3 | "Simulated:" notes appear far from the click | Rejected: prototype-only line; the real UI shows real state changes. The line now sits next to the footer buttons |
| 4 | "UTF-16", "plain text file" | Fixed: plain reason, UTF-16 only inside the "?" |
| 5 | Failed, skipped and not copied are three words for one thing | Fixed: one word, "Not copied"; button "Leave it out" |
| 6 | "Salt", "link" unexplained | Fixed: first screen says "connection to the server is slow"; Salt only in the "?" |
| 7 | "working out", "—" chips | Fixed: chips hidden when unknown, one "Estimating time" chip |
| 8 | "What you got" line unreadable | Fixed: shorter, "51 checked" moved into the "?" |
| 9 | Timeline dialog dead end | Fixed: one line explaining a case; the dialog ends with "Added to the case" and an "Open the timeline" button |
| 10 | Two "Close" buttons | Rejected: dialog close plus Escape is standard |
| 11 | Preview strip looks like product | Fixed: small "Preview controls" label |
| 12 | 52-row file list | Rejected: collapsed by default; real data |
| 13 | 61 vs 61.5 MB | Fixed |
| 14 | State numbers differ between states | Rejected: different moments of one copy |
