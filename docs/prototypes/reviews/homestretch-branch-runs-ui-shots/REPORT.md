# Unravis UI audit report

Run: 2026-12-02 06:49 UTC | Build: demo build of this checkout | Demo clock: 2026-10-20 09:00 UTC | Browser: Chromium via Playwright 1.64.1

Looks checked: desktop 1440 px and phone 390 px wide, each in dark and light theme. Data: the built-in demo (`--demo`), never real sources.

## Verdict: PASS

- Screens: 2. Screen looks checked: 8. Not reached: 0 (0 new). Skipped: 0. Not on this build: 0.
- New errors: **0**. New warnings: 16. Known errors: 0. Known warnings: 0. Notes (info): 54.
- PASS means no new errors and no newly unreachable screen. "Known" means listed in `tools/uiaudit/baseline.json` with a reason or backlog item.

## How to read this

- **ERROR** is something a person would see as broken: sideways scroll, cut-off text, overlapping controls, unreadable text, console errors.
- **warn** is a likely flaw to judge: a tap target under 24 px, text under 11 px, controls a few pixels off line.
- **info** is a note (for example text shortened with "..."). Only counted here; the full list is in `data/*.json`.
- Each screenshot is the whole screen (the window is stretched to the content). Red boxes are errors, orange boxes are warnings; the number is the row number in the table above it.
- Screens come from `tools/screens/screens.json` (the user-guide screens) plus `tools/uiaudit/extra-screens.json`.

## Problems by kind

| Check | What it means | Errors | Warnings | Notes | New |
| --- | --- | ---: | ---: | ---: | ---: |
| small-target | A button or link is smaller than 24 x 24 px (or under 44 px on a phone). | 0 | 16 | 54 | 16 |

## Problems on screen

New problems, and all errors (marked with their backlog item when they are known). Known warnings are counted in the next section.

### r10-branch-runs

