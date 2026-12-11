# factory-board v4 design gate

Prototype: `docs/prototypes/factory-board/factory-board-prototype.html` (standalone, built by `docs/prototypes/factory-board/build.mjs`). Spec: `docs/factory/vision/PROTOTYPE-ITERATION-BRIEF.md`. Component decisions: `docs/prototypes/factory-board/ITERATION-2.md`.

Honest scope of this note: this is the builder's own self-audit. The Impeccable `context` launcher (`scripts/impeccable.cmd`) was not found, so it did not run and no PRODUCT.md or DESIGN.md was loaded. The audit-ai-design-slop checks were done by reading the page source and my own Playwright screenshots (4 widths, light). An independent reviewer has not seen this yet.

## Impeccable read-through (mode: Operate, dense desktop operations surface)

| Finding | Action |
|---|---|
| Verdict hero (large icon, one sentence) pushed the work below the fold and said what the strip says | Removed. Five-cell answer strip replaces it. |
| Hiding drawer covered the page it was explaining | Replaced by split-view panes on their own routes and native dialogs for the composer and previews. |
| Item rows cut their truth line ("Merged, 3 of 4 gates unm...") | Fixed: wider title column, shorter line. Remaining cuts are the item title only, and the full title is in the pane. |
| Strip cell "Blocked" ran two sentences together without a full stop | Fixed. |
| The page heading showed a heavy focus ring after every route change | Fixed: programmatic focus on `[tabindex=-1]` shows no ring; focusable controls keep a visible ring. |
| First Tab did not reach the skip link, because the page moved focus to the heading on first load | Fixed: focus management only runs on route changes, not on first load. |
| Tables overflowed the page at 390 wide (approval docs, jobs preview, decisions, evidence, efficiency) | Fixed: each table sits in a scroll region with `position: relative`; grids use `minmax(0, 1fr)`. Test checks all 9 routes at 4 widths. |
| A 17 px tall "Original notes" summary | Fixed: 24 px minimum target. The test measures targets on every route at 1440 and 390. |
| Empty commit chip on the approval page for uncommitted docs | Fixed: shows "uncommitted". |
| Overview proof panel said "0 of 12" failed gates and "12 of 54" evidence, while the Evidence page says 4 failed and 16 of 38 | Fixed: both read the same rows. |
| Focal point per screen | Overview: the two desk buttons ("Get steps", "Review and approve"), the only filled blue buttons. Approval: Approve. Others: none needed. |
| Dark mode | Colours are tokens with a dark variant. Contrast measured in light and dark. Dark was not looked at in screenshots. |

## audit-ai-design-slop

### Verdict
No P0. The strongest earlier slop pattern (the hero verdict plus four metric tiles) is removed. What remains is deliberate: one outline per panel, hairline rows, a single accent colour for the primary action, status always shown as icon plus word plus colour.

### Checked scope
- All 9 routes (Overview, Work with an item selected, Decisions, Jobs, Evidence, Health, Efficiency, Activity, Approval) in the real state at 1440, plus Overview at 1920, 1024 and 390, Decisions and Evidence at 390.
- Preview states (loading, disconnected, recovery, conductor, gate, needs, answer, several, first) were run through the automated checks (overflow, clicks, contrast, wording). I did not read screenshots of each one.
- Source: `src/*.js`, `src/board.css`.

### Findings
| Priority | Class | Pattern | Evidence | Harm | Remove or fix |
|---|---|---|---|---|---|
| P2 | Slop pattern | Big-number cells in the strip (hero-metric template) | Strip cells show "2", "1", "13", "1" in large type | Could read as KPI tiles with no meaning | Kept, but each number sits beside a sentence that says what it counts and why, and there is no sparkline, gradient or delta arrow. "Getting better?" has no number because no trend exists. |
| P2 | Slop pattern | Repeated gate dots on every item row | Eight dots on all 21 rows | Looks identical row to row | Kept: the dots are the only stage signal, and unmet gates are named in the line next to them. Removing them loses the stage. |
| P2 | Quality defect | Long Evidence gate table (38 rows) with repeated item names | Evidence page | Slow to scan | Kept: filter chips (Failed, Not current, No evidence to open) cut it. Grouping by item is a later option. |
| P3 | Quality defect | Amber-tinted cards for both desk items | Overview desk column | Two cards with the same weight | Kept: both are blocking you. The order is the priority. |
| P3 | Slop pattern | Hub lane chip in the header repeats the proof panel | Header and Efficiency | Duplicate number | Kept: it is the one place the "not your quota" wording must always be visible. |

No gradients, glow, glass, particles, decorative icon tiles, invented proof or testimonial blocks. Sample numbers are labelled "sample" under a banner. Motion: only a 150 ms chevron turn, switched off under reduced motion.

### Unknowns
- Independent reviewer, first-time-user (goldfish) read and screen reader run have not happened.
- Dark mode and the preview states have not been viewed as images.
- Impeccable launcher and detector did not run.
- Print layout not checked.

## Round 2: after the independent first-time-user review

Review: `docs/prototypes/reviews/factory-board-v4-r1.md` (PASS WITH CHANGES: 0 blockers, 15 majors, 20 minors). The builder fixed all 15 majors and the minors the coordinator listed. Below is what changed in design terms, and what the builder looked at.

