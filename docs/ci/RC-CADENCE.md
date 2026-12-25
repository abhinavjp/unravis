# RC cadence: one rc every 2 hours when develop changed (25 Nov 2026)

Owner rule (nachi, 25 Nov 2026): "Try to release a new version every 2 hours if changes are there." The rc is not installed by hand: the app auto-updates itself.

Related: `docs/ci/RELEASE-TRAIN.md` (promotion, rollback), `docs/auto-updater/RELEASE-COORDINATION.md` (release lock), `docs/auto-updater/CONTROL.md` (pause or withdraw a release).

## The slot

A scheduled task fires every 2 hours. At each slot, in this order. The first "no" ends the slot.

1. **Changed?** Does `develop` hold merged commits that are not in the last rc tag? No: skip, say nothing.
2. **Green?** Is the newest push run of `ci.yml` on `develop` green, including `build` (the full CI that master requires)? No: do "Red build" below, skip the slot.
3. **Lock free?** Read `lock.json` on branch `release-lock`. 404 or `free`: go. `held` with `holdMerges: true`: wait 2 minutes, read again, up to 30 minutes; still held: skip, try next slot.
4. **Promote and release (on the PC, DESKTOP-QQDVSD1):** `pwsh tools/release/Promote-Develop.ps1`, then `pwsh tools/release/Release.ps1 -Channel rc -Yes -Requester <thread> -WaitMinutes 30`. Never hand-roll a release, never write the lock branch.
5. **No install.** Do not install on nachi's PC. Check `Release.ps1 -Status` says the rc is published, then report once: rc number plus a short list of what it carries. Batch reports: never more than one message per slot.

Stop only for: the signing passphrase (Proton Pass), Windows UAC, secrets, deleting user data.

## Before the owner is told to test (real-build journeys)

Owner rule, 2026-12-02: do not tell nachi to test an rc until the journeys in `docs/prototypes/REAL-BUILD-JOURNEYS.md` have been tried on that rc's installed build. rc.78 was announced with a Check connection endpoint and no button; a person trying the task for two minutes would have found that.

After step 5 ("published"), before any "please test" message:

1. **Where:** a separate test install of the published rc (a separate Windows user, a Windows Sandbox or a spare machine; or the same machine with `UNRAVIS_DATA_DIR` and `AUDIT_CONFIG_DIR` pointing at empty folders (`cmd/audit-explorer/storage.go`)), never nachi's PC and never the dev server. If no test install is possible this slot, say so in the report and send no "please test"; do not skip the step silently.
2. **Who:** a fresh reviewer (a new subagent, no history of the change) using "Real installed build mode" in `docs/prototypes/GOLDFISH-REVIEW-PROMPT.md`, given only the Task column of the journeys. Run the journeys that the rc's changes touch plus journeys 1, 2 and 4 (the ones that have gone missing before). All of them once a week.
3. **Result:** one row per journey, saved as `docs/prototypes/reviews/real-build-<rc>.md`. A `not reached` journey is listed in the report with its BACKLOG id. If it is a journey the rc's What's new notes promise, the rc is a bad rc: follow "Bad rc" below (pause it, fix forward).
4. **Backend-only list:** read `docs/ui/BACKEND-ONLY.md` and `node tools/release/check-feature-groups.mjs` output. Name every backend-only item the rc carries in the report so nobody looks for a button that is not there.

The slot script does not run this (it needs a person or an agent with a screen). The step is part of what a thread does when it reports an rc.

## Run by script

`tools/release/Invoke-RcSlot.ps1` does the slot above with no model: a Windows scheduled task, "Unravis rc slot", runs it every 2 hours on the PC. Tests: `pwsh -File tools/release/Test-RcSlot.ps1`.

```powershell
pwsh tools/release/Invoke-RcSlot.ps1 -DryRun     # decide and print; no promote, no release, no log, no status.json
pwsh tools/release/Invoke-RcSlot.ps1 -Install    # from a normal terminal (not the Claude app); re-run after the script changes
pwsh tools/release/Invoke-RcSlot.ps1 -Uninstall  # removes the task only
```

