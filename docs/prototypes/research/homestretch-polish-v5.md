# Homestretch polish v5: overview focus, run story, activity purpose

Date: 2026-11-28. Screen types: CI overview, run detail, audit log.

## 1. Goal and real data
- Overview shows 8 blocks at once: headline, machine line, counts row, running list, branches table, PR table, releases, local-check stats, machines, queue. No single focal point.
- Run page (PR 493): 2 failed, 2 running, 3 not started, 5 passed. Running icons on the run page do not spin; only the expanded job header does. Cause found: `app.js:367,389,470,496` call `ico(statusIcon(state))` without the `spin` class, while `sic()` and `st()` add it.
- Activity: 15 rows of drain, resume, hold, lift, mostly demo and e2e verification, with an unfilled `(owner <name>)`.

## 2. What similar screens do
- Buildkite condensed the build header to put more attention on failed steps and annotations, and moved annotations to the Summary tab with links to the job that produced them. https://buildkite.com/resources/changelog/290-the-next-phase-of-the-build-page-experience , https://buildkite.com/docs/pipelines/configure/annotations
- GitHub Actions shows error and warning annotations at the top of the run summary, offers "Explain error" at the top, and lets you filter to failed or in-progress jobs. https://docs.github.com/en/enterprise-cloud@latest/actions/how-tos/troubleshoot-workflows , https://github.blog/changelog/2025-12-22-improved-performance-for-github-actions-workflows-page
- TeamCity Sakura puts build and test problems in expandable sections on Overview, links each to the log line, flags flaky tests and shows the build where a failure first appeared. https://jetbrains.com/help/teamcity/teamcity-sakura-ui.html , https://jetbrains.com/help/teamcity/investigating-and-muting-build-failures.html?map=4

## 3. Patterns to copy
- One verdict at the top, failures before everything else, each failure linked to its log line. Reason: the reader's first question is "what is wrong".
- Detail one click down, not beside the verdict (Buildkite sub-tabs, TeamCity sections).
- "First failed in build X" on a failure: tells new from old.
- Filter to failed or running jobs.

## 4. Patterns to avoid
- A page where every block has equal weight.
- Status icons that look the same whether alive or dead.
- Audit rows that show raw tool names and unfilled placeholders.

## 5. Visual style
Technical audience, so keep the facts (sha, job names, counts). One focal block per screen, secondary blocks collapsed or lighter, existing tokens and colours only.
