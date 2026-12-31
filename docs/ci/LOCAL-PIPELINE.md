# Local pipeline: CI on a PC instead of GitHub ("TeamCity Lite")

Status: spec, written 2026-11-25 (BL-TBD, see BACKLOG). Owner decision (nachi, 2026-11-25): **replace** the GitHub CI gate and use only the local PC. GitHub Actions stops being the gate once the local pipeline is proven. Companion of [RELEASE-TRAIN.md](RELEASE-TRAIN.md) (develop, fast gate, promotion) and of the release manager ([../auto-updater/RELEASE-MANAGER.md](../auto-updater/RELEASE-MANAGER.md), [RELEASE-COORDINATION.md](../auto-updater/RELEASE-COORDINATION.md), lock on branch `release-lock`).

## Reading used (what was asked, what is built)

"Run the whole CI pipeline locally on any PC, like TeamCity Lite, by upgrading the Release Manager, and use only the local PC instead of GitHub." Read as:

1. A **local pipeline runner** executes the same stages as the GitHub workflows (fast gate, full CI, supply-chain checks, UI audit, nightly e2e and fuzz) on a Windows PC.
2. **No second pipeline definition.** The files in `.github/workflows/` stay the single source; the runner reads them.
3. Build **agents and a queue** (several PCs may serve one queue), per-stage logs and results, shown in the **Releases app** (`unravis-releases`).
4. The runner posts **commit statuses** to GitHub, so branch protection (`fast-build` on develop, `build` on master) is satisfied by the PC. GitHub workflows then stop running on pushes and pull requests.
5. **Scope is CI only** (nachi, 2026-11-25). Releases stay on GitHub and are not touched in this work: `Release.ps1`, `release.yml`, `verify-release.yml` and the release lock keep working exactly as today. Making releases an abstraction too is **future work** (see the end of this document). **Not replaced**: `release.yml` (build with build attestation needs GitHub's own signer) and `verify-release.yml` (a clean GitHub machine proves the update path). They are release steps, not CI gates; the release manager keeps driving them. A release still needs GitHub. Everything that gates a merge or a promotion moves to the PC.

## What moves where

| Workflow | Today | After cutover |
|---|---|---|
| `fast-gate.yml` (job `fast-build`) | PR and push on develop | Local, posts status `fast-build` |
| `ci.yml` (job `build`, shards, race, screenshots, docs) | push develop and master, PR into master | Local, posts status `build` |
| `supply-chain.yml`, `desktop-windows.yml` | PR into master, push master | Local (jobs that need a tool the PC lacks are listed as "not run locally", never as passed) |
| `ui-audit.yml`, `nightly-e2e.yml`, `nightly-fuzz.yml`, `mutants.yml`, `mirror-feed.yml` | schedules and path filters | Local scheduler (cron from the workflow `on.schedule`), results only in the Releases app; no status |
| `release.yml`, `verify-release.yml` | tag, dispatch | Unchanged (GitHub) |

After cutover each moved workflow keeps its jobs and steps and loses only its automatic triggers (`on:` shrinks to `workflow_dispatch`). That is the **fallback**: when the PC is gone, "Run workflow" on the branch runs the old pipeline unchanged on GitHub.

## Design

### 1. The runner reads the workflows (no copy)

New Go package `internal/localci` and command `cmd/unravis-ci` (not shipped in the Unravis exe; built with the releases app tools). It parses a workflow file and runs it with a small, strict subset of GitHub Actions:

- **Supported**: `on` (push, pull_request, schedule, workflow_dispatch), `jobs.<id>` with `needs`, `if`, `strategy.matrix` (lists, `fail-fast`), `env`, `steps` with `run` (bash, pwsh, powershell, cmd), `shell`, `working-directory`, `id`, `if`, `continue-on-error`, `timeout-minutes`, `$GITHUB_OUTPUT`, `$GITHUB_ENV`, `$GITHUB_PATH`, `$GITHUB_STEP_SUMMARY`, contexts `github`, `runner`, `env`, `matrix`, `needs`, `steps`, `inputs`, `vars`; expression functions actually used by our files: `success()`, `failure()`, `always()`, `cancelled()`, `hashFiles()`, plus `==`, `!=`, `&&`, `||`, `!`, string literals.
- **`uses:` shims** (each a few lines, listed in one table in code): `actions/checkout` (the run's own checkout, below), `actions/setup-go` and `actions/setup-node` (check the installed version satisfies `go.mod` / `node-version`, else the job fails with a clear line; no download), `actions/cache/*` (no-op, the PC keeps its own persistent Go and npm caches), `actions/upload-artifact` and `download-artifact` (copy to and from `ci\artifacts\<run>\`), `trufflesecurity/trufflehog` (runs the installed `trufflehog` binary with the same args). Anything else (for example `attest-build-provenance`) is **unsupported**.
- **Unsupported means loud.** Any key, function or `uses:` the runner does not know fails the job with `unsupported: <thing> at <file>:<line>`; it is never skipped silently. A test walks every workflow and fails when a moved workflow contains something unsupported. That keeps "single source" honest: if someone adds a feature the runner lacks, the test says so before the gate changes.
- **`runs-on`** is mapped by one small file, `.github/local-ci.yml` (overrides only, no steps): `windows-*` runs on the host; `ubuntu-*` runs on the host through Git Bash (Go, Node and the CI scripts are cross-platform; the Linux failure baseline is a list of Windows-only failures, so a Windows run passes it); a job can be marked `skip: <reason>` (macOS entries of the desktop matrix) and is then reported as **not run locally**, and the gate job counts it as failure unless the file lists it as `accepted`. A job can name an `exclusive:` resource of the PC (for example the desktop app's per-user first-instance name): instances that name the same resource run one at a time, across the legs of a matrix and across the runs one agent has going. `step-exclusive:` does the same for single steps (step name -> resource): only that step holds the resource, so the other steps of the job still run in parallel. The Go shard steps now take the lock inside `go-test-run.mjs`, around the desktop packages only. Your own pre-push run takes the same lock: `unravis-ci exclusive desktop-first-instance -- <command>` waits for the resource, runs the command and returns its exit code (`tools/ci/prepush.sh` keeps step 8 under it and delegates step 9 to the package runner), so a local run and an agent run never fight over the first-instance name. `step-watch:` starts a watcher command beside a step (step name -> command line, with `{log}` and `{stop}` filled in): the watcher writes a line to the log for each problem it sees, creates `<stop>.ready` once it is watching and exits when `<stop>` appears; a step whose watcher logged anything fails (a watcher that cannot start only warns). The Go test steps use `tools/ci/watch-test-windows.ps1` this way, so a test that opens a real window fails the item and the window is closed. Docker or WSL is not required, and not assumed (Docker Desktop is stopped on the owner's PC).
- Own jobs that gate (`fast-build`, `build`) stay what they are: ordinary jobs in the workflow that read `needs.*.result`. The runner derives the commit status from the gate job's result, so the definition of "green" stays in the workflow file.

Workflow job and step `timeout-minutes` limits are scaled 4x locally, with a 45 minute floor, because a shared PC runs several jobs and other work at once while GitHub uses dedicated runners. An unset limit remains 360 minutes. Deadline failures name the timed-out step and report the effective limit and its workflow source instead of the last log line.

A bash step whose shell ended before the step's script began is started once more (BL-1318). The runner knows this from a marker file that the script empties as its first act. The step log says so, and a second time the step stays red as "a fault of this PC, not of the change". A step that printed anything, ran any part of its script, was cancelled, ran out of time or sets `BASH_ENV` is never started again.

The local runner also scales Go test's per-binary `-timeout` in `tools/ci/go-test-run.mjs` when `LOCAL_CI_RUNNER=true`: 4x the supplied duration with a 30 minute floor, rounded up to whole minutes (`8m` becomes `32m`); GitHub keeps `8m`, and an absent flag stays absent. On nachi's PC on 7 Dec 2026, local fast gate `20261207-154957-pr767-fast-gate` failed `go-tests-windows (3/4)` and `(4/4)` with `panic: test timed out after 8m0s` in `internal/server` and `internal/setup`, which take 108 s and 91 s on GitHub's dedicated Windows runner; the shared PC runs several jobs and other work at once. #764 scaled job deadlines but left this per-binary limit unchanged.

### 2. A run: checkout, scope, work area

- A **run** is (workflow, event, commit). For a PR the commit is GitHub's merge ref `refs/pull/N/merge` (what Actions checks out), fetched into a throw-away worktree under `%LOCALAPPDATA%\Unravis\ci\work\<run>`; first parent is the base tip, as `fast-scope.mjs` expects (`fetch-depth: 2` behaviour). Worktrees are removed after the run (kept on failure for 24 h so a log line can be reproduced).
- Environment per step: `CI=true`, `GITHUB_*` variables the scripts read, a **scrubbed** parent environment: no `GH_TOKEN`, no Proton Pass, no `D:\secret` access, no release variables. Steps never see the status-posting token (it lives only in the agent process).
- Persistent caches (`GOCACHE`, `GOMODCACHE`, npm cache) live in a shared folder per agent, so a run starts warm without the `actions/cache` round trip.

### 3. Agents, queue, triggers

- **Triggers by polling** (the PC has no public address): the agent polls GitHub every 30 s with ETags (open PRs into develop and master, pushes to develop and master, and `on.schedule` cron entries locally). A new head sha of a PR cancels its older queued or running run (same rule as the workflow `concurrency` groups, read from the workflow).
- **Queue** is a local store (`ci\queue\`, JSON files, one per run, moved atomically). **Agent** = the `unravis-ci serve` process on a PC with `slots` (default 2 requests at once; cores and RAM are plentiful on the owner's PC, 32 cores and 64 GB). Priority: PR gates first, then push runs, then scheduled work.
- **Many PCs, one queue** (slice 6): a run is claimed with an atomic GitHub operation, exactly like the release lock: create the ref `refs/ci-claim/<sha>-<workflow>` (creating an existing ref fails), release by deleting it, a lease with a heartbeat for crashes. No server, no database. Runs from a PC that is not the owner's are shown with its opaque id only.
- **Never run the release and CI at the same time on one PC when they compete for the machine**: the agent pauses taking new jobs while `release.lock` of the release manager is held on this PC (a release is rare and always wins).
- **Sleep and offline**: while the queue is non-empty or a job is running, the agent keeps Windows awake (`SetThreadExecutionState`, system-required only; the screen may sleep). When the PC was off, on start the agent lists every open PR head and tracked branch tip without a status from this agent and runs them newest first. Nothing is lost, it is late.

### 4. Commit statuses (what GitHub sees)

- On queue: `pending` "queued". On start: `pending` "running, job 3 of 7". On finish: `success` or `failure` with the time. Context names: `fast-build` for pull requests into develop, `build` for pull requests into master and for the push to master and develop, plus one non-required `local/<job>` status per job so the PR page shows which one failed. `target_url` stays empty until the Releases app can be reached from GitHub (it cannot: loopback only); the description carries the failing job and step name.
- Posted with the signed-in `gh` token of the agent (`repo:status` is enough). Posting is the only network write the runner does.
- **Fork pull requests never run** (trust, section 6). They get a `failure` status `fast-build` "fork pull request: a maintainer pushes it to a branch of this repository".

### 5. Releases app: a Pipelines page

The Releases app (`cmd/unravis-releases`, `internal/releasedash`) gets a **Pipelines** area next to the release list: runs (queued, running, passed, failed, not run locally), per-job and per-step timings, live log tail with the existing search/copy/jump (same `redact.go`, same loopback and one-time-code rules), the queue and each agent (name, slots, last seen, current jobs), and the last status posted per commit. It reads the runner's store files; it stays **read-only** (GET and HEAD only) in the first slices. Actions (re-run, cancel, drain) are CLI commands first (`unravis-ci rerun`, `cancel`, `status`, `drain`); buttons come last and need their own POST rule and security review (slice 7).

### 5a. One UI for runs and releases (decision from [research-ci-ui.md](research-ci-ui.md))

Layout A: header with a **project switcher** (shown only when more than one project is configured), then top tabs **Overview | Runs | Releases | Machines** (Machines hidden until an agent reports). Other tools keep runs and releases as two linked lists (GitHub Actions and Releases, GitLab pipelines and environments, Vercel deployments), so we do the same and join them by commit: a run shows "This commit was released as 1.4.0-rc2", a release links to its run.
- **Releases tab** = today's screen unchanged (list left, detail right, lock banner, logs), scoped by project. Releases keep working exactly as now.
- **Runs tab** = the same two-pane shell: rows with status word, branch, short commit and message, trigger, start, duration, a mini step strip; detail tabs Steps / Tests / Files / Changes / Log reusing the current panels and log viewer (search, live tail, failing line marked; a failed step opens by itself).
- **Overview** answers "is anything wrong right now?": what is running, latest result per branch, live versions per channel, last 20 runs, "Needs attention".
- The lock banner stays visible on every tab. Hash routes (`#/unravis/runs/212`) give deep links and a working Back button. New routes are read-only (`/api/projects`, `/api/runs`, `/api/run`, `/api/run/tests`, `/api/run/changes`); the server stays GET-only, loopback, strict CSP.
- Project-agnostic: a project is a small config record (id, name, repo, branches, step names and help text, whether releases exist, channel names). The "rc", "stable" and the 7 release steps now hard-coded in the app move into that record; a project without releases hides the Releases tab. Deferred: card grid across projects, notifications, write actions, parallel-job graph.
- Copy rules (beginner-friendly): one status set (Passed, Failed, Running, Waiting, Stopped, Not recorded here); "Run" = one automatic check of the code, "Release" = a version people can install, defined in tooltips and empty states; every empty state says why, what was checked and the next action; relative times with exact on hover.

### 6. Trust and secrets (the part that needs the most care)

The repository is public and the runner executes code from branches on a personal PC. So:

1. Only commits of **branches in this repository** by an allow-list of authors (the repository's collaborators, read from GitHub) run. Forks never run. Every pull request, the owner's included, runs the workflow files, `tools/ci` and `.github/local-ci.yml` of its **base** branch, so a PR cannot widen its own sandbox or weaken a gate for its own run (BL-1180, owner decision 2026-12-22); the PR's changes are tested, the runner definition is not theirs. Its own changes to those files are listed as "tooling change pending" (checkout log, `run.json` `tooling_pending`, the `run-pr` summary) and apply once merged. One exception, built in Go (`internal/localci/overlaydata.go`): `tools/ci/impact-map.json` is the base file plus the pull request's new `e2e.specs` entries (spec file present, areas known on the base) minus entries of specs it deleted; every other change to it is ignored, and the checkout log names the files read from the base ("tooling change pending"). So a pull request whose code needs a matching change to any other `tools/ci` data file lands that change first. Push and schedule runs run the branch's own files.
2. The agent runs as its own Windows user (recommended: a standard account `unravis-ci`; documented, not forced), whose profile holds no keys, no Proton Pass session, no `gh` token for the owner; the status token is a fine-grained token (statuses write on this repository only) readable by the agent process and by nobody else. This is the **honest limit**: without a VM the code runs with that user's rights. Windows Sandbox or a VM is the next step if the repository ever takes outside collaborators.
3. Job Object per step: the whole process tree is killed on timeout or cancel; output is redacted as it is written (`Protect-LogLine` rules, same patterns as the release logs).
4. The release signing key, passphrase and the release lock are not reachable from a CI user. The runner never calls `Release.ps1`.
5. The runner has no inbound listener. The Releases app stays loopback-only.

What the runner does about it (slice 2, `internal/localci`):

- **Who runs.** Collaborators are only users with push permission. Every pull request runs the runner definition of its base branch; who wrote it decides the caches. A pull request of the owner uses the owner's caches only when every commit in it was written and committed by the owner (GitHub's web editor committer counts); one foreign, unknown or truncated commit gives the run its own untrusted caches, like a collaborator's. The commit logins are text the pusher wrote, so there is a second proof from GitHub's own record (the repository activity feed): every record of the head branch except a deletion (a push, a force push, the creation, a pull request merge, a merge queue merge) must name the owner, the head commit must be one of them, and the oldest record must be the owner creating the branch; any other account, a kind of record this code does not know, a lookup error or a short or cut-off feed uses the untrusted caches too (RV-SEC-3). A pull request merged by somebody else counts: GitHub's web-flow is the committer of such a merge, so the commit logins alone cannot show it. `--trust-owner-branch` waives only the commit-login check, never this one. **Never store an owner personal access token as a repository secret or in a workflow:** the feed names whoever held an owner token, so a collaborator who can use such a token pushes as the owner and defeats this check. A non-owner pull request runs only into a trusted base (the bases of the workflow map, plus `--trusted-base`), never into a branch somebody with push access could have just created.
- **Git is sealed.** The runner's own git ignores the user's and the system's config, hooks, fsmonitor and replace objects, never follows symlinks and never signs. The mirror's `config` is rewritten from a fixed template and its hooks are emptied before every run; stale worktrees are pruned. Only the fetch sees the user's credential helper.
- **Steps get a profile of their own.** Each run gets a throw-away folder as `HOME`, `USERPROFILE`, `APPDATA`, `LOCALAPPDATA`, `GH_CONFIG_DIR` and `XDG_*`, git with no global or system config and an empty `credential.helper`, no ssh agent, no askpass; `GH_TOKEN` and `GITHUB_TOKEN` hold a placeholder that is not a credential (so a plain `gh` call fails instead of using the owner's login), Go and npm settings and caches come from the store, and a run of a pull request whose definition is not the owner's gets caches apart from the owner's. The environment is an allow-list (`PATH`, `SystemRoot`, ... plus `--allow-env NAME`), and every secret-looking value, plus the `gh auth token` value, is masked in every sink.
- **This stops casual access only.** A step still runs as the runner's Windows user: it can call the Windows Credential Manager API, start a credential helper by its full path, or read files elsewhere in that user's profile by absolute path. A step that unsets `GH_TOKEN` and runs `gh auth token` gets the owner's `gh` token, because `gh` keeps it in the Credential Manager (verified live). Pointing `HOME` somewhere else closes none of that. **A separate Windows user for the CI runner (point 2) therefore stays the recommendation**, and is the only thing that closes it; until then, treat the collaborator allow-list as the real boundary.

### 7. Cutover: replacing the GitHub gate safely

Branch protection today: `develop` requires `fast-build`, source **any** (`app_id` null); `master` requires `build`, source **GitHub Actions** (`app_id` 15368), strict. Both stay as they are, with one change on master, below.

| Phase | What happens | Branch protection |
|---|---|---|
| 0. Shadow | The agent runs fast gate and full CI on every PR and push and posts `local/fast-build` and `local/build` (not required). GitHub still gates. A page compares the two answers per commit. | none |
| 1. Develop | After at least 20 consecutive PRs where local and GitHub agree (and every disagreement explained), a PR changes `fast-gate.yml`: job renamed `fast-build-github`, triggers reduced to `workflow_dispatch`. The agent posts `fast-build`. | **none** (`fast-build` already accepts any source) |
| 2. Master | Same for `ci.yml` and the master workflows: agent posts `build`. | **nachi changes one thing**: required check `build` on `master`: source from "GitHub Actions" to "Any source". |
| 3. Clean-up | `pull_request` / `schedule` triggers removed from the moved workflows. **`ci.yml` keeps its `push` trigger on `master`**: `Release.ps1` and `release.yml` read that GitHub run as release evidence and are not changed (owner scope, 2026-11-25: CI only). | none |

Rollback at any phase: revert the trigger PR (the workflows are intact); phase 2 rollback sets the source back to GitHub Actions.

**Offline or asleep PC.** No status arrives, the PR shows "Expected: waiting for status" and cannot merge; nothing merges unverified. Options in order: wait (the agent catches up when it wakes); run the fallback on GitHub (`gh workflow run fast-gate.yml --ref <branch>`, wrapped as `unravis-ci fallback <pr>`: the dispatched run posts the same context); the owner merges as admin (`enforce_admins` is off) only on purpose. Promotion and release already need the owner's PC, so nothing new is lost there.

**The weakness that comes with "Any source".** Any token with `repo:status` on the repository can post `fast-build`. Today only the owner and one collaborator have push access; the status token is fine-grained and kept out of steps. If outside collaborators are added, switch the source to a GitHub App that only the agent holds.

## The Linux leg (BL-889)

The runner runs `ubuntu-*` jobs on the Windows host through Git Bash, so a test that only fails on Linux (a Windows path, a file mode, a case-sensitive name) passed here and failed on GitHub: a false green. `.github/local-ci.yml` can now run one step in a Linux container instead (`step-docker: step name -> {image, build}`):

- The image is Ubuntu 24.04 with the Go and Node versions the workflows pin (`tools/ci/linux-leg/Dockerfile`). PowerShell comes from its official release, pinned by checksum. It is built the first time it is missing; its tag names the Go and PowerShell versions, so a change of either builds a new one, and a test checks they agree with `go.mod`, the Dockerfile and `local-ci.yml`.
- The step runs as an ordinary user (uid 1001, like the GitHub runner), never root, which hides permission errors. The checkout is mounted at `/work`, the job temp folder at `/ci-tmp`. The Go build and module caches are named volumes (`localci-gocache`, `localci-gomod`).
- Only variables the workflow or `local-ci.yml` set go in. The host's own (PATH, profile folders, Go cache paths) are dropped, and paths are mapped to the mount points.
- Steps wired today: the `linux-tests` Go step and its baseline comparison, the `go-race` step, and the tests of the CI tools (`ci-tools`). They no longer take the `desktop-first-instance` lock, because nothing in the container touches this PC's desktop app. Lint stays on the host with `GOOS=linux`.
- Needs Docker Desktop running. When it is not, the step fails with a message that says so; it is never skipped to green. Docker also holds the Runner Hub, so the leg never prunes or removes images or volumes it did not make.
- A per-job checkout is a git worktree, whose `.git` file names a folder on this PC. The container gets that folder (writable) and the shared repository (read-only) mounted, and a replacement `.git` file that names them there, so git commands on the repository work. A test that writes to the shared repository fails here, a false red and the safe direction.
- The tests of the CI tools start hundreds of short processes, which is slow on Windows and over the mount. In the container `run-tool-tests.mjs` first copies the checkout to the container's own disk (`tools/ci/linux-copy.mjs`) and runs there. The copy is the working tree, so protected files keep the base's content, and a copy that fails is a failed step. Cases that only run on Windows are skipped, as on GitHub. The image has the PowerShell version of GitHub's Ubuntu runner, so the ten cases that need `pwsh` (in `test-rc-cadence.mjs`, `test-update-live-ci-agent.mjs` and `test-redeploy-start.mjs`) run here too since BL-1654 (`CUTOVER.md`, G10).

### Fail-fast and current PR text

`.github/local-ci.yml` accepts `fail-fast: <reason>` per workflow job. After that job's final non-advisory result is failure, the runner cancels running siblings through the existing process cancellation path and prevents queued siblings from starting. Unfinished jobs report `not run: stopped because <job> failed`; the run and required gate fail. The gate description names the failing job, step and last non-empty log line, capped at the commit-status description limit. Advisory and continue-on-error results retain their existing rules. Fail-fast jobs automatically get priority for free slots; `first: true` also requests that ordering without enabling cancellation. Only quick checks (`ci-tools` and `changes`) are marked; heavy checks still run normally.

At execution time the runner fetches the current PR body and labels for `github.event.pull_request`, so edits while queued are visible. If that metadata fetch fails, a log line records the fallback to the queued snapshot. Checkout head/base and trust verification still require the host as before.

`serve --job-slots` defaults to **4** jobs within each request; `--slots` remains **2** requests. On 7 December the owner's 32-core PC was only 34 to 40 percent CPU busy with 31 GB free during local runs, leaving measured headroom for more jobs. A PC under heavy load can set `--job-slots 2` again. Only one run of the full workflow (`ci.yml`) goes at a time on a PC; a second one waits in the queue, and smaller runs still go beside it, such as the checks of a pull request into develop. A pull request into master runs the full workflow, so it waits too. On 29 December the develop and master runs overlapped and every Windows test shard took up to three times longer, so shards that pass alone hit their time limit. Actual wall time depends on caches, locks and workload.

### Advisory jobs (BL-889)

A job the workflow's own gate does not wait for (the lint job of `fast-gate.yml`: its `fast-build` job lists the jobs it needs and leaves lint out) is advisory on GitHub: it can fail and the required status still passes. `.github/local-ci.yml` marks such a job `advisory: <why>`: its failure is reported (and posted as its own `local/<job>` status), `needs.<id>.result` is still `failure` for jobs after it, but it does not fail the run. Without this the local `fast-build` was stricter than GitHub's and every lint-only failure counted as a disagreement in the streak.

## Schedules of our own

A workflow can be scheduled here without a GitHub `on.schedule` trigger. Name it in `.github/local-ci.yml` with its cron entries (five fields, UTC):

```yaml
schedule:
  release-scope.yml: ["7 * * * *"]
```

- The agent reads this from the tip of the schedule branch only (`serve --schedule-branch`, default `develop`). A pull request's own copy never causes a scheduled run.
- No command line flag is needed. `--schedule file.yml` still works for a workflow the map does not name (it reads the workflow's `on.schedule`). If a workflow is in both, the map wins.
- A new entry starts counting when the agent first sees it; nothing from the past is made up. A removed entry stops firing.
- While the setting cannot be read (a failed read or a broken file), no schedule fires, `--schedule` ones included, and nothing is forgotten. It is logged once per commit. A 404 for the file is looked at again on the next poll before it counts as "no file".
- An entry whose name the agent cannot claim is a broken setting; one naming no workflow on the branch is logged.
- A scheduled run that still waits when the next one falls due is replaced by it (BL-1655): the newest commit is checked, and the new run keeps the waiting time of the old one.
- The agent keeps polling and queueing pull requests and pushes, but a run whose own checkout holds a broken `local-ci.yml` still fails with that error.
- Redeploy the agent before adding the map to the real file: an older agent refuses the unknown `schedule` key.

## Modules, config and extraction (owner direction 2026-11-25: modular, reusable for other projects)

Research behind this: [research-ci-structure.md](research-ci-structure.md) (TeamCity, Buildkite, Jenkins, the GitHub runner, act, Woodpecker/Drone, Dagger, Gitea; sources listed there, gaps marked "unverified"). What we take and what we leave out on purpose is the table in its section 10; in short: take pull-based agents with outbound-only traffic, label routing, repo-side workflow files, quiet period plus branch filter, commit statuses, host execution, own-repos-only; leave out plugin systems, containers per step, a database server, pools, templates, priorities, dynamic pipelines. One deliberate difference: our "server" is GitHub itself (claims by ref, statuses by API), so one PC needs no daemon besides the agent and a second PC needs no new server.

**Two products in one Releases app, side by side.** The Releases app keeps showing releases exactly as today (release list, detail, lock, logs). The Pipelines area is added next to it and shares only the shell (loopback, one-time code, `redact.go`). Neither imports the other; both read their own store.

**Core (no project names, extractable):** each module is a Go package with one small interface; the Unravis-specific parts are config or adapters.

| Module | Interface (sketch) | Unravis-specific part (config, not code) |
|---|---|---|
| `localci` pipeline reader and runner | `Load(workflowFile)`, `Run(ctx, workflow, RunOptions)` | `.github/local-ci.yml` (`runs-on` map, per-job `skip`/`accepted`/`exclusive`, per-step `step-env`), scrub-list names |
| checkout and run store | `Checkout(ref) Workspace`, `SaveRun`, `AppendLog`, `ListRuns` | repo slug, state dir |
| host adapter | `Host` (pull request, head sha, author, collaborators) with a `gh` implementation | which repo, who is trusted |
| agent and queue (slice 3) | `Enqueue`, `Claim(agent, labels)`, `Complete`, `Cancel`; quiet period; cron | branch filter, labels, which workflow serves which base branch |
| status reporter (slice 4) | `Report(sha, context, state, desc)` | context names `fast-build`, `build`, `local/<job>` |
| pipelines UI (slice 5) | JSON over the store, read-only first | page text, tooltips |
| `release` (separate, future) | `Publish(run, artifacts)`; reads run results from the store; the core never imports it | everything about `Release.ps1`, signing, `release-lock` |

Rule for every slice: the core packages must not contain the words Unravis, Brain Payroll, `D:\secret`, or hard-coded context or branch names; a test greps the core packages for them. Process split (from the GitHub runner): the agent only schedules; each job runs in a child process, so a crash or kill of a job never takes the agent down.

**Extraction plan (when a second project, such as the small side project, wants it).**
- Moves to a new repository as is: `internal/localci` (reader, runner, shims), `cmd/unravis-ci` (renamed), the store and checkout, the queue and agent, the status reporter, the host interface with its `gh` implementation, the Windows process and Job Object code, the Pipelines UI components.
- Stays in this repository: `.github/local-ci.yml` and the label map (they are config), the Releases app shell and release module (`tools/release`, `cmd/unravis-releases`), Unravis scrub-list and trust lists, the status context names.
- Needs change at extraction: the Go module path and the binary and package names; the scrub list and secret-name patterns read from config instead of defaults; the state directory and port defaults; the `gh` host replaced or complemented (another forge) behind the same interface; the UI shell taken from a small shared package instead of the Releases app; docs moved with it.
- Cost control now: no abstraction is built before a second project exists beyond the interfaces above; the grep test and the config file are the whole price.

## Slices (each: tests, Sonnet review, Opus only for section 6, UI audit for screens)

1. **Runner core**: workflow parser, expression subset, job graph and matrix, step runner, outputs, `uses:` shims, unsupported-is-loud test over every workflow, `unravis-ci run <workflow> --event ... --local <dir>`. Verified on real data by running `fast-gate.yml` on this repository.
2. **Checkout and store**: PR merge-ref worktrees, scrubbed environment, per-step logs and run records, caches, cancel by Job Object.
3. **Agent and queue**: poller (PRs, pushes, cron), queue, supersede rules, keep-awake, release-lock pause, catch-up after sleep; `status`, `cancel`, `rerun`, `drain`.
4. **Statuses and shadow phase**: status poster, `local/*` contexts, comparison page data.
5. **Releases app: Runs and Overview tabs** (layout in 5a): project config record, tab bar and hash routes, read-only run routes, Runs list and detail on the existing shell, Overview, commit links between runs and releases; Releases tab unchanged; UI audit of every screen.
6. **Many PCs**: ref-based claim, lease, agent list.
7. **Cutover pieces** (CI only): workflow trigger PRs (`ci.yml` keeps its `push` trigger on master for the release manager), fallback command, optional buttons in the app.

Backlog items and the checklist live in [../BACKLOG.md](../BACKLOG.md); an item is ticked only when it works on the real data path (a real PR of this repository ran, was posted and was read back).

## Open points (decide in shadow phase, not now)

- Windows-host runs of `ubuntu` jobs: the `go-race` job needs a C compiler on Windows; if the PC has none, that job is `skip` with the reason shown until one is installed.
- macOS entries of `desktop-sidecar` cannot run on a Windows PC; they stay on GitHub as a manual job and are listed as not run locally.
- Disk: worktree plus caches about 3 to 6 GB per active run; the agent removes the worktrees, profile and temp folder that a killed run left behind after 24 h, finished runs' logs and work areas after 7 days or over 10 GB, and caches over a size limit.
  Housekeeping on the developer PC (session scratch, merged worktrees, Temp probes, Go cache) is separate: `tools/maint/Housekeeping.ps1` (CLAUDE.md, BL-597). It never touches the agent's work areas or caches. It caps the developer's own Go build caches at 8 GB each (the same cap as the runner cache, `DefaultCacheLimit` in `internal/localci/cachetrim.go`), including the one the Claude desktop app keeps under `Packages\Claude_*\LocalCache\Local\go-build` (BL-730).

## Future work (not in scope now)

Releases on an abstraction, like CI: `Release.ps1` waiting for the commit status `build` of the pinned commit instead of the `ci.yml` run on master; `release.yml` skipping its tests from that status; then dropping the `push` trigger of `ci.yml` on master; a local equivalent of `verify-release.yml` and of build attestation. Only on the owner's go, as a separate spec.

### Desktop package lock (Packet H)

Host scripts receive `UNRAVIS_CI_EXCLUSIVE_CMD` from the CLI adapter: the running executable, its engine prefix (`ci` for homestretch), `exclusive desktop-first-instance`, the same store used for whole-job locks, and `--`. The core accepts the executable argv and environment key as options. Git Bash paths are quoted literally; Docker steps receive no host lock command. A caller that does not enable the option keeps the previous environment.

`tools/ci/go-test-run.mjs` (all packages, or one half with `--only ordinary` or `--only desktop`) runs ordinary packages and parts first, then whole desktop packages in a separate `go test` call. Only that call holds the lock. JSON streams, test flags, first test failure and merged coverage remain intact; a busy lock returns 75 even after a prior test failure, bypassing baseline allowances and preserving prepush?s ?lock was not free in time? message. Prepush passes its existing wait/progress/no-steal/state arguments. Step 8 and the desktop-sidecar job retain their existing whole-call/job locks; window watchers remain active for the entire test step.

The conservative list and reasons live in `tools/ci/desktop-packages.json`. `node tools/ci/test-desktop-packages.mjs` scans every tracked and untracked Go test (all build tags). It requires entries for instance/pipe/locator imports, tests in those implementation packages or cmd/audit-explorer, CreateMutex calls, and files combining process-start/build calls with desktop build/exe markers. It includes private-name and fixture tests when these markers match, except the files named one by one under `runsUnlocked` (BL-1257: `internal/setup` and `internal/clicore/cmdtree`, proven to use only private names; they were most of the time under the lock). A new marked file in those packages, or a real shared name in a named file, fails the guard. A new matching package fails with the package name and the list to edit; add its module path and a `why`, then rerun the guard. Listed packages must exist. Desktop packages remain whole even when weights request parts. Planner `--only-desktop` and `--skip-desktop` filter after planning; `--check` always validates full coverage and both filters? exact partition.

Before BL-1257 the Windows weights totalled **275.064 seconds** across the eight listed packages. For the current full 150-package Windows plan, expected additive lock weights per shard are **0 / 181.703 / 90.890 / 2.471 s**, versus roughly 450 s held by every shard before. Fast-gate uses Linux weights to assign packages but runs on the Windows host locally: its full-list Windows lock weights are **90.890 / 0 / 16.578 / 167.596 s**. An affected list changes these placements; a solo selection can put all selected desktop weight into shard 1 (up to 275.064 s). These are package-time estimates, excluding compilation and lock-helper overhead, not measured lock durations; the real desktop tests were not run to avoid opening the owner?s app.

## `ci-tools` in parallel

The fast gate's `ci-tools` job was the longest job of a local fast gate (458 s quiet, 1628 s loaded, against 83 s on GitHub) because it ran 53 self-tests one after another. `tools/ci/run-tool-tests.mjs` runs them with 4 workers from the list in `tools/ci/tool-tests.txt`; the step name is unchanged, so the local runner's `first` and `fail-fast` keys still apply.