- **Install:** copies the script and `rcslot.json` (the checkout to read git from) to `%LOCALAPPDATA%\Unravis\rcslot` and registers the task at user level: no admin, runs only while the user is logged on (so `gh` and Proton Pass work), first run in 5 minutes, then every 2 hours, one catch-up run after sleep (never two), 6 hours at most (the promote and the release each wait up to 60 minutes for CI), never two at once. **Once this task is installed, disable the old model-driven task "Unravis rc every 2 hours"**: two drivers would race for the same release. It refuses in the same cases as `tools/maint/Housekeeping.ps1 -Install` (the Claude desktop app redirects writes under `%LOCALAPPDATA%`). The installed copy runs `Promote-Develop.ps1` and `Release.ps1` from its own detached work tree (`-WorkTree`, default `D:\Scratch\relwt`), never from its own folder, so it needs no refresh when those scripts change.
- **The checks, in order** (the first "no" ends the slot with one line in `rc-slot.log` and a fresh `status.json`, exit 0, no output): single instance; tools (git, gh signed in, pwsh, Node exactly 22.23.5 in `-NodeDir`; a missing one is a `failed` run, exit 1); last release tag after `git fetch --tags --force origin` (stable `vX.Y.Z` and rc `vX.Y.Z-rc.N` in SemVer order: version first, a stable above any rc of its version, rcs by number; after a stable X.Y.Z numbering restarts at X.Y.(Z+1)-rc.1, so a lower rc number can be newer); newest green push run of `ci.yml` on develop, whose commit G must be on `origin/develop`; a product change between the tag and G (`git diff <tag>...<G>`; `internal/`, `cmd/`, `web/src/`, `tools/release/`, `go.mod`, `go.sum`, root `*.go`; tests, test data and `*.md` do not count); no open `promote/*` pull request into master and the release lock not held (read only, 404 is free, anything unreadable is a skip); something left to release: master does not contain G, or it does but the newest release tag does not (see release-only mode). **Stuck rules:** an open `promote/*` pull request created over 3 hours ago, or a held release lock whose freshest time field (heartbeat, started) is over 3 hours old, is a `failed` run ("open for over 3 hours (red or stuck build?)" / "release lock held by <who> for over 3 hours (stuck?): run Release.ps1 -Status"), not a silent skip; a time that cannot be read keeps the plain skip.
- **Then:** `Promote-Develop.ps1 -UpTo <G> -CiWaitMinutes 60`, then `Release.ps1 -Channel rc -Yes -Requester rc-slot -WaitMinutes 30 -CiWaitMinutes 60` from a work tree at `origin/master`. No installer is run. The new rc tag is read back (it must be an rc tag, newer than the previous release tag, and it must contain G: if `Release.ps1` resumed an older unfinished version the slot is `failed` with "release finished <tag> which does not contain <G7>" and the next slot retries), the "carries" list is the first-parent subjects on develop since the previous tag (at most 8, 120 characters each), and housekeeping runs once if it is installed. The work tree is reset and cleaned after every run.
- **Nothing a person can see changed:** the "product change" check counts `tools/release/` and other files no user sees, so a slot can get past it while the What's new check in `Promote-Develop.ps1` still has no entry newer than the last release. That refusal is not a failure of the slot. `Promote-Develop.ps1` exits with the distinct code **6** for exactly this refusal (state `missing`: nothing waiting in `docs/whatsnew/fragments`, no entry newer than the newest release, no `-NoUserVisibleChange`; the message text and the gate are unchanged) and the slot records `skipped` with the reason "Nothing a person can see has changed since <last release>; no release cut.", logs it as skipped, exits 0, prints nothing, raises no failure and does not run `Release.ps1`. The next slot checks again. Everything else stays `failed` (exit 1): note files still waiting in `docs/whatsnew/fragments`, unreadable notes, a hold, CI red, any other refusal. The slot never passes `-NoUserVisibleChange`: saying that nothing a person can see changes is a person's call (`Promote-Develop.ps1 -NoUserVisibleChange '<reason>'` by hand), and it never lets waiting notes through.
- **Release-only mode:** if a release fails after a successful promote, master contains G but the newest release tag does not. The next slot then skips `Promote-Develop.ps1` and runs only `Release.ps1` (the dry run says "release an rc only"). When master and the newest tag both contain G, the slot skips with "nothing to promote".
- **Different from the manual slot:** it promotes up to the newest *green* commit (the manual step 2 skips when the newest push run is red); it does not wait for a held lock (step 3 waits up to 30 minutes), it skips and the next slot tries again; it does not post a report. A caller reads `%LOCALAPPDATA%\Unravis\rcslot\status.json`.
- **status.json:** `{ at (UTC), outcome running|released|skipped|failed|busy, reason, rc, previous, gSha, carries[] }`, written for every run. `running` (reason `started <UTC>`, with gSha and previous) is written before the promote/release starts and overwritten by the final status, so a status that stays `running` long after its time means the run was killed (PC off, task stopped at the 6 hour limit); the next slot picks up (release-only if the promote had finished). `rc-slot.log` keeps one line per run (last 500). `last-output.txt` holds the last 40 lines of the promote or release run that ran last (secrets masked).
- **When it stops:** a `failed` run says why in `reason` (exit 1). A signing passphrase, Proton Pass or UAC stop shows as `failed` with `release: <that text>`; do that step by hand, the next slot continues. The script never writes the `release-lock` branch, never installs anything, and deletes files only inside `-WorkTree` (through git).
- **Housekeeping:** `Housekeeping.ps1` removes a registered worktree under `D:\Scratch` that has been idle for a day and is merged. The slot re-creates its work tree when that happens.

