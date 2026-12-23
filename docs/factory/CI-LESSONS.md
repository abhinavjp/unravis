# What goes wrong again and again

`tools/factory/learn/ci-lessons.mjs` finds repeating delivery failures from GitHub alone. No AI, read only, and it needs no conversation.

```
node tools/factory/learn/ci-lessons.mjs --summary     # the lines for the hourly report
node tools/factory/learn/ci-lessons.mjs               # plus every repeating cause of the last 7 days
```

It reports:

- **Merge gate and develop:** how many gate runs failed, and how many hours full CI on develop was red.
- **The slowest step** of the pull requests merged in the last 24 hours (before the pull request, until green, until merged) and whether it changed since the day before.
- **Repeats without a permanent fix:** a cause seen in 3 or more runs that no entry in `ci-fixes.json` covers.
- **Whether a fix worked:** failures per 100 runs before and after its merge. A fix is judged after 30 gate runs (10 for full CI on develop); until then it says "too early".

Each call reads only new runs and logs it has not read (60 a call by default), and keeps its state in
`%LOCALAPPDATA%\Unravis\factory\learn\ci-lessons.json`. If GitHub cannot be read it exits 2 and leaves the state alone.

## When a cause repeats

1. Find why, and make a check, a test or a template change that stops it. An instruction alone does not count.
2. Add a line to `tools/factory/learn/ci-fixes.json`: the backlog id, a pattern for the cause, and `mergedAt` once merged.
3. The next reports say whether it worked. "Not working" means the cause was not found.

The hourly report also names the CI jobs and release steps that used 70% or more of their time limit in the last day, read from the 12 newest and the 12 longest runs of each workflow (`node tools/ci/near-limits.mjs`): make it faster, split it, or raise the limit with a reason, before a busy day stops it.

What it cannot see: local pre-push runs on the PC, and token use (`tools/factory/usage-report.mjs`).
