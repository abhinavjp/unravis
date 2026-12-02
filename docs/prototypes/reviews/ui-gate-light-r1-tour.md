# UI gate, light theme, round 1: tour (read-only Sonnet reviewer, answer saved unchanged)

Cost: $0.20

I looked at the 17 wide shots and 6 of the 390 px tiles (04 p1/p2, 14 p1, 01 p1, 12 p1, 16 p2). I did not open the other 390 tiles.

### Verdict
The light theme mostly holds up. Status colours, the timeline hatching and the error banner are all readable on white. Two things are wrong: the "Normal gaps, by design" box has near-invisible white row labels, and two of the "light" files are actually dark-theme captures.

### Findings
| # | Severity | Where | What you see | Smallest fix |
|---|---|---|---|---|
| 1 | major | UIT-TOUR-14-1440-light, UIT-TOUR-04-1440-light | In the dashed "Normal gaps, by design" box the row labels are near-white on white and almost unreadable: "Normal gaps, by design", "Log and settings file locations", "Server details", "SQL Server error log", "Watched programs' processor and memory", "Web server processes". Only the values ("every 2 minutes") show. In the 390 version (UIT-TOUR-14-390-light-p1) the same labels are dark and fine, so the wide light theme is missing a text colour on these labels. | Give the label elements the normal light-theme text colour instead of the dark-theme `--fg`/white. |
| 2 | major | UIT-TOUR-02, 05, 07, 08, 11 and 15-web-a (all `-1440-light.png`) | The files say light but show the dark theme: black panel, light text, teal "Next" and "Done" buttons. The theme switch did not apply in those runs, so they prove nothing about the light theme. | Recapture them after forcing the light theme; check that the theme is set before the tour starts. |
| 3 | minor | UIT-TOUR-01, 03, 04, 09 (1440 light); UIT-TOUR-01 and 04 (390 tiles) | During the tour, the "Back" button is grey text on a grey border and looks disabled. It is probably meant to be, on a "1 of 1" tour. With the step shown as "5 of 8" in UIT-TOUR-09, Back is dark and looks enabled, so the two states can be told apart. | None needed if Back is disabled on purpose. If it isn't, darken its text. |
| 4 | minor | UIT-TOUR-01, 03, 04, 09 (1440 light) | Under the tour dim layer, the table rows beside the tooltip are covered or cut ("hat" instead of "What", "Timeline of this..."). That is expected for a spotlight, but the tooltip hides the "When" column and the first rows. | Not a light-theme problem; leave it, or move the tooltip below the spotlight. |
| 5 | minor | UIT-TOUR-04-390-light-p1 and p2, UIT-TOUR-01-390-light-p1 | The dim layer covers only the first screen height. Below "Timeline of this time range" the undimmed page behind shows through ("500 completed", "5.0x the earlier period", the chart). The tour looks broken at the cut line. It may only be a full-page-capture effect. | Make the overlay `position:fixed` over the full page, or ignore it if it is a capture artefact. |
| 6 | minor | UIT-TOUR-13-1440-light | The error banner ("The recording share did not answer. Check that the share is reachable, then press Try again.") has pale pink fill and a thin red border. It is readable, but the red is weak. "Try again" does look like a button. The rest of the panel is empty white, and "Start the tutorial" is absent. | Optional: a stronger red border or left bar. |
| 7 | minor | UIT-TOUR-10, 15-web-c (1440 light) | The "Disk low" heading is plain black bold text. It looks the same as the "working normally" heading in the other shots, so the warning does not stand out. The small amber dot in the table is the only warning cue. | Add an amber icon or tint to the "Disk low" line. |
| 8 | minor | UIT-TOUR-12 and 16 (1440 light) | Strings such as "Crash dump: <img src=x onerror=alert(1)>.dmp" appear as plain text, which is correct. Long runs of "qqqq…" and "kkkk…" end with "…", so truncation works. A first-time investigator may not know what "Recorder note: kkkk…" means. | None. |

### Not judged
- The 390 tiles I did not open: 02, 03, 05–11, 13, 15-web-a and 15-web-c (p1 and p2), plus 01 p2, 12 p2, 14 p2, 16 p1.
- The full-page 390 files `UIT-TOUR-*-390-light.png` in ui-shots, for which I used the tiles instead.
- The dark or blurred page behind the modal at 1440 px (the narrow strip at the screen edge), which is not legible.
- Colour contrast ratios, which I judged by eye only.