## Automatic rc as factory packets (BL-1214)

The slot above still decides; the factory's work packets (BL-1212, `tools/factory/watchdog/README.md`) do the work, so a promote or release
outlives the slot process, each step starts the moment the one before writes its completion record, and a cut-off step is seen by the
one-minute pulse. No AI is in this path.

- **Off by default.** Nothing is promoted or released unless `%LOCALAPPDATA%\Unravis\rcslot\rc-auto.json` is exactly `{ "enabled": true }`
  (optional `"mode": "packet"` (default) or `"inline"` (the old in-process run), `"workRoot"` (default `D:\Scratch\rc-cadence`),
  `"factoryStateDir"` (default `%LOCALAPPDATA%\Unravis\factory`)). Off, a slot that would go records outcome `off` with what it would have done.
- **Freeze.** On a "go" the slot makes a detached work tree at exactly G (`<workRoot>\<g7>`), runs `Promote-Develop.ps1 -UpTo G -DryRun` there
  (exit 6 = nothing a person can see changed: skipped; 5 = a hold: skipped; anything else: failed), then
  `node tools/release/rc-cadence.mjs freeze` from that tree first runs the release reconciliation (`reconcile.mjs --from <previous> --head G`,
  read-only toward GitHub, written to `<factoryStateDir>\release-reconcile\<packet id>\report.md`, one folder per packet). The packet records
  that path in `rcCadence.reconcile`. The repository folder may be the factory runtime (`%LOCALAPPDATA%\Unravis\factory\runtime`, which tracks develop). It is a sparse checkout, so every work tree the slot adds has its sparse checkout turned off. If GitHub cannot be read, or the reconciliation froze another commit or counted from another tag, the
  freeze is refused and no packet is written. Then it writes packet `rc-<version>-<g7>` and starts its first step. Outcome `frozen`.
  The version is pinned (`v0.1.0-rc.96` -> `0.1.0-rc.97`; after a stable `vX.Y.Z` -> `X.Y.(Z+1)-rc.1`).
