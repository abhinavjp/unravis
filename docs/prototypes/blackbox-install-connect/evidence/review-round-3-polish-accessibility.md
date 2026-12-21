Reviewer: visual polish and accessibility (fresh agent)
Date: 2026-12-21
Findings: 4
Status: open items
html-sha256: afb6185192d459bbae0daa3e8b731f4ca396645caa09ca932e35a585b42332c4

Method: Playwright scripts outside the repo, 1280x720 and 1920x1080, dark and light, steps 4 to Review, Placed, admin error, plus 640x360, 853x480, 1024x576 (zoom). All simulated.

## Earlier findings re-checked
- Zoom/reflow: FIXED. Dialog scales (640x360: footer in view). Sideways scroll (1100px) comes only from the yellow bar and shell bar, out of scope.
- Errors announced: FIXED. Failed results are role=alert with aria-live assertive; success is status. Admin error is role=alert and takes focus (DIV#resbox).
- Scroll reset on step change: FIXED (scrollTop 200 becomes 0).
- Rail: FIXED (plain list items, not buttons).
- Dark Next/Done 1.1:1: was a transition reading. Settled values: dark rgb(3,19,14) on rgb(63,214,176), light white on rgb(11,107,87). Both pass.
- 1920 height (700px dialog): accepted as matching the real app.
- Focus trap: out of scope.
- Reduced motion: 0 animated elements. Focus style on every dialog tab stop.
- Contrast: 0 text nodes under 4.5:1 on steps 4 to 7, Review, Placed and error states, both themes, both sizes.
- Targets: none under 24px.

## Open findings
1. Focus is lost after a successful Place. After the 1s wait, document.activeElement is BODY in both themes. The next Tab reaches Done. Fix: focus the "Placed" title or Done. (The admin error path already does this.)
2. Placed screen is still weak. It has one 14px line in a roughly 410px empty body. There is no check icon and no large success cue. The rail still shows step 8 as "8 Review" (current), not done, although the title says "Placed". Fix: mark all 8 steps done, add a check and title, state the next action.
3. Footer on step 4 at 1280x720 and 1920x1080 is two rows. Row 1 has Back left and "Skip to review..." right. Row 2 has the note and Next. This takes about 120px. Review uses one row. Back looks like plain text on step 4 and Review, not like a secondary button. Fix: one row (Back left, note, Skip and Next right) and a visible secondary Back.
4. Failed checks are not tied to the field. After wrong password, cannot reach or certificate, #server has aria-describedby="serverhint" only and aria-invalid is null (measured). Fix: add the result id to aria-describedby and set aria-invalid on failed fields.

Evidence: screenshots in D:/Scratch/us-run/r3p (outside the repo).

VERDICT: FAIL