Runs screen filtered to one branch (#/runs?branch=...): heading, branch switch, verdict line, the branch's own runs only, counts from the server own=1 filter.

#### r10-branch-runs - desktop-dark

| # | Level | Check | Where | What | Known |
| ---: | --- | --- | --- | --- | --- |
| 1 | warn | small-target | Homestretch, overview | Tap target is 115 x 22 px (the web accessibility rule WCAG 2.2 asks for at least 24 x 24). | NEW |
| 2 | warn | small-target | Search runs | Tap target is 169 x 22 px (the web accessibility rule WCAG 2.2 asks for at least 24 x 24). | NEW |

![r10-branch-runs desktop-dark](shots/r10-branch-runs__desktop-dark.png)

#### r10-branch-runs - desktop-light

| # | Level | Check | Where | What | Known |
| ---: | --- | --- | --- | --- | --- |
| 1 | warn | small-target | Homestretch, overview | Tap target is 115 x 22 px (the web accessibility rule WCAG 2.2 asks for at least 24 x 24). | NEW |
| 2 | warn | small-target | Search runs | Tap target is 169 x 22 px (the web accessibility rule WCAG 2.2 asks for at least 24 x 24). | NEW |

![r10-branch-runs desktop-light](shots/r10-branch-runs__desktop-light.png)

#### r10-branch-runs - phone-dark

| # | Level | Check | Where | What | Known |
| ---: | --- | --- | --- | --- | --- |
| 1 | warn | small-target | Homestretch, overview | Tap target is 22 x 22 px (the web accessibility rule WCAG 2.2 asks for at least 24 x 24). | NEW |
| 2 | warn | small-target | Search runs | Tap target is 169 x 22 px (the web accessibility rule WCAG 2.2 asks for at least 24 x 24). | NEW |

![r10-branch-runs phone-dark](shots/r10-branch-runs__phone-dark.png)

#### r10-branch-runs - phone-light

| # | Level | Check | Where | What | Known |
| ---: | --- | --- | --- | --- | --- |
| 1 | warn | small-target | Homestretch, overview | Tap target is 22 x 22 px (the web accessibility rule WCAG 2.2 asks for at least 24 x 24). | NEW |
| 2 | warn | small-target | Search runs | Tap target is 169 x 22 px (the web accessibility rule WCAG 2.2 asks for at least 24 x 24). | NEW |

![r10-branch-runs phone-light](shots/r10-branch-runs__phone-light.png)

### r11-branch-runs-none

Runs screen filtered to a branch that has no runs of its own.

#### r11-branch-runs-none - desktop-dark

| # | Level | Check | Where | What | Known |
| ---: | --- | --- | --- | --- | --- |
| 1 | warn | small-target | Homestretch, overview | Tap target is 115 x 22 px (the web accessibility rule WCAG 2.2 asks for at least 24 x 24). | NEW |
| 2 | warn | small-target | Search runs | Tap target is 169 x 22 px (the web accessibility rule WCAG 2.2 asks for at least 24 x 24). | NEW |

![r11-branch-runs-none desktop-dark](shots/r11-branch-runs-none__desktop-dark.png)

#### r11-branch-runs-none - desktop-light

| # | Level | Check | Where | What | Known |
| ---: | --- | --- | --- | --- | --- |
| 1 | warn | small-target | Homestretch, overview | Tap target is 115 x 22 px (the web accessibility rule WCAG 2.2 asks for at least 24 x 24). | NEW |
| 2 | warn | small-target | Search runs | Tap target is 169 x 22 px (the web accessibility rule WCAG 2.2 asks for at least 24 x 24). | NEW |

![r11-branch-runs-none desktop-light](shots/r11-branch-runs-none__desktop-light.png)

#### r11-branch-runs-none - phone-dark

| # | Level | Check | Where | What | Known |
| ---: | --- | --- | --- | --- | --- |
| 1 | warn | small-target | Homestretch, overview | Tap target is 22 x 22 px (the web accessibility rule WCAG 2.2 asks for at least 24 x 24). | NEW |
| 2 | warn | small-target | Search runs | Tap target is 169 x 22 px (the web accessibility rule WCAG 2.2 asks for at least 24 x 24). | NEW |

![r11-branch-runs-none phone-dark](shots/r11-branch-runs-none__phone-dark.png)

#### r11-branch-runs-none - phone-light

| # | Level | Check | Where | What | Known |
| ---: | --- | --- | --- | --- | --- |
| 1 | warn | small-target | Homestretch, overview | Tap target is 22 x 22 px (the web accessibility rule WCAG 2.2 asks for at least 24 x 24). | NEW |
| 2 | warn | small-target | Search runs | Tap target is 169 x 22 px (the web accessibility rule WCAG 2.2 asks for at least 24 x 24). | NEW |

![r11-branch-runs-none phone-light](shots/r11-branch-runs-none__phone-light.png)

## Known problems (on the baseline)

None.

## Screens that could not be reached

None.

## All screens

"clean" means no errors or warnings. Each cell links to the screenshot.

| Screen | desktop-dark | desktop-light | phone-dark | phone-light |
| --- | --- | --- | --- | --- |
| r10-branch-runs | [2 W](shots/r10-branch-runs__desktop-dark.png) | [2 W](shots/r10-branch-runs__desktop-light.png) | [2 W](shots/r10-branch-runs__phone-dark.png) | [2 W](shots/r10-branch-runs__phone-light.png) |
| r11-branch-runs-none | [2 W](shots/r11-branch-runs-none__desktop-dark.png) | [2 W](shots/r11-branch-runs-none__desktop-light.png) | [2 W](shots/r11-branch-runs-none__phone-dark.png) | [2 W](shots/r11-branch-runs-none__phone-light.png) |

## What is checked, and what is not

Checked on every screen and look: sideways page scroll, elements past the window edge, cut-off or spilling text, overlapping controls and headings, tap targets, text contrast, text size, rows and stacks off line by a few pixels, broken pictures, code words on screen, missing names and labels, duplicate ids, heading jumps, wrong-brightness surfaces, console errors, failed requests and server errors.

Not checked here: text drawn inside charts (canvas), colour behind gradients and pictures (skipped, counted in the data files), moving parts (motion is turned off), real data, and the Windows-only screens a Linux run cannot reach (listed above). Whether a screen is pleasant to use still needs a person; this report finds the mechanical faults.

Rerun: `cd tools/uiaudit && npm ci && npx playwright install chromium && node run-audit.mjs` (see README.md).