- **Current tooling, frozen content (audit F3).** The packet has `cwd` = the frozen tree (the evidence binding, what is promoted and released) and
  `tooling: 'runtime'`: the runner (`packets.mjs`) runs each `node tools/release/<name>.mjs` step from the factory runtime the
  watchdog keeps current (`<state dir>/runtime`, found from the state folder; never from where the installed `packets.mjs` sits, and the same for the
  watchdog pass, a freeze and a job supervisor), not from the frozen commit. `continuity.json` `retryDelayMinutes` (up to three numbers, default 5/15/45) tunes the retry waits for all of them. A repair to the gate runner, `rc-cadence.mjs` or the completeness checkers merged after the
  freeze therefore reaches a packet that is already frozen. Only `tools/release/*.mjs` is redirected; a missing script in the runtime is an ordinary
  failed attempt with that reason, never a run of another copy. `gates` runs the runtime's `Promote-Develop.ps1`, `ReleaseLib.ps1` and checkers with
  `-TreeRoot` = the frozen tree as the content (preflight and the drift gate read that tree through `-JudgedRoot`, because the runtime is a sparse checkout with no web, cmd or internal folders). The per-tree pass cache records the checker's identity (`HEAD:tools` of the checker checkout); a gates run reuses a pass only from the same checker, while the frozen promote accepts any recorded pass for its tree. If someone promotes the same commit by hand while the gates are backing off, the gates exit 1 (nothing to promote) until they escalate. `promote` and `release` still run the frozen tree's own `Promote-Develop.ps1` and `Release.ps1`
  (Release.ps1 refuses a script that differs from master's). Packets frozen before this change have no `tooling` and run as before; the slot's own
  `freeze` call still runs from the frozen tree.
- **Steps** (all `node tools/release/rc-cadence.mjs <step>`, cwd the frozen tree, optional `--tree <dir>`; the packet allow-list is unchanged, and these wrappers are
  the only way a packet reaches the release scripts, with fixed arguments):
  1. `snapshot`: the tree is exactly G and clean.
  2. `gates` (changes nothing, so the factory retries it: 3 tries, 5/15/45 minute backoff; rc.98 follow-up, 22 Dec 2026, audit F5):
     `Promote-Develop.ps1 -UpTo G -GatesOnly -CiWaitMinutes 60 -TreeRoot <frozen tree>`. The same mandatory gates a promotion runs (holds, notes,
     completeness with its tests, click matrix, blackbox reliability, feature groups, release scope, requirements, collection matrix) with the same
     strictness, but real refusals (exit 7), and it stops before anything is created. The heavy checks (about 30 minutes for completeness, up to 55
     for the reliability dispatch) therefore fail in a step that can simply run again, not inside the step that changes the repository. A pass is
     written to `<release data>/rc-gates/<G>.json` (sha, tree, repository, time, tooling revision) only on exit 0, and the existing per-tree
     cache (`unravis-completeness-pass.json`) remembers the expensive passes. Exit 7 is retried like any failure (it also means "the check could not
     run"); only the LAST failed try with exit 7 supersedes the packet (as below), any other failure on the last try escalates once for a person.
  3. `promote` (changes the repository: one attempt, never re-run by itself): first it demands a gate pass for exactly this commit, this tree,
     this repository and at most 24 hours old; without one it exits 7 before any change (superseded, a fresh packet runs the gates). Then
     `Promote-Develop.ps1 -UpTo G -CiWaitMinutes 60` from the frozen tree, which runs every gate again (a pass on the same tree is remembered,
     not skipped). Nothing promotes without a pass bound to that sha, and the gates themselves are unchanged.
  4. `release`: skipped only when Release.ps1's own `state.json` says this version is `done` (a public GitHub release is not enough: a run
     cut off after Publish has not moved the feed or verified, and Verify is what withdraws a bad rc); a `stopped`, `withdrawn` or
     `withdraw-pending` state for this version exits 9 (a person decides). Before starting: master must contain G and hold the same
     `Release.ps1`, `ReleaseLib.ps1`, `ProtonPass.ps1` as G (the bootstrap needs that), and while the tag does not exist yet develop's first
     merge after G must NOT be on master (Release.ps1 pins master's newest green commit, so a later promotion by anyone would ship). Any of
     these: exit 1 for a person. Then `Release.ps1 -Channel rc -Version <version> -Yes -Requester rc-cadence -WaitMinutes 30 -CiWaitMinutes 60`.
     Two attempts at most: a cut-off run is continued once by Release.ps1's own resume, under its own locks (the BL-1207 watchdog resume
     uses the same locks, so the two never run at once). A promotion that lands between this check and the tag is caught by `verify`.
  5. `verify`: `v<version>` is public, newer than the previous release, contains G, and does NOT contain develop's first merge after G
     (printed as evidence: `developMovedPastSnapshot`, `laterMergesInRc: false`).
- **Never passed:** `-NoUserVisibleChange`, `-Again`, `-From`, `-LastGreen`, `-KeyFile`, `-KeyDir`, `-PassphraseFromProtonPass`, `-SkipVerify`.
  No passphrase or key is read by this code; Release.ps1 fetches its own.
- **A refused promote recovers by itself, a bounded number of times (rc.98, 21 Dec 2026).** `Promote-Develop.ps1` exit 7 (the completeness
  check, the click matrix or the blackbox reliability run refused) is raised before it makes any branch, pull request or merge (its header
  states this as the REFUSAL CONTRACT; `test-rc-cadence.mjs` fails if a later path could raise 7). The promote step therefore declares
  `refusalExitCodes: [7]` (`PROMOTE_PRE_MUTATION_EXITS` in `rc-cadence.mjs`): that exit is a clean refusal, not an unknown outcome. The packet is
  marked **superseded** (`progress.json` `supersededAt` and `superseded`: by `factory`, the exit code, a 600-character tail of the output stored
  as untrusted text, the old sha, the refusal fingerprint, and a history line), it is no longer open, and the next slot freezes a **new**
  packet at the newest green develop commit (the old frozen tree is never re-run: it lacks whatever fixed the refusal). Exit 7 also means "the check could not
  run" (node missing, GitHub unreadable, the reliability run timed out), so a refused commit is not shut out forever: inside a 60-minute cooldown
  `freeze` answers `waiting` (and the slot's `rc-cadence.mjs refused` pre-check skips the expensive promote dry run, outcome `skipped`); after it
  the same commit is frozen again under a suffixed id (`...-r2`, `-r3`, up to 6 tries; its release-reconcile folder is per id, so the earlier
  evidence is kept). `Promote-Develop.ps1` itself turns any exit 7 raised after its PRE-MUTATION LINE into 1 (`$script:PastPreMutation`). After 3 refused packets in a row for the same
  refusal (the fingerprint ignores numbers and ids; any 6 refusals in a row also count) the third stays escalated: one stop for a person, no
  fourth packet. A timeout, a kill, a crash or any other exit code is NOT a refusal: the step is escalated as before, and running it again
  needs the owner's confirmation (`packet.mjs retry`, interactive console). An owner stop is untouched. `packet.mjs status`, the dashboard
  packets panel and `workers.json` show such a packet as **superseded**, never as healthy or pending. It is also written as completed (`completedAt` = `supersededAt`), so an
  older installed slot, which does not know `supersededAt`, skips it instead of answering `busy` forever; everything new checks `supersededAt` first.
- **Rollout (needed once, from a normal terminal):** the installed slot script is a copy. After this lands run `pwsh tools/release/Invoke-RcSlot.ps1 -Install`
  (refreshes `%LOCALAPPDATA%\Unravis\rcslot\Invoke-RcSlot.ps1` and the 2-hourly task) and make sure the factory runtime has tracked develop. Until then the
  dashboard release panel shows the gate "Installed slot script knows superseded rc packets" as failed ("reinstall needed"), and `packet.mjs status`
  prints REINSTALL NEEDED when a superseded packet exists. A packet already escalated before this change stays escalated: `packet.mjs stop <id>` it so the slot can freeze a new one.
- **One at a time, no endless retry:** an open rc packet makes every slot `busy`; an escalated one makes it `failed` ("needs a person at step
  ...") until a person settles it (`packet.mjs retry <id> <step>`, or `packet.mjs stop <id> --note "<why>"` to end it). The slot never freezes
  a newer commit over an unsettled packet. Later merges into develop are not in the frozen rc; the next slot after the packet completes picks them up.
- **Stops for a person:** a designated blocker (`Blocker: true`), an item whose rc tag the roll cannot edit, a roll pull request a person
  closed, a red required check on a roll or notes pull request, Owner-ack for a blocker; a promote refused 3 times in a row for the same
  reason (see above; one refusal alone is recovered by a new packet), any promote end other than a declared refusal (a timeout, a kill, exit 1
  or 5, ...); a release that stopped itself. Unfinished non-blocker items and a missing rc-scope entry no longer stop it: see "Rolling scope"
  below. This code never writes an Owner-ack, an approvedRef or a drop.
- **Turn on:** from a normal terminal (not the Claude app): `pwsh tools/release/Invoke-RcSlot.ps1 -Install` (refreshes the installed copy and
  the 2-hourly task), write `rc-auto.json` as above, then `Enable-ScheduledTask -TaskName 'Unravis rc slot'`. The factory pulse
  (`Unravis-FactoryPulse`) and watchdog must be installed (they advance the packet). Turn off: delete `rc-auto.json` (or set `enabled` false);
  a packet already frozen carries on unless stopped with `packet.mjs stop`.
- **Check first:** `pwsh tools/release/Invoke-RcSlot.ps1 -DryRun` prints the decision and `automatic rc: on|off`;
  `node tools/release/rc-cadence.mjs plan --sha <G> --previous <tag>` prints the packet it would freeze; `node tools/release/rc-cadence.mjs active`
  lists open rc packets. Tests: `node --test tools/release/test-rc-cadence.mjs`, `pwsh -File tools/release/Test-RcSlot.ps1`.

## Rolling scope (owner standing policy, 20 Dec 2026, BL-1234)

Owner answer `cmsg_01VVUHoHEyyvssnDwyqE3iAcXGq5JjWTvBHaZh9UN3JqNT` (round `2026-12-20-rolling-rc-scope`, R1 "Roll them forward automatically"):
at each freeze, unfinished non-blocking items carry forward with their priority, history and requirements; repeated deferrals are tracked
and go first; no recurring scope approvals. Excluded: `Blocker: true` items, drops, security/credential/rights/deletion approvals, and the CI,
completeness, feature-group, What's new and drift gates (unchanged).

- **When:** in the slot's scope step (`Step-Scope`), when `rc-status.mjs --preflight` or `check-release-scope.mjs` refuses rc.N, automatic rc
  is on and `rc-auto.json` also says `"autoRoll": true` (off by default), no release is in flight and a product change waits. The gates are not weakened: they run again on the next green G.
- **What:** `node tools/release/rc-roll.mjs ensure --target N --wait-minutes 30` from the repository folder. On the tip of `origin/develop`,
  every item tagged rc.M (M <= N) that is not merged, not dropped and not a designated blocker gets its tag changed to rc.(N+1) and
  `; Moved: rc.M -> rc.(N+1); carried forward at the rc.N freeze ...` appended (plus `Owner-Delegation: <policy id>` when it has none).
  Earlier `Moved:` entries stay, so the first promised rc (age) and the number of moves stay readable. `rc-scope.json`: an absent `rc.N`
  entry is declared (`declaredBy`, no items: no approval is ever copied from another rc), each move is a deferral citing the policy,
  and an approved rc.N item takes its approval record to rc.(N+1). No AI; the commit is made without a work tree (the checkout is not touched).
- **Through the gates:** one pull request `auto-roll/rc.N-<sha7>` into develop. The same command later waits (bounded) for develop's
  required checks (`fast-build`) and merges it when they pass, and only when its head is one commit on develop whose content equals what the
  roll of its parent writes (notes: the Prepare-WhatsNew shape, only its version's entry changed); the merge is pinned to that verified
  head (`--match-head-commit`). Anything else is left for a person. develop needs no review (0 approvals) and repository auto-merge is off, so
  the slot merges it itself. Outcomes: `opened` (slot `skipped`), `merged` (the same slot run
  waits for a green develop commit that holds the roll and goes on; with no time left it ends `skipped` and the next slot freezes),
  `waiting` (`busy`), `clean` (nothing to roll: the real refusal stands, or "waiting for a green develop run that contains it"), `blocked`
  (designated blockers only: they hold the release and are named), `failed`/`refused` (slot `failed`: red required check, push or
  pull request failure, a roll pull request open over 3 hours, or one a person closed; delete its branch to allow a new one).
- **Interruption:** the branch name is fixed per develop tip, so a run cut off after the push only opens the pull request next time; one cut
  off after the merge finds nothing left to roll. One roll pull request at a time.
- **Release notes:** when `Promote-Develop.ps1 -DryRun` refuses because note files wait in `docs/whatsnew/fragments`, the hand-off runs the
  existing `Prepare-WhatsNew.ps1 -Version <next>` (one pull request `whatsnew/<version>`), merges it once its required checks pass
  (`rc-roll.mjs merge-green`), waits for the green develop run and freezes, all in the same run (at most 150 minutes, 3 notes pull requests). Before each notes pull request and each merge it checks again for an open promotion, a held release lock, the switch and its time limit.
  A run that hits a limit stops; the next one resumes from what is on GitHub.
- **Which commit is frozen:** the newest green develop commit. If note files wait there, the slot takes the newest older green commit that is
  covered: it holds the next version's notes, has no waiting note file, is not on master and had no packet yet. So a merge that lands after a
  commit is covered goes to the next rc and cannot hold this one. If that older commit is refused, the same run goes on with the newest green
  commit. Not covered by this rule: a note file that lands between preparing the notes and merging them, in every try, still delays the rc. No notes at all stays the "nothing a person can see changed" skip: the What's new gate is unchanged.
- **Must-haves are not hidden:** the factory queue (`tools/factory/queue.mjs`, used by the starter) puts every eligible Must moved at least
  once first (most moves, then oldest first promised rc), then the ready items a moved Must waits for; the Factory backlog drill-down lists
  ageing and repeat deferrals. Progress is the ticked (verified) count, never moves or releases.
- **Check first:** `node tools/release/rc-roll.mjs plan --target N` (what it would move, and check-release-scope on the result).
  Tests: `node --test tools/release/test-rc-roll.mjs` (planner, gates before and after, and a scratch-repository run through roll, merge,
  freeze and the packet steps with a stubbed publish, including failed push, cut-off before the pull request, red checks, stuck, closed by a
  person, killed after merge, and a cut-off release), `pwsh -File tools/release/Test-RcSlot.ps1`.

## What can go wrong, and what to do

| Case | What to do |
|---|---|
| `build` red on develop | Skip the slot. Find the red job on the newest `ci.yml` run, fix forward through a normal pull request into `develop` (or revert the bad commit by pull request). Never skip or disable a test. If only older commits are green: `Promote-Develop.ps1 -UpTo <sha>` promotes up to the last green commit. Windows-only failures hide behind the Linux fast gate: look at the Windows jobs first. |
| A pull request merges into develop during the release | Fine. Promotion takes one fixed head and merges only that; the new commit goes in the next slot. Do not re-run promotion to "include" it. |
| Release lock held by another thread | Wait and re-read (step 3). Never write the lock. A stuck run: `Release.ps1 -Status` says why; the next run on that PC takes over a crashed one. |
| PC asleep or off at the slot | The promote and release run on the PC, so the slot cannot run. Do not fake it. Next time the PC is awake, run one catch-up slot. One rc covers everything missed: never two rcs to "make up" for a missed slot. If the lock or `-Status` shows a release in progress or just finished, do nothing. |
| GitHub Actions or runner outage | Check githubstatus. If runs are queued or failing for GitHub's own reason, skip the slot, retry at the next slot. A job gets one re-run at most; a repeat failure is a real failure. |
| Flaky or Windows-only test | One re-run only. If it fails again, it is a defect: fix the test or the code (timing waits, platform file modes), record it in `docs/BACKLOG.md`. Never mark it skipped to get green. |
| Promotion conflict or unresolved review conversations on master | Master needs every review conversation resolved. Fix the valid findings (Codex threads), answer the invalid ones with what you traced, resolve them. Never admin-merge. A merge conflict: the script merges master into the promote branch; if it still conflicts, fix by hand on `promote/<sha7>`, never force-push, never squash a `promote/*` pull request. |
| The slot reports the same `failed` or `skipped` outcome every 2 hours | One log line, not one per slot: `<time> failed unchanged since <first time>, N slots (stuck 5h 10m): <reason>`, and `status.json` keeps `since`, `repeats` and `stuck`. A different reason starts a new line. The count says time is passing with no progress: look at the packet (`packet.mjs status`). |
| No changes since the last rc | Skip silently. |
| Changes since the last rc, but none a person can see (no What's new notes) | The script slot records `skipped` (see "Nothing a person can see changed" above): no failure, no release. If a person later decides a release is wanted anyway, run `Promote-Develop.ps1 -NoUserVisibleChange '<what changed and why nobody sees it>'` by hand. |
| Bad rc (found after publishing) | Pause or withdraw it with the control file (`tools/release/Set-Control.ps1`, see `docs/auto-updater/CONTROL.md`): withdrawn versions are never offered, a paused channel offers nothing. A machine that already installed it stays on it until the next rc, so fix forward and cut the next rc at once (outside the 2-hour grid if the bug is serious). Do not delete tags or releases by hand. |
| Local CI cutover changes which check gates master | Read `docs/ci/CUTOVER.md`. Until phase 2 is done by nachi, master still requires GitHub's `build`. Do not change master's required check yourself. After phase 2, step 2 above reads the check that master now requires, and the slot still waits for that exact check. |
| Signing passphrase, UAC or PC permission prompt | Stop that one step and tell nachi which step. Everything else keeps going. |
| Store or data format changes in the rc | List them in the report (for example the MCP grants store v5 is one-way: an older binary refuses it). Rollback of such an rc needs the warn-or-restore step in the backlog (BL-353). |

## Report format

One message per rc, plain words:

- `rc.N published` (or `slot skipped: <reason>` only when the skip needs nachi)
- what it carries, 3 to 8 lines from the merged pull request titles
- real-build journeys: how many reached out of how many tried, and every `not reached` with its BACKLOG id (or "not run: <why>")
- backend-only items this rc carries (`docs/ui/BACKEND-ONLY.md`), so no one looks for a button that is not there
- owed live checks (Windows, UAC, real hosts) that this rc does not prove

## Owner changes

Change the cadence by editing the scheduled task "Unravis rc slot" (`Invoke-RcSlot.ps1 -Install`, every 2 hours); pause it with `-Uninstall` or by disabling it in Task Scheduler. The older model-driven task "Unravis rc every 2 hours" (cron `0 */2 * * *`, UTC) must stay disabled while the script task is installed.

## Prototype drift gate

Before an rc slot, run `node tools/release/drift-gate.mjs` and stop if it fails. The scheduled script's release-only path also needs this check before it calls Release.ps1.