| Review finding | Design response |
|---|---|
| Desk had no order and no time estimates (major 1) | One "Start here" card, ranked approvals, then decisions, then live tests; each card says "Time needed: about N min". |
| Blocked meant three things (2), counts disagreed (3), headings disagreed (4, 5) | One vocabulary: Needs you (only you can act), Blocked (stopped, cannot go on by itself), Merged not verified, In progress. Strip, desk, board chips, group headings and nav badges come from the same rows. A test compares them in all 18 preview states. |
| Green on untrusted checks (6) | Green "Passed" only when evidence opens and the commit matches. Everything else says "Recorded, unproven" with a dashed chip and a hollow dot. |
| Failed sources still showed numbers (7) | Unknown, or last known with its age, in the header chip, strip, Jobs heading, Health bars and run list. |
| "Check failed" had no next action (8) | Named in the strip, a Blocked card on the desk with "Ask Claude to look into it", counted everywhere. |
| "Queued" before saving (9), dead end when disconnected (10) | Notice says nothing is sent or run; the confirmation appears inside the dialog after saving; Ask Claude is switched off in the header while disconnected. |
| Internal codes (11) | Plain words first. Packet codes sit behind a small "i" mark with a tooltip. |
| In progress, merged rows, healthy preview, "If it stops" (12 to 15) | "Still open: ..." rows, two-line titles with PR number and merge date, merged items grouped by the next action, a healthy state with consistent numbers, and an "If it stops" panel on Health. |
| Overview scroll inside scroll, blank card at 1920 (minor 22) | No inner scroll regions. The page scrolls once and the side columns size to their content (sticky at 1100 px and wider). |

Looked at as images this round: the Overview in every one of the 18 preview states at 1440 wide; the Overview in the real state at 1920, 1024 and 390; Work, Decisions, Jobs, Evidence and Health in the real state at 1440. Not looked at as images: Efficiency, Activity and Approve in preview states, dark mode, print. At 1920 the side columns end well above the bottom of the Work board (they are sticky in use).

Still unknown: a second independent read of this round has not happened.

## Round 3 (response to `factory-board-v4-r2.md`)

The second independent review found 0 blockers, 12 majors and 18 minors. All 12 majors and 11 of the 18 minors are fixed in this build; the rest are listed in `docs/prototypes/factory-board/ITERATION-2.md` under "Round 3". The design responses:

| Review finding | Design response |
|---|---|
| Merged without a pull request read as merged (major 2, 12) | Two kinds: "merged with a pull request" and "marked merged in a report, no pull request linked". The Merge stage of a report-merged item is a dashed green ring, "marked merged, not confirmed". |
| Unproven checks looked like passes in counts (3) | Not passed means failed, unproven and not recorded; one function builds every row count. |
| Blocked said 0 when nothing could notice a stop (4) | Blocked shows `?` or `N+` with "Cannot tell: ..." when the watchdog is silent, a source is unreadable or cloud work is blind. |
| Same fact, different signal (5, 17) | One list of problems feeds the strip, the nav badge and the Health page; the real state now shows the merged-with-failed-checks note. |
| Approval page led with the wrong evidence (6, 7) | One line for this build first: who reviewed it, the verdict, open findings, or "not reviewed yet". Approve asks once in the page and then says nothing starts by itself yet. |
| Invented figures in sample states (8) | Every figure that differs from the real one carries "sample", including nav badges. |
| Jargon in headline lines (9, 10) | "Automatic mover (the conductor)", "which version was checked", plain item names, "accepted" defined once. |
| Several clocks (11) | One "as of" per figure; later events say "recorded after the capture". |
| No key to the stage dots (12) | A visible stage key above the rows. |

Still unknown: no independent read of this round has happened (the review process asked for no third pass).

## Iteration 3: simplification (8 Dec 2026)

nachi reopened the approval of build `f92dcafb` ("too complicated"). The design change, from `docs/prototypes/research/factory-simplify.md`:

| Problem in the approved build | Design response |
|---|---|
| About 30 numbers, five-cell strip, three columns, eight nav items with badges, header usage chip, stage legend, six words for "needs you or blocked" | One Home in a fixed order: a state line (icon, word, one sentence), Needs you cards (one button each), the work as four columns (Planning, Building, Checking, Delivered), and three numbers (Verified, Speed, Hands-off). At most 12 numbers, tested. |
| Everything on the first screen, nothing ordered by what the owner must do | Needs you leads. Stuck and unproven are marked in the item line with a short phrase. 13 items marked merged with no proof are one line with a Why link, not 13 rows of qualifiers. |
| Navigation that needed explaining | One Details menu (Decisions, Evidence, Jobs, Health, Efficiency, Activity, Approval while it waits). Each page opens with one sentence and folds secondary tables behind "Show more". |
| Internal names (conductor, gate, head revision, hub lanes) on the first screen | Plain words on Home in every preview state, enforced by a test. Internal names stay on Details pages, explained. |
| Honesty | Unchanged: unproven is never passed, sample figures are marked, blind states are never green ("Cannot tell"), hub load stays "not your Claude quota" on Health. |

The earlier approval is not carried over: the approve card stays in Needs you and says the earlier build was approved and that this simpler build needs approval again. No independent review of this build exists yet; the approval page says so. Details are in `docs/prototypes/factory-board/ITERATION-2.md`, "Iteration 3".
