# RC cadence: one rc every 4 hours when develop changed (25 Nov 2026, changed 13 Dec 2026)

Owner rule (nachi, 25 Nov 2026): "Try to release a new version every 2 hours if changes are there." 13 Dec 2026: nachi asked for continuous releases; cadence is 4 hours. The rc is not installed by hand: the app auto-updates itself.

Related: `docs/ci/RELEASE-TRAIN.md` (promotion, rollback), `docs/auto-updater/RELEASE-COORDINATION.md` (release lock), `docs/auto-updater/CONTROL.md` (pause or withdraw a release).

## The slot

A scheduled task fires every 4 hours. At each slot, in this order. The first "no" ends the slot.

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

`tools/release/Invoke-RcSlot.ps1` does the slot above with no model: a Windows scheduled task, "Unravis rc slot", runs it every 4 hours on the PC (`$script:SlotHours` in the script). Tests: `pwsh -File tools/release/Test-RcSlot.ps1`.

```powershell
pwsh tools/release/Invoke-RcSlot.ps1 -DryRun     # decide and print; no promote, no release, no log, no status.json
pwsh tools/release/Invoke-RcSlot.ps1 -Install    # from a normal terminal (not the Claude app); re-run after the script changes
pwsh tools/release/Invoke-RcSlot.ps1 -Uninstall  # removes the task only
```

