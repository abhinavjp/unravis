# UI gate review r1: Runs on a branch (reviewer answer, unchanged)

Review of "Runs on <branch>" (screenshots only; nothing edited or built).

(a) Visual defects
1. r10/r11, all 8 looks: the "Branch: X x" chip's close x is a tiny glyph, roughly 8-10px, inside a chip about 18px tall. It is a control in this slice and is under 24px (44px on phone). The audit did not flag it, so it is probably not measured as a target. Severity: medium. Fix: pad the x button to at least 24x24 (44 on phone).
2. Phone r10/r11: the Time/Started line is centered and detached from the row above it, as in the prototype. Severity: low, not a regression.
3. Phone r10/r11, both themes: the three-chip switch (All runs / develop / master) looks about 28px tall. The chips are not flagged, but under the 44px phone guideline. Severity: low-medium. Check the chip height.
4. Desktop r10: the verdict reads "Failing Open the failed run" with only a font-weight change between "Failing" and the link. Severity: low.
5. Dark and light are consistent. No clipping, overlap, sideways scroll or low contrast found in the slice. The search placeholder is cut off ("PR, branch, step, commi"). It is the same in the prototype, so it is existing behaviour. Severity: low.
6. The brand link (115x22 desktop, 22x22 phone) and the search input (169x22) small-target warnings are existing Runs-screen elements. Mentioned, not counted.

(b) Confusing wording
1. r11 (no recorded run): "No recorded run yet." sits above "No run matches. Clear the search or pick All to see every run again." The second line is generic empty-table text. The user has not searched, and "All" is already selected. It reads as an error and gives wrong advice. The right message here is something like "No runs on develop yet. Runs appear here after the next push." Severity: high for first-time users, because it is the first thing they see for an empty branch.
2. The verdict word ("Failing", "Running") is bold with no separator before the sentence. "Failing for 39 h 11 min Open the failed run" and "Failing Open the failed run" read as one run-on line. Add a separator or put the link on its own. Severity: low-medium.
3. r10: "Open the failed run" appears next to a table that has a single failed run, so it is fine here. On develop the verdict says "A new full check is running now. Open the failed run", which is fine.
4. "1 of 1 on this branch" and "waited 5 s median for a machine" are jargon-ish. Severity: low.

(c) Built vs prototype (fid1, 6 shots)
1. Overview, develop and master at 1440 and 390 are visually identical: same heading, chips, verdict, filters, chip and table, with only live-data differences. No layout, spacing or wording drift.
2. The master heading is monospaced for the branch name in both, and develop is not. Both builds match, but this is inconsistent between the two branches. Severity: low, and it is in the approved prototype.
3. r11 is not covered by the prototype side-by-sides, so the empty-state wording could not be compared.

Verdict: FIX
Must-fix:
1. Replace the empty-state text on a branch with no runs ("No run matches. Clear the search...") with a branch-specific message.
2. Enlarge the tap area of the chip's close x to at least 24px (44px on phone).
Optional: add a separator after the verdict word; check the phone chip height.
