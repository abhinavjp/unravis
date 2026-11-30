# Design gate: scheduled-cadence tour prototype

Runs: rounds 1 to 3 ran during the build and fix passes (no P0 or P1 left after round 3); their report text was only delivered as hand-back and was not saved. The final run below is the last gate before delivery. Fix pass 4 changed copy and the step-5 target only; precheck re-run after it: 0 FAIL, first screen 56 words.

## Final run (precheck 0 FAIL; audit-ai-design-slop at 1440 and 390, P0/P1 only)

## Verdict
No P0 or P1 defects found in `D:\Scratch\wt-sc\web\prototype\scheduled-cadence.html` at 1440x900 and 390x844, dark and light. The new work holds up. The chips, toast, example-day tag and strip text all pass contrast. The 8-step tutorial, the 3-step local tours and the gap action all behave correctly on both widths. Stubs toast and live controls do not. The remaining observations are P2 or lower and are listed under Unknowns, not as gating findings.

## Checked scope
Chromium via Playwright over file://, with `prefers-color-scheme` set to dark and to light. There is no theme switch: the header theme button is a `data-stub`. Scripts and screenshots are in `C:\Users\Abhinav\AppData\Local\Temp\gate-final`. No repo file was edited.

**States covered at both widths**
- landing
- Blackbox drawer
- status pop-up
- Charts (all views)
- What happened for all five example days, driven from the yellow prototype-controls bar
- gap action "Show Windows events near 10:21 and 10:35" in "A real gap"
- toast on stub controls (e.g. "Scan this PC")

**Tutorial checks**
- The 8-step tutorial was stepped through at both widths.
- Each popover is on-screen and does not cover its target. Text is readable.
- Focus moves in on start and returns on end. The Tab trap holds.
- Esc skips. Arrow keys work.
- The tutorial sets `#win` and `#proto` inert while running.
- The example-day swap shows the tag "Example day, for this step only", then the toast "Back to your own data."
- The panel and status "Start the tutorial" variants were run, and so were the 3-step local tours from the Tutorial memory buttons (First visit, Seen before, New server, After reset).

**Contrast**
- I used getComputedStyle plus the WCAG formula, including `color-mix` results, since axe is not installed.
- All text I measured passes AA in light and dark.
- The lowest text ratio is 6.14:1, the "⚠ Earlier gap" chip in light.
- The lowest non-text ratio is 3.68:1, the toast and tour-popover border in light. That clears the 3:1 minimum.
- The tag "Example day, for this step only" and the new strip text pass in both schemes.

**Touch, overflow and focus**
- All interactive elements are at least 44px at 390, including `.bbc-gap-action` (full width, 44px). There was no horizontal overflow.
- A keyboard Tab sweep through the drawer, status, Charts and What happened showed a 2px solid `#7ff0d0` focus ring on buttons, summaries and inputs. Nothing was clipped, covered or off-view. Tab wraps out of the page to browser chrome rather than into the layer behind.

**Stub versus live**
- Stubs toast "Not part of this prototype. The real app does this." and the toast clears after about 3s.
- 6 hours, Show, Open status of the running server, Open charts, the "?" help, "Got it", the Counters tab and the Charts and What happened view switches do not toast.

**Gap action**
- It opens the Windows events section and scrolls it into view (heading at y=688 at 1440, y=505 at 390).
- The 7036 row lists 10:21 and 10:35.

## Findings
| Priority | Class | Pattern | Evidence | Harm | Fix |
|---|---|---|---|---|---|
| none | | No P0 or P1 found | See Checked scope | | |

## Unknowns
Notes below are P2 or lower and were not verified further.

- **Tour step 5 and local step 1 copy.** "Start here to see where recording stopped…" spotlights the explanatory "What this shows" strip, not the notes or table it describes. The spotlight is on-screen and readable but points slightly short of the copy. Fix: retarget the step, or reword it to describe the strip.
- **Toast.** It is bottom-centre, detached from the pressed control, not dismissible, and lasts about 3s. Repeated presses with the same text may not re-announce to a screen reader, which I did not test. The prototype stubs are not in the real product, so impact is low.
- **Heading focus.** `#windows-events-title` takes programmatic focus after the gap action and has no visible indicator, because `[tabindex="-1"]:focus { outline:none }` at line 151. This is acceptable for a scroll target, but a sighted keyboard user gets no cue about where focus went.
- **Layout at 390.** The What happened header stack is about 300px tall before the controls. The gap action and "Start the tutorial: this screen" are equal-weight secondary buttons.
- **Not verified:**
  - reduced-motion behaviour under emulation (only the CSS rule at line 96 was read)
  - screen-reader announcements
  - real dark-mode switching (only `prefers-color-scheme` was used)
  - light-mode tour screenshots (checked numerically only)
  - the real app's behaviour for the stubs

**Largest single improvement:** none is required to pass the gate. If one change is made, retarget the tour step 5 and local step 1 spotlight, or its copy, so the spotlight sits on the notes or table the text describes.