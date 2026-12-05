# Reusing a full CI result on master

A PR into master runs `ci.yml` on GitHub's test merge. The real merge usually has a different commit SHA and the same Git tree. On a push to `refs/heads/master`, CI can reuse an eligible full result and finish in about a minute instead of 6–9 minutes, subject to runner queues and GitHub API latency. [GitHub pull request event reference](https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#pull_request)

PRs, develop pushes, scheduled runs, manual runs and the local runner keep their existing job selection. A source proof comes from a successful first attempt of an eligible promotion PR or a full push to master. A develop push omits the committed-web comparison, and a partial rerun can inherit results from a previous attempt.

The lookup checks the most recent 40 successful PR and push runs of `ci.yml` in the seven-day window. It matches the complete checked-out Git tree, SHA-256 of the committed bytes of `.github/workflows/ci.yml` and `.github/local-ci.yml`, and the base used by the Linux lint diff. The PR uses the test merge's first parent as its lint base. A master push qualifies when its previous head is the first parent of the pushed commit, so the old result covers the same diff.

A PR proof can come from a same-repository `pull_request` run from `develop` or from `promote/<sha>` with 7 to 40 lowercase hexadecimal digits, as created by `Promote-Develop.ps1`. The run must have at least one associated PR entry. Every entry must identify this repository on both sides, the run's head branch and head SHA, and `master` as the base with the proof's lint-base SHA.

The workflow writes its own proof, so PR evidence depends on who can start the workflow. Only runs started by the repository owner's own login on an eligible promotion branch into `master` can supply PR evidence. The run's `actor.login` and, when present, `triggering_actor.login` must both match the owner's login, ignoring case. Collaborator and fork PR runs are ineligible. An owner could still forge a proof, which is the same trust granted by owner merge rights. Stolen owner credentials defeat this check.

PR proof verification fetches the head SHA recorded by GitHub and runs `git merge-tree --write-tree` with the proof's lint base and that head SHA. The recomputed tree must match both the proof and the master commit. Git, fetch or merge failures invalidate that candidate. Lookup logs and skips malformed candidates. Otherwise valid evidence that disagrees on the workflow hashes for the same tree and lint base forces a full run. If verification fails after lookup has skipped the heavy jobs, `build` fails.

## Read the proof

Open the Actions run summary for the source link, or download `tree-proof` with `gh run download <run-id> --name tree-proof`. GitHub retains the artifact for 14 days. Its `tree-proof.json` includes the schema, tree and lint base, checked-out commit, run ID and attempt, event and ref, both file hashes, each upstream job result, and the creation time. A full proof has `full: true` and every upstream job succeeded. A reuse receipt has `full: false` and `reused_from`, the ID of the full proof's run. Only a full proof can supply reuse.

The release manager checks the receipt against the release commit's Git tree, confirms that the referenced run is still successful and has a matching full proof, and independently recomputes the merge for PR sources. Its audit record names the green `ciRun` and, for reuse, `ciReusedFrom`. A receipt with invalid evidence stops the release.

When the master run has no proof artifact or its 14-day retention has expired, release checks the current attempt's job results. Every heavy job and matrix shard must have succeeded. A reused run with a deleted or expired receipt fails this check because its heavy jobs were skipped. If a full rerun leaves an earlier receipt in place, release requires the current attempt's successful `build` with the proof step skipped, along with successful heavy jobs. [GitHub workflow attempt jobs API](https://docs.github.com/en/rest/actions/workflow-jobs#list-jobs-for-a-workflow-run-attempt)

## Disable reuse

Set the GitHub Actions repository variable `CI_DISABLE_TREE_REUSE` to `true` before the next master push or rerun. Remove the variable or set it to `false` to enable reuse again. A run that has already skipped its heavy jobs must finish verification or be rerun with reuse disabled.