- **Install:** copies the script and `rcslot.json` (the checkout to read git from) to `%LOCALAPPDATA%\Unravis\rcslot` and registers the task at user level: no admin, runs only while the user is logged on (so `gh` and Proton Pass work), first run in 5 minutes, then every 4 hours, one catch-up run after sleep (never two), 6 hours at most (the promote and the release each wait up to 60 minutes for CI), never two at once. **Once this task is installed, disable the old model-driven task "Unravis rc every 2 hours"**: two drivers would race for the same release. It refuses in the same cases as `tools/maint/Housekeeping.ps1 -Install` (the Claude desktop app redirects writes under `%LOCALAPPDATA%`). The installed copy runs `Promote-Develop.ps1` and `Release.ps1` from its own detached work tree (`-WorkTree`, default `D:\Scratch\relwt`), never from its own folder, so it needs no refresh when those scripts change.
- **The checks, in order** (the first "no" ends the slot with one line in `rc-slot.log` and a fresh `status.json`, exit 0, no output): single instance; tools (git, gh signed in, pwsh, Node exactly 22.23.5 in `-NodeDir`; a missing one is a `failed` run, exit 1); last release tag after `git fetch --tags --force origin` (stable `vX.Y.Z` and rc `vX.Y.Z-rc.N` in SemVer order: version first, a stable above any rc of its version, rcs by number; after a stable X.Y.Z numbering restarts at X.Y.(Z+1)-rc.1, so a lower rc number can be newer); newest green push run of `ci.yml` on develop, whose commit G must be on `origin/develop`; a product change between the tag and G (`git diff <tag>...<G>`; `internal/`, `cmd/`, `web/src/`, `tools/release/`, `go.mod`, `go.sum`, root `*.go`; tests, test data and `*.md` do not count); no open `promote/*` pull request into master and the release lock not held (read only, 404 is free, anything unreadable is a skip); something left to release: master does not contain G, or it does but the newest release tag does not (see release-only mode). **Stuck rules:** an open `promote/*` pull request created over 3 hours ago, or a held release lock whose freshest time field (heartbeat, started) is over 3 hours old, is a `failed` run ("open for over 3 hours (red or stuck build?)" / "release lock held by <who> for over 3 hours (stuck?): run Release.ps1 -Status"), not a silent skip; a time that cannot be read keeps the plain skip.
- **Then:** `Promote-Develop.ps1 -UpTo <G> -CiWaitMinutes 60`, then `Release.ps1 -Channel rc -Yes -Requester rc-slot -WaitMinutes 30 -CiWaitMinutes 60` from a work tree at `origin/master`. No installer is run. The new rc tag is read back (it must be an rc tag, newer than the previous release tag, and it must contain G: if `Release.ps1` resumed an older unfinished version the slot is `failed` with "release finished <tag> which does not contain <G7>" and the next slot retries), the "carries" list is the first-parent subjects on develop since the previous tag (at most 8, 120 characters each), and housekeeping runs once if it is installed. The work tree is reset and cleaned after every run.
- **Nothing a person can see changed:** the "product change" check counts `tools/release/` and other files no user sees, so a slot can get past it while the What's new check in `Promote-Develop.ps1` still has no entry newer than the last release. That refusal is not a failure of the slot. `Promote-Develop.ps1` exits with the distinct code **6** for exactly this refusal (state `missing`: nothing waiting in `docs/whatsnew/fragments`, no entry newer than the newest release, no `-NoUserVisibleChange`; the message text and the gate are unchanged) and the slot records `skipped` with the reason "Nothing a person can see has changed since <last release>; no release cut.", logs it as skipped, exits 0, prints nothing, raises no failure and does not run `Release.ps1`. The next slot checks again. Everything else stays `failed` (exit 1): note files still waiting in `docs/whatsnew/fragments`, unreadable notes, a hold, CI red, any other refusal. The slot never passes `-NoUserVisibleChange`: saying that nothing a person can see changes is a person's call (`Promote-Develop.ps1 -NoUserVisibleChange '<reason>'` by hand), and it never lets waiting notes through.
- **Waiting What's new notes:** when the commit to promote has `.json` files in `docs/whatsnew/fragments` (`Promote-Develop.ps1` would refuse), the slot runs `Prepare-WhatsNew.ps1` from its work tree first (one pull request into `develop`, branch `whatsnew/<version>`), waits up to 30 minutes for that pull request's required check `fast-build` to be green (`gh pr checks`), then squash-merges exactly that pull request (`gh pr merge <n> --squash`; never `--admin`, never auto-merge). It then re-reads `origin/develop` and promotes up to the new tip. Prepare failing, a red or late check or a refused merge is a `failed` slot with that reason and no release.
- **Release-only mode:** if a release fails after a successful promote, master contains G but the newest release tag does not. The next slot then skips `Promote-Develop.ps1` and runs only `Release.ps1` (the dry run says "release an rc only"). When master and the newest tag both contain G, the slot skips with "nothing to promote".
- **Different from the manual slot:** it promotes up to the newest *green* commit (the manual step 2 skips when the newest push run is red); it does not wait for a held lock (step 3 waits up to 30 minutes), it skips and the next slot tries again; it does not post a report. A caller reads `%LOCALAPPDATA%\Unravis\rcslot\status.json`.
- **status.json:** `{ at (UTC), outcome running|released|skipped|failed|busy, reason, rc, previous, gSha, carries[] }`, written for every run. `running` (reason `started <UTC>`, with gSha and previous) is written before the promote/release starts and overwritten by the final status, so a status that stays `running` long after its time means the run was killed (PC off, task stopped at the 6 hour limit); the next slot picks up (release-only if the promote had finished). `rc-slot.log` keeps one line per run (last 500). `last-output.txt` holds the last 40 lines of the promote or release run that ran last (secrets masked).
- **When it stops:** a `failed` run says why in `reason` (exit 1). A signing passphrase, Proton Pass or UAC stop shows as `failed` with `release: <that text>`; do that step by hand, the next slot continues. The script never writes the `release-lock` branch, never installs anything, and deletes files only inside `-WorkTree` (through git).
- **Housekeeping:** `Housekeeping.ps1` removes a registered worktree under `D:\Scratch` that has been idle for a day and is merged. The slot re-creates its work tree when that happens.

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
| No changes since the last rc | Skip silently. |
| Changes since the last rc, but none a person can see (no What's new notes) | The script slot records `skipped` (see "Nothing a person can see changed" above): no failure, no release. If a person later decides a release is wanted anyway, run `Promote-Develop.ps1 -NoUserVisibleChange '<what changed and why nobody sees it>'` by hand. |
| Bad rc (found after publishing) | Pause or withdraw it with the control file (`tools/release/Set-Control.ps1`, see `docs/auto-updater/CONTROL.md`): withdrawn versions are never offered, a paused channel offers nothing. A machine that already installed it stays on it until the next rc, so fix forward and cut the next rc at once (outside the 4-hour grid if the bug is serious). Do not delete tags or releases by hand. |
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

Change the cadence by editing the scheduled task "Unravis rc slot" (`Invoke-RcSlot.ps1 -Install`, every 4 hours; change `$script:SlotHours`); pause it with `-Uninstall` or by disabling it in Task Scheduler. The older model-driven task "Unravis rc every 2 hours" (cron `0 */2 * * *`, UTC) must stay disabled while the script task is installed.

## Prototype drift gate

Before an rc slot, run `node tools/release/drift-gate.mjs` and stop if it fails. The scheduled script's release-only path also needs this check before it calls Release.ps1.
