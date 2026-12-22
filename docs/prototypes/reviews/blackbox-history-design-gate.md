# Blackbox look back: design gate

Prototype: docs/prototypes/blackbox-history/blackbox-history-PROTOTYPE.html

## Run 1 (first build)
- precheck: FAIL, 175 words on the first screen. Fixed: readings are closed until asked (108 words).
- viewport-run: refused without SPEC states; then navigation not visible on the Blackbox list. Fixed: nav moved to the header.
- Impeccable: context loading did not run (launcher not installed); read-through against reference/audit.md only, no detect.
- audit-ai-design-slop (1440 and 390, self-run): axis boxes looked like input fields, 390 axis labels collided, coverage strips had no spoken name, tab roles without tab behaviour, server menu had no Escape, made-up data not labelled. All fixed.

## Run 2 (after round 1, adversarial and polish reviews)
- precheck: 0 FAIL, 108 of 120 words. No console errors.

## Run 3 (final, after round 2)
- precheck: 0 FAIL, 14 WARN, 108 of 120 words, 60 controls clicked.
  - click-failed (12): the tool stops pressing Escape after 40 screenshots, so a dialog it opened stays up and blocks later clicks. Checked with a full error log; not a page defect.
  - click-hidden-state on "Close": closing a dialog changes nothing else. Expected.
  - contrast skipped (axe-core not installed); viewport-run measures contrast instead.
- viewport-run: 96 results (12 states, 4 sizes, dark and light).
- Impeccable and slop read-through of the final screenshots: nothing P0 or P1 open. The Impeccable launcher is still not installed.

## UX checklist (boxes not marked [auto])
Ticked: one next action per state; failure actions target the failure; complete state says so; state shown in place with words and shape; plain labels with help behind "?"; numbers carry units; way back and names consistent; old Blackbox card actions kept ("Open status", "Open charts"); whole-connection button and line on "not reachable"; Escape and dialog focus return; typed values kept; focal point and collapsed detail; SPEC and BEFORE-AFTER present.

Not ticked, with the reason:
- Real snapshot: only This PC hour statuses and four machine readings are real. The other servers, parts and Redis, MongoDB and SQL readings are made up and labelled (SPEC "Simulated vs Verified").
- Every list item leads to its explanation: parts that were not recorded are plain text; their group carries the fix.
- Plain words: "IIS", "Redis", "MongoDB", "UTC" are product and task names; reviewers did not all know them.
- Every action clicked at 390: desktop only; 390 was only checked for overflow and layout.

## Run 4 (after a last self-review)
- Fixed: "Before recording began" never showed in the older-than-kept state; the collapsed SQL group dropped the "Hidden by rule" row; made-up part readings were not clearly labelled.
- A script checked the SPEC acceptance states against the built HTML: all passed.
- precheck: 0 FAIL, 14 WARN (same as run 3), 113 of 120 words. viewport-run: 96 results.
- No fresh reviewer saw the fixes made after round 2.
