# Release stalled: detection and event-driven slot start

Answers RECOVERY-AUDIT-2026-12-22 F10 and "slot rerun on events". Inside the existing 10-minute watchdog pass
(`tools/factory/watchdog/lib/release-stall.mjs`); no AI, no new process, no new gate. The slot (`Invoke-RcSlot.ps1`, task `Unravis rc slot`) is
unchanged and still decides and publishes on its own gates.

## Detector (episode class `release-stalled`, ids `rcstall:*`)

One ordinary watchdog episode per cause: deduped by id, `since` fixed at first sight, re-reported only with the existing 30 min doubling backoff,
closed (and kept in `watchdog.json` history) the first pass the fact is gone. Shown red on the dashboard.

| Id | Raised when | Notes |
|---|---|---|
| `rcstall:age` | product work has waited over 12 h: counted from the later of the newest tag and the oldest product commit after it; not raised while the slot task or lock runs, an rc packet moves, or the slot gave the designed skip "Nothing a person can see has changed" | product rule = `Test-ProductPath` in the slot (a test compares both on a path list); tag order = `Get-LastReleaseTag` |
| `rcstall:repeat` | slot `status.json` shows `failed` 3+ times unchanged (`repeats`, `since`), or `skipped` 3+ times while product files wait | `skipped` with only docs/tests waiting is normal and never raised |
| `rcstall:packet:<id>` | an open or escalated rc packet, or a superseded one with no newer packet frozen since, shows no progress for 4 h | progress is read from content (step `startedAt`/`resumedAt`, evidence `finishedAt`, newest history line, `frozenAt`, the job's heartbeat and log), never file times: the watchdog rewrites `progress.json` every pass; a packet's own `stop` file closes that packet only |

Each episode's evidence starts with `cause class: <transient|recoverable|approval-dependent|permanent>` (taxonomy in `DURABLE-DEVELOPMENT.md`),
then the real facts with file names (the status.json line, the last `rc-slot.log` line), and `suggestedAction` is the exact next step. Approval-
dependent causes (automatic rc off, an owner hold or stop) say what the owner must do; the factory never lifts either. When git or `gh` cannot be
read the pass reports `unknown: release facts` and keeps earlier episodes untouched (it never closes on a failed read).

## Slot trigger

When the pass sees the slot idle it starts the existing task `Unravis rc slot` through the allowlisted `Start-ScheduledTask` executor (`actions.mjs`),
once per distinct change, when ALL hold: `rc-auto.json` says `enabled: true`; no owner stop (`rcslot\stop` file, or an active Home Stretch hold for
unravis/all); task state `Ready`; `rc-slot.lock` not held; no open rc packet; at most 1 start per 20 min and 24 per 24 h.
Precondition (each fires once per key; keys and every start with its reason are in `factory\rc-trigger.json`):

- `new-green-sha`: the newest green `ci.yml` develop push run differs from the slot's last `gSha` and holds product files since the last tag
  (docs/tests-only develop never starts it);
- `superseded-cooldown`: a packet was superseded, 60 min passed (= `REFUSAL_COOLDOWN_MS` in `rc-cadence.mjs`, asserted by a test) and the slot has not run since;
- `tool-failed`: the slot failed because its own tool gave no usable answer (the scope roll crashed, or `gh` output was unreadable). One more try
  per commit (per 24 h when it never got a commit), 20 min after that run. A gate that refused never matches.

The notes pull request merging is not a separate trigger: the freeze needs a green commit that contains it, which `new-green-sha` catches. A git command that hangs is killed with its process tree at 30 s; a failed `git fetch` makes the facts unknown.

A dry run (`watchdog.mjs` without `--act`) reports `would run (<reason>)` and writes nothing. The installer passes `--rcslot-dir`; without it
the whole feature is off.

## Owner alerts (BL-1254, `lib/alerts.mjs`)

At the end of an `--act` pass the watchdog shows a Windows notification for what needs a person: the last slot run failed (one per reason, whatever the commit);
a packet escalated or a `release-stalled` or `release-needs-person` episode opened (one per episode); a non-draft pull request to `develop` whose newest `fast-build` has been
red for 30 minutes to 24 hours with no run going on (one per head commit; the thread comes from the claims store). Events older than a day are not told, except a release that stands still.
A standing-still episode behind a known cause, or behind another one that was told, stays quiet; three hours after that cause went away it is told.
More than three at once become one notification.

`alerts.json` in the state folder remembers what was told for 30 days. It is written before the notification, so a crash loses one instead of repeating
it. An alert Windows did not show waits there and is tried again at the next two passes, unless its problem is over by then. Without that file the first pass only remembers what is already open. Each alert and its result (`shown` or why not) is an action in `watchdog.log`.
A notification is taken off the screen once its problem is over (BL-1322): the slot got through, was skipped or switched off, or failed for another reason, the episode closed, the
pull request was merged, closed, got a newer commit or a green check, or a newer release is out than the one whose packet stopped (such a packet is
not told at all). Only a fact that was read ends it: with GitHub, the slot status or a source of episodes unreadable, a packet held by another pass, or a run
still going on, it stays. An ended problem is forgotten, so the same one coming back is told again; when the reason that was told ends and the release still
stands still for another, that one is told. `latest` in `alerts.json` keeps the last published release for a slot that names none. New alerts go out before
old ones are withdrawn. `shown` in `alerts.json` remembers for three days (as long as Windows keeps them) what is on screen; a withdrawal that failed is tried at every pass. The text says what stopped,
never a command to run. The hourly report shows one of its own, when develop breaks, and withdraws it in the first hour develop is green;
one that Windows did not show is tried again the next hour. Every
other bottleneck (a queue, a busy PC) is only in the report.
Alerts only tell: they never start, retry, merge or fix anything. They appear on this PC while the owner is signed in; there is no phone alert.

## Dashboard

The rc panel reads `rcslot\status.json` and the `rcstall:*` episodes in `escalation.json`: health `failed` and "not ready" / "RELEASE STALLED"
wording while the slot's last outcome is `failed` or an episode is open; new mandatory gate `slot-outcome` (unknown when `status.json` is missing or `escalation.json` is missing or older than 30 min).

## Not proven here

Tests use real git repositories, real files and the real watchdog pass; `gh` and the task start are faked. A live start of `Unravis rc slot` on
this PC and the installed task picking up `--rcslot-dir` are proven only after the installer runs from develop (`Install-Watchdog.ps1 -Install`).
