# Triage, round 2 (servers-wizard-copy-progress)

Round 2 result: 18 findings, no blockers, 7 majors. No third round was run (needs the owner's go).

Fixed in the prototype
- #1 Done with SQL left out now says "Done. One log was left out." instead of a bare "Done".
- #2 Retry now confirms: "<file> is copied now."
- #3 SQL reason reworded: cannot be read yet, waiting will not fix it, the other files are fine.
- #4 Stopped, Limited and Stuck notes: finished files kept, the file in progress starts again, "N files are still to copy, then step 7".
- #5 Quiet state now shows Resume the copy, and the note says "press Resume the copy".
- #6 Stopped tag label shortened to "Stopped".
- #11 File counts now spelled the same way in the notes and the bar.

Rejected, out of scope (approved v5 steps 1 to 5, not part of this change)
- #10, #13, #14, #15.

Deferred or rejected
- #7, #8, #9, #16, #17, #18: wording or layout taste, no task impact; revisit after the owner's review.
