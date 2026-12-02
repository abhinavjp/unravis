# Design gate: homestretch-branch-runs prototype

File: docs/prototypes/homestretch-branch-runs/homestretch-branch-runs-prototype.html (route `#/branch/<name>`)

## Run 1 (2026-12-02, after build)

**precheck** (`PRECHECK_NODE_MODULES=tools/e2e/node_modules`, routes `#/branch/develop` and `#/branch/master`): labels and sentences within budget, no overflow at 390 or 1440, 142 clicks all changed the page, no layout collisions, no console errors. FAIL 1: first screen 206 words (budget 120). That is the existing Overview (baseline before this change was 208), not the new branch page; the new link adds no words, and the change removed two. WARN 1: axe-core not installed. First pass found a dead click (current branch pill linked to itself); fixed by making the current branch a non-link with `aria-current="page"`.

**Impeccable read-through** (Operate mode, critique and audit; its `detect` launcher is offline): one focal point per page (branch name, then the result of its newest run). The branch page answers one question: what ran on this branch. Hierarchy: name, branch pills, verdict line, result chips with counts, rows. Rows carry result as icon plus word, then the failed step ("Where it failed") so identical "Full CI" rows are told apart. Fixed after the first look: the "Switch branch" heading was dropped and the pills moved to the top; "Where it failed" column added. Open: the verdict line sits below the pills; acceptable.

**audit-ai-design-slop** (1440 and 390): no gradient, glow, glass, icon-in-circle tiles, fake proof or motion theatre. Status never by colour alone. No em dashes. No P0 or P1.

Unknowns: contrast measured by neither tool (axe absent); real-data only, no mock rows.

## Run 2 (2026-12-02, after round-1 fixes)

**precheck** on `#/branch/develop` (118 clicks) and `#/branch/master`: all clicks changed the page, no dead clicks, no layout collisions, no console errors, labels and sentences within budget, no overflow at 390 or 1440. FAIL 1: Overview first screen 208 words (budget 120), unchanged from the baseline before this change. WARN 1: axe-core not installed.

Note: a "Page crashed" seen earlier was caused by wrapping the sweep in a shell `timeout` that killed the browser; the sweep needs about 2 minutes. Run it without a wrapper.

Round-1 fixes in this run: "Open latest run" link text, Stopped chip, tooltips on Fast gate and Full CI, running-state sentence, "Showing N of M" line, friendly dead-end note with links to the latest develop and master runs.
