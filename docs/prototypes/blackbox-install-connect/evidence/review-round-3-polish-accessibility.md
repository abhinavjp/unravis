# Review R3: visual polish and accessibility (simulation, Playwright, dark and light, 1920x1080 and 1280x720)

Contrast measured in page. All text in both themes passes AA (lowest: hint, sumstat 7.3 dark / 7.9 light; saved-note 12px 7.3; yellow bar text 11.1). Input borders all >= 3:1. Chip, warning box and error text pass. No control under 24px. Every input, button and summary has an accessible name. Radio groups are fieldsets with legends. All 78 tab stops show a focus style. prefers-reduced-motion works (0 animated elements when set).

## Findings, most severe first
1. FAIL, reflow and zoom. At 200% (640x360 CSS) the scroll area is 32px tall, the footer overlaps content ("Skip to review" prints over the gloss), page scrolls sideways (scrollWidth > innerWidth) and the yellow bar clips "Certificate". At 150% (853x480) the scroll area is 88px, still sideways overflow. At 1024x576 it is 184px. Fix: below ~700px height let the dialog body, not the footer, take the space (collapse rail labels, put the header inside the scroll area, drop the footer note); at <=900px width wrap the yellow bar and remove sideways overflow.
2. Errors are not announced as errors. Check results (wrong password, unreachable, certificate) use role=status (polite). Fix: role=alert for the failed outcomes, keep status for success. The "Failed" chip beside it is plain text.
3. Errors are not tied to inputs. Measured: none of server, port, certmode, pem, hcert, maddr, mauth, mu, mp, menc has aria-describedby. The "looks like another computer" hint, the trust warning and test failures are not linked to #server. Fix: aria-describedby to the hint/error id and aria-invalid on failed fields.
4. Focus is lost after Place. After the 1s "placing" wait the focused Next button is replaced and document.activeElement becomes BODY. The success line is role=status but nothing is focused. Fix: move focus to the "Placed" heading (tabindex=-1) or Done.
5. Focus is not trapped. The dialog is aria-modal, but Tab runs through the yellow bar buttons and back. (Scaffolding only; real build needs a trap and inert background.)
6. Placed screen: one 14px line in a 500px empty panel, rail still shows step 8 active as if unfinished, no success cue. Fix: mark all 8 steps done, add a check icon and a large title, show the next action.
7. Scroll position is kept between steps: the Review step opens scrolled and clips the "Basics" heading. Fix: scrollTo(0,0) on each step change.
8. Wasted height at 1920x1080: dialog 702px of 1080 with a 390px scroll area (526px of content), so it scrolls while 300px of screen is empty. Fix: height = min(content, 100vh - 160px) so 1080p needs no scroll.
9. Footer layout at 1280x720 on step 4: Back / Skip on one row, the note and Next on a second row left-aligned; the Review step puts Next right. Fix: one row, Back left, note and Next right, Skip as a quiet button in the same row.
10. Button styles are mixed: Back is class secondary-button but renders borderless like a link; Check connection has a border. Fix: make Back a visible secondary style.
11. Rail steps are buttons: confirm they disable or explain when later steps are not reachable.
12. Dark "Place on this PC" measured 1.1:1 in the in-page script right after the error. This looks like a mid-transition reading (the screenshot shows dark text on mint); re-measure after 300ms.

## Evidence
Screenshots in C:/Users/Abhinav/AppData/Local/Temp/rv3 (not in repo). Simulated: all outcomes (yellow bar). Verified in page: contrast, names, targets, focus, reduced motion, zoom.

VERDICT: FAIL
