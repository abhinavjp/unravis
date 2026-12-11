# W2 brief: observer (delegate job, Sonnet, effort medium)

Source: SPEC 2 (OBSERVE), 2.7, 6.4 degraded states; ROADMAP W2. New files only: `tools/factory/observe/` (`index.mjs`, `git.mjs`, `github.mjs`, `hub.mjs`, `usage.mjs`, `sessions.mjs`, `lib.mjs`), `test-observe.mjs`, fixtures under `tools/factory/observe/fixtures/`. Registers nothing in `factory.mjs` yet. Reuse `tools/factory/lib/cli-util.mjs`, the existing hub client in `tools/factory/sweep/hub-jobs.mjs` and the watchdog session readers; do not copy them.

Contract: every reader returns `{value, observedAt, source}` or `{unknown: true, reason, since}`; it never throws and never returns an empty value for a failure (unknown is not zero).
- git: state files from `origin/develop` and from every open PR head (`git show`, no checkout), branch to item links, merged-PR coverage.
- github (via `gh`, injectable runner): open and merged PRs (paged, capped), check-runs and commit statuses per head SHA, latest run of every non-required workflow.
- hub: jobs, paged past 60, with a hard cap and a timeout.
- usage: the hub Claude-lane proxy, labelled `proxy`, never presented as quota.
- sessions: watchdog episodes and `escalation.json`.
- Each pass has a total time budget (default 60 s) and per-reader caps; exceeding it yields `unknown: budget`.

Tests offline with fixtures: gh missing, gh 403 rate limit, timeout, malformed JSON, hub down, 150 hub jobs paged, a PR head with a state file that differs from develop, a branch deleted mid-read, duplicate PRs for one item. Plus one real read-only run against this repo; its output goes to the evidence file.

Done when: all of the above pass in `run-tool-tests.mjs`, a real run completes under 60 s, and no reader writes anything.
