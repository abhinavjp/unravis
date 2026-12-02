# Triage: goldfish round 1 (servers-wizard-copy-progress)

Round 1: 21 findings (2 blockers, majors #3 to #13). Result in `servers-wizard-copy-progress-r1.md`.

## Fixed
- #1 (432.1 MB vs 98.5 MB): the reviewer had ticked extra machines. Ticked machines now show their own panels outside the collapsed "Copy options", so the total always matches what is on screen.
- #2 (Open the timeline looks dead): the timeline view now shows the case name, the file counts and a note that the files are part of the case.
- #3 percent did not follow bytes: percent is now computed from bytes done over the plan total.
- #4 Quiet and Stuck gave no instruction: both now say what to press ("Stop, then Resume the copy" and "Resume the copy").
- #5 "Continue" meant two things: the copy-again button is now "Resume the copy"; "Continue" only moves to the next step.
- #6 limited state jumped to step 7: it now stays on step 6 with "Copy was cut at 20 minutes" and "Resume the copy".
- #12 failed file title and tag: title "Copy finished, 1 file failed", tag "1 file failed. Retry it below."
- #14, #15 case hint and options copy: reworded in plain words.

## Rejected
- #7, #8, #9, #10, #11, #13, #16, #17, #20: all about steps 1 to 5, which nachi approved in v5. Out of scope here.
- #18 (where are the files on my PC): checked in the real build, where the open-folder action exists.
- #19 (Stopped does not say files are kept): the Stopped text already says "Every file already copied is kept."
- #21 "Pulled copy, last sample": nachi's own wording (BL-733). Kept.
