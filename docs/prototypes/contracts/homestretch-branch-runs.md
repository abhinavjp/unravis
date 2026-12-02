# Contract: homestretch-branch-runs

Prototype file: D:/Scratch/hs-branchruns/docs/prototypes/homestretch-branch-runs/homestretch-branch-runs-prototype.html (also on the branch claude/hs-branch-runs, commit 82a9fc6b; Desktop copy homestretch-branch-runs-prototype.html)
Approved by nachi: 2026-12-02 ("Approved", cited by the coordinator at 06:28 UTC; asked for at 2026-12-02 05:12 UTC as "open the Runs screen with the branch filter")
Review trail: docs/prototypes/reviews/homestretch-branch-runs-v2-r1.md, -v2-r2.md, -v2-triage.md

Container: the existing Runs page, filtered by `#/runs?branch=<name>`. Not a new page, drawer or modal. Clicking a branch (develop, master) anywhere opens this view; clicking one run opens the existing run page.
Layout regions: heading ("Runs" or "Runs on <branch>"), branch switch nav (All runs / develop / master), verdict line, filter row (chips, search, status), runs table.

| Component | Widget type | Notes |
|---|---|---|
| Heading | h1 | "Runs on develop" in branch view, with the branch in mono |
| Branch switch | nav of pill links | Current one is a span with aria-current="page"; also shown on the plain Runs page |
| Verdict line | one paragraph under the switch | "Failing for X", "Passing", "Running", "No recorded run yet", plus a note and "Open the failed run" link when the latest full check failed |
| Branch chip | removable chip with a clear link | "Branch: develop ×", clears to #/runs |
| "Latest per PR or branch" tick | checkbox | Hidden in branch view and ignored there |
| Count line | text | "N of M on this branch"; M is the server total |
| Runs table | table | Same columns as plain Runs; push and scheduled runs of that branch only, no pull requests |
| Overview branch rows and headline | link | Branch name goes to the branch view; "Open latest run" in the now cell still opens the run |
| Run page breadcrumb | breadcrumb | "Runs / develop / this run" for branch runs |
| Run-not-readable state | empty panel | Links to the branch views, taken from the overview |

Key states (one screenshot each in docs/prototypes/reviews/homestretch-branch-runs-shots/):
1. plain-runs: Runs page with the branch switch
2. develop-rechecking: develop failed earlier, new check running
3. master-failing: master failed
4. overview: branch rows and headline link to the branch view
5. run-breadcrumb: run page shows the branch step
6. run-error: run could not be read

Primary buttons: none added. Existing "Open the failed run" and run links only.

Reuse allowed: existing app.js render and bind functions, A11y helpers, tokens in components.css. The prototype's own src/app.js is an older copy and is NOT copied over the real one.

Deviations: listed by the builder in the PR and docs/BACKLOG.md. Expected: counts come from a new server filter (own=1) instead of the loaded 200 runs; prototype log limits do not apply to the real app.
