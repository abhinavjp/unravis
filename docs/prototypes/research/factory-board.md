# Research: factory board (screen type: pipeline and work-item status board)

Date: 2026-12-07. One pass, web search; sources are blogs and design docs, not studies, so they guide and do not prove.

## 1. Goal and real data

One glanceable page for nachi: is the autonomous factory running, what needs me, where is each work item, what is running, how fast are the gates against 5 min (per-PR gate) and 15 min (full CI), which steps are still manual. Real data only: `.forge/*/state.json` (stage, gates, blockers, handoff), `factory queue`, `%LOCALAPPDATA%\Unravis\factory\{status,escalation,watchdog}.json`, the delegation ledger, Runner Hub `/api/jobs` and `/api/busy`, `gh` PRs and workflow runs, `docs/factory/GAP-LIST.md` for manual steps.

## 2. What similar screens do

- Concourse dashboard redesign: on a wall monitor people want pass or fail first, not the pipeline's shape. [blog](https://blog.concourse-ci.org/2019/07/02/designing-a-dashboard-for-concourse.html)
- GitLab mini pipeline graph: stage dots in one row; for the whole pipeline use a single status badge. [design.gitlab.com](https://design.gitlab.com/data-visualization/mini-pipeline-graph)
- GitLab large-display request: status readable from across a room. [issue](https://gitlab.com/gitlab-org/gitlab/-/issues/17577)
- ServiceNow DevOps pipeline UI: green, yellow, red, grey (not run yet) per stage. [docs](https://www.servicenow.com/docs/r/Mr7qUatbFXax1_h~z60rmA/ihcPnxZZ5solCxtcGEVdLQ)
- Datadog CI monitoring: one quick-reference view, drill down elsewhere. [blog](https://www.datadoghq.com/blog/best-practices-for-ci-cd-monitoring.md)
- Linear dashboards: short, purpose-built, "needs attention" panel for stale and waiting items. [blog](https://linear.app/blog/dashboards-best-practices)
- Jira "Needs Attention" filter: default views treat all data as equal, which fails at a glance. [ONES](https://ones.com/blog/?p=1061173)
- Personal kanban: blocked work goes in a separate "Waiting" column, not "Doing". [Super Productivity](https://super-productivity.com/blog/personal-kanban-for-developers/)
- ADHD-friendly design: predictable layout, calm visuals, fewer competing elements, top-to-bottom reading; evidence is thin and some users prefer text, so keep numbers readable as words too. [St Andrews](https://digitalcommunications.wp.st-andrews.ac.uk/2025/02/12/designing-for-users-with-adhd/)

## 3. Patterns to copy

- One verdict at the top ("running / needs you / stopped"), then "needs you" as its own short list. Matches nachi: he acts on few things.
- A stage strip (eight dots, grey for not reached) per work item, not a table of gates.
- A "Waiting on you" group separate from "Working", so waiting items do not look busy.
- Gate times as a bar against the SLA line (5 and 15 min); over the line is plain at a glance.
- Numbers over sentences; detail collapsed.

## 4. Patterns to avoid

- A wall of equal cards for 15 items (Jira default problem). Group by state; show only exceptions open.
- Colour-only status; every state gets a shape and a word.
- Inventing health. If a source is not readable (cloud threads, watchdog sees PC sessions only), say "not visible", not green.

## 5. Visual style

One focal verdict, at most three attention items open at once, state = icon shape + word + colour, stage strip and SLA bars instead of paragraphs, cards with space, detail collapsed, calm neutral palette with a single accent for "needs you".
