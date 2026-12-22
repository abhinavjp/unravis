# Release stalled: detection and event-driven slot start

Answers RECOVERY-AUDIT-2026-12-22 F10 and "slot rerun on events". Inside the existing 10-minute watchdog pass
(`tools/factory/watchdog/lib/release-stall.mjs`); no AI, no new process, no new gate. The slot (`Invoke-RcSlot.ps1`, task `Unravis rc slot`) is
unchanged and still decides and publishes on its own gates.

## Detector (episode class `release-stalled`, ids `rcstall:*`)

One ordinary watchdog episode per cause: deduped by id, `since` fixed at first sight, re-reported only with the existing 30 min doubling backoff,
closed (and kept in `watchdog.json` history) the first pass the fact is gone. Shown red on the dashboard.

| Id | Raised when | Notes |
|---|---|---|
| `rcstall:age` | newest release tag older than 12 h and `origin/develop` holds product files since it | product rule = `Test-ProductPath` in the slot (a test compares both on a path list); tag order = `Get-LastReleaseTag` |
| `rcstall:repeat` | slot `status.json` shows `failed` 3+ times unchanged (`repeats`, `since`), or `skipped` 3+ times while product files wait | `skipped` with only docs/tests waiting is normal and never raised |
| `rcstall:packet:<id>` | an open or escalated rc packet, or a superseded one with no newer packet, shows no progress for 4 h | progress = `progress.json`, `packet.json`, the step job's heartbeat and log |

Each episode's evidence starts with `cause class: <transient|recoverable|approval-dependent|permanent>` (taxonomy in `DURABLE-DEVELOPMENT.md`),
then the real facts with file names (the status.json line, the last `rc-slot.log` line), and `suggestedAction` is the exact next step. Approval-
dependent causes (automatic rc off, an owner hold or stop) say what the owner must do; the factory never lifts either. When git or `gh` cannot be
read the pass reports `unknown: release facts` and keeps earlier episodes untouched (it never closes on a failed read).

## Slot trigger

When the pass sees the slot idle it starts the existing task `Unravis rc slot` through the allowlisted `Start-ScheduledTask` executor (`actions.mjs`),
once per distinct change, when ALL hold: `rc-auto.json` says `enabled: true`; no owner stop (`rcslot\stop` file, an active Home Stretch hold for
unravis/all, an rc packet `stop` file); task state `Ready`; `rc-slot.lock` not held; no open rc packet; at most 1 start per 20 min and 8 per 24 h.
Precondition (each fires once per key; keys and every start with its reason are in `factory\rc-trigger.json`):

- `new-green-sha`: the newest green `ci.yml` develop push run differs from the slot's last `gSha` and holds product files since the last tag
  (docs/tests-only develop never starts it);
- `notes-merged`: the `whatsnew/<version>` pull request the slot waits on merged after the slot's last run;
- `superseded-cooldown`: a packet was superseded, 20 min passed and the slot has not run since.

A dry run (`watchdog.mjs` without `--act`) reports `would run (<reason>)` and writes nothing. The installer passes `--rcslot-dir`; without it
the whole feature is off.

## Dashboard

The rc panel reads `rcslot\status.json` and the `rcstall:*` episodes in `escalation.json`: health `failed` and "not ready" / "RELEASE STALLED"
wording while the slot's last outcome is `failed` or an episode is open; new mandatory gate `slot-outcome` (unknown when `status.json` is missing).

## Not proven here

Tests use real git repositories, real files and the real watchdog pass; `gh` and the task start are faked. A live start of `Unravis rc slot` on
this PC and the installed task picking up `--rcslot-dir` are proven only after the installer runs from develop (`Install-Watchdog.ps1 -Install`).
